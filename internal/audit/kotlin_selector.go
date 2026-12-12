package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

// Port of the pure selector, typed-evidence and gap rules in
// engine/crates/legion-audit/src/native_providers/code/kotlin_detekt.rs
// (select_kotlin_files, glob_match, validate_typed_evidence, validate_pin,
// plan gap ordering). It reads no files, runs no process and builds no argv.

// KotlinSelectorLimitations lists what this port does not prove.
var KotlinSelectorLimitations = []string{
	"selection and gaps are computed from the supplied inventory entries only: nothing here proves detekt, a JDK or any classpath exists or ran",
	"typed evidence is checked for shape, seals, target, variant and provenance flags; the caller's importer must set Authenticated, this code never verifies provenance",
	"a runnable plan is not coverage: findings, report parsing, exit classification and plugin qualification are not ported",
	"scope digest, owned config digest, argv, SARIF parsing and plugin qualification gaps of the Rust source are not ported, so no byte parity with Rust scope_digest is claimed",
	"the source selection result is never typed coverage: TypedPlanReady is true only for typed mode with zero gaps",
}

const (
	KotlinSourceProviderID = "code.kotlin.detekt-source"
	KotlinTypedProviderID  = "code.kotlin.detekt-typed"

	KotlinPinnedDetektVersion = "1.23.8"

	KotlinProvenanceAdmittedBuild       = "admitted-build"
	KotlinProvenanceAuthenticatedImport = "authenticated-import"
)

const kotlinProvenanceUnknownGapKind = "typed-provenance-unknown"
const kotlinSelectorDigestPrefix = "sha256:"
const kotlinSelectorDigestLen = 71
const kotlinGapZeroFiles = "detekt-zero-files-selected"
const kotlinGapDigestMissing = "detekt-distribution-digest-missing"
const kotlinGapJDKMissing = "jdk-version-missing"
const kotlinGapLanguageMissing = "kotlin-language-version-missing"
const kotlinGapJVMTargetMissing = "jvm-target-missing"
const kotlinGapVersionMismatchPrefix = "detekt-version-mismatch:"
const kotlinGapUnsealedFilePrefix = "detekt-scanned-file-unsealed:"
const kotlinGapUnsupportedSyntaxPrefix = "detekt-unsupported-syntax:"

// KotlinMode selects the provider. The two modes never share outcomes.
type KotlinMode string

const (
	KotlinModeSource KotlinMode = "source"
	KotlinModeTyped  KotlinMode = "typed"
)

// ProviderID returns the provider id of the mode, or "" for an unknown mode.
func (m KotlinMode) ProviderID() string {
	switch m {
	case KotlinModeSource:
		return KotlinSourceProviderID
	case KotlinModeTyped:
		return KotlinTypedProviderID
	}
	return ""
}

// KotlinProviderSelectorExtensions is the frozen denominator selector shared by
// both modes (anyExtension kt, kts). kts is selected so it is accounted for.
func KotlinProviderSelectorExtensions() []string { return []string{"kt", "kts"} }

// KotlinEntry is one inventory entry. Digest "" means no digest was frozen.
type KotlinEntry struct {
	Path   string
	Digest string
}

// KotlinFile is a frozen scanned file.
type KotlinFile struct {
	Path   string
	Digest string
}

// KotlinExclusion is a repository-relative glob with a reason.
type KotlinExclusion struct {
	Pattern string
	Reason  string
}

// KotlinExcluded names a selected path and the frozen pattern that claimed it.
type KotlinExcluded struct {
	Path    string
	Pattern string
}

// KotlinSelection accounts for every selected kt/kts path: scanned, excluded
// with its pattern, or unsupported (kts). Modules maps the nearest build-file
// directory ("" is the repository root) to its scanned paths.
type KotlinSelection struct {
	Scanned     []KotlinFile
	Excluded    []KotlinExcluded
	Unsupported []string
	Modules     map[string][]string
}

var kotlinBuildFiles = map[string]bool{
	"build.gradle": true, "build.gradle.kts": true,
	"settings.gradle": true, "settings.gradle.kts": true, "pom.xml": true,
}

