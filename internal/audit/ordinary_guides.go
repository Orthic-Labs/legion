package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	ordinaryInvocationKind = "legion-audit-invocation"
	// guidanceVersion marks a review plan whose lens questions carry the lens
	// plan and whose lens-to-unit invocations are frozen. Earlier plans have 0.
	// Version 2 freezes the obligations and the basis of each review; a plan of
	// version 1 stays readable and is never reused.
	guidanceVersion = 2
	// guideSkillMinVersion is the oldest audit skill whose guide files match this binary.
	guideSkillMinVersion = "1.1.0"
	maxGuideExcerpt      = 8192
	maxInvocationGuides  = 5
	maxGuideFile         = 256 << 10
	noCardExcerpt        = "No pattern card names this lens."
)

// GuideRef is one guide a reviewer receives: where it came from, the digest of
// the whole file and the bounded excerpt the reviewer reads.
type GuideRef struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Digest    string `json:"digest"`
	Bytes     int    `json:"bytes"`
	Excerpt   string `json:"excerpt"`
	Truncated bool   `json:"truncated,omitempty"`
}

// GuideSource says which audit skill the guides came from, or why none were delivered.
type GuideSource struct {
	Skill      string `json:"skill"`
	Version    string `json:"version,omitempty"`
	Limitation string `json:"limitation,omitempty"`
}

// ReviewInvocation is invocations/<lens>/<unit>.json: what one lens receives
// for one unit besides the unit's source files. It stays outside the shared unit
// JSON so a unit reused by several lenses keeps one digest.
type ReviewInvocation struct {
	SchemaVersion int         `json:"schemaVersion"`
	Kind          string      `json:"kind"`
	Lens          string      `json:"lens"`
	Unit          string      `json:"unit"`
	PacketDigest  string      `json:"packetDigest"`
	FilesDigest   string      `json:"filesDigest"`
	Contract      string      `json:"contract"`
	Questions     []string    `json:"questions"`
	Standards     []unitPath  `json:"standards,omitempty"`
	GuideSource   GuideSource `json:"guideSource"`
	Guides        []GuideRef  `json:"guides"`
	OmittedGuides []string    `json:"omittedGuides,omitempty"`
	// Result tells the reviewer which field binds the answer to this invocation.
	Result string `json:"result"`
	// Flows, Counterparts and Limitations are bounded context from outside the
	// unit. A counterpart may be cited as evidence, earns no review credit and
	// is not a judged file.
	Flows               []FlowRecord  `json:"flows,omitempty"`
	Counterparts        []Counterpart `json:"counterparts,omitempty"`
	OmittedCounterparts int           `json:"omittedCounterparts,omitempty"`
	Limitations         []string      `json:"limitations,omitempty"`
	// Withheld names dependency source this lens needed to judge an effect of
	// the unit and did not receive. It keeps the lens a GAP.
	Withheld []string `json:"withheld,omitempty"`
	// Basis is what outside the unit this review rests on. A resumed run reuses the answer only when it is the same.
	Basis []unitPath `json:"basis,omitempty"`
	// Obligations are what this lens must show for this unit, and Answer says how.
	Obligations []ReviewObligation `json:"obligations,omitempty"`
	Answer      string             `json:"obligationAnswer,omitempty"`
}

const obligationAnswerField = "Answer each obligation without gaps in the result's obligations array: obligation_id, status CHECKED or GAP, observation, evidence_ref (path:start-end, one or a list, covering every site listed), evidence_type, snapshot_sha (the filesDigest of this file), and app_root, guide_digest and dependency_context as given here. Put the id of a finding that breaks the claim in findings; the obligation is still CHECKED. A GAP needs a reason. Every obligation listed applies, so if you think one does not, answer GAP and say why. An obligation without an answer stays a GAP, and a finding on one obligation closes no other."

const invocationResultField = "Set invocationDigest in the result to the digest review.json lists for this lens and unit, which is the SHA-256 of this file. A result without it is refused."

