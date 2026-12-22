package legioncli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

func skillListingFixture(t *testing.T, settings string) (home, file string) {
	t.Helper()
	home = t.TempDir()
	file = filepath.Join(home, ".claude", "settings.json")
	if settings != "" {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, file
}

func skillListingRun(home, op string, confirm bool) plugininstall.HostStep {
	return skillListingStep(home, filepath.Join(home, ".claude"), op, confirm)
}

func skillListingText(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSetupRaisesTheSkillListingBudgetAndUninstallPutsItBack(t *testing.T) {
	before := "{\n  \"model\": \"opus\",\n  \"permissions\": {\n    \"allow\": [\n      \"Bash(go test:*)\"\n    ]\n  },\n  \"skillListingBudgetFraction\": 0.02,\n  \"enabledPlugins\": {\n    \"legion@orthic-labs\": true\n  }\n}\n"
	home, file := skillListingFixture(t, before)
	record := filepath.Join(home, ".legion", skillListingRecord)

	plan := skillListingRun(home, plugininstall.OpInstall, false)
	if plan.Status != "planned" || !strings.Contains(plan.Detail, "raised from 0.02 to 0.05") || skillListingText(t, file) != before {
		t.Fatalf("a plan must say the change and write nothing: %+v", plan)
	}
	if _, err := os.Stat(record); err == nil {
		t.Fatal("a plan left a record")
	}

	done := skillListingRun(home, plugininstall.OpInstall, true)
	want := strings.Replace(before, "0.02", "0.05", 1)
	if done.Status != "ok" || skillListingText(t, file) != want {
		t.Fatalf("the value is raised in place and nothing else moves: %+v\n%s", done, skillListingText(t, file))
	}
	var note skillListingNote
	if err := json.Unmarshal([]byte(skillListingText(t, record)), &note); err != nil || note.Previous == nil || *note.Previous != 0.02 || note.Set != 0.05 {
		t.Fatalf("the record keeps what was there before: %+v %v", note, err)
	}

	again := skillListingRun(home, plugininstall.OpRefresh, true)
	if again.Status != "skipped" || skillListingText(t, file) != want {
		t.Fatalf("a second run changes nothing: %+v", again)
	}

	back := skillListingRun(home, plugininstall.OpUninstall, true)
	if back.Status != "ok" || skillListingText(t, file) != before {
		t.Fatalf("uninstall restores the earlier value: %+v\n%s", back, skillListingText(t, file))
	}
	if _, err := os.Stat(record); err == nil {
		t.Fatal("uninstall left the record")
	}
}

func TestSetupAddsTheSkillListingBudgetWhereThereIsNone(t *testing.T) {
	home, file := skillListingFixture(t, "")
	if step := skillListingRun(home, plugininstall.OpInstall, true); step.Status != "ok" || skillListingText(t, file) != "{\n  \"skillListingBudgetFraction\": 0.05\n}\n" {
		t.Fatalf("no settings file: %+v", step)
	}
	if step := skillListingRun(home, plugininstall.OpUninstall, true); step.Status != "ok" || skillListingText(t, file) != "{}\n" {
		t.Fatalf("uninstall removes the key Legion added: %+v %q", step, skillListingText(t, file))
	}

	home, file = skillListingFixture(t, "{\"theme\":\"dark\"}")
	if step := skillListingRun(home, plugininstall.OpInstall, true); step.Status != "ok" || skillListingText(t, file) != "{\n  \"theme\": \"dark\",\n  \"skillListingBudgetFraction\": 0.05\n}\n" {
		t.Fatalf("a key is added after the others: %+v %q", step, skillListingText(t, file))
	}
}

func TestSetupLeavesASkillListingBudgetItShouldNotTouch(t *testing.T) {
	for name, settings := range map[string]string{
		"already larger":   "{\"skillListingBudgetFraction\": 0.1}",
		"not JSON":         "{\"model\": \"opus\",}",
		"not a number":     "{\"skillListingBudgetFraction\": \"big\"}",
		"not an object":    "[1, 2]",
		"text after":       "{} {}",
		"equal to the aim": "{\"skillListingBudgetFraction\": 0.05}",
	} {
		t.Run(name, func(t *testing.T) {
			home, file := skillListingFixture(t, settings)
			if step := skillListingRun(home, plugininstall.OpInstall, true); step.Status != "skipped" || skillListingText(t, file) != settings {
				t.Fatalf("%+v %q", step, skillListingText(t, file))
			}
			if _, err := os.Stat(filepath.Join(home, ".legion", skillListingRecord)); err == nil {
				t.Fatal("a record was written for a value Legion did not set")
			}
		})
	}

	home, file := skillListingFixture(t, "{}")
	skillListingRun(home, plugininstall.OpInstall, true)
	changed := "{\n  \"skillListingBudgetFraction\": 0.2\n}\n"
	if err := os.WriteFile(file, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if step := skillListingRun(home, plugininstall.OpUninstall, true); step.Status != "skipped" || skillListingText(t, file) != changed {
		t.Fatalf("a value the user changed afterwards is theirs: %+v", step)
	}
	home, file = skillListingFixture(t, "{\"skillListingBudgetFraction\": 0.3}")
	if step := skillListingRun(home, plugininstall.OpUninstall, true); step.Status != "skipped" || skillListingText(t, file) != "{\"skillListingBudgetFraction\": 0.3}" {
		t.Fatalf("uninstall with no record changes nothing: %+v", step)
	}
}