func kotlinNameOf(path string) string {
	return path[strings.LastIndex(path, "/")+1:]
}

func kotlinDirOf(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[:i]
	}
	return ""
}

// kotlinExtension is the ASCII-lowercased text after the last '.' of the file
// name; a name with no dot has none. A leading-dot name such as ".kt" has "kt".
func kotlinExtension(path string) string {
	name := kotlinNameOf(path)
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return ""
	}
	b := []byte(name[i+1:])
	for j, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[j] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// KotlinGlobMatch matches a repository-relative '/' path. A whole segment "**"
// spans zero or more segments; '*' and '?' stay inside one segment.
func KotlinGlobMatch(pattern, path string) bool {
	return kotlinGlobSegments(strings.Split(pattern, "/"), strings.Split(path, "/"))
}

func kotlinGlobSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for skip := 0; skip <= len(path); skip++ {
			if kotlinGlobSegments(pattern[1:], path[skip:]) {
				return true
			}
		}
		return false
	}
	if len(path) == 0 || !kotlinGlobSegment(pattern[0], path[0]) {
		return false
	}
	return kotlinGlobSegments(pattern[1:], path[1:])
}

func kotlinGlobSegment(pattern, segment string) bool {
	p, s := []rune(pattern), []rune(segment)
	pi, si, star, mark := 0, 0, -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// SelectKotlinFiles ports select_kotlin_files. kts is unsupported before any
// exclusion is considered; the first matching exclusion claims a kt file.
func SelectKotlinFiles(entries []KotlinEntry, exclusions []KotlinExclusion) KotlinSelection {
	dirSet := map[string]bool{}
	for _, e := range entries {
		if kotlinBuildFiles[kotlinNameOf(e.Path)] {
			dirSet[kotlinDirOf(e.Path)] = true
		}
	}
	moduleOf := func(path string) string {
		best, found := "", false
		for dir := range dirSet {
			if dir == "" || strings.HasPrefix(path, dir+"/") {
				if !found || len(dir) > len(best) {
					best, found = dir, true
				}
			}
		}
		return best
	}
	var kotlin []KotlinEntry
	for _, e := range entries {
		if x := kotlinExtension(e.Path); x == "kt" || x == "kts" {
			kotlin = append(kotlin, e)
		}
	}
	sort.SliceStable(kotlin, func(i, j int) bool { return kotlin[i].Path < kotlin[j].Path })
	sel := KotlinSelection{Modules: map[string][]string{}}
files:
	for _, e := range kotlin {
		if kotlinExtension(e.Path) == "kts" {
			sel.Unsupported = append(sel.Unsupported, e.Path)
			continue
		}
		for _, x := range exclusions {
			if KotlinGlobMatch(x.Pattern, e.Path) {
				sel.Excluded = append(sel.Excluded, KotlinExcluded{Path: e.Path, Pattern: x.Pattern})
				continue files
			}
		}
		m := moduleOf(e.Path)
		sel.Modules[m] = append(sel.Modules[m], e.Path)
		sel.Scanned = append(sel.Scanned, KotlinFile{Path: e.Path, Digest: e.Digest})
	}
	return sel
}

func kotlinIsSHA256(v string) bool {
	if len(v) != kotlinSelectorDigestLen || !strings.HasPrefix(v, kotlinSelectorDigestPrefix) {
		return false
	}
	for i := len(kotlinSelectorDigestPrefix); i < len(v); i++ {
		c := v[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func kotlinGap(provider, kind string) string { return provider + ":" + kind }

func kotlinSortDedup(gaps []string) []string {
	sort.Strings(gaps)
	out := gaps[:0]
	for i, g := range gaps {
		if i == 0 || g != gaps[i-1] {
			out = append(out, g)
		}
	}
	return out
}

// KotlinToolPin is the pinned detekt and JVM identity supplied by the caller.
type KotlinToolPin struct {
	DetektVersion         string
	DistributionDigest    string
	JDKVersion            string
	KotlinLanguageVersion string
	JVMTarget             string
}

// ValidateKotlinPin returns the named pin gaps in validation order.
func ValidateKotlinPin(pin KotlinToolPin, providerID string) []string {
	var gaps []string
	if pin.DetektVersion != KotlinPinnedDetektVersion {
		gaps = append(gaps, kotlinGap(providerID, kotlinGapVersionMismatchPrefix+pin.DetektVersion))
	}
	if !kotlinIsSHA256(pin.DistributionDigest) {
		gaps = append(gaps, kotlinGap(providerID, kotlinGapDigestMissing))
	}
	if strings.TrimSpace(pin.JDKVersion) == "" {
		gaps = append(gaps, kotlinGap(providerID, kotlinGapJDKMissing))
	}
	if strings.TrimSpace(pin.KotlinLanguageVersion) == "" {
		gaps = append(gaps, kotlinGap(providerID, kotlinGapLanguageMissing))
	}
	if strings.TrimSpace(pin.JVMTarget) == "" {
		gaps = append(gaps, kotlinGap(providerID, kotlinGapJVMTargetMissing))
	}
	return gaps
}

// KotlinClasspathEntry is one sealed classpath element.
type KotlinClasspathEntry struct {
	Path   string
	Digest string
}

// KotlinClasspathDigest is sha256 over path NUL digest lines, sorted by path
// and joined by "\n".
func KotlinClasspathDigest(cp []KotlinClasspathEntry) string {
	items := append([]KotlinClasspathEntry(nil), cp...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Path < items[j].Path })
	lines := make([]string, len(items))
	for i, e := range items {
		lines[i] = e.Path + "\x00" + e.Digest
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return kotlinSelectorDigestPrefix + hex.EncodeToString(sum[:])
}

// KotlinTypedProvenance records how typed evidence was produced. Authenticated
// is meaningful for an authenticated import and must be set by the importer.
type KotlinTypedProvenance struct {
	Kind           string
	ReceiptID      string
	ArtifactDigest string
	Attestor       string
	Authenticated  bool
}

// KotlinTypedEvidence is exact typed input from a build or authenticated import.
type KotlinTypedEvidence struct {
	Classpath         []KotlinClasspathEntry
	ClasspathDigest   string
	GeneratedSources  []KotlinFile
	CompilationTarget string
	Variant           string
	Provenance        KotlinTypedProvenance
}

// ValidateKotlinTypedEvidence ports validate_typed_evidence with the typed
// provider id. Nil evidence is typed-classpath-missing. Result is sorted and
// de-duplicated; empty means typed coverage may be attempted, nothing more.
func ValidateKotlinTypedEvidence(ev *KotlinTypedEvidence, expectedTarget, expectedVariant string) []string {
	const id = KotlinTypedProviderID
	if ev == nil {
		return []string{kotlinGap(id, "typed-classpath-missing")}
	}
	var gaps []string
	if len(ev.Classpath) == 0 {
		gaps = append(gaps, kotlinGap(id, "typed-classpath-empty"))
	}
	for _, e := range ev.Classpath {
		if strings.TrimSpace(e.Path) == "" || !kotlinIsSHA256(e.Digest) {
			gaps = append(gaps, kotlinGap(id, "typed-classpath-entry-unsealed:"+e.Path))
		}
	}
	if ev.ClasspathDigest != KotlinClasspathDigest(ev.Classpath) {
		gaps = append(gaps, kotlinGap(id, "typed-classpath-digest-mismatch"))
	}
	for _, g := range ev.GeneratedSources {
		if !kotlinIsSHA256(g.Digest) {
			gaps = append(gaps, kotlinGap(id, "typed-generated-source-unsealed:"+g.Path))
		}
	}
	if expectedTarget == "" || ev.CompilationTarget != expectedTarget {
		gaps = append(gaps, kotlinGap(id, "typed-target-mismatch:"+ev.CompilationTarget))
	}
	if expectedVariant == "" || ev.Variant != expectedVariant {
		gaps = append(gaps, kotlinGap(id, "typed-variant-mismatch:"+ev.Variant))
	}
	p := ev.Provenance
	switch p.Kind {
	case KotlinProvenanceAdmittedBuild:
		if strings.TrimSpace(p.ReceiptID) == "" {
			gaps = append(gaps, kotlinGap(id, "typed-build-receipt-missing"))
		}
		if !kotlinIsSHA256(p.ArtifactDigest) {
			gaps = append(gaps, kotlinGap(id, "typed-build-artifact-unsealed"))
		}
	case KotlinProvenanceAuthenticatedImport:
		if !p.Authenticated || strings.TrimSpace(p.Attestor) == "" {
			gaps = append(gaps, kotlinGap(id, "typed-import-unauthenticated"))
		}
		if !kotlinIsSHA256(p.ArtifactDigest) {
			gaps = append(gaps, kotlinGap(id, "typed-import-artifact-unsealed"))
		}
	default:
		// Rust cannot represent an unknown kind; Go refuses it by name.
		gaps = append(gaps, kotlinGap(id, kotlinProvenanceUnknownGapKind))
	}
	return kotlinSortDedup(gaps)
}

// KotlinSelectorResult is one mode's selection and gaps. Gaps is sorted and
// de-duplicated. Runnable is true when no blocking gap exists; unsupported
// kts syntax is a coverage gap but never blocks the kt files.
type KotlinSelectorResult struct {
	Mode                 KotlinMode
	ProviderID           string
	Selection            KotlinSelection
	Gaps                 []string
	Runnable             bool
	TypedClasspathDigest string
}

// TypedPlanReady is true only for typed mode with a runnable plan and no gap of
// any kind. A source result, or a typed result with any gap, is never typed.
func (r KotlinSelectorResult) TypedPlanReady() bool {
	return r.Mode == KotlinModeTyped && r.Runnable && len(r.Gaps) == 0
}

// PlanKotlinSource selects and gaps the source mode. It never consults typed
// evidence, a Gradle wrapper, repo plugin or repo script.
func PlanKotlinSource(entries []KotlinEntry, pin KotlinToolPin, exclusions []KotlinExclusion) KotlinSelectorResult {
	return planKotlin(KotlinModeSource, entries, pin, exclusions, nil, nil)
}

// PlanKotlinTyped selects and gaps the typed mode. Invalid typed evidence adds
// its gaps and is dropped (no classpath digest); it never borrows source
// coverage, and a separate PlanKotlinSource result stays independent.
func PlanKotlinTyped(entries []KotlinEntry, pin KotlinToolPin, exclusions []KotlinExclusion, ev *KotlinTypedEvidence, expectedTarget, expectedVariant string) KotlinSelectorResult {
	gaps := ValidateKotlinTypedEvidence(ev, expectedTarget, expectedVariant)
	var used *KotlinTypedEvidence
	if len(gaps) == 0 {
		used = ev
	}
	return planKotlin(KotlinModeTyped, entries, pin, exclusions, used, gaps)
}

func planKotlin(mode KotlinMode, entries []KotlinEntry, pin KotlinToolPin, exclusions []KotlinExclusion, typed *KotlinTypedEvidence, typedGaps []string) KotlinSelectorResult {
	id := mode.ProviderID()
	sel := SelectKotlinFiles(entries, exclusions)
	gaps := ValidateKotlinPin(pin, id)
	gaps = append(gaps, typedGaps...)
	if len(sel.Scanned) == 0 {
		gaps = append(gaps, kotlinGap(id, kotlinGapZeroFiles))
	}
	for _, f := range sel.Scanned {
		if !kotlinIsSHA256(f.Digest) {
			gaps = append(gaps, kotlinGap(id, kotlinGapUnsealedFilePrefix+f.Path))
		}
	}
	blocking := len(gaps)
	for _, p := range sel.Unsupported {
		gaps = append(gaps, kotlinGap(id, kotlinGapUnsupportedSyntaxPrefix+p))
	}
	res := KotlinSelectorResult{
		Mode:       mode,
		ProviderID: id,
		Selection:  sel,
		Gaps:       kotlinSortDedup(gaps),
		Runnable:   blocking == 0,
	}
	if typed != nil {
		res.TypedClasspathDigest = typed.ClasspathDigest
	}
	return res
}
