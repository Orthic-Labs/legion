package devcli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnknownCommandFails(t *testing.T) {
	var out, err bytes.Buffer
	if got := Run([]string{"not-a-command"}, &out, &err); got != 2 || !strings.Contains(err.String(), "unknown command") {
		t.Fatalf("code=%d err=%q", got, err.String())
	}
}

func TestRunSkillEvalsRejectsCorruptObservations(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "bad.json")
	if err := os.WriteFile(p, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if got := Run([]string{"run-skill-evals", "--observations", p, d}, &out, &errOut); got != 2 {
		t.Fatalf("code=%d err=%q", got, errOut.String())
	}
}

func TestRunSkillEvalsKeepsRootWhenFlagsFollow(t *testing.T) {
	d := t.TempDir()
	var out, errOut bytes.Buffer
	if got := Run([]string{"run-skill-evals", d, "--json"}, &out, &errOut); got != 1 || errOut.Len() != 0 {
		t.Fatalf("code=%d err=%q", got, errOut.String())
	}
	var result struct {
		OK      *bool          `json:"ok"`
		Bundles map[string]any `json:"bundles"`
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.OK == nil || *result.OK || result.Bundles == nil || len(result.Bundles) != 0 {
		t.Fatalf("expected empty evaluation for explicit root, got %q", out.String())
	}
	out.Reset()
	if got := Run([]string{"run-skill-evals", d}, &out, &errOut); got != 1 || !strings.Contains(errOut.String(), "no matching") {
		t.Fatalf("text code=%d err=%q", got, errOut.String())
	}
}

func TestDependencyClosureRejectsUnknownKind(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "skill-library", "library", "core", "demo")
	if err := os.MkdirAll(p, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "dependencies.json"), []byte(`{"kind":"wrong","resources":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if got := Run([]string{"check-dependency-closure", d}, &out, &errOut); got != 1 || !strings.Contains(errOut.String(), "unsupported") {
		t.Fatalf("code=%d err=%q", got, errOut.String())
	}
}

func TestCatalogRejectsUnknownFlagAndDrift(t *testing.T) {
	var out, errOut bytes.Buffer
	if got := Run([]string{"generate-skill-catalog", "--unknown"}, &out, &errOut); got != 2 {
		t.Fatalf("unknown flag code=%d", got)
	}
	d := t.TempDir()
	if err := os.MkdirAll(filepath.Join(d, "skills", "demo"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "skills", "demo", "SKILL.md"), []byte("---\nname: demo\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	library := filepath.Join("..", "..", "skill-library", "library")
	if err := os.CopyFS(filepath.Join(d, "skill-library", "library"), os.DirFS(library)); err != nil {
		t.Fatal(err)
	}
	errOut.Reset()
	if got := Run([]string{"generate-skill-catalog", "--check", d}, &out, &errOut); got != 1 || !strings.Contains(errOut.String(), "drift") {
		t.Fatalf("drift code=%d err=%q", got, errOut.String())
	}
}

func TestCheckEvalsIncludesTrackedRoleSkills(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	r := trackedSkillEvalReport(root)
	if r.Skills != 5 || r.Files != 6 || r.Cases != 82 || len(r.StructuralErrors) != 0 {
		t.Fatalf("tracked role evals omitted: %+v", r)
	}
}
