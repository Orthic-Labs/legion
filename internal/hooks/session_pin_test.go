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

func pinProgramSlot(t *testing.T, root, slot, version, digest, assets, program string) string {
	t.Helper()
	dir := filepath.Join(root, slot)
	raw, _ := json.Marshal(map[string]any{"releaseVersion": version, "stateSchemaVersion": 1, "runtime": map[string]any{"sha256": digest}, "declarativeAssetsSha256": assets})
	for path, body := range map[string][]byte{
		filepath.Join(dir, "share", "legion", "release.json"): raw,
		filepath.Join(dir, "bin", program):                    []byte("program"),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "bin", program)
}

func TestSessionPinRunsTheHookSubcommandOfAOneProgramReleaseAndTheHookProgramOfAnEarlierOne(t *testing.T) {
	ctx := context.Background()
	db := loopGuardDB(t)
	root := t.TempDir()
	exe := pinProgramSlot(t, root, "current", "1.0.10", "cccc", "assets-10", "legion")
	one := pinProgramSlot(t, root, "previous", "1.0.9.1", "bbbb", "assets-9", "legion")
	earlier := pinProgramSlot(t, root, "older", "1.0.8", "aaaa", "assets-8", "lg-hook")
	for session, digest := range map[string][2]string{"on-previous": {"bbbb", "assets-9"}, "on-older": {"aaaa", "assets-8"}} {
		if err := liveEmit(ctx, db, Envelope{Session: session, Host: "claude"}, "hook_identity", HookIdentity{RuntimeVersion: "x", RuntimeSHA256: digest[0], AssetsSHA256: digest[1]}); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func(session string) Envelope { return Envelope{Session: session, Host: "claude", Event: "prompt"} }
	pin, ok := ResolveSessionPin(ctx, db, prompt("on-previous"), exe)
	if !ok || pin.Program != one || len(pin.Lead) != 1 || pin.Lead[0] != "hook" {
		t.Fatalf("a release that is one program runs through its hook subcommand: %+v %v", pin, ok)
	}
	pin, ok = ResolveSessionPin(ctx, db, prompt("on-older"), exe)
	if !ok || pin.Program != earlier || len(pin.Lead) != 0 {
		t.Fatalf("a release with a hook program of its own runs that program as it did: %+v %v", pin, ok)
	}
}
