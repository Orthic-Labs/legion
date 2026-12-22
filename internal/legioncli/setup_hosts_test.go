package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/host"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

type hostCallRecorder struct {
	calls  []string
	effect func(line string)
}

func (r *hostCallRecorder) Run(call plugininstall.HostCall) plugininstall.HostRunResult {
	argv := call.Argv
	line := filepath.Base(argv[0]) + " " + strings.Join(argv[1:], " ")
	r.calls = append(r.calls, line)
	if r.effect != nil {
		r.effect(line)
	}
	return plugininstall.HostRunResult{Output: "ok"}
}

func writeHostFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func piRegisters(t *testing.T, home, current string) func(string) {
	return func(line string) {
		if !strings.HasPrefix(line, "pi install ") {
			return
		}
		settings := filepath.Join(home, ".pi", "agent", "settings.json")
		rel, _ := filepath.Rel(filepath.Dir(settings), filepath.Join(current, "plugin"))
		raw, _ := json.Marshal(map[string]any{"packages": []string{rel}})
		writeHostFile(t, settings, string(raw))
	}
}

func claudeRegisters(t *testing.T, home, current string) func(string) {
	return func(line string) {
		if !strings.Contains(line, "plugin install ") && !strings.Contains(line, "plugin update ") {
			return
		}
		store := filepath.Join(home, ".claude", "plugins")
		cache := filepath.Join(store, "cache", "orthic-labs", "legion", "1.0.1")
		cachePath, _ := json.Marshal(cache)
		marketplace, _ := json.Marshal(current)
		writeHostFile(t, filepath.Join(store, "installed_plugins.json"), `{"version":2,"plugins":{"legion@orthic-labs":[{"scope":"user","installPath":`+string(cachePath)+`,"version":"1.0.1"}]}}`)
		writeHostFile(t, filepath.Join(store, "known_marketplaces.json"), `{"orthic-labs":{"source":{"source":"directory","path":`+string(marketplace)+`},"installLocation":`+string(marketplace)+`}}`)
		for _, rel := range []string{".claude-plugin/plugin.json", "hooks.json"} {
			raw, err := os.ReadFile(filepath.Join(current, "plugin", filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			writeHostFile(t, filepath.Join(cache, filepath.FromSlash(rel)), string(raw))
		}
	}
}

// useFakeHostEnv swaps the environment factory so no host CLI runs and the
// PATH holds only the named binaries. The temp home and payload are returned.
func useFakeHostEnv(t *testing.T, bins ...string) (home, current string, rec *hostCallRecorder) {
	t.Helper()
	home, current = t.TempDir(), t.TempDir()
	for rel, content := range map[string]string{
		".claude-plugin/plugin.json": `{"name":"legion","version":"1.0.1"}`,
		"hooks.json":                 `{}`,
	} {
		path := filepath.Join(current, "plugin", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rec = &hostCallRecorder{}
	have := map[string]bool{}
	for _, b := range bins {
		have[b] = true
	}
	previous := setupHostEnvFactory
	setupHostEnvFactory = func(h, c string) plugininstall.HostEnv {
		return plugininstall.HostEnv{
			Product: host.Product(), Home: h, Current: c, Run: rec,
			LookPath: func(name string) (string, error) {
				if have[name] {
					return filepath.Join("fakebin", name), nil
				}
				return "", os.ErrNotExist
			},
		}
	}
	t.Cleanup(func() { setupHostEnvFactory = previous })
	return home, current, rec
}

type hostsOutput struct {
	Kind      string `json:"kind"`
	Operation string `json:"operation"`
	Status    string `json:"status"`
	Effects   string `json:"effects"`
	Steps     []struct {
		Host   string `json:"host"`
		Kind   string `json:"kind"`
		Status string `json:"status"`
	} `json:"steps"`
	Hosts []struct {
		ID    string `json:"id"`
		State string `json:"state"`
	} `json:"hosts"`
	RegistrationStatus string `json:"registrationStatus"`
	RegistrationReason string `json:"registrationReason"`
}

func runSetupJSON(t *testing.T, args ...string) (hostsOutput, int, string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := runSetup(args, &out, &diag, true)
	var got hostsOutput
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("output is not JSON: %v\n%s", err, out.String())
		}
	}
	return got, code, diag.String()
}

func TestSetupInstallPreviewThenConfirm(t *testing.T) {
	home, current, rec := useFakeHostEnv(t, "pi")
	if err := os.MkdirAll(filepath.Join(home, ".pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, code, diag := runSetupJSON(t, "install", "--client", "pi", "--home", home, "--current", current)
	if code != 0 || got.Kind != "legion-setup-hosts" || got.Status != "planned" || got.Effects != "read-only" || len(rec.calls) != 0 {
		t.Fatalf("preview: code=%d got=%+v calls=%v diag=%s", code, got, rec.calls, diag)
	}
	rec.effect = piRegisters(t, home, current)
	got, code, diag = runSetupJSON(t, "install", "--client", "pi", "--home", home, "--current", current, "--confirm")
	if code != 0 || got.Status != "complete" || got.Effects != "applied" {
		t.Fatalf("confirm: code=%d got=%+v diag=%s", code, got, diag)
	}
	want := "pi install " + filepath.Join(current, "plugin")
	if len(rec.calls) != 1 || rec.calls[0] != want {
		t.Fatalf("calls = %q, want %q", rec.calls, want)
	}
}

func TestSetupRepairAndRemoveRouteToHosts(t *testing.T) {
	home, current, rec := useFakeHostEnv(t, "claude")
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	// activate.ps1 calls `setup repair --confirm` and `setup remove --confirm`
	// and requires status=complete in the JSON.
	rec.effect = claudeRegisters(t, home, current)
	got, code, diag := runSetupJSON(t, "repair", "--confirm", "--home", home, "--current", current)
	if code != 0 || got.Status != "complete" || got.Operation != "repair" {
		t.Fatalf("repair: code=%d got=%+v diag=%s", code, got, diag)
	}
	if len(rec.calls) == 0 || !strings.Contains(rec.calls[len(rec.calls)-1], "plugin install legion@orthic-labs --scope user") {
		t.Fatalf("repair did not register: %v", rec.calls)
	}
	rec.calls = nil
	store := filepath.Join(home, ".claude", "plugins")
	if err := os.MkdirAll(store, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "installed_plugins.json"), []byte(`{"plugins":{"legion@orthic-labs":[{"scope":"user","version":"1.0.1"}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, code, diag = runSetupJSON(t, "remove", "--confirm", "--home", home, "--current", current)
	if code != 0 || got.Status != "complete" {
		t.Fatalf("remove: code=%d got=%+v diag=%s", code, got, diag)
	}
	if len(rec.calls) != 2 || !strings.Contains(rec.calls[0], "plugin uninstall legion@orthic-labs") {
		t.Fatalf("remove calls = %v", rec.calls)
	}
}

func TestSetupRepairWithClaudeFlagsKeepsExplicitMCPRepair(t *testing.T) {
	useFakeHostEnv(t, "claude")
	var out, diag bytes.Buffer
	code := runSetup([]string{"repair", "--client", "claude-code", "--claude-config", filepath.Join(t.TempDir(), "missing", ".claude.json"), "--plugin-root", t.TempDir()}, &out, &diag, true)
	if code == 0 || strings.Contains(out.String(), "legion-setup-hosts") || !strings.Contains(diag.String(), "legion setup repair") {
		t.Fatalf("legacy repair was hijacked: code=%d out=%s diag=%s", code, out.String(), diag.String())
	}
}

func TestSetupHostRefusals(t *testing.T) {
	home, current, _ := useFakeHostEnv(t, "claude")
	tests := []struct {
		name string
		args []string
		code int
		diag string
	}{
		{"unknown client", []string{"install", "--client", "emacs", "--home", home, "--current", current}, 2, "unsupported client"},
		{"no payload root", []string{"install", "--home", home}, 2, "installed payload"},
		{"bad flag", []string{"install", "--nope"}, 2, "Usage"},
		{"stray argument", []string{"refresh", "extra"}, 2, "Usage"},
		{"payload without plugin dir", []string{"install", "--home", home, "--current", t.TempDir()}, 1, "plugin directory not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, code, diag := runSetupJSON(t, tc.args...)
			if code != tc.code || !strings.Contains(diag, tc.diag) {
				t.Fatalf("code=%d diag=%q", code, diag)
			}
		})
	}
}

func TestSetupStatusReportsRealHostState(t *testing.T) {
	home, current, _ := useFakeHostEnv(t, "claude")
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, code, diag := runSetupJSON(t, "status", "--client", "claude", "--home", home, "--current", current)
	if code != 0 {
		t.Fatalf("code=%d diag=%s", code, diag)
	}
	if got.RegistrationStatus != "incomplete" || len(got.Hosts) != 1 || got.Hosts[0].ID != "claude-code" || got.Hosts[0].State != "absent" {
		t.Fatalf("status = %+v", got)
	}
}

func TestSetupStatusNeverReadsRealHomeWithoutInstalledRelease(t *testing.T) {
	useFakeHostEnv(t, "claude")
	got, code, _ := runSetupJSON(t, "status")
	if code != 0 || got.RegistrationStatus != "unavailable" || got.RegistrationReason == "" || len(got.Hosts) != 0 {
		t.Fatalf("code=%d got=%+v", code, got)
	}
}

func TestSetupStillRefusesUnknownEffects(t *testing.T) {
	var out, diag bytes.Buffer
	if code := runSetup([]string{"apply"}, &out, &diag, true); code != 2 || !strings.Contains(diag.String(), "unsupported effect") {
		t.Fatalf("code=%d diag=%q", code, diag.String())
	}
}

func TestSetupInstallFailsWhenTheHarnessReadsBackWrong(t *testing.T) {
	home, current, _ := useFakeHostEnv(t, "pi")
	if err := os.MkdirAll(filepath.Join(home, ".pi"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, code, diag := runSetupJSON(t, "install", "--client", "pi", "--home", home, "--current", current, "--confirm")
	if code != 1 || got.Status != "failed" || !strings.Contains(diag, "pi: its command exited 0 and it reads back absent, not current") {
		t.Fatalf("a zero exit was taken for a registration: code=%d got=%+v diag=%s", code, got, diag)
	}
}
