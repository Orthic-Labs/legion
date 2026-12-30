package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// GateReportChecks require owner-produced diagnostics. Never launch a build
// system, infer coverage from a manifest, or promote source lint to typed lint.
func GateReportChecks() []string {
	return []string{"code.android.lint", "code.apple.targets", "code.dotnet", "code.jvm", KotlinTypedProviderID,
		"code.rust.targets", "compatibility.core", "legacy.security.rust-unsafe", "native.family-suite", "code.c-family", "code.php-ruby", runtimeVisualProviderID}
}

func targetChecks() []ToolSpec {
	var out []ToolSpec
	for _, id := range GateReportChecks() {
		out = append(out, ToolSpec{Check: id, Name: "gate", Go: func(in toolPlanInput) ([]ToolFinding, []string, bool) {
			return readTargetReports(in, id)
		}})
	}
	return out
}

// The app's gate owns the expected matrix, not the scanner that happened to
// run. Each required cell must have exactly one matching observation.
type targetReport struct {
	SchemaVersion                        int
	Kind, Check, Commit, Tree, Workspace string
	Required                             []string
	Results                              []targetResult
}

type targetResult struct {
	ownerWorkspace                                    string // Supplied by the gate, never by the observation.
	Journeys                                          *journeyPass
	ID, Tool, Version, Target, Variant, Configuration string
	Phase, EnvironmentDigest                          string
	Status                                            string
	Command                                           []string
	ExitCode                                          *int
	Inputs                                            map[string]string
	Excluded                                          []string
	Diagnostics                                       []targetDiagnostic
	ClasspathDigest                                   string
	GeneratedSources                                  map[string]string
	KotlinPin                                         *KotlinToolPin
	Typed                                             *KotlinTypedEvidence
	Rust                                              *RustTargetSelection
	Destination, TestStatus, Framework                string
	Compatibility                                     []contractComparison
	DocClaims                                         []documentClaim
	Policy                                            map[string]any
	Ownership                                         *capabilityObservation
	SARIF                                             string
}

type targetDiagnostic struct {
	Rule, Path, Severity, Message string
	Line                          int
}

type contractComparison struct {
	Producer, Consumer, Baseline, Expected, Observed string
}

// targetInputs sets a conservative denominator. A platform project controls
// applicability, so an unrelated XML or Java fixture cannot imply Android.
func targetInputs(in toolPlanInput, id string) []string {
	switch id {
	case runtimeVisualProviderID:
		return runtimeInputs(in)
	case KotlinTypedProviderID:
		var entries []KotlinEntry
		for _, p := range in.Paths {
			entries = append(entries, KotlinEntry{p, in.digests[p]})
		}
		sel := SelectKotlinFiles(entries, nil)
		in.observe("modules", sel.Modules)
		var paths []string
		for _, f := range sel.Scanned {
			paths = append(paths, f.Path)
		}
		return paths
	case "code.android.lint":
		manifests := in.named(func(p string) bool { return path.Base(p) == "AndroidManifest.xml" })
		if len(manifests) == 0 {
			return nil
		}
		roots := map[string]bool{}
		for _, p := range manifests {
			d := path.Dir(p)
			if j := strings.Index("/"+p, "/src/"); j >= 0 {
				d = strings.TrimPrefix(("/" + p)[:j], "/")
			}
			if d == "" {
				d = "."
			}
			roots[d] = true
		}
		return in.named(func(p string) bool {
			if !slices.Contains([]string{"xml", "kt", "java"}, repoExt(p)) {
				return false
			}
			for dir := range roots {
				if dir == "." || strings.HasPrefix(p, dir+"/") {
					return true
				}
			}
			return false
		})
	case "code.apple.targets":
		return in.named(func(p string) bool {
			return path.Base(p) == "Package.swift" || strings.HasSuffix(p, ".xcodeproj/project.pbxproj") ||
				strings.HasSuffix(p, ".xcworkspace/contents.xcworkspacedata") || strings.HasSuffix(p, ".xctestplan") ||
				(path.Base(p) == "Package.resolved" && (strings.Contains(p, ".xcworkspace/") || strings.Contains(p, ".xcodeproj/"))) ||
				strings.HasSuffix(p, ".xcscheme") || slices.Contains([]string{"swift", "m", "mm"}, repoExt(p))
		})
	case "code.jvm":
		return in.withExt(".java", ".kt", ".kts", ".scala", ".groovy")
	case "code.dotnet":
		return in.withExt(".cs", ".fs", ".vb", ".csproj", ".fsproj", ".vbproj")
	case "code.rust.targets", "legacy.security.rust-unsafe":
		return in.named(func(p string) bool { return path.Base(p) == "Cargo.toml" || repoExt(p) == "rs" })
	case "compatibility.core":
		return in.named(func(p string) bool {
			b := strings.ToLower(path.Base(p))
			return strings.HasSuffix(b, ".proto") || strings.HasSuffix(b, ".graphql") || strings.HasSuffix(b, ".schema.json") ||
				strings.HasPrefix(b, "openapi.") || strings.HasPrefix(b, "swagger.")
		})
	}
	return nil
}

