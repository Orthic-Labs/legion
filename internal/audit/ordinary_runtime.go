package audit

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const journeySchema = "rightkit.journeys.go/3"

// journeyPass is what `qa-journeys verify` printed for a result it bound to the
// checkout and to Gate's records. RightKit owns that rule; Legion holds no copy
// and never reads the result file or runs the command. The app's gate runs it
// and stores its output in the target report.
type journeyPass struct {
	Schema         string   `json:"schema"`
	RunID          string   `json:"run_id"`
	App            string   `json:"app"`
	Platform       string   `json:"platform"`
	Commit         string   `json:"commit"`
	Tree           string   `json:"tree"`
	ManifestSHA256 string   `json:"manifest_sha256"`
	Passed         []string `json:"passed"`
	// NotChecked passed without a session that proved Gate's app ran.
	NotChecked []string `json:"app_build_not_checked"`
}

func runtimeInputs(in toolPlanInput) []string {
	return in.named(func(p string) bool {
		switch path.Base(p) {
		case "journeys.toml", "tauri.conf.json", "tauri.conf.json5", "Tauri.toml":
			return true
		case "package.json":
			text, ok := in.text(p)
			if !ok {
				return false
			}
			var pkg struct{ Scripts map[string]json.RawMessage }
			if json.Unmarshal([]byte(text), &pkg) != nil {
				return false
			}
			for _, name := range []string{"dev", "start", "preview"} {
				if _, found := pkg.Scripts[name]; found {
					return true
				}
			}
		}
		return false
	})
}

func runtimeSHA(hex string) string { return "sha256:" + strings.TrimPrefix(hex, "sha256:") }

// verifyJourneyPass credits one journey: the cell's variant is its id, and
// manifest is the text of the frozen journeys.toml. A run of an installed or
// signed build earns nothing here.
func verifyJourneyPass(r targetResult, commit, tree, manifest string) error {
	v := r.Journeys
	if r.Tool != "qa-journeys" || len(r.Command) < 2 || r.Command[1] != "verify" || r.Phase != "journey" || r.TestStatus != "pass" ||
		v == nil || v.Schema != journeySchema || strings.TrimSpace(v.RunID) == "" || v.Platform != r.Target || v.App == "" || v.App != r.Framework {
		return errors.New("journey-identity-or-result-missing")
	}
	if commit == "" || v.Commit != commit || tree == "" || v.Tree != tree {
		return errors.New("journey-commit-unbound")
	}
	sum := runtimeSHA(v.ManifestSHA256)
	if !validSHA256Digest(sum) || path.Base(r.Configuration) != "journeys.toml" || r.Inputs[r.Configuration] != sum {
		return errors.New("journey-manifest-unbound")
	}
	seen := map[string]bool{}
	for _, id := range v.Passed {
		if id == "" || seen[id] {
			return errors.New("journey-list-invalid")
		}
		seen[id] = true
	}
	for _, id := range v.NotChecked {
		if !seen[id] {
			return errors.New("journey-list-invalid")
		}
	}
	if !seen[r.Variant] {
		return errors.New("journey-not-passed")
	}
	var doc struct {
		Journey []struct {
			ID      string `toml:"id"`
			Surface string `toml:"surface"`
		} `toml:"journey"`
	}
	if toml.Unmarshal([]byte(manifest), &doc) != nil {
		return errors.New("journey-manifest-unreadable")
	}
	for _, j := range doc.Journey {
		if j.ID != r.Variant {
			continue
		}
		// Verify passes no desktop journey without a session that ran Gate's
		// app, so this pairing can only be a changed object.
		if j.Surface == "dev" && !v.appBuildChecked(j.ID) {
			return errors.New("journey-app-build-unproven")
		}
		return nil
	}
	return errors.New("journey-not-in-manifest")
}

func (v *journeyPass) appBuildChecked(id string) bool { return !slices.Contains(v.NotChecked, id) }
