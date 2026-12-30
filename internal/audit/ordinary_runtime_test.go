package audit

import (
	"encoding/json"
	"testing"
)

func TestRuntimeSelectionRecordsJourneyAppsAndNeverRunsScripts(t *testing.T) {
	root := repoFixture(t, map[string]string{"sub/src-tauri/tauri.conf.json": "{}", "journeys.toml": "app = 'sample'\n", "package.json": `{"scripts":{"dev":"not-an-executable"}}`})
	o := repoOutcome(t, root, runtimeVisualProviderID)
	if !o.Active || !contains(o.Gaps, "gate-report-missing:"+runtimeVisualProviderID) || o.Evidence == "" {
		t.Fatalf("runtime input lost: %+v", o)
	}
}

func TestAJourneyIsCreditedOnlyFromAVerifiedPassOfThisCommit(t *testing.T) {
	const commit, tree = "c0ffee", "7ree"
	const text = "version = 1\napp = 'sample'\n[[journey]]\nid = 'launch'\nsurface = 'dev'\n[[journey]]\nid = 'settings'\nsurface = 'engine'\n"
	manifest := bytesDigest([]byte(text))
	raw := []byte(`{"schema":"rightkit.journeys.go/3","run_id":"run1","app":"sample","platform":"macos","commit":"c0ffee","tree":"7ree","manifest_sha256":"` + manifest[7:] + `","passed":["launch","settings"],"app_build_not_checked":["settings"]}`)
	newResult := func() targetResult {
		v := new(journeyPass)
		if err := json.Unmarshal(raw, v); err != nil {
			t.Fatal(err)
		}
		return targetResult{Journeys: v, Phase: "journey", ID: "mac-launch", TestStatus: "pass", Target: "macos", Variant: "launch", Framework: "sample", Configuration: "journeys.toml", Tool: "qa-journeys", Command: []string{"qa-journeys", "verify", "result.json"}, Inputs: map[string]string{"journeys.toml": manifest}}
	}
	r := newResult()
	if err := verifyJourneyPass(r, commit, tree, text); err != nil {
		t.Fatal(err)
	}
	engine := newResult()
	engine.Variant = "settings"
	if err := verifyJourneyPass(engine, commit, tree, text); err != nil {
		t.Fatalf("an engine journey has no app session to prove: %v", err)
	}
	if !r.Journeys.appBuildChecked("launch") || r.Journeys.appBuildChecked("settings") {
		t.Fatal("the app build check is reported for the wrong journey")
	}
	for name, alter := range map[string]func(*targetResult){
		"wrong platform":       func(r *targetResult) { r.Target = "windows" },
		"wrong manifest":       func(r *targetResult) { r.Inputs["journeys.toml"] = bytesDigest([]byte("other")) },
		"retired config":       func(r *targetResult) { r.Configuration = "rightkit-qa.toml" },
		"wrong app":            func(r *targetResult) { r.Framework = "other" },
		"journey not passed":   func(r *targetResult) { r.Variant = "other" },
		"installed run":        func(r *targetResult) { r.Phase = "installed" },
		"retired runner":       func(r *targetResult) { r.Tool = "rightkit-qa" },
		"run, not verify":      func(r *targetResult) { r.Command[1] = "run" },
		"verify output absent": func(r *targetResult) { r.Journeys = nil },
		"older schema":         func(r *targetResult) { r.Journeys.Schema = "rightkit.journeys.go/2" },
		"another commit":       func(r *targetResult) { r.Journeys.Commit = "0ther" },
		"another tree":         func(r *targetResult) { r.Journeys.Tree = "0ther" },
		"no run id":            func(r *targetResult) { r.Journeys.RunID = " " },
		"nothing passed":       func(r *targetResult) { r.Journeys.Passed = nil },
		"journey listed twice": func(r *targetResult) { r.Journeys.Passed = append(r.Journeys.Passed, "launch") },
		"unchecked not passed": func(r *targetResult) { r.Journeys.NotChecked = []string{"ghost"} },
		"desktop app unproven": func(r *targetResult) { r.Journeys.NotChecked = []string{"launch"} },
		"not in the manifest":  func(r *targetResult) { r.Journeys.Passed, r.Variant = append(r.Journeys.Passed, "ghost"), "ghost" },
	} {
		r := newResult()
		alter(&r)
		if err := verifyJourneyPass(r, commit, tree, text); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if err := verifyJourneyPass(newResult(), "", tree, text); err == nil {
		t.Error("accepted a pass with no audited commit")
	}
	if err := verifyJourneyPass(newResult(), commit, tree, "journey = 1"); err == nil {
		t.Error("accepted a pass with an unreadable manifest")
	}
	if err := verifyJourneyPass(newResult(), commit, tree, ""); err == nil {
		t.Error("accepted a pass with no manifest text")
	}
}