func (g gateReport) read() (targetReport, error) {
	var doc targetReport
	if !filepath.IsAbs(g.folder) || !safeReasoningPath(g.path) {
		return doc, errors.New("invalid-artifact-path")
	}
	f, err := os.OpenInRoot(g.folder, filepath.FromSlash(g.path))
	if err != nil {
		return doc, errors.New("artifact-unreadable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > toolOutputLimit {
		return doc, errors.New("invalid-artifact-size")
	}
	raw, err := io.ReadAll(io.LimitReader(f, toolOutputLimit+1))
	if err != nil || bytesDigest(raw) != "sha256:"+strings.TrimPrefix(g.digest, "sha256:") {
		return doc, errors.New("artifact-digest-mismatch")
	}
	if ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &doc) != nil {
		return doc, errors.New("invalid-artifact-json")
	}
	return doc, nil
}

func readTargetReports(in toolPlanInput, id string) ([]ToolFinding, []string, bool) {
	if slices.Contains(SourceCoverageChecks(), id) {
		return inspectFamilies(in, id)
	}
	return inspectTargetReports(in, id, targetInputs(in, id), nil)
}

func inspectTargetReports(in toolPlanInput, id string, expected []string, accept func(targetResult)) ([]ToolFinding, []string, bool) {
	reports := in.gate.reports[id]
	if len(expected) == 0 && len(reports) == 0 && id != "compatibility.core" && id != runtimeVisualProviderID {
		return nil, nil, false
	}
	in.observe("expectedInputs", expected)
	if len(reports) == 0 {
		return nil, []string{"gate-report-missing:" + id}, true
	}
	var found []ToolFinding
	required, gaps := in.gate.requiredWorkspaceInputs(expected)
	if required == nil {
		return nil, gaps, true
	}
	needed := map[string]bool{}
	for k := range required {
		needed[k.workspace] = true
	}
	if len(expected) == 0 {
		for ws := range in.gate.Workspaces {
			needed[ws] = true
		}
	}
	workspaces := map[string]bool{}
	for _, g := range reports {
		if _, ok := in.gate.Workspaces[g.workspace]; !ok {
			gaps = append(gaps, g.workspace+":unknown-workspace")
			continue
		}
		doc, err := g.read()
		if err != nil {
			gaps = append(gaps, g.workspace+":"+err.Error())
			continue
		}
		if doc.SchemaVersion != 1 || doc.Kind != "legion-target-report" || doc.Check != id ||
			doc.Commit != in.gate.commit || doc.Tree != in.gate.Tree || doc.Workspace != g.workspace || workspaces[g.workspace] || len(doc.Required) == 0 {
			gaps = append(gaps, g.workspace+":invalid-report-identity-or-matrix")
			continue
		}
		workspaces[g.workspace] = true
		pending := map[string]bool{}
		for _, k := range doc.Required {
			if strings.TrimSpace(k) == "" || pending[k] {
				gaps = append(gaps, g.workspace+":invalid-matrix-cell")
			}
			pending[k] = true
		}
		for _, r := range doc.Results {
			key := g.workspace + "/" + r.ID
			if !pending[r.ID] {
				gaps = append(gaps, key+":unexpected-or-duplicate-cell")
				continue
			}
			delete(pending, r.ID)
			diagnostics, err := validateTargetResult(in, id, g, r)
			if err != nil {
				gaps = append(gaps, key+":"+err.Error())
				continue
			}
			for p := range r.Inputs {
				delete(required, workspaceInput{g.workspace, p})
			}
			if accept != nil {
				r.ownerWorkspace = g.workspace
				accept(r)
			}
			if id == runtimeVisualProviderID {
				in.observe("runtime:"+key, map[string]any{"app": r.Journeys.App, "platform": r.Journeys.Platform, "runId": r.Journeys.RunID, "journey": r.Variant, "manifest": r.Journeys.ManifestSHA256, "appBuildChecked": r.Journeys.appBuildChecked(r.Variant)})
			}
			if id == PythonProviderID {
				in.observe("python:"+key, map[string]any{"phase": r.Phase, "environmentDigest": r.EnvironmentDigest, "testStatus": r.TestStatus})
			}
			found = append(found, diagnostics...)
			in.observe(key, map[string]any{"artifact": g.path, "digest": g.digest, "step": g.step, "tool": r.Tool, "version": r.Version, "command": r.Command, "exit": r.ExitCode, "target": r.Target, "variant": r.Variant, "configuration": r.Configuration, "inputs": r.Inputs, "rust": r.Rust, "destination": r.Destination, "framework": r.Framework, "phase": r.Phase, "testStatus": r.TestStatus, "classpath": r.ClasspathDigest, "generatedSources": r.GeneratedSources})
		}
		for k := range pending {
			gaps = append(gaps, g.workspace+"/"+k+":target-not-run")
		}
	}
	for ws := range needed {
		if !workspaces[ws] {
			gaps = append(gaps, ws+":workspace-report-missing")
		}
	}
	var missing []string
	for k := range required {
		missing = append(missing, k.workspace+"/"+k.file)
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		in.observe("uncovered", missing)
		gaps = append(gaps, fmt.Sprintf("target-inputs-uncovered:%d", len(missing)))
	}
	sort.Strings(gaps)
	return found, gaps, true
}

