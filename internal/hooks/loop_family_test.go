package hooks

import (
	"crypto/sha1"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

// pyHash is the independent oracle: sha1 of a literal Python json.dumps text.
func pyHash(jsonText string) string {
	sum := sha1.Sum([]byte(jsonText))
	return hex.EncodeToString(sum[:])[:10]
}

func famCall(cmd, out string, passed bool, exit int, words ...string) FamilyCall {
	return FamilyCall{Command: cmd, Words: words, Output: out, Passed: passed, ExitCode: &exit}
}

func TestLoopHashMatchesPythonJSONText(t *testing.T) {
	cases := []struct {
		v    any
		text string
	}{
		{"TestAdd", `"TestAdd"`},
		{"a\"b\\c\né\U0001F600\x7f", `"a\"b\\c\n\u00e9\ud83d\ude00\u007f"`},
		{[]any{[]string{"example.com/m"}, map[string]string{}}, `[["example.com/m"], {}]`},
		{[]any{[]any{"", []string{"./x"}}, map[string]string{"short": "true", "race": "true"}}, `[["", ["./x"]], {"race": "true", "short": "true"}]`},
		{[]any{[]any{"cd /r", []string{}}, map[string]string{}}, `[["cd /r", []], {}]`},
	}
	for _, c := range cases {
		if got, want := loopHash(c.v), pyHash(c.text); got != want {
			t.Errorf("%s: got %s want %s", c.text, got, want)
		}
	}
}

func TestFamilyScopeShapeAndHashVectors(t *testing.T) {
	ok := "ok\texample.com/m\t0.02s\n"
	fail := "--- FAIL: TestAdd (0.00s)\n    m_test.go:9: got 3 want 4\nFAIL\nFAIL\texample.com/m\t0.01s\n"
	base := "go" + pyHash(`[["example.com/m"], {}]`)
	if got := ComputeFamily(famCall("go test ./pkg/m", ok, true, 0, "./pkg/m")).Scope; got != base {
		t.Fatalf("pass base %q want %q", got, base)
	}
	if got := ComputeFamily(famCall("go test ./pkg/m", fail, false, 1, "./pkg/m")).Scope; got != base {
		t.Fatalf("fail base %q want %q", got, base)
	}
	want := base + ":" + pyHash(`"TestAdd"`)
	if got := ComputeFamily(famCall("go test ./pkg/m -run TestAdd", fail, false, 1, "./pkg/m", "-run", "TestAdd")).Scope; got != want {
		t.Fatalf("run %q want %q", got, want)
	}
	if got := ComputeFamily(famCall("go test ./pkg/m -run=TestAdd", ok, true, 0, "./pkg/m", "-run=TestAdd")).Scope; got != want {
		t.Fatalf("run= %q want %q", got, want)
	}
	// -count and -timeout are dropped; -short joins the filter hash.
	short := "go" + pyHash(`[["example.com/m"], {"short": "true"}]`)
	if got := ComputeFamily(famCall("go test -count=1 -timeout 5s -short ./pkg/m", ok, true, 0, "-count=1", "-timeout", "5s", "-short", "./pkg/m")).Scope; got != short {
		t.Fatalf("short %q want %q", got, short)
	}
}

func TestFamilyNoPackageFallbackUsesPrefixAndTargets(t *testing.T) {
	cmd := "cd /repo; go test ./selfcheck"
	prefix, rest, runs := SplitGoTest(cmd)
	if prefix != "cd /repo" || rest != "./selfcheck" || runs != 1 {
		t.Fatalf("split %q %q %d", prefix, rest, runs)
	}
	got := ComputeFamily(famCall(cmd, "boom\n", false, 1, "./selfcheck")).Scope
	if want := "go" + pyHash(`[["cd /repo", ["./selfcheck"]], {}]`); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestRecoveryCompatibility(t *testing.T) {
	ok := "ok\texample.com/m\t0.02s\n"
	fail := "FAIL\texample.com/m\t0.01s\nFAIL\n"
	broad := ComputeFamily(famCall("go test ./pkg/m", ok, true, 0, "./pkg/m")).Scope
	add := ComputeFamily(famCall("go test ./pkg/m -run TestAdd", fail, false, 1, "./pkg/m", "-run", "TestAdd")).Scope
	sub := ComputeFamily(famCall("go test ./pkg/m -run TestSub", ok, true, 0, "./pkg/m", "-run", "TestSub")).Scope
	addPass := ComputeFamily(famCall("go test ./pkg/m -run TestAdd", ok, true, 0, "./pkg/m", "-run", "TestAdd")).Scope
	// explicit green broad run clears earlier filtered failures (#178)
	if !CoversRecovery(broad, add) {
		t.Error("broad pass must cover filtered failure")
	}
	// filtered pass cannot clear a broad failure
	if CoversRecovery(add, broad) {
		t.Error("filtered pass must not cover broad failure")
	}
	// different filter / different package cannot recover
	if CoversRecovery(sub, add) {
		t.Error("TestSub pass must not cover TestAdd failure")
	}
	other := ComputeFamily(famCall("go test ./other", "ok\tother\t0.01s\n", true, 0, "./other")).Scope
	selfFail := ComputeFamily(famCall("go test ./selfcheck", "FAIL\tselfcheck\t0.01s\nFAIL\n", false, 1, "./selfcheck")).Scope
	if CoversRecovery(other, selfFail) {
		t.Error("unrelated package must not recover")
	}
	if !CoversRecovery(addPass, add) {
		t.Error("same run filter must recover itself")
	}
	// different -run names sharing one package FAIL summary stay distinct
	seen := map[string]bool{}
	for _, n := range []string{"TestAdd", "TestSub", "TestMul"} {
		seen[ComputeFamily(famCall("go test ./pkg/m -run "+n, fail, false, 1, "./pkg/m", "-run", n)).Scope] = true
	}
	if len(seen) != 3 {
		t.Errorf("run names collapsed: %v", seen)
	}
}

func TestPassingUnionRecoversIncludedTargets(t *testing.T) {
	fail := ComputeFamily(famCall("go test -run TestFloor ./e2e", "FAIL\tgate/e2e\t0.05s\nFAIL\n", false, 1, "-run", "TestFloor", "./e2e"))
	union := ComputeFamily(famCall("go test -run 'TestFloor|TestSetupARemoved' ./e2e", "ok\tgate/e2e\t19.254s\n", true, 0,
		"-run", "TestFloor|TestSetupARemoved", "./e2e"))
	pkg := "go" + pyHash(`[["gate/e2e"], {}]`)
	wantRec := []string{pkg + ":" + pyHash(`"TestFloor"`), pkg + ":" + pyHash(`"TestSetupARemoved"`)}
	if !(wantRec[0] < wantRec[1]) {
		wantRec[0], wantRec[1] = wantRec[1], wantRec[0]
	}
	if !reflect.DeepEqual(union.Recovered, wantRec) {
		t.Fatalf("recovered %v want %v", union.Recovered, wantRec)
	}
	found := false
	for _, r := range union.Recovered {
		found = found || r == fail.Scope
	}
	if !found {
		t.Fatalf("failed scope %q not in recovered %v", fail.Scope, union.Recovered)
	}
	// a plain single run name is not an alternation
	if r := ComputeFamily(famCall("go test ./e2e -run TestFloor", "ok\tgate/e2e\t1s\n", true, 0, "./e2e", "-run", "TestFloor")); r.Recovered != nil {
		t.Fatalf("single name recovered %v", r.Recovered)
	}
	// a failing union recovers nothing
	if r := ComputeFamily(famCall("go test -run 'A|B' ./e2e", "FAIL\tgate/e2e\t1s\n", false, 1, "-run", "A|B", "./e2e")); r.Recovered != nil {
		t.Fatalf("failing union recovered %v", r.Recovered)
	}
}

func TestPipedChainSharesFamilyWithPlainRun(t *testing.T) {
	failCmd := "cd /repo; go test -count=1 ./selfcheck 2>&1 | tail -2"
	failed := ComputeFamily(famCall(failCmd, "FAIL\tselfcheck\t0.01s\nFAIL\n", false, 0, "-count=1", "./selfcheck", "2>", "&", "1", "|", "tail", "-2"))
	passed := ComputeFamily(famCall(failCmd+"; go run ./selfcheck", "PASS\nok\tselfcheck\t0.02s\n", true, 0, "-count=1", "./selfcheck", "2>"))
	// "; go run" is not a go test match, so the single go test run is shared
	if failed.Scope == "" || !CoversRecovery(passed.Scope, failed.Scope) {
		t.Fatalf("failed %q passed %q", failed.Scope, passed.Scope)
	}
	// elapsed time must not change the family
	again := ComputeFamily(famCall(failCmd, "FAIL\tselfcheck\t0.03s\nFAIL\n", false, 0, "-count=1", "./selfcheck", "2>"))
	if again.Scope != failed.Scope {
		t.Fatalf("elapsed changed family: %q vs %q", again.Scope, failed.Scope)
	}
}

func TestNonGoAndGuardedCallsHaveNoPassingFamily(t *testing.T) {
	sum := "FAIL\tsuite-a\t0.01s\nFAIL\tsuite-a\t0.01s\n"
	for _, cmd := range []string{"./scripts/suite-a.sh | tail -2", "make suite-b | tail -2", "python3 -I run_suite.py c | tail -2"} {
		if r := ComputeFamily(famCall(cmd, sum, true, 0)); r.Scope != "" {
			t.Errorf("%q passed family %q", cmd, r.Scope)
		}
	}
	if r := ComputeFamily(famCall("echo unrelated", "hello\n", true, 0)); r.Scope == "" {
		t.Error("explicit plain success has its own cmd family")
	} else if r.Scope != "cmd"+pyHash(`"echo unrelated"`) {
		t.Errorf("cmd family %q", r.Scope)
	}
	if r := ComputeFamily(famCall("echo unrelated", "hello\n", false, 1)); r.Scope != "cmd"+pyHash(`"echo unrelated"`) {
		t.Errorf("failed cmd family %q", r.Scope)
	}
	for name, c := range map[string]FamilyCall{
		"read only":     famCall("grep -r x .", "x\n", false, 1),
		"empty":         famCall("   ", "", false, 1),
		"pass+FAIL":     famCall("go test ./p", "ok\tp\t1s\nFAIL\n", true, 0, "./p"),
		"pass+exit1":    famCall("go test ./p", "ok\tp\t1s\n", true, 1, "./p"),
		"no tests":      famCall("go test ./p", "ok\tp\t1s [no tests to run]\n", true, 0, "./p"),
		"list":          famCall("go test -list . ./p", "ok\tp\t1s\n", true, 0, "-list", ".", "./p"),
		"unknown, bare": {Command: "go test ./p", Words: []string{"./p"}, Passed: true},
	} {
		if r := ComputeFamily(c); r.Scope != "" {
			t.Errorf("%s: got %q", name, r.Scope)
		}
	}
	isErr := true
	if r := ComputeFamily(FamilyCall{Command: "go test ./p", Words: []string{"./p"}, Output: "ok\tp\t1s\n", Passed: true, IsError: &isErr}); r.Scope != "" {
		t.Errorf("is_error pass got %q", r.Scope)
	}
}

func TestTokenizeFailureAndDanglingFlag(t *testing.T) {
	cmd := "go test ./p -run"
	if r := ComputeFamily(famCall(cmd, "x", true, 0, "./p", "-run")); r.Scope != "" {
		t.Errorf("passed dangling %q", r.Scope)
	}
	want := "cmd" + pyHash(`"`+cmd+`"`)
	if r := ComputeFamily(famCall(cmd, "FAIL\tp\t1s\n", false, 1, "./p", "-run")); r.Scope != want {
		t.Errorf("failed dangling %q want %q", r.Scope, want)
	}
	bad := famCall(cmd, "FAIL\tp\t1s\n", false, 1)
	bad.WordsErr = true
	if r := ComputeFamily(bad); r.Scope != want {
		t.Errorf("tokenize error %q want %q", r.Scope, want)
	}
	if strings.Contains(want, ":") {
		t.Error("cmd family has no selection")
	}
}

func TestLegionReadToolsAreReadOnlyLikeLgTools(t *testing.T) {
	for _, cmd := range []string{"lg-ctx", "legion ctx", "legion hunks --staged", "legion risk", "legion files retry", "legion stats --since 7d", "legion hotspots"} {
		if !loopFamReadOnly.MatchString(cmd) {
			t.Errorf("%q reads and is read-only", cmd)
		}
	}
	for _, cmd := range []string{"legion task new x", "legion guard approve k", "legion update", "legion install git"} {
		if loopFamReadOnly.MatchString(cmd) {
			t.Errorf("%q is not a read tool", cmd)
		}
	}
}