// effectLenses judge what a handler's effect does, so they need its source.
var effectLenses = []string{"correctness", "data-safety", "resilience", "security"}

// InvocationRef binds an invocation file to review.json. GuideDigest ignores the
// unit id so a resumed run can compare it across runs.
type InvocationRef struct {
	Lens        string `json:"lens"`
	Unit        string `json:"unit"`
	Digest      string `json:"digest"`
	GuideDigest string `json:"guideDigest"`
	// OmittedGuides are shown and never block. Withheld keeps the lens a GAP.
	OmittedGuides []string `json:"omittedGuides,omitempty"`
	Withheld      []string `json:"withheld,omitempty"`
}

type guideSignals struct{ tauri, sqlite, react, qwik bool }

type guideSpec struct {
	id, file string
	lenses   []string
	cards    bool
	match    func(paths []string, s guideSignals) bool
}

func anyExt(paths []string, exts ...string) bool {
	for _, p := range paths {
		if slices.Contains(exts, strings.ToLower(path.Ext(p))) {
			return true
		}
	}
	return false
}

func anyBase(paths []string, name string) bool {
	for _, p := range paths {
		if path.Base(p) == name {
			return true
		}
	}
	return false
}

func anyWorkflow(paths []string) bool {
	for _, p := range paths {
		if strings.HasPrefix(p, ".github/workflows/") && anyExt([]string{p}, ".yml", ".yaml") {
			return true
		}
	}
	return false
}

func anyMigration(paths []string) bool {
	for _, p := range paths {
		if strings.ToLower(path.Ext(p)) == ".sql" || strings.Contains("/"+strings.ToLower(p), "/migrations/") {
			return true
		}
	}
	return false
}

var (
	rubricCode  = []string{"correctness", "security", "resilience", "performance"}
	desktopSeam = []string{"correctness", "performance", "security", "resilience", "release-readiness", "platform-parity", "data-safety"}
)

// guideSpecs is the routing of lens-routing.md. Order is priority when more than
// maxInvocationGuides apply; the rest are listed as omitted, never dropped silently.
var guideSpecs = []guideSpec{
	{id: "pattern-cards", file: "references/pattern-cards.md", cards: true,
		lenses: []string{"a11y", "architecture", "correctness", "data-safety", "doc-drift", "performance", "release-readiness", "resilience", "security", "platform-parity"},
		match:  func([]string, guideSignals) bool { return true }},
	{id: "desktop-tauri", file: "references/desktop-tauri-checklist.md", lenses: desktopSeam,
		match: func(_ []string, s guideSignals) bool { return s.tauri }},
	{id: "sqlite-local-first", file: "references/sqlite-local-first.md", lenses: []string{"performance", "data-safety"},
		match: func(_ []string, s guideSignals) bool { return s.sqlite }},
	{id: "migration-safety", file: "references/migration-safety.md", lenses: []string{"data-safety"},
		match: func(p []string, _ guideSignals) bool { return anyMigration(p) }},
	{id: "a11y-checklist", file: "references/a11y-checklist.md", lenses: []string{"a11y"},
		match: func([]string, guideSignals) bool { return true }},
	{id: "rubric-rust", file: "references/rubrics/rust.md", lenses: rubricCode,
		match: func(p []string, _ guideSignals) bool { return anyExt(p, ".rs") }},
	{id: "rubric-swift", file: "references/rubrics/swift.md", lenses: []string{"correctness", "security", "resilience", "platform-parity"},
		match: func(p []string, _ guideSignals) bool { return anyExt(p, ".swift") }},
	{id: "rubric-github-workflow", file: "references/rubrics/github-workflow.md", lenses: []string{"security", "release-readiness"},
		match: func(p []string, _ guideSignals) bool { return anyWorkflow(p) }},
	{id: "rubric-cargo-toml", file: "references/rubrics/cargo-toml.md", lenses: []string{"security", "release-readiness", "minimize"},
		match: func(p []string, _ guideSignals) bool { return anyBase(p, "Cargo.toml") }},
	{id: "rubric-typescript", file: "references/rubrics/typescript.md", lenses: rubricCode,
		match: func(p []string, _ guideSignals) bool { return anyExt(p, ".ts", ".tsx", ".mts", ".cts") }},
	{id: "rubric-react", file: "references/rubrics/react.md", lenses: []string{"correctness", "security", "performance", "a11y"},
		match: func(p []string, s guideSignals) bool { return s.react && anyExt(p, ".tsx", ".jsx") }},
	{id: "rubric-qwik", file: "references/rubrics/qwik.md", lenses: []string{"correctness", "security", "performance"},
		match: func(p []string, s guideSignals) bool { return s.qwik && anyExt(p, ".ts", ".tsx", ".js", ".jsx") }},
}

