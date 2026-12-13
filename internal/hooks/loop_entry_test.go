package hooks

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"testing"
)

// rawSHA is independent of the package's own hashing helpers; the expected
// preimages below are raw literals written from loop_guard.py semantics.
func rawSHA(s string, n int) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])[:n]
}

func entryCall(cmd, out string, code int) GoCallInput {
	c := code
	return GoCallInput{
		Call: Call{Name: "Bash", Kind: "shell", Input: []byte(`{"command":"` + cmd + `"}`), Output: out, ExitCode: &c},
	}
}

const entryFailOut = "--- FAIL: TestA (0.00s)\n    a_test.go:12: got 5 want 6\nFAIL\nFAIL\texample.com/p\t0.01s\n"

func TestGoErrorSignaturePreimages(t *testing.T) {
	got, ok := GoErrorSignature(entryFailOut, "")
	want := rawSHA("go-assert a_test.go: got # want #\ngo-fail TestA\ngo-package example.com/p", 12)
	if !ok || got != want {
		t.Fatalf("got %q,%v want %q", got, ok, want)
	}

	// Extra error line outside the Go summary is kept (normalized).
	got, ok = GoErrorSignature("panic: boom\n--- FAIL: TestA (0.00s)\nFAIL\nFAIL\texample.com/p\t0.01s\n", "")
	want = rawSHA("go-fail TestA\ngo-package example.com/p\npanic: boom", 12)
	if !ok || got != want {
		t.Fatalf("panic: got %q,%v want %q", got, ok, want)
	}

	// Package-only result with a scope adds the work marker.
	got, ok = GoErrorSignature("FAIL\texample.com/p [build failed]\n", "fp1")
	want = rawSHA("go-package example.com/p\nwork fp1", 12)
	if !ok || got != want {
		t.Fatalf("summary_only: got %q,%v want %q", got, ok, want)
	}
	noScope, _ := GoErrorSignature("FAIL\texample.com/p [build failed]\n", "")
	if noScope != rawSHA("go-package example.com/p", 12) {
		t.Fatalf("no scope: %q", noScope)
	}
}

func TestGoErrorSignatureRefusesNonGo(t *testing.T) {
	for _, out := range []string{"", "ok  \texample.com/p\t0.01s\n", "panic: boom\n", "error: x\n"} {
		if s, ok := GoErrorSignature(out, "fp"); ok {
			t.Fatalf("%q: signature %q", out, s)
		}
	}
}

func TestBuildGoFailureEntryHashes(t *testing.T) {
	in := entryCall("go test ./...", entryFailOut, 1)
	in.Argv = []string{"./..."}
	e, err := BuildGoFailureEntry(in, "fp1", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw := rawSHA("go-assert a_test.go: got # want #\ngo-fail TestA\ngo-package example.com/p", 12)
	scope := "go" + rawSHA(`[["example.com/p"], {}]`, 10)
	base := rawSHA(`["`+raw+`", "`+scope+`"]`, 10)
	if e.RawBase != raw || e.Family.Scope != scope || e.Base != base {
		t.Fatalf("raw=%q scope=%q base=%q", e.RawBase, e.Family.Scope, e.Base)
	}
	if e.ErrSig != base+"~f"+scope || e.SameBatch || e.Scope != "fp1" {
		t.Fatalf("entry %+v", e)
	}
	if e.ResultHash != rawSHA(`"`+"--- FAIL: TestA (0.00s)\\n    a_test.go:12: got 5 want 6\\nFAIL\\nFAIL\\texample.com/p\\t0.01s\\n"+`|fp1"`, 10) {
		t.Fatalf("result hash %q", e.ResultHash)
	}

	// Same base earlier in the batch is tagged, not dropped.
	e2, err := BuildGoFailureEntry(in, "fp1", []string{e.ErrSig})
	if err != nil || !e2.SameBatch || e2.ErrSig != e.ErrSig+"~same-batch" {
		t.Fatalf("same batch: %+v %v", e2, err)
	}
	b, f, sb := ParseErrSig(e2.ErrSig)
	if b != base || f != scope || !sb {
		t.Fatalf("parse %q %q %v", b, f, sb)
	}
}

func TestBuildGoFailureEntryScopes(t *testing.T) {
	in := entryCall("go test -run TestA ./p", entryFailOut, 1)
	in.Argv = []string{"-run", "TestA", "./p"}
	e, err := BuildGoFailureEntry(in, "fp", nil)
	if err != nil {
		t.Fatal(err)
	}
	pkg := "go" + rawSHA(`[["example.com/p"], {}]`, 10)
	if e.Family.Scope != pkg+":"+rawSHA(`"TestA"`, 10) {
		t.Fatalf("scope %q", e.Family.Scope)
	}
}

func TestBuildGoFailureEntryRefuses(t *testing.T) {
	cases := []struct {
		name string
		in   GoCallInput
		fp   string
		want error
	}{
		{"not go", entryCall("make test", entryFailOut, 1), "fp", ErrEntryNotGoTest},
		{"pass", entryCall("go test ./...", "ok  \texample.com/p\t0.01s\n", 0), "fp", ErrEntryNoFailure},
		{"no evidence", entryCall("go test ./...", "boom\n", 1), "fp", ErrEntryNoEvidence},
		{"refusal", entryCall("go test ./...", "\n[legion rule] no\n"+entryFailOut, 1), "fp", ErrEntryRefusal},
		{"argv unknown", entryCall("go test ./...", entryFailOut, 1), "fp", ErrEntryUnknown},
		{"empty", GoCallInput{}, "fp", ErrEntryNotGoTest},
	}
	for _, c := range cases {
		if c.name == "pass" {
			c.in.Argv = []string{"./..."}
		}
		if _, err := BuildGoFailureEntry(c.in, c.fp, nil); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", c.name, err, c.want)
		}
	}
}

func TestPackageFailureWithDiagnosticKeepsWorktreeScope(t *testing.T) {
	output := "error: build failed\nFAIL\texample.com/p\t[build failed]\n"
	for _, fp := range []string{"worktree-a", "worktree-b"} {
		got, ok := GoErrorSignature(output, fp)
		want := rawSHA("error: build failed\ngo-package example.com/p\nwork "+fp, 12)
		if !ok || got != want {
			t.Fatalf("scope %s: got %q, want %q", fp, got, want)
		}
	}
}

func TestGenericErrorSignatureAndExitFallback(t *testing.T) {
	if got := GenericErrorSignature("panic: boom\n", nil); got != rawSHA("panic: boom", 12) {
		t.Fatalf("generic signature = %q", got)
	}
	code := 7
	if got := GenericErrorSignature("unexpected output\n", &code); got != rawSHA("exit|7", 12) {
		t.Fatalf("exit signature = %q", got)
	}
}
