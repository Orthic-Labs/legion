package legioncli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func TestOrdinaryReviewContextBindsSupportingInputsWithoutScopeCredit(t *testing.T) {
	root := copyFixture(t, "service")
	put := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("limits.md", "Published maximum is ten.\n")
	put("policy.md", "All calls must respect the maximum.\n")
	a := newRun(t, root, noShellCheck(t)...)
	for _, args := range [][]string{
		{"--context-file", "../missing.md"}, {"--context-file", "unknown"},
		{"--context-file", "limits.md", "--context-file", "limits.md"},
		{"--context-file", "limits.md", "--isolate-file", "limits.md"},
	} {
		if code, _, _ := auditJSON(t, append([]string{"units", a}, args...)...); code != 2 {
			t.Fatalf("accepted invalid context %v", args)
		}
	}
	lens := "reasoning.correctness"
	flags := []string{"--lens", lens, "--context-file", "policy.md", "--context-file", "limits.md", "--unit-files", "1"}
	p := planUnits(t, a, flags...)
	u := unitHolding(t, p, "main.go")
	packet := filepath.Join(a, "units", u["id"].(string)+".json")
	raw, err := os.ReadFile(packet)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Context, Files []struct{ Path, Digest string }
	}
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Context) != 2 || doc.Context[0].Path != "limits.md" || doc.Context[0].Digest == "" || len(doc.Files) != 1 {
		t.Fatalf("packet missing context: %v %+v", err, doc)
	}
	result := writeLensResult(t, t.TempDir(), lens, p, u)
	if code, _, diag := ingestResult(t, a, lens, result); code != 0 {
		t.Fatal(diag)
	}
	run, err := audit.ComputeOrdinaryRun(a)
	if err != nil || run.Reviewed != 1 {
		t.Fatalf("context credited as review: %v", err)
	}
	b := newRun(t, root, noShellCheck(t)...)
	args := append([]string{"units", b, "--resume", a}, flags...)
	if code, out, diag := auditJSON(t, args...); code != 0 || out["resumed"] != float64(1) {
		t.Fatalf("unchanged context: %v %s", out["resumed"], diag)
	}
	put("limits.md", "Published maximum is twenty.\n")
	c := newRun(t, root, noShellCheck(t)...)
	args[1] = c
	if code, out, diag := auditJSON(t, args...); code != 0 || out["resumed"] != float64(0) {
		t.Fatalf("changed context: %v %s", out["resumed"], diag)
	}
	pc := planUnits(t, c, append([]string{"--resume", a}, flags...)...)
	uc := unitHolding(t, pc, "main.go")
	if u["digest"] == uc["digest"] {
		t.Fatal("packet does not bind supporting context")
	}
	put("limits.md", "Published maximum is thirty.\n")
	if code, _, _ := ingestResult(t, c, lens, writeLensResult(t, t.TempDir(), lens, pc, uc)); code != 2 {
		t.Fatal("accepted changed supporting document")
	}
}

func TestOrdinaryIngestRefusesChangedPacket(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	lens := "reasoning.correctness"
	p := planUnits(t, run, "--lens", lens)
	u := unitHolding(t, p, "main.go")
	packet := filepath.Join(run, "units", u["id"].(string)+".json")
	if err := os.WriteFile(packet, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := ingestResult(t, run, lens, writeLensResult(t, t.TempDir(), lens, p, u)); code != 2 {
		t.Fatal("modified unit accepted")
	}
}
