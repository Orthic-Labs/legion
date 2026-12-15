package hooks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func pinSlot(t *testing.T, root, slot, version, digest, assets string, schema int) string {
	t.Helper()
	dir := filepath.Join(root, slot)
	raw, _ := json.Marshal(map[string]any{"releaseVersion": version, "stateSchemaVersion": schema, "runtime": map[string]any{"sha256": digest}, "declarativeAssetsSha256": assets})
	for path, body := range map[string][]byte{
		filepath.Join(dir, "share", "legion", "release.json"): raw,
		filepath.Join(dir, "bin", "lg-hook"):                  []byte("program"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "bin", "lg-hook")
}

func TestResolveSessionPin(t *testing.T) {
	ctx := context.Background()
	db := loopGuardDB(t)
	root := t.TempDir()
	exe := pinSlot(t, root, "current", "1.0.3", "cccc", "assets-3", 1)
	pinSlot(t, root, "previous", "1.0.2", "cccc", "assets-2", 1)
	older := pinSlot(t, root, "older", "1.0.1", "aaaa", "assets-1", 1)
	started := func(session, digest, assets string) {
		t.Helper()
		if err := liveEmit(ctx, db, Envelope{Session: session, Host: "claude"}, "hook_identity", HookIdentity{RuntimeVersion: "x", RuntimeSHA256: digest, AssetsSHA256: assets}); err != nil {
			t.Fatal(err)
		}
	}
	started("on-older", "aaaa", "assets-1")
	started("on-previous", "cccc", "assets-2")
	started("on-current", "cccc", "assets-3")
	started("on-unknown", "dddd", "assets-1")
	started("no-digest", "", "")

	prompt := func(session string) Envelope { return Envelope{Session: session, Host: "claude", Event: "prompt"} }
	if pin, ok := ResolveSessionPin(ctx, db, prompt("on-older"), exe); !ok || pin.Slot != "older" || pin.Program != older || pin.Version != "1.0.1" || pin.Current != "1.0.3" || pin.PluginRoot != filepath.Join(root, "older", "plugin") {
		t.Fatalf("a session two releases back: %+v %v", pin, ok)
	}
	if pin, ok := ResolveSessionPin(ctx, db, prompt("on-previous"), exe); !ok || pin.Slot != "previous" {
		t.Fatalf("a session one release back: %+v %v", pin, ok)
	}
	for _, session := range []string{"on-current", "on-unknown", "no-digest", "never-started", "default", ""} {
		if pin, ok := ResolveSessionPin(ctx, db, prompt(session), exe); ok {
			t.Fatalf("session %q must run the current release, got %+v", session, pin)
		}
	}
	if _, ok := ResolveSessionPin(ctx, db, Envelope{Session: "on-older", Event: "session_start", Source: "startup"}, exe); ok {
		t.Fatal("a session start is answered by the current release")
	}
	if _, ok := ResolveSessionPin(ctx, db, Envelope{Session: "on-older", Event: "session_start", Source: "resume"}, exe); !ok {
		t.Fatal("a resumed session stays on its release")
	}
	if _, ok := ResolveSessionPin(ctx, db, prompt("on-older"), filepath.Join(root, "checkout", "dist", "lg-hook")); ok {
		t.Fatal("a program outside current/bin never hands a session on")
	}
	if _, ok := ResolveSessionPin(ctx, nil, prompt("on-older"), exe); ok {
		t.Fatal("no database, no pin")
	}
	var rows int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE kind='hook_pinned'").Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("one hook_pinned row per pinned session, got %d (%v)", rows, err)
	}
	if err := os.Remove(older); err != nil {
		t.Fatal(err)
	}
	if _, ok := ResolveSessionPin(ctx, db, prompt("on-older"), exe); ok {
		t.Fatal("a release whose program is gone is not started")
	}
}
