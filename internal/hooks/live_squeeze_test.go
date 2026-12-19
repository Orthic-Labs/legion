package hooks

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLiveSqueezePostReplacesAndKeepsPrivateLog(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	command, output := "printf", strings.Repeat("normal line\n", 2000)
	got, err := liveSqueezePost(context.Background(), nil, Envelope{ProjectRoot: root, Tool: &Tool{Kind: "shell", Command: &command, Output: &output}})
	if err != nil || got.ReplaceOutput == nil {
		t.Fatalf("result=%#v err=%v", got, err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".legion", "logs"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("logs=%v err=%v", entries, err)
	}
	data, err := os.ReadFile(filepath.Join(root, ".legion", "logs", entries[0].Name()))
	if err != nil || string(data) != output {
		t.Fatalf("original log mismatch: %v", err)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("mode=%o", info.Mode().Perm())
	}
}

func TestLiveSqueezePostDoesNotLogExemptOrUnvalidated(t *testing.T) {
	output := strings.Repeat("x\n", 4000)
	for _, tc := range []struct{ root, cmd string }{{t.TempDir(), "cat file"}, {t.TempDir(), "printf"}} {
		got, err := liveSqueezePost(context.Background(), nil, Envelope{ProjectRoot: tc.root, Tool: &Tool{Kind: "shell", Command: &tc.cmd, Output: &output}})
		if tc.cmd == "cat file" && (err != nil || got.ReplaceOutput != nil) {
			t.Fatalf("exempt result=%#v err=%v", got, err)
		}
		// Not a git repository and no user folder to keep the full output in:
		// the output is left whole. That is a normal case, not an error.
		if tc.cmd == "printf" && (err != nil || got.ReplaceOutput != nil) {
			t.Fatalf("unvalidated result=%#v err=%v", got, err)
		}
		if _, statErr := os.Stat(filepath.Join(tc.root, ".legion")); !os.IsNotExist(statErr) {
			t.Fatalf("a non-git root must not get a .legion folder: %v", statErr)
		}
	}
}

func TestLiveSqueezeTextRetainsFailureSignal(t *testing.T) {
	out, _, ok := liveSqueezeText(strings.Repeat("ok\n", 1000)+"fatal: broken\n"+strings.Repeat("ok\n", 1000), 6000, 25, 60)
	if !ok || !strings.Contains(out, "fatal: broken") {
		t.Fatalf("output omitted signal: %q", out)
	}
}

func TestLiveSqueezeLeavesTheOutputOfLegionToolsAlone(t *testing.T) {
	for _, cmd := range []string{"lg-ctx", "legion ctx", "legion hunks --worktree", "legion task show", "legion verify --status"} {
		if !liveSqueezeExemptCommand(cmd) {
			t.Errorf("%q prints a digest already and is not squeezed", cmd)
		}
	}
	for _, cmd := range []string{"legion update --check", "legion audit .", "legion", "legionella ctx", "go test ./..."} {
		if liveSqueezeExemptCommand(cmd) {
			t.Errorf("%q is not a tool and is squeezed like any command", cmd)
		}
	}
}
