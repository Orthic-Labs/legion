package audit

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
)

// The gate binds this projection of a RightKit QA v4 bundle to its release
// binary, platform and source commit. Ignore user data in details or settings.
// Nothing in a QA receipt, including an artifact path, is ever executed or read.
type runtimeBundle struct {
	SchemaVersion                                       int
	App, Platform, RunID, Status, StartedAt, FinishedAt string
	Identity                                            struct {
		Config    struct{ SHA256 string }
		Binaries  map[string]struct{ SHA256 string }
		Scenarios []string
	}
	Checks []struct{ Name, Status string }
}

func runtimeInputs(in toolPlanInput) []string {
	return in.named(func(p string) bool {
		switch path.Base(p) {
		case "rightkit-qa.toml", "tauri.conf.json", "tauri.conf.json5", "Tauri.toml":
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
			for _, name := range []string{"dev", "start", "preview", "qa:browser"} {
				if _, found := pkg.Scripts[name]; found {
					return true
				}
			}
		}
		return false
	})
}

func runtimeSHA(hex string) string { return "sha256:" + strings.TrimPrefix(hex, "sha256:") }

func verifyRuntimeBundle(r targetResult) error {
	q := r.QA
	if r.Tool != "rightkit-qa" || r.Phase != "installed" || r.TestStatus != "pass" || q == nil || q.SchemaVersion != 4 ||
		q.Status != "passed" || strings.TrimSpace(q.RunID) == "" || q.Platform != r.Target || q.App == "" || q.App != r.Framework {
		return errors.New("installed-qa-identity-or-result-missing")
	}
	start, e := time.Parse(time.RFC3339, q.StartedAt)
	end, f := time.Parse(time.RFC3339, q.FinishedAt)
	if e != nil || f != nil || end.Before(start) {
		return errors.New("runtime-interval-invalid")
	}
	config := runtimeSHA(q.Identity.Config.SHA256)
	if !validSHA256Digest(config) || path.Base(r.Configuration) != "rightkit-qa.toml" || r.Inputs[r.Configuration] != config {
		return errors.New("runtime-config-unbound")
	}
	if !validSHA256Digest(r.BinaryDigest) || r.BinaryLabel == "" || runtimeSHA(q.Identity.Binaries[r.BinaryLabel].SHA256) != r.BinaryDigest {
		return errors.New("runtime-installed-binary-unbound")
	}
	// RightKit can finish a bundle as passed even for a skipped check. Only
	// the named scenario and its actual passing checks can cover this cell.
	if !slices.Contains(q.Identity.Scenarios, r.Variant) {
		return errors.New("runtime-scenario-unbound")
	}
	seen := map[string]bool{}
	for _, c := range q.Checks {
		if c.Name == "" || seen[c.Name] || c.Status != "passed" || !slices.Contains(q.Identity.Scenarios, c.Name) {
			return errors.New("runtime-check-incomplete")
		}
		seen[c.Name] = true
	}
	for _, name := range q.Identity.Scenarios {
		if !seen[name] {
			return errors.New("runtime-scenario-unexamined")
		}
	}
	if len(q.Identity.Scenarios) != len(seen) {
		return errors.New("runtime-duplicate-scenario")
	}
	return nil
}