func guideSpecByID(id string) *guideSpec {
	for i := range guideSpecs {
		if guideSpecs[i].id == id {
			return &guideSpecs[i]
		}
	}
	return nil
}

func selectGuides(lens string, paths []string, s guideSignals) (chosen []guideSpec, omitted []string) {
	for _, g := range guideSpecs {
		if !slices.Contains(g.lenses, lens) || !g.match(paths, s) {
			continue
		}
		if len(chosen) == maxInvocationGuides {
			omitted = append(omitted, g.id)
			continue
		}
		chosen = append(chosen, g)
	}
	return chosen, omitted
}

func readGuideSignals(root string, files FrozenFiles) guideSignals {
	var s guideSignals
	for _, f := range files.Judged() {
		lower := strings.ToLower(f.Path)
		base := path.Base(lower)
		if strings.HasPrefix(lower, "src-tauri/") || strings.Contains(lower, "/src-tauri/") || base == "tauri.conf.json" {
			s.tauri = true
		}
		switch base {
		case "package.json", "cargo.toml", "go.mod", "pyproject.toml", "requirements.txt":
		default:
			continue
		}
		src, err := ReadJudgedSources(root, []FrozenFile{f})
		if err != nil {
			continue
		}
		text := strings.ToLower(string(src[f.Path]))
		if base == "package.json" {
			s.react = s.react || strings.Contains(text, `"react"`)
			s.qwik = s.qwik || strings.Contains(text, "@builder.io/qwik") || strings.Contains(text, "@qwik.dev/core")
		}
		s.sqlite = s.sqlite || strings.Contains(text, "sqlite") || strings.Contains(text, "sqlcipher")
	}
	return s
}

type guideFile struct {
	data   []byte
	digest string
}

type guideLibrary struct {
	dir   string
	files map[string]guideFile
}

// readInRoot reads one regular file below dir. A link that leaves dir is refused.
func readInRoot(dir, rel string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return readFromRoot(root, rel, limit)
}

func readFromRoot(root *os.Root, rel string, limit int64) ([]byte, error) {
	name := filepath.FromSlash(rel)
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%s is not a regular file of at most %d bytes", rel, limit)
	}
	return root.ReadFile(name)
}

func (l *guideLibrary) load(rel string) (guideFile, error) {
	if f, ok := l.files[rel]; ok {
		return f, nil
	}
	data, err := readInRoot(l.dir, rel, maxGuideFile)
	if err != nil {
		return guideFile{}, err
	}
	f := guideFile{data: data, digest: bytesDigest(data)}
	l.files[rel] = f
	return f, nil
}

var skillVersionLine = regexp.MustCompile(`(?m)^[ \t]*version:[ \t]*([0-9]+\.[0-9]+\.[0-9]+)[ \t]*$`)

func skillVersion(raw []byte) string {
	m := skillVersionLine.FindSubmatch(raw)
	if m == nil {
		return ""
	}
	return string(m[1])
}

func versionAtLeast(have, want string) bool {
	h, w := strings.Split(have, "."), strings.Split(want, ".")
	if len(h) != 3 || len(w) != 3 {
		return false
	}
	for i := range h {
		a, errA := strconv.Atoi(h[i])
		b, errB := strconv.Atoi(w[i])
		if errA != nil || errB != nil {
			return false
		}
		if a != b {
			return a > b
		}
	}
	return true
}

