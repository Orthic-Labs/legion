package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
)

func TestRunHostRejectsMissingDriver(t *testing.T) {
	var stderr bytes.Buffer
	if code := RunHost(context.Background(), []string{HostCodex, "pre_tool"}, strings.NewReader(`{}`), nil, &stderr, DispatchDependencies{}, nil, "", "", ""); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "missing SQLite driver") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunHostArgumentOrder(t *testing.T) {
	var stderr bytes.Buffer
	if code := RunHost(context.Background(), []string{HostCodex}, strings.NewReader("{"), nil, &stderr, DispatchDependencies{}, nil, "", "", ""); code != 0 {
		t.Fatalf("usage exit code = %d", code)
	}
	if !strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestRunHostRejectsInvalidRequestsBeforeStoreAccess(t *testing.T) {
	for _, tc := range []struct{ host, input, reason string }{{"unknown", "{}", "unknown host"}, {HostCodex, "[1]", "invalid request"}, {HostCodex, "{", "invalid request"}, {HostCodex, "", "missing SQLite driver"}} {
		var out, diag bytes.Buffer
		if code := RunHost(context.Background(), []string{tc.host, "pre_tool"}, strings.NewReader(tc.input), &out, &diag, DispatchDependencies{}, nil, "", "", ""); code != 1 || out.Len() != 0 || !strings.Contains(diag.String(), tc.reason) {
			t.Fatalf("code=%d diag=%s", code, diag.String())
		}
	}
}

func TestHostPreservesDenialOnDiagnostic(t *testing.T) {
	var out, diag bytes.Buffer
	failure := errors.New("private payload")
	resp := DispatchResponse{Envelope: Envelope{KnownHost: true}, Output: "denied"}
	if code := emitHostResponse(&out, &diag, resp, failure); code != 0 || out.String() != "denied" || strings.Contains(diag.String(), "private payload") {
		t.Fatal("lost denial or disclosed diagnostic")
	}
	if emitHostResponse(&out, &diag, DispatchResponse{}, failure) == 0 || emitHostResponse(nil, &diag, resp, nil) == 0 {
		t.Fatal("lost decision reported as success")
	}
}

func TestRunHostAnswersACancelledHook(t *testing.T) {
	for input, want := range map[string]string{
		`{"tool_name":"Bash","tool_input":{"command":"pwd"}}`:                   "",
		`{"tool_name":"Write","tool_input":{"file_path":"a.go","content":"x"}}`: "",
		`{"tool_name":"Write","tool_input":{"file_path":".env","content":"x"}}`: `"permissionDecision":"deny"`,
	} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var out, diag bytes.Buffer
		// A payload already in memory is read although the hook was cut off: an edit
		// to a protected file is refused, and nothing else is.
		if code := RunHost(ctx, []string{HostClaude, "pre_tool"}, strings.NewReader(input), &out, &diag, DispatchDependencies{}, &sqlite.Driver{}, t.TempDir(), t.TempDir(), ""); code != 0 {
			t.Fatalf("code=%d diag=%s", code, diag.String())
		}
		if !strings.Contains(out.String(), "hook canceled") || !strings.Contains(out.String(), want) || want == "" && strings.Contains(out.String(), "deny") {
			t.Fatalf("%s: output=%q", input, out.String())
		}
		if got := canceledHostResponse(HostClaude, "pre_tool", []byte(input), ctx.Err(), t.TempDir(), t.TempDir()); !strings.Contains(got.Output, want) || want == "" && strings.Contains(got.Output, "deny") {
			t.Fatalf("%s: output=%q", input, got.Output)
		}
	}
}

func TestRunHostCancellationUnblocksReader(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	var out, diag bytes.Buffer
	started := time.Now()
	reader, writer := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	code := RunHost(ctx, []string{HostCodex, "pre_tool"}, reader, &out, &diag, DispatchDependencies{}, &sqlite.Driver{}, t.TempDir(), t.TempDir(), "")
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("blocked reader was not canceled: %s", elapsed)
	}
	if code != 0 || !strings.Contains(out.String(), "hook timed out") {
		t.Fatalf("code=%d output=%q diag=%q", code, out.String(), diag.String())
	}
}

