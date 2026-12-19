package planstate

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func stateDoc(t *testing.T, rows ...string) (string, Doc) {
	t.Helper()
	proj := t.TempDir()
	for name, body := range map[string]string{"src/parse.go": "package src\n", "src/validate.go": "package src\n", "src/e2e_test.go": "package src\n", "docs/readme.md": "x\n"} {
		full := filepath.Join(proj, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(rows) == 0 {
		rows = []string{
			"| S1 | parser | `src/parse.go` | - | START | yes | `true` | - | no |",
			"| S2 | validator | `src/validate.go` | `src/parse.go` | S1 | no | `go test ./v` | - | no |",
			"| S3 | notes | `docs/` | - | START | yes | `ls docs` | - | no |",
			"| S4 | journey | `src/e2e_test.go` | - | S1, S2, S3 | no | `go test ./...` | - | yes |",
		}
	}
	slices, defects := Parse(planOf(rows...))
	if len(defects) > 0 {
		t.Fatal(defects)
	}
	return proj, Doc{Schema: 1, Plan: "plan.md", Slices: slices}
}

func record(proj string, doc Doc, proofs Proofs, id, result string) {
	s, _ := doc.Slice(id)
	proofs[id] = Proof{Result: result, CommandSHA: CommandSHA(s), InputsSHA: Inputs(proj, doc)(s)}
}

func text(states []SliceState) string {
	var out []string
	for _, st := range states {
		out = append(out, st.ID+"="+st.State)
	}
	return strings.Join(out, " ")
}

func write(t *testing.T, proj, rel, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(proj, filepath.FromSlash(rel)), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProgressionFollowsRecordedProof(t *testing.T) {
	proj, doc := stateDoc(t)
	proofs := Proofs{}
	full := func() []SliceState { return Derive(doc, proofs, nil, Inputs(proj, doc)) }
	if got := text(full()); got != "S1=ready S2=waiting S3=ready S4=waiting" {
		t.Fatalf("start: %s", got)
	}
	msg := EditBlock(doc, full(), "src/validate.go")
	for _, want := range []string{"slice S2", "S1 (ready; legion verify --slice S1, which runs `true`)", "Ready now: S1, S3."} {
		if !strings.Contains(msg, want) {
			t.Fatalf("the refusal names the slice, the prerequisite and its command: %q lacks %q", msg, want)
		}
	}
	for _, free := range []string{"src/parse.go", "docs/notes/new.md", "README.md"} {
		if msg := EditBlock(doc, full(), free); msg != "" {
			t.Fatalf("%s is editable: %q", free, msg)
		}
	}
	record(proj, doc, proofs, "S1", "pass")
	if got := text(full()); got != "S1=proven S2=ready S3=ready S4=waiting" {
		t.Fatalf("after S1: %s", got)
	}
	record(proj, doc, proofs, "S2", "fail")
	if got := text(full()); got != "S1=proven S2=ready S3=ready S4=waiting" {
		t.Fatalf("a failed slice holds back only its dependents: %s", got)
	}
	if reason := ByID(full())["S2"].Reason; reason != "its last verify run was fail" {
		t.Fatalf("reason: %q", reason)
	}
	for _, id := range []string{"S2", "S3", "S4"} {
		record(proj, doc, proofs, id, "pass")
	}
	if got := text(full()); got != "S1=proven S2=proven S3=proven S4=proven" {
		t.Fatalf("all proven: %s", got)
	}
}

func TestFreshnessFollowsWhatASliceConsumes(t *testing.T) {
	proj, doc := stateDoc(t)
	proofs := Proofs{}
	for _, id := range []string{"S1", "S2", "S3", "S4"} {
		record(proj, doc, proofs, id, "pass")
	}
	full := func() string { return text(Derive(doc, proofs, nil, Inputs(proj, doc))) }
	write(t, proj, "src/e2e_test.go", "package src\n\nvar downstream = 1\n")
	if got := full(); got != "S1=proven S2=proven S3=proven S4=ready" {
		t.Fatalf("a downstream edit leaves earlier proof alone: %s", got)
	}
	record(proj, doc, proofs, "S4", "pass")
	write(t, proj, "src/parse.go", "package src\n\nvar changed = 1\n")
	if got := full(); got != "S1=ready S2=waiting S3=proven S4=waiting" {
		t.Fatalf("S1 and what consumes it lose their proof, S3 keeps it: %s", got)
	}
	record(proj, doc, proofs, "S1", "pass")
	if got := full(); got != "S1=proven S2=ready S3=proven S4=waiting" {
		t.Fatalf("a dependent's old pass does not come back when its prerequisite is verified again: %s", got)
	}
	record(proj, doc, proofs, "S2", "pass")
	record(proj, doc, proofs, "S4", "pass")
	write(t, proj, "go.mod", "module x\n")
	if got := full(); got != "S1=ready S2=waiting S3=ready S4=waiting" {
		t.Fatalf("a manifest change is an input of every slice: %s", got)
	}
	_ = os.Remove(filepath.Join(proj, "go.mod"))
	if got := full(); !strings.HasPrefix(got, "S1=proven S2=proven") {
		t.Fatalf("the same content is the same input again: %s", got)
	}
	doc.Slices[0].Verify = "false"
	if got := full(); !strings.HasPrefix(got, "S1=ready S2=waiting") {
		t.Fatalf("a pass for another verify command is not this slice's proof: %s", got)
	}
}

func TestStoredStateNeedsNoFileRead(t *testing.T) {
	proj, doc := stateDoc(t)
	proofs := Proofs{}
	record(proj, doc, proofs, "S1", "pass")
	stored := func() string { return text(Derive(doc, proofs, nil, nil)) }
	if got := stored(); got != "S1=proven S2=ready S3=ready S4=waiting" {
		t.Fatalf("stored: %s", got)
	}
	if got := strings.Join(Affected(doc, []string{"src/parse.go"}), ","); got != "S1,S2,S4" {
		t.Fatalf("an edit unproves the slice, what needs the file and what depends on them: %s", got)
	}
	if got := strings.Join(Affected(doc, []string{"docs/new.md"}), ","); got != "S3,S4" {
		t.Fatalf("affected by a docs edit: %s", got)
	}
	if got := strings.Join(Affected(doc, []string{"Cargo.lock"}), ","); got != "S1,S2,S3,S4" {
		t.Fatalf("a lockfile edit affects every slice: %s", got)
	}
	if got := Affected(doc, []string{"README.md"}); len(got) != 0 {
		t.Fatalf("a path no slice covers affects nothing: %v", got)
	}
	p := proofs["S1"]
	p.Stale = true
	proofs["S1"] = p
	if got := stored(); got != "S1=ready S2=waiting S3=ready S4=waiting" {
		t.Fatalf("a stale mark unproves at once: %s", got)
	}
	if _, ok := LoadDoc("not json"); ok {
		t.Fatal("a malformed stored plan is no plan")
	}
}

func TestCompileBoundaryGroupsDependentSlices(t *testing.T) {
	proj, doc := stateDoc(t,
		"| S1 | types | `src/parse.go` | - | START | no | `cargo test -p core` | - | no |",
		"| S2 | handlers | `src/validate.go` | - | S1 | no | `cargo test -p core` | - | no |",
		"| S3 | notes | `docs/` | - | START | yes | `ls docs` | - | no |",
		"| S4 | journey | `src/e2e_test.go` | - | S1, S2, S3 | no | `cargo test` | - | yes |")
	heavy := regexp.MustCompile(`\bcargo\s+(build|test)\b`).MatchString
	proofs := Proofs{}
	states := Derive(doc, proofs, heavy, nil)
	if got := text(states); got != "S1=ready S2=ready S3=ready S4=waiting" {
		t.Fatalf("a dependent of a compile-verified slice is not held back, the rest is: %s", got)
	}
	if msg := EditBlock(doc, states, "src/validate.go"); msg != "" {
		t.Fatalf("no compile is demanded between dependent coding slices: %q", msg)
	}
	if msg := EditBlock(doc, states, "src/e2e_test.go"); !strings.Contains(msg, "S3") {
		t.Fatalf("the final slice still waits for the cheap prerequisite: %q", msg)
	}
	members, outside := Group(doc, states, "S2")
	if strings.Join(members, ",") != "S1" || len(outside) != 0 {
		t.Fatalf("one run of the shared command proves S1 then S2: %v %v", members, outside)
	}
	members, outside = Group(doc, states, "S4")
	if len(members) != 0 || strings.Join(outside, ",") != "S1,S2,S3" {
		t.Fatalf("another command is no proof of the prerequisites: %v %v", members, outside)
	}
	without := Derive(doc, proofs, nil, nil)
	if got := text(without); got != "S1=ready S2=waiting S3=ready S4=waiting" {
		t.Fatalf("with no heavy command the plain rule holds: %s", got)
	}
	_ = proj
}
