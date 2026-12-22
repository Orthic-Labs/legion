package hooks

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestASessionMovesToTheInstalledReleaseWhenItReloadsItsHooks(t *testing.T) {
	ctx := context.Background()
	db := loopGuardDB(t)
	root := t.TempDir()
	exe := pinSlot(t, root, "current", "1.0.3", "cccc", "assets-3", 1)
	pinSlot(t, root, "previous", "1.0.2", "bbbb", "assets-2", 1)
	env := Envelope{Session: "s", Host: HostClaude, Event: "prompt"}
	if err := liveEmit(ctx, db, env, "hook_identity", HookIdentity{RuntimeVersion: "1.0.2", RuntimeSHA256: "bbbb", AssetsSHA256: "assets-2"}); err != nil {
		t.Fatal(err)
	}
	now := ResolveHookIdentity(exe, filepath.Join(root, "current", "plugin"))

	for i, loaded := range []string{"", "1.0.2"} {
		env.LoadedRelease = loaded
		pin, ok := ResolveSessionPin(ctx, db, env, exe)
		if !ok || pin.Version != "1.0.2" {
			t.Fatalf("hooks loaded from %q keep the session on its release: %+v %v", loaded, pin, ok)
		}
		if told := strings.Contains(pin.Notice, "/reload-plugins"); told != (i == 0) {
			t.Fatalf("the waiting update is named once, prompt %d: %q", i, pin.Notice)
		}
		if text := sessionReloaded(ctx, db, env, now); text != "" {
			t.Fatalf("no reload happened: %q", text)
		}
	}

	env.LoadedRelease = "1.0.3"
	tool := env
	tool.Event = "pre_tool"
	if _, ok := ResolveSessionPin(ctx, db, tool, exe); ok {
		t.Fatal("a tool call after the reload runs the installed release")
	}
	if text := sessionReloaded(ctx, db, tool, now); text != "" {
		t.Fatalf("a tool call carries no rules: %q", text)
	}
	text := sessionReloaded(ctx, db, env, now)
	if !strings.Contains(text, "now runs Legion 1.0.3 (it started on 1.0.2)") || !strings.Contains(text, sessionRules[0]) {
		t.Fatalf("the first prompt after the reload carries the new rules: %q", text)
	}
	if text := sessionReloaded(ctx, db, env, now); text != "" {
		t.Fatalf("the rules are given once: %q", text)
	}
}

func TestOtherHostsAreNotToldToReload(t *testing.T) {
	db := loopGuardDB(t)
	env := Envelope{Session: "s", Host: HostCodex, Event: "prompt"}
	if text := updateWaitingNotice(context.Background(), db, env, SessionPin{Version: "1", Current: "2"}); text != "" {
		t.Fatal(text)
	}
}

func TestANoticeKeepsThePinnedAnswer(t *testing.T) {
	for in, want := range map[string]string{
		"": "note",
		`{"systemMessage":"own","hookSpecificOutput":{"additionalContext":"a < b"}}`: "own\nnote",
	} {
		var doc map[string]any
		if err := json.Unmarshal(withSystemMessage([]byte(in), "note"), &doc); err != nil || doc["systemMessage"] != want {
			t.Fatalf("%q: %v %v", in, doc, err)
		}
		if in != "" && doc["hookSpecificOutput"].(map[string]any)["additionalContext"] != "a < b" {
			t.Fatalf("the pinned answer was lost: %v", doc)
		}
	}
	for _, in := range []string{"plain text", "null", "[1]"} {
		if got := string(withSystemMessage([]byte(in), "note")); got != in {
			t.Fatalf("%q became %q", in, got)
		}
	}
}