// openGuideLibrary finds the audit skill folder. A named folder must work; an
// installed one that is absent, old or incomplete becomes a recorded limitation.
func openGuideLibrary(explicit string) (*guideLibrary, GuideSource, error) {
	src := GuideSource{Skill: "audit"}
	dirs := []string{}
	if explicit != "" {
		dirs = append(dirs, explicit)
	} else {
		for _, env := range []string{"LEGION_PLUGIN_ROOT", "CLAUDE_PLUGIN_ROOT"} {
			if v := os.Getenv(env); v != "" {
				dirs = append(dirs, filepath.Join(v, "skills", "audit"))
			}
		}
	}
	for _, dir := range dirs {
		raw, err := readInRoot(dir, "SKILL.md", 64<<10)
		if err != nil {
			if explicit != "" {
				return nil, src, fmt.Errorf("--skill-dir %s holds no readable audit SKILL.md: %w", explicit, err)
			}
			continue
		}
		version := skillVersion(raw)
		if !versionAtLeast(version, guideSkillMinVersion) {
			if explicit != "" {
				return nil, src, fmt.Errorf("the audit skill in %s is version %q; this legion needs %s or later for its guides", explicit, version, guideSkillMinVersion)
			}
			src.Limitation = "the installed audit skill is older than " + guideSkillMinVersion + "; its guides were not delivered"
			return nil, src, nil
		}
		src.Version = version
		return &guideLibrary{dir: dir, files: map[string]guideFile{}}, src, nil
	}
	src.Limitation = "no audit skill folder was found; reviewers received the lens questions but no guides. Pass --skill-dir <audit skill folder> to deliver them"
	return nil, src, nil
}

var cardRow = regexp.MustCompile("^\\| `([a-z0-9-]+)` / ([a-z0-9-]+) \\| ([^|]*)\\|([^|]*)\\|([^|]*)\\|")

func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + "..."
}

// cardExcerpt lists the pattern cards a lens owns with trigger, trace and clean
// control. Each part is shortened only as far as the excerpt limit needs.
func cardExcerpt(content []byte, lens string) string {
	out := cardList(content, lens, 500)
	for _, width := range []int{200, 100} {
		if len(out) <= maxGuideExcerpt {
			break
		}
		out = cardList(content, lens, width)
	}
	return out
}

func cardList(content []byte, lens string, width int) string {
	var b strings.Builder
	for _, line := range strings.Split(string(content), "\n") {
		m := cardRow.FindStringSubmatch(line)
		if m == nil || m[2] != lens {
			continue
		}
		fmt.Fprintf(&b, "- %s: %s Trace: %s Clean control: %s\n", m[1], clipText(strings.TrimSpace(m[3]), width), clipText(strings.TrimSpace(m[4]), width), clipText(strings.TrimSpace(m[5]), width))
	}
	if b.Len() == 0 {
		return noCardExcerpt
	}
	return b.String()
}

func boundExcerpt(content []byte) (string, bool) {
	if len(content) <= maxGuideExcerpt {
		return string(content), false
	}
	cut := string(content[:maxGuideExcerpt])
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i+1]
	}
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut, true
}

func guideDigest(inv ReviewInvocation) string {
	parts := []any{inv.Questions, inv.Standards, inv.GuideSource, inv.Guides, inv.OmittedGuides, inv.Flows, inv.Counterparts, inv.OmittedCounterparts, inv.Limitations, inv.Withheld}
	if inv.Answer != "" || len(inv.Basis) > 0 {
		obligations := slices.Clone(inv.Obligations)
		for i := range obligations {
			obligations[i].Unit = "" // unit ids differ between runs
		}
		parts = append(parts, obligationPolicy, inv.Basis, obligations)
	}
	return bytesDigest(objectBytes(parts))
}

type guidePick struct {
	lens, unit string
	chosen     []guideSpec
	omitted    []string
}

