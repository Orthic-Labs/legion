package lgtask

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/planstate"
	"github.com/Orthic-Labs/legion/internal/state"
)

const planHead = "# Plan\n\n## Slices\n\n| id | goal | files | needs | depends | parallel | verify | criteria | final |\n|---|---|---|---|---|---|---|---|---|\n"

func planOf(rows ...string) string { return planHead + strings.Join(rows, "\n") + "\n" }

func TestGuardPlanActivation(t *testing.T) {
	te := newTestEnv(t)
	te.Terminal = func() bool { return true }
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(te.proj, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("bad.md", planOf(
		"| S1 | a | a | - | S2 | no | `x` | - | no |",
		"| S2 | b | b | - | S1 | no | `x` | - | no |"))
	write("good.md", planOf(
		"| S1 | a | a | - | - | yes | `x` | ac1 | no |",
		"| S2 | b | b | - | - | yes | manual | - | no |",
		"| S3 | c | c | a | S1, S2 | no | `x` | - | yes |"))

	if code := RunGuard(te.Env, []string{"plan", "bad.md"}); code != 1 {
		t.Fatalf("invalid plan exit %d", code)
	}
	if e := te.errOut.String(); !strings.Contains(e, "plan: dependency cycle: S1 -> S2 -> S1") || !strings.HasSuffix(e, "plan refused: 1 defect(s)\n") {
		t.Fatalf("stderr %q", e)
	}
	te.reset()
	if code := RunGuard(te.Env, []string{"status"}); code != 0 || strings.Contains(te.out.String(), "bad.md") {
		t.Fatalf("a refused plan became active: %q", te.out.String())
	}

	te.reset()
	if code := RunGuard(te.Env, []string{"plan", "check", "good.md"}); code != 0 || !strings.Contains(te.out.String(), "plan check: 3 slices, ready now: S1, S2") {
		t.Fatalf("check exit %d out %q err %q", code, te.out.String(), te.errOut.String())
	}
	te.reset()
	if code := RunGuard(te.Env, []string{"status"}); code != 0 || strings.Contains(te.out.String(), "good.md") {
		t.Fatalf("plan check changed state: %q", te.out.String())
	}

	te.reset()
	if code := RunTask(te.Env, []string{"new", "work", "--accept", "it holds :: true"}); code != 0 {
		t.Fatalf("task: %q", te.errOut.String())
	}
	te.reset()
	if code := RunGuard(te.Env, []string{"plan", "good.md"}); code != 0 {
		t.Fatalf("valid plan exit %d err %q", code, te.errOut.String())
	}
	out := te.out.String()
	if !strings.Contains(out, "active plan: good.md") || !strings.Contains(out, "plan check: 3 slices, ready now: S1, S2") {
		t.Fatalf("stdout %q", out)
	}
	te.reset()
	g := openTestGuard(t, te)
	raw, ok := g.get("plan_slices")
	if !ok {
		t.Fatal("plan_slices not stored")
	}
	var doc planstate.Doc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || doc.Schema != 1 || doc.Plan != "good.md" || len(doc.Slices) != 3 || len(doc.SHA256) != 64 {
		t.Fatalf("stored %q (%v)", raw, err)
	}
	if plan, _ := g.get("plan"); plan != "good.md" {
		t.Fatalf("plan = %q", plan)
	}
	g.st.Close()

	te.reset()
	if code := RunGuard(te.Env, []string{"plan", "bad.md"}); code != 1 {
		t.Fatalf("refused plan exit %d", code)
	}
	g = openTestGuard(t, te)
	if plan, _ := g.get("plan"); plan != "good.md" {
		t.Fatalf("a refused plan replaced the active one: %q", plan)
	}
	g.st.Close()

	te.reset()
	if code := RunGuard(te.Env, []string{"plan", "off"}); code != 0 {
		t.Fatalf("plan off exit %d err %q", code, te.errOut.String())
	}
	g = openTestGuard(t, te)
	defer g.st.Close()
	if _, ok := g.get("plan"); ok {
		t.Fatal("plan survived plan off")
	}
	if _, ok := g.get("plan_slices"); ok {
		t.Fatal("plan_slices survived plan off")
	}
}

func openTestGuard(t *testing.T, te *testEnv) *guard {
	t.Helper()
	proj := te.Env.Project()
	st, err := state.OpenRepo(te.Env.ctx(), te.Env.Driver, te.Env.Home, proj)
	if err != nil {
		t.Fatal(err)
	}
	return &guard{env: te.Env, st: st, proj: proj}
}
