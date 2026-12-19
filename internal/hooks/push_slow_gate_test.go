package hooks

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
)

// A gate that never answers ends, through the real host entry, as a rendered
// "not checked" inside the host's limit: never a hook the host had to kill.
func TestASlowGateEndsAsAVisibleNotCheckedThroughTheHostEntry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in gate is a shell script")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := hgTestRepo(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gate"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	input := `{"session_id":"s-slow","cwd":` + jsonString(repo) + `,"tool_name":"Bash","tool_input":{"command":"git push origin HEAD"}}`
	var out, diag bytes.Buffer
	start := time.Now()
	// As the CLI (hookcli) calls it: live handlers, the repo and its common dir.
	code := RunHost(context.Background(), []string{HostClaude, "pre_tool"}, strings.NewReader(input), &out, &diag, LiveDependencies(), &sqlite.Driver{}, home, repo, filepath.Join(repo, ".git"))
	took := time.Since(start)
	if code != 0 {
		t.Fatalf("code=%d diag=%s", code, diag.String())
	}
	if took >= 8*time.Second {
		t.Fatalf("the hook ran past the host's 8 s limit: %s", took)
	}
	if strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), "not checked") {
		t.Fatalf("a slow gate is a visible not-checked, never a refusal or silence (%s): %s %s", took, out.String(), diag.String())
	}
}

func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}
