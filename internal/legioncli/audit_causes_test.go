package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCauseSummariesCiteConfirmedGroupsAndNeverChangeThem(t *testing.T) {
	root := copyFixture(t, "service")
	run := newRun(t, root, noShellCheck(t)...)
	lens := firstLens(t, run)
	plan := planUnits(t, run, "--lens", lens)
	unit := unitHolding(t, plan, "main.go")
	line, text := lineOf(t, root, "main.go", "value := compute(41)")
	finding := findingJSON("f1", "high", "wrong increment", "main.go", line, text)
	finding["reproduction"] = "TestComputeIncrement"
	reviewEverything(t, run, plan, func(l string, u map[string]any) []map[string]any {
		if l == lens && u["id"] == unit["id"] {
			return []map[string]any{finding}
		}
		return nil
	})
	_, groups, diag := auditJSON(t, "groups", run)
	list, _ := groups["groups"].([]any)
	if len(list) != 1 {
		t.Fatalf("groups: %v %s", groups, diag)
	}
	group := list[0].(map[string]any)
	write := func(name string, doc any) string {
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	cause := func(id string, ref map[string]any) map[string]any {
		return map[string]any{"id": id, "title": "Increment is wrong", "effect": "every caller receives one too many", "owner": "service package", "consumers": []string{"main"},
			"groups": []any{ref}, "impact": "wrong results", "evidence": "traced", "fixOwner": "service owner", "witness": "TestComputeIncrement"}
	}
	strength := map[string]any{"claim": "compute is a pure function", "path": "main.go", "line": line, "text": text}
	causes := func(doc map[string]any) (int, string) {
		code, _, diag := auditJSON(t, "causes", run, "--result", write("causes.json", doc))
		return code, diag
	}
	doc := func(c map[string]any, strengths ...map[string]any) map[string]any {
		if strengths == nil {
			strengths = []map[string]any{}
		}
		return map[string]any{"schemaVersion": 1, "kind": "legion-audit-causes", "causes": []any{c}, "strengths": strengths}
	}
	ref := map[string]any{"id": group["id"], "digest": group["digest"]}

	if code, _ := causes(doc(cause("c1", ref))); code != 2 {
		t.Fatalf("a cause over an unchallenged group was stored: exit %d", code)
	}
	challenge := map[string]any{"schemaVersion": 1, "kind": "legion-audit-challenge", "groups": []any{map[string]any{"group": group["id"], "digest": group["digest"], "verdict": "confirmed", "reason": "the increment is wrong at the caller"}}}
	if code, out, diag := auditJSON(t, "challenge", run, "--result", write("challenge.json", challenge)); code != 0 || len(out["recorded"].([]any)) != 1 {
		t.Fatalf("challenge: %d %v %s", code, out, diag)
	}
	if code, _ := causes(doc(cause("c1", map[string]any{"id": group["id"], "digest": "sha256:" + strings.Repeat("0", 64)}))); code != 2 {
		t.Fatalf("a cause over a changed digest was stored: exit %d", code)
	}
	if code, _ := causes(doc(cause("c1", ref), map[string]any{"claim": "invented", "path": "main.go", "line": line, "text": "this line is not in the file at all"})); code != 2 {
		t.Fatalf("a strength with an altered quote was stored: exit %d", code)
	}
	twice := doc(cause("c1", ref))
	twice["causes"] = []any{cause("c1", ref), cause("c2", ref)}
	if code, _ := causes(twice); code != 2 {
		t.Fatalf("one group was cited by two causes: exit %d", code)
	}
	if code, diag := causes(doc(cause("c1", ref), strength)); code != 0 {
		t.Fatalf("a valid summary was refused: %d %s", code, diag)
	}
	if code, _ := causes(doc(cause("c1", ref))); code != 2 {
		t.Fatalf("the summaries were recorded twice: exit %d", code)
	}

	_, after, _ := auditJSON(t, "groups", run)
	if after["groups"].([]any)[0].(map[string]any)["digest"] != group["digest"] {
		t.Fatalf("a cause summary changed a group digest: %v", after)
	}
	auditJSON(t, "report", run)
	report, err := os.ReadFile(filepath.Join(run, "report.md"))
	if err != nil || !strings.Contains(string(report), "## Root causes") || !strings.Contains(string(report), "## Strengths reviewers reported") || strings.Contains(string(report), "Verified strengths") || !strings.Contains(string(report), group["id"].(string)+"@") || !strings.Contains(string(report), "not a runtime witness") {
		t.Fatalf("report lacks the cause summary or strengths: %v\n%s", err, report)
	}
	var out, errOut bytes.Buffer
	Run([]string{"audit", "verify", run}, &out, &errOut)
	var verified map[string]any
	if err := json.Unmarshal(out.Bytes(), &verified); err != nil || verified["status"] != "consistent" {
		t.Fatalf("verify refused a run with cause summaries: %v %s %s", err, out.String(), errOut.String())
	}
}
