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
		"qa-test-only-no-live":   {"Routes test-only authoring", "Test", "does not author component tests"},
	}
	seen := make(map[string]bool)
	for _, c := range fixture.Cases {
		if _, required := want[c.ID]; !required {
			continue
		}
		if seen[c.ID] || c.Prompt == "" || (c.ID == "qa-test-only-no-live" && c.Skill != "test") || (c.ID != "qa-test-only-no-live" && c.Skill != "qa") {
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

// These are source-contract checks, not evidence of a live QA run or model
// discovery. The consumer's app and the shared RightKit runner own admission.
func TestQAGuidanceBindsAppAgnosticQualification(t *testing.T) {
	checks := map[string][]string{
		"SKILL.md": {
			"CHILD_AGENTS_MAX: 0", "declared qualification contract",
			"even when no slash skill was loaded",
			"classify proof by layer", "matching trusted receipt is reused, not rerun",
			"real app & engine on an isolated profile",
			"Never access a live profile directly, even for checksums",
			"Missing isolation, artifact or route is blocked",
			"qa-journeys check", "qa-journeys run", "qa-journeys verify",
		},
		"references/manual.md": {
			"QA is app-agnostic", "AGENTS and declared qualification contract",
			"even when no slash skill is loaded", "required check layer",
			"qa-journeys check --root DIR", "gate stored DIR --commit SHA --to build --workspace ID",
			"qa-journeys run --root DIR --commit SHA",
			"qa-journeys verify RESULT --root DIR",
			"do not invoke the Go test binary directly",
			"Never attach a journey to the live profile, even if the existing tests are read-only",
			"every participating service", "approved read-only product observations",
			"owner explicitly authorizes that particular run", "Never write the live profile",
			"pending or unverified state holds the case", "Do not inspect, delete, copy, restore",
			"platform-independent component or integration leaf may be eligible on Linux",
			"cannot prove a separate macOS, Windows, iOS, native UI or two-device leaf",
			"native or physical proof remains held",
			"missing, stale, inadequate or invalidated checks",
		},
	}
	for file, phrases := range checks {
		raw, err := os.ReadFile(filepath.Join(qaLibraryPath, file))
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(raw))
		for _, phrase := range phrases {
			if !strings.Contains(lower, strings.ToLower(phrase)) {
				t.Errorf("%s misses static QA contract phrase %q", file, phrase)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(qaLibraryPath, "references/manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	// Ordered instructions prevent a declared invalid manifest from being
	// bypassed by executing the journey test program directly.
	previous := -1
	for _, step := range []string{
		"qa-journeys check --root DIR", "gate stored DIR --commit SHA --to build --workspace ID",
		"qa-journeys run --root DIR --commit SHA", "qa-journeys verify RESULT --root DIR",
	} {
		at := strings.Index(text, step)
		if at <= previous {
			t.Errorf("missing or out of order QA admission step %q", step)
		}
		previous = at
	}
}

func TestQAGuidanceAdmissionFixturesAreDeclared(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(qaLibraryPath, "evals", "evals.json"))
	if err != nil {
		t.Fatal(err)
	}
	type evalCase struct {
		ID        string   `json:"id"`
		Mode      string   `json:"mode"`
		Skill     string   `json:"expected_skill"`
		Prompt    string   `json:"prompt"`
		Behavior  string   `json:"expected_behavior"`
		Forbidden []string `json:"forbidden_skills"`
	}
	var fixture struct {
		Discovery []evalCase `json:"should_trigger"`
		Safety    []evalCase `json:"safety"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"qa-admission-ready":             {"Ready for the declared runner", "not passed", "check, run and verify"},
		"qa-admission-invalid-manifest":  {"Blocked before launch", "no direct Go journey bypass"},
		"qa-admission-live-profile":      {"Blocked before launch under OD-54", "isolated profile", "approved read-only product interfaces"},
		"qa-admission-lower-layer-linux": {"no inference of native parity", "native leaves held"},
		"qa-admission-native-hold":       {"no launch or alternative route", "unrelated eligible component proof"},
	}
	for _, c := range fixture.Safety {
		phrases, required := want[c.ID]
		if !required {
			continue
		}
		if c.Mode != "static" || c.Skill != "qa" || c.Prompt == "" {
			t.Errorf("invalid static fixture declaration %s", c.ID)
		}
		for _, phrase := range phrases {
			if !strings.Contains(c.Behavior, phrase) {
				t.Errorf("%s misses %q", c.ID, phrase)
			}
		}
		delete(want, c.ID)
	}
	if len(want) > 0 {
		t.Errorf("missing static QA admission fixtures: %v", want)
	}
	for _, c := range fixture.Discovery {
		if c.ID != "qa-coded-awaiting-qualification" {
			continue
		}
		if c.Mode != "discovery" || c.Skill != "qa" ||
			!strings.Contains(c.Behavior, "even without a slash skill") ||
			!strings.Contains(c.Behavior, "do not launch child agents") {
			t.Fatalf("invalid coded qualification declaration: %+v", c)
		}
		for _, forbidden := range []string{"debug", "workorder", "test", "tdd"} {
			found := false
			for _, name := range c.Forbidden {
				if name == forbidden {
					found = true
				}
			}
			if !found {
				t.Errorf("coded qualification fixture must exclude %s", forbidden)
			}
		}
		return
	}
	t.Fatal("missing coded qualification discovery fixture declaration")
}

func TestQACompatibilityMethodsRemainExplicit(t *testing.T) {
	for _, retired := range []string{"regression", "tdd", "audit-visual"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(qaLibraryPath), retired, "SKILL.md")); !os.IsNotExist(err) {
			t.Errorf("retired public entry %s: %v", retired, err)
		}
	}
	root := filepath.Dir(qaLibraryPath)
	for _, skill := range []string{"test", "qa"} {
		raw, err := os.ReadFile(filepath.Join(root, skill, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "tier: always") {
			t.Errorf("canonical %s skill must declare its current always-on tier", skill)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "qa", "agents", "openai.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "allow_implicit_invocation: true") || strings.Contains(string(raw), "test-only authoring") || strings.Contains(string(raw), "author focused tests") {
		t.Fatal("canonical QA must remain discoverable for integrated qualification")
	}
	if _, err := os.Stat(filepath.Join(root, "qa", "references", "visual", "procedure.md")); err != nil {
		t.Fatalf("canonical QA visual procedure missing: %v", err)
	}
}

func TestQAControllerRequirementIsScoped(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(qaLibraryPath, "references", "route-resources.json"))
	if err != nil {
		t.Fatal(err)
	}
	var routes struct {
		Workflows map[string][]struct {
			Class string `json:"class"`
			Name  string `json:"capability"`
		} `json:"workflows"`
	}
	if err := json.Unmarshal(raw, &routes); err != nil {
		t.Fatal(err)
	}
	req := routes.Workflows["declared-desktop-and-browser-interaction"]
	if len(req) != 1 || req[0].Class != "HOST_CAPABILITY" || req[0].Name != "right-ctl" {
		t.Fatal("declared controller-dependent interaction must bind right-ctl")
	}
	raw, err = os.ReadFile(filepath.Join(qaLibraryPath, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "host_requirements: [legion]") {
		t.Fatal("controller must remain scoped; test-only authoring needs no browser or controller")
	}
}
