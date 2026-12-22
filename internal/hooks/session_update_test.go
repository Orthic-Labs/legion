package hooks

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnOpenSessionMovesToTheInstalledReleaseAtItsNextPrompt(t *testing.T) {
	for _, host := range []string{HostClaude, HostCodex, HostAgy, HostMuse, HostCodeRight} {
		t.Run(host, func(t *testing.T) {
			ctx := context.Background()
			db := loopGuardDB(t)
			root := t.TempDir()
			exe := pinSlot(t, root, "current", "1.0.3", "cccc", "assets-3", 1)
			pinSlot(t, root, "previous", "1.0.2", "bbbb", "assets-2", 1)
			at := func(event string) Envelope { return Envelope{Session: "s", Host: host, Event: event} }
			if err := liveEmit(ctx, db, at("session_start"), "hook_identity", HookIdentity{RuntimeVersion: "1.0.2", RuntimeSHA256: "bbbb", AssetsSHA256: "assets-2"}); err != nil {
				t.Fatal(err)
			}
			now := ResolveHookIdentity(exe, filepath.Join(root, "current", "plugin"))

			if pin, ok := ResolveSessionPin(ctx, db, at("pre_tool"), exe); !ok || pin.Version != "1.0.2" {
				t.Fatalf("the turn that began before the update keeps its release: %+v %v", pin, ok)
			}
			if text := sessionUpdated(ctx, db, at("pre_tool"), now); text != "" {
				t.Fatalf("a tool call carries no rules: %q", text)
			}
			if _, ok := ResolveSessionPin(ctx, db, at("prompt"), exe); ok {
				t.Fatal("the next prompt is answered by the installed release")
			}
			text := sessionUpdated(ctx, db, at("prompt"), now)
			if !strings.Contains(text, "updated from 1.0.2 to 1.0.3") || !strings.Contains(text, sessionRules[0]) {
				t.Fatalf("the next prompt carries the new rules: %q", text)
			}
			if out, err := Render(host, "prompt", HookResult{Context: text}); err != nil || !strings.Contains(out, "updated from 1.0.2 to 1.0.3") {
				t.Fatalf("the harness is given the rules: %q %v", out, err)
			}
			if _, ok := ResolveSessionPin(ctx, db, at("pre_tool"), exe); ok {
				t.Fatal("after that prompt every event runs the installed release")
			}
			if text := sessionUpdated(ctx, db, at("prompt"), now); text != "" {
				t.Fatalf("the rules are given once: %q", text)
			}
		})
	}
}