// freezeGuidance selects the guides of every lens and unit, reads them from the
// audit skill and returns the invocation files to write. It records the refs in the plan.
func (p *ReviewPlan) freezeGuidance(root string, files FrozenFiles, skillDir string, scan flowScan) (map[string][]byte, error) {
	p.GuidanceVersion = guidanceVersion
	lib, src, err := openGuideLibrary(skillDir)
	if err != nil {
		return nil, err
	}
	signals := readGuideSignals(root, files)
	units := map[string]ReviewUnit{}
	for _, u := range p.Units {
		units[u.ID] = u
	}
	lenses := map[string]ReviewLens{}
	var picks []guidePick
	needed := map[string]bool{}
	for _, l := range p.Lenses {
		lenses[l.ID] = l
		short := strings.TrimPrefix(l.ID, "reasoning.")
		for _, id := range l.Units {
			chosen, omitted := selectGuides(short, units[id].Files, signals)
			picks = append(picks, guidePick{l.ID, id, chosen, omitted})
			for _, g := range chosen {
				needed[g.file] = true
			}
		}
	}
	if lib != nil {
		rels := make([]string, 0, len(needed))
		for rel := range needed {
			rels = append(rels, rel)
		}
		sort.Strings(rels)
		for _, rel := range rels {
			if _, err := lib.load(rel); err != nil {
				if skillDir != "" {
					return nil, fmt.Errorf("audit guide %s cannot be used: %w", rel, err)
				}
				src.Version = ""
				src.Limitation = "the installed audit skill lacks the guide " + rel + "; no guides were delivered"
				lib = nil
				break
			}
		}
	}
	p.GuideSource, p.Invocations = &src, nil
	docs := map[string][]byte{}
	included := map[string]map[string]bool{}
	invocations := map[string]*ReviewInvocation{}
	for _, pk := range picks {
		l, u := lenses[pk.lens], units[pk.unit]
		inv := ReviewInvocation{SchemaVersion: 1, Kind: ordinaryInvocationKind, Lens: pk.lens, Unit: pk.unit, PacketDigest: u.Digest, FilesDigest: p.FilesDigest,
			Contract: l.Contract, Questions: l.Questions, Standards: p.Standards, GuideSource: src, Guides: []GuideRef{}, Result: invocationResultField}
		if lib != nil {
			inv.OmittedGuides = pk.omitted
			for _, g := range pk.chosen {
				f, err := lib.load(g.file)
				if err != nil {
					return nil, err
				}
				content := f.data
				if g.cards {
					content = []byte(cardExcerpt(f.data, strings.TrimPrefix(pk.lens, "reasoning.")))
				}
				excerpt, cut := boundExcerpt(content)
				inv.Guides = append(inv.Guides, GuideRef{ID: g.id, Path: g.file, Digest: f.digest, Bytes: len(f.data), Excerpt: excerpt, Truncated: cut})
			}
		}
		var withheld, lensFiles []string
		for _, id := range l.Units {
			lensFiles = append(lensFiles, units[id].Files...)
		}
		inv.Flows, inv.Counterparts, inv.OmittedCounterparts, inv.Limitations, withheld = scan.context(u.Files, lensFiles...)
		if slices.Contains(effectLenses, strings.TrimPrefix(pk.lens, "reasoning.")) {
			inv.Withheld = withheld
		}
		for _, c := range inv.Counterparts {
			if prefix, _, ok := splitDependencyPath(c.Path); ok {
				if included[prefix] == nil {
					included[prefix] = map[string]bool{}
				}
				included[prefix][c.Path] = true
			}
		}
		inv.Basis = scan.reviewBasis(files, u.Files)
		invocations[pk.lens+"\x00"+pk.unit] = &inv
	}
	p.freezeObligations(files, scan, invocations)
	for _, pk := range picks {
		inv := invocations[pk.lens+"\x00"+pk.unit]
		if len(inv.Obligations) > 0 {
			inv.Answer = obligationAnswerField
		}
		raw := objectBytes(*inv)
		if raw == nil {
			return nil, errors.New("cannot encode an invocation")
		}
		docs["invocations/"+pk.lens+"/"+pk.unit+".json"] = raw
		p.Invocations = append(p.Invocations, InvocationRef{Lens: pk.lens, Unit: pk.unit, Digest: bytesDigest(raw), GuideDigest: guideDigest(*inv), OmittedGuides: inv.OmittedGuides, Withheld: inv.Withheld})
	}
	p.Dependencies = nil
	prefixes := make([]string, 0, len(scan.packages))
	for prefix := range scan.packages {
		prefixes = append(prefixes, prefix)
	}
	sort.Strings(prefixes)
	for _, prefix := range prefixes {
		d := *scan.packages[prefix]
		d.Included = len(included[prefix])
		p.Dependencies = append(p.Dependencies, d)
	}
	return docs, nil
}

