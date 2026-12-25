package hooks

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

const PinnedEnv = "LEGION_HOOK_PINNED"

const pinnedMargin = 250 * time.Millisecond

type SessionPin struct {
	Program string `json:"program"`
	// Lead is what stands between the program and the hook's own arguments:
	// "hook" for a release that is one program, nothing for one that has the
	// hook program lg-hook of its own.
	Lead       []string `json:"-"`
	PluginRoot string   `json:"plugin_root"`
	Slot       string   `json:"slot"`
	Version    string   `json:"version"`
	SHA256     string   `json:"runtime_sha256"`
	Assets     string   `json:"assets_sha256"`
	Current    string   `json:"current_version"`
}

type SessionPinner func(ctx context.Context, db *sql.DB, env Envelope) (SessionPin, bool)

type slotRelease struct {
	ReleaseVersion     string `json:"releaseVersion"`
	StateSchemaVersion int64  `json:"stateSchemaVersion"`
	Runtime            struct {
		SHA256 string `json:"sha256"`
	} `json:"runtime"`
	Assets string `json:"declarativeAssetsSha256"`
}

func (r slotRelease) same(digest, assets string) bool {
	return r.Runtime.SHA256 == digest && r.Assets == assets
}

func readSlotRelease(slot string) slotRelease {
	var release slotRelease
	raw, err := os.ReadFile(filepath.Join(slot, "share", "legion", "release.json"))
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &release) != nil {
		return slotRelease{}
	}
	return release
}

func sessionPinCandidates(exe string) (slotRelease, []SessionPin) {
	if exe == "" {
		return slotRelease{}, nil
	}
	bin := filepath.Dir(exe)
	current := filepath.Dir(bin)
	if filepath.Base(bin) != "bin" || filepath.Base(current) != "current" {
		return slotRelease{}, nil
	}
	self := readSlotRelease(current)
	if self.ReleaseVersion == "" || self.Runtime.SHA256 == "" {
		return slotRelease{}, nil
	}
	var pins []SessionPin
	for _, slot := range []string{"previous", "older"} {
		dir := filepath.Join(filepath.Dir(current), slot)
		release := readSlotRelease(dir)
		if release.ReleaseVersion == "" || release.Runtime.SHA256 == "" || release.same(self.Runtime.SHA256, self.Assets) || release.StateSchemaVersion != self.StateSchemaVersion {
			continue
		}
		program, lead, found := sessionPinProgram(dir, exe, release.ReleaseVersion)
		if !found {
			continue
		}
		pins = append(pins, SessionPin{Program: program, Lead: lead, PluginRoot: filepath.Join(dir, "plugin"), Slot: slot, Version: release.ReleaseVersion, SHA256: release.Runtime.SHA256, Assets: release.Assets, Current: self.ReleaseVersion})
	}
	return self, pins
}

// sessionPinProgram finds the program of the release in dir that answers for the
// hook. From 1.0.10 a release is one program, legion, and the hook is its hook
// subcommand; an earlier release has the hook program lg-hook beside it, and a
// session that started on one keeps running it. The release version decides, as
// it does in the launcher (core/hooks/legion-hook): 1.0.10 and later is legion hook,
// so an lg-hook left in a newer release is not run; 1.0.0 to 1.0.9 is lg-hook,
// and when that program is gone the release is not started rather than handed to
// a legion that has no hook subcommand; 0.x and a version that cannot be read are
// told apart by the file.
func sessionPinProgram(dir, exe, version string) (string, []string, bool) {
	bin := filepath.Join(dir, "bin")
	layout := releaseLayoutOf(version)
	if layout != layoutOneProgram {
		for _, name := range []string{"lg-hook", "lg-hook.exe"} {
			program := filepath.Join(bin, name)
			if info, err := os.Stat(program); err == nil && info.Mode().IsRegular() {
				return program, nil, true
			}
		}
		if layout == layoutEarlier {
			return "", nil, false
		}
	}
	program := filepath.Join(bin, filepath.Base(exe))
	if info, err := os.Stat(program); err == nil && info.Mode().IsRegular() {
		return program, []string{"hook"}, true
	}
	return "", nil, false
}

const (
	layoutUnknown    = iota // 0.x or a version that cannot be read: the file decides
	layoutEarlier           // 1.0.0 to 1.0.9: separate lg-* programs
	layoutOneProgram        // 1.0.10 and later: legion alone
)