// A hook that is cut off keeps the protected-edit policy: an ordinary edit goes
// on and says it was not checked, a protected one is refused, and a request
// that was never read is not reported as checked.
func TestATimedOutHookKeepsTheProtectedEditPolicy(t *testing.T) {
	proj := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		full := filepath.Join(proj, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/HEAD", "ref: refs/heads/main\n")
	write("frozen-paths.json", `{"frozen":[{"path":"gen/*","why":"it is generated"}]}`)
	write("sub/a.go", "package sub\n")
	edit := func(tool, path string) string {
		raw, err := json.Marshal(map[string]any{"tool_name": tool, "tool_input": map[string]any{"file_path": path, "content": "x", "old_string": "a", "new_string": "b"}})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	patch, _ := json.Marshal(map[string]any{"tool_name": "apply_patch", "tool_input": map[string]any{"command": "*** Begin Patch\n*** Update File: a.go\n@@\n-a\n+b\n*** Update File: gen/x.go\n@@\n-a\n+b\n*** End Patch"}})
	move, _ := json.Marshal(map[string]any{"tool_name": "apply_patch", "tool_input": map[string]any{"command": "*** Begin Patch\n*** Update File: a.go\n*** Move to: .legion/config.json\n@@\n-a\n+b\n*** End Patch"}})
	for _, tc := range []struct{ name, input, decision, says string }{
		{"an ordinary write", edit("Write", "a.go"), "allow", "did not run"},
		{"an ordinary edit", edit("Edit", filepath.Join(proj, "docs", "x.md")), "allow", "did not run"},
		{"a secret", edit("Write", ".env"), "deny", "protected file"},
		{"Legion's policy", edit("Edit", ".legion/config.json"), "deny", "protected file"},
		{"a frozen-path record", edit("Edit", "frozen-authorisations.json"), "deny", "protected file"},
		{"a frozen path", edit("Edit", "gen/a.go"), "deny", "protected file"},
		{"a patch that touches a frozen path", string(patch), "deny", "protected file"},
		{"a patch that moves a file onto Legion's policy", string(move), "deny", "protected file"},
		{"git's own files", edit("Write", ".git/config"), "deny", "protected file"},
		{"an edit without a path", `{"tool_name":"Write","tool_input":{"content":"x"}}`, "deny", "hook timed out"},
		{"a request that was not read", "", "allow", "nothing was checked"},
	} {
		// The project is the folder the host reported when git never answered.
		for _, project := range []string{proj, filepath.Join(proj, "sub")} {
			if project != proj && !strings.Contains(tc.input, proj) {
				continue
			}
			got := canceledHostResponse(HostClaude, "pre_tool", []byte(tc.input), context.DeadlineExceeded, t.TempDir(), project)
			text := got.Result.Reason + got.Result.Context
			if got.Result.Decision != tc.decision || got.Result.Code != "hook_timeout" || !strings.Contains(text, tc.says) || !strings.Contains(got.Output, tc.says) {
				t.Errorf("%s: %+v %s", tc.name, got.Result, got.Output)
			}
		}
	}
	got := canceledHostResponse(HostClaude, "pre_tool", []byte(edit("Edit", filepath.Join(proj, "gen", "a.go"))), context.DeadlineExceeded, t.TempDir(), filepath.Join(proj, "sub"))
	if got.Result.Decision != "deny" {
		t.Errorf("a frozen path named from a subfolder: %+v", got.Result)
	}
}

// The same holds when the guard itself runs out of the hook's own time.
func TestAGuardThatRunsOutOfTimeKeepsTheProtectedEditPolicy(t *testing.T) {
	proj := t.TempDir()
	stuck := func(ctx context.Context, _ string, _ Envelope) (HookResult, error) {
		<-ctx.Done()
		return HookResult{}, ctx.Err()
	}
	for path, want := range map[string]string{"a.go": "allow", ".legion/state/a.json": "deny"} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		env := Envelope{Host: HostClaude, KnownHost: true, Hook: "pre_tool", Event: "pre_tool", ProjectRoot: proj, Cwd: proj, Tool: &Tool{Name: "Write", Kind: "write", Input: map[string]json.RawMessage{"file_path": json.RawMessage(`"` + path + `"`)}}}
		classify := func() (OperationClass, error) {
			return ClassifyOperation(env, proj, liveEditPolicy(proj, DefaultHookConfig()))
		}
		got, err := runPreTool(ctx, env, "", classify, stuck)
		cancel()
		if err == nil || got.Decision != want || want == "allow" && !strings.Contains(got.Context, "did not run") {
			t.Errorf("%s: %+v, %v", path, got, err)
		}
	}
}

// An allowed edit whose checks did not run says so on each host that shows
// anything with an allow; for the others the line goes to the hook's log.
func TestATimedOutHookSaysSoOnEachHost(t *testing.T) {
	for _, tc := range []struct{ host, input string }{
		{HostClaude, `{"tool_name":"Write","tool_input":{"file_path":"a.go","content":"x"}}`},
		{HostAgy, `{"toolCall":{"name":"write_to_file","args":{"TargetFile":"a.go"}}}`},
		{HostGrok, `{"tool_name":"Write","tool_input":{"file_path":"a.go","content":"x"}}`},
	} {
		got := canceledHostResponse(tc.host, "pre_tool", []byte(tc.input), context.DeadlineExceeded, t.TempDir(), t.TempDir())
		var out, diag bytes.Buffer
		if code := emitHostResponse(&out, &diag, got, nil); code != 0 || got.Result.Decision != "allow" {
			t.Errorf("%s: exit %d %+v", tc.host, code, got.Result)
		}
		if tc.host != HostGrok && !strings.Contains(out.String(), "did not run") || !strings.Contains(diag.String(), "did not run") {
			t.Errorf("%s: output %q, log %q", tc.host, out.String(), diag.String())
		}
	}
}

// The same when the guard spent its own time and the program did not.
func TestAGuardThatDidNotRunSaysSoOnEachHost(t *testing.T) {
	for _, host := range []string{HostClaude, HostAgy, HostGrok} {
		result := MergeResults([]HookResult{{Context: "another module"}, preToolFallback(OpEdit)})
		output, err := Render(host, "pre_tool", result)
		if err != nil {
			t.Fatal(err)
		}
		var out, diag bytes.Buffer
		emitHostResponse(&out, &diag, DispatchResponse{Result: result, Output: output}, nil)
		if host != HostGrok && !strings.Contains(out.String(), "did not run") || !strings.Contains(diag.String(), "did not run") {
			t.Errorf("%s: output %q, log %q", host, out.String(), diag.String())
		}
	}
}
