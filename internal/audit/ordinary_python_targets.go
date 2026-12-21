package audit

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// ReadPythonConfigFacts reads data only. An unreadable config does not become
// an empty config, and importing a project is never part of selection.
func ReadPythonConfigFacts(root string, inventory []byte, digest string) PythonConfigFacts {
	var inv inventoryDoc
	out := PythonConfigFacts{PytestConfigMentions: map[string]bool{}, Manifests: map[string]PythonManifestFacts{}}
	if verifyInventoryDigest(inventory, digest) != nil || json.Unmarshal(inventory, &inv) != nil {
		return out
	}
	for _, entry := range inv.Entries {
		base := path.Base(entry.Path)
		if !pythonPytestConfigFiles[base] {
			continue
		}
		raw, err := readSealedInput(root, entry, 1<<20)
		if err != nil {
			continue
		}
		out.PytestConfigMentions[entry.Path] = base == "pytest.ini" || strings.Contains(strings.ToLower(string(raw)), "pytest")
		if base != "pyproject.toml" {
			continue
		}
		var doc struct {
			Build struct {
				Backend  string   `toml:"build-backend"`
				Requires []string `toml:"requires"`
				Path     []string `toml:"backend-path"`
			} `toml:"build-system"`
			Project struct {
				Name    string `toml:"name"`
				Version string `toml:"version"`
			} `toml:"project"`
		}
		malformed := toml.Unmarshal(raw, &doc) != nil
		valid := !malformed && strings.TrimSpace(doc.Build.Backend) != "" && len(doc.Build.Requires) > 0
		for _, r := range doc.Build.Requires {
			valid = valid && strings.TrimSpace(r) != ""
		}
		for _, d := range doc.Build.Path {
			valid = valid && (d == "." || safeReasoningPath(d))
		}
		out.Manifests[kotlinDirOf(entry.Path)] = PythonManifestFacts{Malformed: malformed, BackendValid: valid, StaticMetadataSet: !malformed && strings.TrimSpace(doc.Project.Name) != "" && strings.TrimSpace(doc.Project.Version) != ""}
	}
	return out
}

// PythonTargetEvidence holds only diagnostics & observations backed by the
// same-tree gate artifact. Ruff proves its own lint pass separately.
type PythonTargetEvidence struct {
	Observations map[string]any  `json:"observations"`
	Gaps         []string        `json:"gaps"`
	Findings     []ResultFinding `json:"findings"`
	Accepted     int             `json:"accepted"`
}

func ImportPythonTargets(gate GateFacts, inventory []byte, digest string, plan PythonPlan) PythonTargetEvidence {
	out := PythonTargetEvidence{Observations: map[string]any{}}
	scope, err := PythonScopeFor(inventory, digest)
	if err != nil || !plan.Runnable || !slices.Equal(plan.Selected, pythonScopePaths(scope)) {
		out.Gaps = []string{"python-inventory-unverified"}
		return out
	}
	in := toolPlanInput{gate: gate, digests: map[string]string{}, observed: out.Observations}
	for _, entry := range scope.Entries {
		in.digests[entry.Path] = entry.Digest
	}
	covered := map[string]map[workspaceInput]bool{}
	accept := func(r targetResult) {
		if covered[r.Phase] == nil {
			covered[r.Phase] = map[workspaceInput]bool{}
		}
		for p := range r.Inputs {
			covered[r.Phase][workspaceInput{r.ownerWorkspace, p}] = true
		}
		for _, d := range r.Diagnostics {
			loc := fmt.Sprintf("%s:%d", d.Path, d.Line)
			out.Findings = append(out.Findings, ResultFinding{ID: PythonProviderID + ":" + r.Phase + ":" + d.Rule + ":" + loc, Title: d.Rule, Location: loc, Message: d.Message, Severity: NormalizeSeverity(d.Severity), Evidence: map[string]any{"tool": r.Tool, "phase": r.Phase, "path": d.Path, "line": d.Line, "ruleId": d.Rule, "message": d.Message}})
		}
		out.Accepted++
	}
	_, out.Gaps, _ = inspectTargetReports(in, PythonProviderID, plan.Selected, accept)
	for _, phase := range []string{"compile", "type", "test", "package"} {
		if !plan.Tools[phase].Planned {
			continue
		}
		expected := plan.Selected
		if phase == "package" {
			expected = nil
			for _, root := range plan.PackageRootsPlanned {
				expected = append(expected, path.Join(root, "pyproject.toml"))
			}
		}
		var missing []string
		required, lost := gate.requiredWorkspaceInputs(expected)
		for k := range required {
			if !covered[phase][k] {
				missing = append(missing, k.workspace+"/"+k.file)
			}
		}
		slices.Sort(missing)
		if len(missing) > 0 || len(lost) > 0 || len(expected) == 0 {
			out.Gaps = append(out.Gaps, "python-"+phase+"-result-required")
			in.observe("missing-"+phase, missing)
		}
	}
	slices.Sort(out.Gaps)
	return out
}

func pythonScopePaths(scope PythonScope) []string {
	var paths []string
	for _, e := range SelectPythonFiles(scope.Entries) {
		paths = append(paths, e.Path)
	}
	return paths
}