func validateTargetResult(in toolPlanInput, id string, g gateReport, r targetResult) ([]ToolFinding, error) {
	if r.Status != "complete" || len(r.Inputs) == 0 || len(r.Command) == 0 || r.ExitCode == nil || *r.ExitCode != 0 || len(r.Excluded) > 0 || r.Diagnostics == nil {
		return nil, errors.New("incomplete-target")
	}
	for _, v := range []string{r.Tool, r.Version, r.Target, r.Variant, r.Configuration, r.Command[0]} {
		if strings.TrimSpace(v) == "" {
			return nil, errors.New("missing-tool-or-target-identity")
		}
	}
	for p, d := range r.Inputs {
		if !in.gate.workspaceReadsFile(g.workspace, p) {
			return nil, errors.New("target-input-outside-workspace")
		}
		if !kotlinIsSHA256(d) || in.digests[p] != d {
			return nil, errors.New("target-input-mismatch")
		}
	}
	var found []ToolFinding
	switch id {
	case runtimeVisualProviderID:
		manifest, _ := in.text(r.Configuration)
		if err := verifyJourneyPass(r, in.gate.commit, in.gate.Tree, manifest); err != nil {
			return nil, err
		}
	case PythonProviderID:
		if !slices.Contains([]string{"compile", "type", "test", "package"}, r.Phase) || !kotlinIsSHA256(r.EnvironmentDigest) {
			return nil, errors.New("python-environment-or-phase-missing")
		}
		if r.Phase == "test" && r.TestStatus != "pass" {
			return nil, errors.New("python-test-result-missing")
		}
	case KotlinTypedProviderID:
		if r.KotlinPin == nil || r.Typed == nil || r.Typed.GeneratedSources == nil || r.Tool != "detekt" || r.Version != r.KotlinPin.DetektVersion {
			return nil, errors.New("typed-detekt-inputs-missing")
		}
		if gaps := ValidateKotlinPin(*r.KotlinPin, id); len(gaps) > 0 {
			return nil, errors.New(gaps[0])
		}
		// Derive trust from the checked gate artifact, never a self-asserted flag.
		r.Typed.Provenance = KotlinTypedProvenance{Kind: KotlinProvenanceAdmittedBuild, ReceiptID: g.workspace + "/" + g.step, ArtifactDigest: "sha256:" + strings.TrimPrefix(g.digest, "sha256:")}
		if gaps := ValidateKotlinTypedEvidence(r.Typed, r.Target, r.Variant); len(gaps) > 0 {
			return nil, errors.New(gaps[0])
		}
	case "code.jvm":
		if !kotlinIsSHA256(r.ClasspathDigest) || r.GeneratedSources == nil {
			return nil, errors.New("jvm-classpath-or-generated-sources-missing")
		}
		for p, d := range r.GeneratedSources {
			if !safeReasoningPath(p) || !kotlinIsSHA256(d) {
				return nil, errors.New("unsealed-generated-source")
			}
		}
	case "code.dotnet":
		if r.Framework == "" {
			return nil, errors.New("target-framework-missing")
		}
	case "code.apple.targets":
		if r.Destination == "" || r.TestStatus != "pass" {
			return nil, errors.New("apple-destination-or-test-result-missing")
		}
	case "code.android.lint":
		if r.Tool != "android-lint" {
			return nil, errors.New("android-lint-not-run")
		}
	case "code.rust.targets", "legacy.security.rust-unsafe":
		t := r.Rust
		if t == nil || t.Toolchain == "" || t.TargetTriple != r.Target || t.Package == "" || t.Profile == "" || t.Features.Mode == "" || t.Variant() != r.Variant || !kotlinIsSHA256(t.BuildConfigDigest) {
			return nil, errors.New("rust-target-matrix-mismatch")
		}
		if id == "legacy.security.rust-unsafe" && r.Tool != "cargo-geiger" {
			return nil, errors.New("unsafe-observation-missing")
		}
	case "compatibility.core":
		if len(r.Compatibility) == 0 {
			return nil, errors.New("compatibility-observations-missing")
		}
		for _, c := range r.Compatibility {
			if r.Inputs[c.Producer] == "" || r.Inputs[c.Consumer] == "" || c.Baseline == "" || c.Expected == "" || c.Observed == "" {
				return nil, errors.New("unbound-compatibility-observation")
			}
			if c.Expected != c.Observed {
				found = append(found, repoFinding("contract-mismatch", "high", c.Consumer, 1, "The consumer disagrees with the recorded baseline for "+c.Producer))
			}
		}
	}
	for _, d := range r.Diagnostics {
		if d.Rule == "" || d.Message == "" || !severityWords[d.Severity] || r.Inputs[d.Path] == "" || d.Line < 1 {
			return nil, errors.New("invalid-diagnostic")
		}
		found = append(found, repoFinding(d.Rule, d.Severity, d.Path, d.Line, d.Message))
	}
	return found, nil
}
