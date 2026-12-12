package hooks

import (
	"encoding/json"
	"strings"
	"testing"
)

func goTestCall(t *testing.T, cmd, out string, exit int, passed bool, argv []string) GoCallEvidence {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"command": cmd})
	code := exit
	return AnalyzeGoCall(GoCallInput{
		Call:   Call{Name: "Bash", Kind: "shell", Input: raw, Output: out, ExitCode: &code},
		Passed: passed,
		Argv:   argv,
	})
}

const goAddFail = "--- FAIL: TestAdd (0.00s)\n\tadd_test.go:12: got 3 want 4\nFAIL\nFAIL\texample.com/m\t0.01s\n"
const goOK = "ok\texample.com/m\t0.02s\n"

func TestGoCallFailureThenSuccessRecovers(t *testing.T) {
	fail := goTestCall(t, "go test ./pkg/m -run TestAdd", goAddFail, 1, false, []string{"./pkg/m", "-run", "TestAdd"})
	pass := goTestCall(t, "go test ./pkg/m", goOK, 0, true, []string{"./pkg/m"})
	want := []string{"go-fail TestAdd", "go-assert add_test.go: got # want #", "go-package example.com/m"}
	if strings.Join(fail.Signatures, "|") != strings.Join(want, "|") {
		t.Fatalf("signatures = %q", fail.Signatures)
	}
	if !fail.Failure || fail.Family.Scope == "" || pass.Failure || pass.Family.Scope == "" {
		t.Fatalf("fail=%+v pass=%+v", fail, pass)
	}
	if !GoRecovers(pass, fail) {
		t.Fatal("whole-package pass must recover the filtered failure")
	}
	if GoRecovers(fail, pass) {
		t.Fatal("recovery is not symmetric")
	}
}

func TestGoCallWrongFilterDoesNotRecover(t *testing.T) {
	fail := goTestCall(t, "go test ./pkg/m -run TestAdd", goAddFail, 1, false, []string{"./pkg/m", "-run", "TestAdd"})
	pass := goTestCall(t, "go test ./pkg/m -run TestSub", goOK, 0, true, []string{"./pkg/m", "-run", "TestSub"})
	if pass.Family.Scope == "" || GoRecovers(pass, fail) {
		t.Fatalf("wrong filter recovered: pass=%+v", pass.Family)
	}
	alt := goTestCall(t, "go test ./pkg/m -run 'TestAdd|TestSub'", goOK, 0, true, []string{"./pkg/m", "-run", "TestAdd|TestSub"})
	if !GoRecovers(alt, fail) {
		t.Fatalf("alternation must recover TestAdd: %+v", alt.Family)
	}
}

func TestGoCallHiddenPipelineIsMaskedFailure(t *testing.T) {
	cmd := "cd /repo; go test -count=1 ./selfcheck 2>&1 | tail -2"
	argv := []string{"-count=1", "./selfcheck", "2>", "&", "1", "|", "tail", "-2"}
	out := "--- FAIL: TestX (0.00s)\nFAIL\nFAIL\tselfcheck\t0.01s\n"
	masked := goTestCall(t, cmd, out, 0, true, argv)
	if !masked.Masked || !masked.Failure || !masked.ExplicitPass {
		t.Fatalf("masked=%+v", masked)
	}
	if got := masked.Signatures; len(got) != 2 || got[0] != "go-fail TestX" || got[1] != "go-package selfcheck" {
		t.Fatalf("signatures = %q", got)
	}
	pass := goTestCall(t, "go test -count=1 ./selfcheck", "ok\tselfcheck\t0.01s\n", 0, true, []string{"-count=1", "./selfcheck"})
	if !GoRecovers(pass, masked) {
		t.Fatalf("pass=%+v masked=%+v", pass.Family, masked.Family)
	}
	// `||` and a clean pipe are not masked failures.
	if e := goTestCall(t, "go test ./x || true", "FAIL\tx\t0.01s\n", 0, true, []string{"./x", "||", "true"}); e.Masked {
		t.Fatal("|| must not count as a pipe")
	}
	if e := goTestCall(t, "go test ./x | tail", "ok\tx\t0.01s\n", 0, true, []string{"./x", "|", "tail"}); e.Masked || e.Failure {
		t.Fatalf("clean pipe flagged: %+v", e)
	}
}

func TestGoCallPreservesUnknowns(t *testing.T) {
	// No argv and shell parsing unavailable: family unknown, signatures kept.
	e := goTestCall(t, "go test ./pkg/m -run TestAdd", goAddFail, 1, false, nil)
	if e.FamilyKnown || e.Family.Scope != "" || len(e.Signatures) != 3 {
		t.Fatalf("%+v", e)
	}
	if GoRecovers(goTestCall(t, "go test ./pkg/m", goOK, 0, true, []string{"./pkg/m"}), e) {
		t.Fatal("unknown family must not recover")
	}
	// Non-zero exit with no Go evidence defers to the generic signature.
	g := goTestCall(t, "go test ./pkg/m", "boom\n", 2, false, []string{"./pkg/m"})
	if !g.GenericSignatureNeeded || g.Signatures != nil {
		t.Fatalf("%+v", g)
	}
	// Non-shell and read-only calls carry nothing.
	raw, _ := json.Marshal(map[string]string{"command": "go test ./x"})
	if e := AnalyzeGoCall(GoCallInput{Call: Call{Name: "Read", Kind: "read", Input: raw}}); e.GoTest || e.Command != "" {
		t.Fatalf("%+v", e)
	}
	if e := goTestCall(t, "grep -n 'go test' x.md", "", 0, true, nil); e.GoTest || e.Command != "" {
		t.Fatalf("%+v", e)
	}
}

func TestGoCallUnknownStatusDoesNotFailOrRecover(t *testing.T) {
	raw, _ := json.Marshal(map[string]string{"command": "go test ./pkg/m"})
	in := GoCallInput{Call: Call{Kind: "shell", Input: raw, Output: goOK}, Passed: true, Argv: []string{"./pkg/m"}}
	unknown := AnalyzeGoCall(in)
	in.Call.Output = goAddFail
	failed := AnalyzeGoCall(in)
	if unknown.Failure || unknown.ExplicitPass || !failed.Failure || GoRecovers(unknown, failed) {
		t.Fatalf("unknown=%+v failed=%+v", unknown, failed)
	}
}