// releaseLayoutOf reads a release version (an optional leading v, a pre-release
// or build suffix) and says which layout the release has.
func releaseLayoutOf(version string) int {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if i := strings.IndexAny(version, "-+"); i >= 0 {
		version = version[:i]
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return layoutUnknown
	}
	var n [3]int
	for i, p := range parts {
		if p == "" || len(p) > 9 || strings.Trim(p, "0123456789") != "" {
			return layoutUnknown
		}
		for _, c := range p {
			n[i] = n[i]*10 + int(c-'0')
		}
	}
	switch {
	case n[0] > 1 || (n[0] == 1 && (n[1] > 0 || n[2] >= 10)):
		return layoutOneProgram
	case n[0] == 1:
		return layoutEarlier
	}
	return layoutUnknown
}

func ResolveSessionPin(ctx context.Context, db *sql.DB, env Envelope, exe string) (SessionPin, bool) {
	if db == nil || env.Session == "" || env.Session == "default" {
		return SessionPin{}, false
	}
	// A session start and a prompt carry this release's rules to the session, so
	// from there on this release decides. Only the rest of a turn that began
	// under older rules is answered by the release that gave them.
	if env.Event == "session_start" || env.Event == "prompt" {
		return SessionPin{}, false
	}
	self, pins := sessionPinCandidates(exe)
	if len(pins) == 0 {
		return SessionPin{}, false
	}
	var raw string
	err := db.QueryRowContext(ctx, "SELECT data_json FROM events WHERE kind='hook_identity' AND session=? ORDER BY ts DESC, id DESC LIMIT 1", env.Session).Scan(&raw)
	if err != nil {
		return SessionPin{}, false
	}
	var started HookIdentity
	if json.Unmarshal([]byte(raw), &started) != nil || started.RuntimeSHA256 == "" || self.same(started.RuntimeSHA256, started.AssetsSHA256) {
		return SessionPin{}, false
	}
	for _, pin := range pins {
		if pin.SHA256 != started.RuntimeSHA256 || pin.Assets != started.AssetsSHA256 {
			continue
		}
		var seen int
		if db.QueryRowContext(ctx, "SELECT 1 FROM events WHERE kind='hook_pinned' AND session=? LIMIT 1", env.Session).Scan(&seen) != nil {
			_ = liveEmit(ctx, db, env, "hook_pinned", pin)
		}
		return pin, true
	}
	return SessionPin{}, false
}

func LiveSessionPin(ctx context.Context, db *sql.DB, env Envelope) (SessionPin, bool) {
	if os.Getenv(PinnedEnv) != "" {
		return SessionPin{}, false
	}
	exe, err := os.Executable()
	if err != nil {
		return SessionPin{}, false
	}
	if real, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = real
	}
	return ResolveSessionPin(ctx, db, env, exe)
}

func runPinnedProgram(ctx context.Context, pin SessionPin, host, hook string, raw []byte, stdout, stderr io.Writer, home, project, commonDir string) (int, bool) {
	args := []string{"--home", home, "--project", project}
	if ctx == nil {
		ctx = context.Background()
	}
	if deadline, ok := ctx.Deadline(); ok {
		left := time.Until(deadline) - pinnedMargin
		if left <= 0 {
			return 0, false
		}
		args = append([]string{"--timeout", left.String()}, args...)
	}
	if commonDir != "" {
		args = append(args, "--common-dir", commonDir)
	}
	args = append(args, host, hook)
	cmd := exec.CommandContext(ctx, pin.Program, append(append([]string{}, pin.Lead...), args...)...)
	cmd.Dir = project
	for _, item := range os.Environ() {
		if strings.HasPrefix(item, PluginRootEnv+"=") || strings.HasPrefix(item, PinnedEnv+"=") || strings.HasPrefix(item, telemetry.ParentEnv+"=") {
			continue
		}
		cmd.Env = append(cmd.Env, item)
	}
	cmd.Env = append(cmd.Env, PluginRootEnv+"="+pin.PluginRoot, PinnedEnv+"="+pin.Current)
	if id := telemetry.From(ctx).ID(); id != "" {
		cmd.Env = append(cmd.Env, telemetry.ParentEnv+"="+id)
	}
	cmd.Stdin = bytes.NewReader(raw)
	var out, errs bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errs
	cmd.WaitDelay = pinnedMargin
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return 0, false
	}
	if ctx.Err() != nil || (exit != nil && exit.ExitCode() < 0) {
		return 0, false
	}
	_, _ = stdout.Write(out.Bytes())
	_, _ = stderr.Write(errs.Bytes())
	if exit != nil {
		return exit.ExitCode(), true
	}
	return 0, true
}