// invocationRef returns the frozen ref of one lens and unit, or an empty one.
func (p ReviewPlan) invocationRef(lens, unit string) InvocationRef {
	for _, r := range p.Invocations {
		if r.Lens == lens && r.Unit == unit {
			return r
		}
	}
	return InvocationRef{}
}

// withheldEvidence lists the dependency source a lens needed and did not receive, with the units it affects.
func (p ReviewPlan) withheldEvidence(lens string) []string {
	units := map[string][]string{}
	for _, r := range p.Invocations {
		if r.Lens != lens {
			continue
		}
		for _, w := range r.Withheld {
			units[w] = append(units[w], r.Unit)
		}
	}
	out := make([]string, 0, len(units))
	for w, ids := range units {
		out = append(out, "evidence-withheld: "+w+" (units "+strings.Join(ids, " ")+")")
	}
	sort.Strings(out)
	return out
}

// validateInvocationRefs checks the shape of the refs in review.json against its lenses and units.
func validateInvocationRefs(plan ReviewPlan) error {
	if plan.GuidanceVersion == 0 {
		if len(plan.Invocations) != 0 || plan.GuideSource != nil {
			return errors.New("a plan frozen before lens guidance carries invocations")
		}
		return nil
	}
	if plan.GuidanceVersion < 0 || plan.GuidanceVersion > guidanceVersion {
		return fmt.Errorf("review.json has guidance version %d; this legion reads up to %d", plan.GuidanceVersion, guidanceVersion)
	}
	if (plan.GuidanceVersion >= 2) != (plan.Obligations != nil) || plan.Obligations != nil && plan.Obligations.Policy != obligationPolicy {
		return fmt.Errorf("the plan does not carry the obligations of %s", obligationPolicy)
	}
	if plan.GuideSource == nil {
		return errors.New("the plan names no guide source")
	}
	if plan.GuideSource.Version != "" && !versionAtLeast(plan.GuideSource.Version, guideSkillMinVersion) {
		return fmt.Errorf("the guides were frozen from audit skill %s, older than the %s this legion needs", plan.GuideSource.Version, guideSkillMinVersion)
	}
	for _, d := range plan.Dependencies {
		bound := filepath.IsAbs(d.Root) && crateWord.MatchString(d.Name) && crateWord.MatchString(d.Version) && d.Prefix == depVirtualPrefix+d.label()
		if !strings.HasPrefix(d.Prefix, depVirtualPrefix) || (d.Available && (!bound || provenanceNote(d.Provenance) == "")) {
			return fmt.Errorf("invalid dependency %s", d.Prefix)
		}
	}
	want := map[string]bool{}
	for _, l := range plan.Lenses {
		for _, u := range l.Units {
			want[l.ID+"\x00"+u] = true
		}
	}
	if len(plan.Invocations) != len(want) {
		return errors.New("the plan lacks an invocation for some lens and unit")
	}
	seen := map[string]bool{}
	for _, r := range plan.Invocations {
		key := r.Lens + "\x00" + r.Unit
		if !want[key] || seen[key] || !validSHA256Digest(r.Digest) || !validSHA256Digest(r.GuideDigest) {
			return fmt.Errorf("invalid invocation %s/%s", r.Lens, r.Unit)
		}
		seen[key] = true
	}
	return nil
}

