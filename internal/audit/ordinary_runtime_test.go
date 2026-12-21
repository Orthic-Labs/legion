package audit

import (
	"encoding/json"
	"testing"
)

func TestRuntimeSelectionRecordsInstalledAppsAndNeverRunsScripts(t *testing.T) {
	root := repoFixture(t, map[string]string{"sub/src-tauri/tauri.conf.json": "{}", "rightkit-qa.toml": "name = 'Sample'\n", "package.json": `{"scripts":{"dev":"not-an-executable"}}`})
	o := repoOutcome(t, root, runtimeVisualProviderID)
	if !o.Active || !contains(o.Gaps, "gate-report-missing:"+runtimeVisualProviderID) || o.Evidence == "" {
		t.Fatalf("runtime input lost: %+v", o)
	}
}
func TestRuntimeChecksNeedAnActualPassForTheMatchingInstalledBinary(t *testing.T) {
	config := bytesDigest([]byte("sample config"))
	binary := bytesDigest([]byte("sample installed binary"))
	raw := []byte(`{"schemaVersion":4,"runId":"run1","app":"sample","platform":"darwin","startedAt":"2026-11-01T01:00:00Z","finishedAt":"2026-11-01T01:01:00Z","status":"passed","checks":[{"name":"launch","status":"passed"}],"identity":{"scenarios":["launch"],"config":{"sha256":"` + config[7:] + `"},"binaries":{"ui":{"sha256":"` + binary[7:] + `"}}}}`)
	newResult := func() targetResult {
		q := new(runtimeBundle)
		if err := json.Unmarshal(raw, q); err != nil {
			t.Fatal(err)
		}
		return targetResult{QA: q, Phase: "installed", ID: "mac-launch", TestStatus: "pass", Target: "darwin", Variant: "launch", Framework: "sample", Configuration: "rightkit-qa.toml", Tool: "rightkit-qa", BinaryLabel: "ui", BinaryDigest: binary, Inputs: map[string]string{"rightkit-qa.toml": config}}
	}
	if err := verifyRuntimeBundle(newResult()); err != nil {
		t.Fatal(err)
	}
	for name, alter := range map[string]func(*targetResult){
		"wrong platform":    func(r *targetResult) { r.Target = "windows" },
		"wrong binary":      func(r *targetResult) { r.BinaryDigest = config },
		"wrong config":      func(r *targetResult) { r.Inputs["rightkit-qa.toml"] = binary },
		"wrong app":         func(r *targetResult) { r.Framework = "other" },
		"wrong scenario":    func(r *targetResult) { r.Variant = "other" },
		"wrong phase":       func(r *targetResult) { r.Phase = "dev" },
		"bundle missing":    func(r *targetResult) { r.QA = nil },
		"no observations":   func(r *targetResult) { r.QA.Checks = nil },
		"skipped but green": func(r *targetResult) { r.QA.Checks[0].Status = "skipped" },
		"check absent":      func(r *targetResult) { r.QA.Identity.Scenarios = append(r.QA.Identity.Scenarios, "settings") },
		"unfinished":        func(r *targetResult) { r.QA.FinishedAt = "" },
	} {
		r := newResult()
		alter(&r)
		if err := verifyRuntimeBundle(r); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
