package skills

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const qaLibraryPath = "../../skill-library/library/engineering/qa"

func TestQAGuidanceRejectsStaleBundle(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "library"), os.DirFS("../../skill-library/library")); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyLibrary(root); err != nil {
		t.Fatalf("current bundle: %v", err)
	}
	skill := filepath.Join(root, "library", "engineering", "qa", "SKILL.md")
	f, err := os.OpenFile(skill, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("\nRetired QA route.\n")
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("modify copied skill: %v, %v", err, closeErr)
	}
	_, err = VerifyLibrary(root)
	if err == nil || !strings.Contains(err.Error(), "skill qa: SKILL.md: sha256 mismatch") {
		t.Fatalf("stale QA skill must fail integrity verification: %v", err)
	}
}

func TestBundledSkillsDoNotSelectRetiredQARunners(t *testing.T) {
	root := "../../skill-library/library"
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		switch filepath.Ext(path) {
		case ".md", ".json", ".yaml":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := strings.ToLower(string(data))
		for _, retired := range []string{"qa:browser", "rightkit-qa", "rightkit qa", "qa-engine"} {
			if strings.Contains(text, retired) {
				t.Errorf("%s selects retired QA route %q", path, retired)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTestAuthorAliasTargetsCanonicalQA(t *testing.T) {
	raw, err := os.ReadFile("../../src/config/capability-aliases.json")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Aliases map[string]string `json:"aliases"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	if target := catalog.Aliases["/test-author"]; target != "/qa test-author" {
		t.Fatalf("test-author must resolve to canonical QA test-only mode, got %q", target)
	}
}

func TestQAGuidanceSurfaceCases(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(qaLibraryPath, "evals", "evals.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			ID       string `json:"id"`
			Prompt   string `json:"prompt"`
			Skill    string `json:"expected_skill"`
			Behavior string `json:"expected_behavior"`
		} `json:"should_trigger"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"qa-migrated-desktop":    {"Go", "right-ctl", "cleanup"},
		"qa-unmigrated-desktop":  {"blocked", "retired"},
		"qa-web-go":              {"Go", "browser", "without payment"},
		"qa-physical-authorized": {"installed", "native dialog", "cleanup"},
		"qa-package-exclusion":   {"artifact", "do not publish"},
		"qa-unauthorized-effect": {"Stop before sending", "blocked"},
		"qa-test-only-no-live":   {"focused test", "do not repair", "live journey"},
	}
	seen := make(map[string]bool)
	for _, c := range fixture.Cases {
		if _, required := want[c.ID]; !required {
			continue
		}
		if seen[c.ID] || c.Skill != "test" || c.Prompt == "" {
			t.Fatalf("invalid QA case %s", c.ID)
		}
		seen[c.ID] = true
		for _, text := range want[c.ID] {
			if !strings.Contains(c.Behavior, text) {
				t.Errorf("%s lacks expected behavior %q", c.ID, text)
			}
		}
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("missing QA case %s", id)
		}
	}
}

func TestQAGuidanceHasNoSelectableLegacyRoutes(t *testing.T) {
	for _, file := range []string{"SKILL.md", "references/manual.md", "references/browser-automation.md", "agents/openai.yaml"} {
		data, err := os.ReadFile(filepath.Join(qaLibraryPath, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, retired := range []string{"pnpm qa:browser", "?qa=1", "rightkit-qa 0.5.0", "kind = \"functional\"", "kind = \"visual\""} {
			if strings.Contains(string(data), retired) {
				t.Errorf("%s selects retired route %q", file, retired)
			}
		}
	}
}