// checkInvocation reads the invocation of one lens and unit and refuses it
// unless it matches the digest frozen in review.json and carries only known guides.
func (p ReviewPlan) checkInvocation(run string, lens ReviewLens, u ReviewUnit) (ReviewInvocation, error) {
	var inv ReviewInvocation
	if p.GuidanceVersion == 0 {
		return inv, nil
	}
	ref := p.invocationRef(lens.ID, u.ID)
	if ref.Digest == "" {
		return inv, fmt.Errorf("no frozen invocation for %s %s", lens.ID, u.ID)
	}
	root, err := os.OpenRoot(run)
	if err != nil {
		return inv, err
	}
	defer root.Close()
	for _, dir := range []string{"invocations", filepath.Join("invocations", lens.ID)} {
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() {
			return inv, fmt.Errorf("missing or redirected invocation directory for %s", lens.ID)
		}
	}
	name := filepath.Join("invocations", lens.ID, u.ID+".json")
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return inv, fmt.Errorf("missing invocation %s/%s", lens.ID, u.ID)
	}
	raw, err := root.ReadFile(name)
	if err != nil || bytesDigest(raw) != ref.Digest {
		return inv, fmt.Errorf("invocation %s/%s differs from the frozen plan", lens.ID, u.ID)
	}
	if err := json.Unmarshal(raw, &inv); err != nil {
		return inv, fmt.Errorf("invocation %s/%s is not valid: %w", lens.ID, u.ID, err)
	}
	var differs []string
	for _, c := range []struct {
		field string
		bad   bool
	}{
		{"kind", inv.Kind != ordinaryInvocationKind || inv.SchemaVersion != 1}, {"lens", inv.Lens != lens.ID}, {"unit", inv.Unit != u.ID},
		{"packet", inv.PacketDigest != u.Digest}, {"files", inv.FilesDigest != p.FilesDigest}, {"contract", inv.Contract != lens.Contract},
		{"questions", !slices.Equal(inv.Questions, lens.Questions)}, {"guide source", p.GuideSource == nil || p.GuideSource != nil && inv.GuideSource != *p.GuideSource},
		{"guidance digest", guideDigest(inv) != ref.GuideDigest}, {"omitted guides", !slices.Equal(inv.OmittedGuides, ref.OmittedGuides)},
		{"withheld", !slices.Equal(inv.Withheld, ref.Withheld)},
	} {
		if c.bad {
			differs = append(differs, c.field)
		}
	}
	if len(differs) > 0 {
		return inv, fmt.Errorf("invocation %s/%s does not match the review plan: %s", lens.ID, u.ID, strings.Join(differs, ", "))
	}
	if p.Obligations != nil {
		var frozen []ReviewObligation
		for _, o := range p.Obligations.Items {
			if o.Lens == lens.ID && o.Unit == u.ID {
				frozen = append(frozen, o)
			}
		}
		if !slices.EqualFunc(frozen, inv.Obligations, func(a, b ReviewObligation) bool { return bytes.Equal(objectBytes(a), objectBytes(b)) }) {
			return inv, fmt.Errorf("invocation %s/%s does not hold the obligations of the review plan", lens.ID, u.ID)
		}
	}
	short := strings.TrimPrefix(lens.ID, "reasoning.")
	if p.GuideSource.Version == "" && len(inv.Guides) != 0 {
		return inv, fmt.Errorf("invocation %s/%s carries guides the plan has no source for", lens.ID, u.ID)
	}
	for _, g := range inv.Guides {
		spec := guideSpecByID(g.ID)
		if spec == nil || g.Path != spec.file || !slices.Contains(spec.lenses, short) || !validSHA256Digest(g.Digest) || g.Bytes <= 0 || len(g.Excerpt) > maxGuideExcerpt {
			return inv, fmt.Errorf("invocation %s/%s names a guide that is unknown, for another lens or malformed: %s", lens.ID, u.ID, g.ID)
		}
	}
	return inv, nil
}

// counterpartSources verifies the counterparts of an invocation against the
// frozen file list and the named dependency folders, and returns their bytes.
// They are admissible evidence for the unit; only the unit's own files count as read.
func (p ReviewPlan) counterpartSources(root string, byPath map[string]FrozenFile, inv ReviewInvocation) (map[string][]byte, error) {
	out := map[string][]byte{}
	var first []FrozenFile
	for _, c := range inv.Counterparts {
		if c.ExcerptDigest != bytesDigest([]byte(c.Excerpt)) || len(c.Excerpt) > counterpartExcerpt+3 || !validSHA256Digest(c.Digest) {
			return nil, fmt.Errorf("counterpart %s of %s %s is malformed", c.Path, inv.Lens, inv.Unit)
		}
		if c.Kind == "dependency" {
			raw, err := p.readDependencyFile(c.Path, c.Digest)
			if err != nil {
				return nil, err
			}
			out[c.Path] = raw
			continue
		}
		f, ok := byPath[c.Path]
		if !ok || !f.Judged || f.Digest != c.Digest {
			return nil, fmt.Errorf("context file %s is not in the frozen file list at that digest", c.Path)
		}
		first = append(first, f)
	}
	app, err := ReadJudgedSources(root, first)
	if err != nil {
		return nil, err
	}
	for name, raw := range app {
		out[name] = raw
	}
	return out, nil
}

// assignment returns the lens and unit of a review record.
func (p ReviewPlan) assignment(lens, unit string) (ReviewLens, ReviewUnit, error) {
	l := slices.IndexFunc(p.Lenses, func(l ReviewLens) bool { return l.ID == lens })
	u := slices.IndexFunc(p.Units, func(u ReviewUnit) bool { return u.ID == unit })
	if l < 0 || u < 0 || !slices.Contains(p.Lenses[l].Units, unit) {
		return ReviewLens{}, ReviewUnit{}, fmt.Errorf("record %s/%s is not part of the plan", lens, unit)
	}
	return p.Lenses[l], p.Units[u], nil
}

// recordCounterparts returns the counterpart bytes that a record of this lens and unit may cite.
func (p ReviewPlan) recordCounterparts(run, root string, byPath map[string]FrozenFile, lens, unit string) (map[string][]byte, error) {
	if p.GuidanceVersion == 0 {
		return nil, nil
	}
	l, u, err := p.assignment(lens, unit)
	if err != nil {
		return nil, err
	}
	inv, err := p.checkInvocation(run, l, u)
	if err != nil {
		return nil, err
	}
	return p.counterpartSources(root, byPath, inv)
}

// groupDependency returns the frozen digest of a dependency file that a unit
// behind one of the group's findings received, so the group may be judged on it.
func (p ReviewPlan) groupDependency(run string, g FindingGroup, virtual string) (string, error) {
	for _, m := range g.Members {
		l, u, err := p.assignment(m.Lens, m.Unit)
		if err != nil {
			return "", err
		}
		inv, err := p.checkInvocation(run, l, u)
		if err != nil {
			return "", err
		}
		for _, c := range inv.Counterparts {
			if c.Kind == "dependency" && c.Path == virtual {
				return c.Digest, nil
			}
		}
	}
	return "", fmt.Errorf("%s is not a counterpart of any unit of this group", virtual)
}

// disproofSources reads the file a refutation quotes: a frozen file, or a
// dependency file one of the group's units received.
func (p ReviewPlan) disproofSources(run, root string, byPath map[string]FrozenFile, g FindingGroup, name string) (map[string][]byte, error) {
	if strings.HasPrefix(name, depVirtualPrefix) {
		digest, err := p.groupDependency(run, g, name)
		if err != nil {
			return nil, err
		}
		raw, err := p.readDependencyFile(name, digest)
		if err != nil {
			return nil, err
		}
		return map[string][]byte{name: raw}, nil
	}
	file, known := byPath[name]
	if !known || !file.readable() {
		return nil, errors.New("the disproof quote is outside the frozen file list")
	}
	return ReadJudgedSources(root, []FrozenFile{file})
}
