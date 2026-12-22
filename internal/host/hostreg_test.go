package host

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type recordRunner struct {
	calls   [][]string
	results map[string]HostRunResult // keyed by argv[1:] joined with spaces
	effect  func(argv []string)
}

func (r *recordRunner) Run(argv []string) HostRunResult {
	r.calls = append(r.calls, append([]string(nil), argv...))
	if res, ok := r.results[strings.Join(argv[1:], " ")]; ok {
		return res
	}
	if r.effect != nil {
		r.effect(argv)
	}
	return HostRunResult{Output: "ok"}
}

func (f *hostFixture) registered(argv []string) {
	if len(argv) < 2 {
		return
	}
	line := strings.Join(argv[1:], " ")
	switch filepath.Base(argv[0]) {
	case "claude", "muse":
		if strings.HasPrefix(line, "plugin install ") || strings.HasPrefix(line, "plugin update ") {
			f.claudeStore(f.userEntry("1.0.1"), f.current, true)
		}
	case "codex":
		if strings.HasPrefix(line, "plugin add ") {
			f.codexConfig(f.current, "true")
			f.copyPlugin(filepath.Join(f.home, ".codex", "plugins", "cache", "legion", "legion", "1.0.1"), ".codex-plugin/plugin.json", "hooks.json")
		}
	case "agy":
		if strings.HasPrefix(line, "plugin install ") {
			f.copyPlugin(filepath.Join(f.home, ".gemini", "config", "plugins", "legion"), ".antigravity-plugin/plugin.json", "hooks.json", "rules/AGENTS.md")
		}
	case "pi":
		if strings.HasPrefix(line, "install ") {
			settings := filepath.Join(f.home, ".pi", "agent", "settings.json")
			doc := map[string]any{}
			if raw, err := os.ReadFile(settings); err == nil {
				_ = json.Unmarshal(raw, &doc)
			}
			rel, _ := filepath.Rel(filepath.Dir(settings), f.plugin)
			list, _ := doc["packages"].([]any)
			doc["packages"] = append(list, rel)
			raw, _ := json.Marshal(doc)
			writeFixtureFile(f.t, settings, string(raw))
		}
	}
}

func (r *recordRunner) joined() []string {
	out := make([]string, 0, len(r.calls))
	for _, c := range r.calls {
		out = append(out, filepath.Base(c[0])+" "+strings.Join(c[1:], " "))
	}
	return out
}

type hostFixture struct {
	t       *testing.T
	home    string
	current string
	plugin  string
	runner  *recordRunner
	env     HostEnv
}

func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newHostFixture builds a temp home and a temp installed payload. bins are the
// host CLIs that exist on the fake PATH.
func newHostFixture(t *testing.T, bins ...string) *hostFixture {
	t.Helper()
	f := &hostFixture{t: t, home: t.TempDir(), current: t.TempDir(), runner: &recordRunner{results: map[string]HostRunResult{}}}
	f.plugin = filepath.Join(f.current, "plugin")
	f.runner.effect = f.registered
	for rel, content := range map[string]string{
		".claude-plugin/plugin.json":      `{"name":"legion","version":"1.0.1"}`,
		".codex-plugin/plugin.json":       `{"name":"legion","version":"1.0.1","skills":"./skills/"}`,
		".antigravity-plugin/plugin.json": `{"name":"legion","version":"1.0.1","logo":"assets/logo.svg"}`,
		"hooks.json":                      `{"legion":{}}`,
		"hooks/claude-hooks.json":         `{"hooks":{}}`,
		"rules/AGENTS.md":                 "# rules\n",
	} {
		writeFixtureFile(t, filepath.Join(f.plugin, filepath.FromSlash(rel)), content)
	}
	have := map[string]bool{}
	for _, b := range bins {
		have[b] = true
	}
	f.env = HostEnv{
		Home: f.home, Current: f.current, Run: f.runner,
		LookPath: func(name string) (string, error) {
			if have[name] {
				return filepath.Join("fakebin", name), nil
			}
			return "", fmt.Errorf("%s not found", name)
		},
		Now: func() time.Time { return time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC) },
	}
	return f
}

func (f *hostFixture) copyPlugin(dst string, files ...string) {
	f.t.Helper()
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(f.plugin, filepath.FromSlash(rel)))
		if err != nil {
			f.t.Fatal(err)
		}
		writeFixtureFile(f.t, filepath.Join(dst, filepath.FromSlash(rel)), string(raw))
	}
}

var claudeFingerprintFiles = []string{".claude-plugin/plugin.json", "hooks/claude-hooks.json", "rules/AGENTS.md"}

// claudeStore writes installed_plugins.json, known_marketplaces.json and the
// cached plugin copy Claude would hold.
func (f *hostFixture) claudeStore(entries string, marketplacePath string, copyFiles bool) {
	f.t.Helper()
	dir := filepath.Join(f.home, ".claude", "plugins")
	writeFixtureFile(f.t, filepath.Join(dir, "installed_plugins.json"), `{"version":2,"plugins":{"other@x":[{"scope":"user","version":"9"}],"legion@orthic-labs":`+entries+`}}`)
	known := `{}`
	if marketplacePath != "" {
		raw, _ := json.Marshal(marketplacePath)
		known = `{"orthic-labs":{"source":{"source":"directory","path":` + string(raw) + `},"installLocation":` + string(raw) + `}}`
	}
	writeFixtureFile(f.t, filepath.Join(dir, "known_marketplaces.json"), known)
	if copyFiles {
		f.copyPlugin(filepath.Join(dir, "cache", "orthic-labs", "legion", "1.0.1"), claudeFingerprintFiles...)
	}
}

func (f *hostFixture) userEntry(version string) string {
	raw, _ := json.Marshal(filepath.Join(f.home, ".claude", "plugins", "cache", "orthic-labs", "legion", "1.0.1"))
	return `[{"scope":"user","installPath":` + string(raw) + `,"version":"` + version + `"}]`
}

func stateOf(t *testing.T, id string, f *hostFixture) HostStatus {
	t.Helper()
	spec, ok := FindHost(DefaultHosts(), id)
	if !ok {
		t.Fatalf("no host %q", id)
	}
	return ProbeHost(spec, f.env)
}

func TestProbeClaudeStates(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *hostFixture)
		want  string
		note  string
	}{
		{"absent without store", func(f *hostFixture) {}, StateAbsent, ""},
		{"current", func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), f.current, true) }, StateCurrent, ""},
		{"an old version in its record is current when it reads current in place", func(f *hostFixture) { f.claudeStore(f.userEntry("0.9.0"), f.current, true) }, StateCurrent, "its own record names 0.9.0; it loads 1.0.1 from current"},
		{"stale version when the marketplace is elsewhere", func(f *hostFixture) { f.claudeStore(f.userEntry("0.9.0"), filepath.Join(f.home, "elsewhere"), true) }, StateStale, "differs from payload"},
		{"the copy in Claude Code's store is not what it reads", func(f *hostFixture) {
			f.claudeStore(f.userEntry("1.0.1"), f.current, true)
			writeFixtureFile(f.t, filepath.Join(f.home, ".claude", "plugins", "cache", "orthic-labs", "legion", "1.0.1", "rules", "AGENTS.md"), "old\n")
		}, StateCurrent, "read in place from"},
		{"a missing copy in the store changes nothing", func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), f.current, false) }, StateCurrent, "read in place from"},
		{"stale marketplace elsewhere", func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), filepath.Join(f.home, "elsewhere"), true) }, StateStale, "points at"},
		{"the copy counts again when the marketplace is elsewhere", func(f *hostFixture) {
			f.claudeStore(f.userEntry("1.0.1"), filepath.Join(f.home, "elsewhere"), false)
		}, StateStale, "installed copy is missing"},
		{"stale marketplace missing", func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), "", true) }, StateStale, "not registered"},
		{"project scope only is absent", func(f *hostFixture) {
			f.claudeStore(`[{"scope":"project","projectPath":"D:\\proj","version":"1.0.1"}]`, f.current, false)
		}, StateAbsent, "none at user scope"},
		{"unreadable store", func(f *hostFixture) {
			writeFixtureFile(f.t, filepath.Join(f.home, ".claude", "plugins", "installed_plugins.json"), `{not json`)
		}, StateUnreadable, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostFixture(t, "claude")
			if err := os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			tc.setup(f)
			got := stateOf(t, "claude-code", f)
			if got.State != tc.want {
				t.Fatalf("state = %s, want %s; evidence=%v reason=%s", got.State, tc.want, got.Evidence, got.Reason)
			}
			if tc.note != "" && !strings.Contains(strings.Join(got.Evidence, "|"), tc.note) {
				t.Fatalf("evidence %v lacks %q", got.Evidence, tc.note)
			}
			if tc.name == "an old version in its record is current when it reads current in place" {
				if got.RecordedVersion != "0.9.0" || got.InstalledVersion != "1.0.1" {
					t.Fatalf("recorded=%q installed=%q, want recorded=0.9.0 installed=1.0.1", got.RecordedVersion, got.InstalledVersion)
				}
			}
		})
	}
}

func TestClaudeStaleRecordRunsRefreshAndFailsWhenUnchanged(t *testing.T) {
	for _, op := range []string{OpInstall, OpRefresh} {
		t.Run(op, func(t *testing.T) {
			f := newHostFixture(t, "claude")
			f.runner.effect = nil // simulate Claude exiting 0 without updating its own record
			if err := os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755); err != nil {
				t.Fatal(err)
			}
			f.claudeStore(f.userEntry("0.9.0"), f.current, true)
			res, err := RunHostOperation(DefaultHosts(), f.env, op, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
			if err != nil {
				t.Fatal(err)
			}
			want := []string{
				"claude plugin marketplace add " + f.current,
				"claude plugin marketplace update orthic-labs",
				"claude plugin update legion@orthic-labs --scope user",
			}
			if got := strings.Join(f.runner.joined(), "\n"); got != strings.Join(want, "\n") {
				t.Fatalf("refresh was skipped or wrong\n got %q\nwant %q", got, strings.Join(want, "\n"))
			}
			if res.Status != "failed" {
				t.Fatalf("status = %s, want failed when Claude's record stays at 0.9.0 (problems=%v)", res.Status, res.Problems)
			}
			joined := strings.Join(res.Problems, "|")
			if !strings.Contains(joined, "0.9.0") || !strings.Contains(joined, "1.0.1") {
				t.Fatalf("problems %v must name recorded 0.9.0 and source 1.0.1", res.Problems)
			}
			if len(res.Hosts) != 1 || res.Hosts[0].RecordedVersion != "0.9.0" || res.Hosts[0].InstalledVersion != "1.0.1" {
				t.Fatalf("host readback = %+v, want recorded=0.9.0 installed=1.0.1", res.Hosts)
			}
		})
	}
}

func TestClaudeBlankRecordRunsRefreshAndFailsWhenUnchanged(t *testing.T) {
	f := newHostFixture(t, "claude")
	f.runner.effect = nil // simulate Claude exiting 0 without writing its own record
	if err := os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.claudeStore(f.userEntry(""), f.current, true)
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"claude plugin marketplace add " + f.current,
		"claude plugin marketplace update orthic-labs",
		"claude plugin update legion@orthic-labs --scope user",
	}
	if got := strings.Join(f.runner.joined(), "\n"); got != strings.Join(want, "\n") {
		t.Fatalf("a missing record is not refreshed\n got %q\nwant %q", got, strings.Join(want, "\n"))
	}
	if res.Status != "failed" {
		t.Fatalf("status = %s, want failed when Claude's record stays missing (problems=%v)", res.Status, res.Problems)
	}
	joined := strings.Join(res.Problems, "|")
	if !strings.Contains(joined, "no version") || !strings.Contains(joined, "1.0.1") {
		t.Fatalf("problems %v must name the missing record and source 1.0.1", res.Problems)
	}
}

func TestProbeNotDetectedAndManualHosts(t *testing.T) {
	f := newHostFixture(t) // no CLI on PATH, empty home
	for id, want := range map[string]string{"claude-code": StateNotDetected, "codex": StateNotDetected, "antigravity": StateNotDetected, "pi": StateNotDetected, "muse": StateNotDetected, "cursor": StateUnmanaged, "devin": StateUnmanaged} {
		if got := stateOf(t, id, f); got.State != want {
			t.Errorf("%s state = %s, want %s", id, got.State, want)
		}
	}
	if got := stateOf(t, "cursor", f); !strings.Contains(got.Reason, "does not guess") {
		t.Fatalf("manual host reason = %q", got.Reason)
	}
}

const codexConfigTemplate = `model = "x"

[marketplaces.legion]
source_type = "local"
source = '%s'

[plugins."legion@legion"]
enabled = %s

[plugins."other@x"]
enabled = true
`

func (f *hostFixture) codexConfig(marketplace, enabled string) {
	f.t.Helper()
	writeFixtureFile(f.t, filepath.Join(f.home, ".codex", "config.toml"), fmt.Sprintf(codexConfigTemplate, marketplace, enabled))
}

func TestProbeCodexStates(t *testing.T) {
	cache := func(f *hostFixture, version string, files ...string) {
		f.copyPlugin(filepath.Join(f.home, ".codex", "plugins", "cache", "legion", "legion", version), files...)
	}
	tests := []struct {
		name  string
		setup func(f *hostFixture)
		want  string
		note  string
	}{
		{"absent without config", func(f *hostFixture) {}, StateAbsent, ""},
		{"current", func(f *hostFixture) {
			f.codexConfig(`\\?\`+f.current, "true")
			cache(f, "1.0.1", ".codex-plugin/plugin.json", "hooks.json")
		}, StateCurrent, ""},
		{"disabled is absent", func(f *hostFixture) { f.codexConfig(f.current, "false") }, StateAbsent, "disabled"},
		{"stale cache version", func(f *hostFixture) {
			f.codexConfig(f.current, "true")
			cache(f, "0.9.0", ".codex-plugin/plugin.json", "hooks.json")
		}, StateStale, "differs from payload"},
		{"stale no cache", func(f *hostFixture) { f.codexConfig(f.current, "true") }, StateStale, "no cached plugin copy"},
		{"stale cache bytes", func(f *hostFixture) {
			f.codexConfig(f.current, "true")
			cache(f, "1.0.1", ".codex-plugin/plugin.json", "hooks.json")
			writeFixtureFile(f.t, filepath.Join(f.home, ".codex", "plugins", "cache", "legion", "legion", "1.0.1", "hooks.json"), `{}`)
		}, StateStale, "hooks.json"},
		{"stale marketplace elsewhere", func(f *hostFixture) {
			f.codexConfig(filepath.Join(f.home, "elsewhere"), "true")
			cache(f, "1.0.1", ".codex-plugin/plugin.json", "hooks.json")
		}, StateStale, "points at"},
		{"current with the hook definition", func(f *hostFixture) {
			writeFixtureFile(f.t, filepath.Join(f.plugin, "core", "hooks", "codex.json"), `{"hooks":{"Stop":[]}}`)
			f.codexConfig(f.current, "true")
			cache(f, "1.0.1", ".codex-plugin/plugin.json", "core/hooks/codex.json", "hooks.json")
		}, StateCurrent, ""},
		{"stale cache hook definition", func(f *hostFixture) {
			writeFixtureFile(f.t, filepath.Join(f.plugin, "core", "hooks", "codex.json"), `{"hooks":{"Stop":[]}}`)
			f.codexConfig(f.current, "true")
			cache(f, "1.0.1", ".codex-plugin/plugin.json", "hooks.json")
			writeFixtureFile(f.t, filepath.Join(f.home, ".codex", "plugins", "cache", "legion", "legion", "1.0.1", "core", "hooks", "codex.json"), `{"hooks":{"Stop":[{"hooks":[]}]}}`)
		}, StateStale, "core/hooks/codex.json"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostFixture(t, "codex")
			if err := os.MkdirAll(filepath.Join(f.home, ".codex"), 0o755); err != nil {
				t.Fatal(err)
			}
			tc.setup(f)
			got := stateOf(t, "codex", f)
			if got.State != tc.want {
				t.Fatalf("state = %s, want %s; evidence=%v", got.State, tc.want, got.Evidence)
			}
			if tc.note != "" && !strings.Contains(strings.Join(got.Evidence, "|"), tc.note) {
				t.Fatalf("evidence %v lacks %q", got.Evidence, tc.note)
			}
		})
	}
}

func TestProbeAntigravityCopyAndDeadMCP(t *testing.T) {
	setup := func(t *testing.T, version string, deadMCP bool) *hostFixture {
		f := newHostFixture(t, "agy")
		dir := filepath.Join(f.home, ".gemini", "config", "plugins", "legion")
		f.copyPlugin(dir, ".antigravity-plugin/plugin.json", "hooks.json", "rules/AGENTS.md")
		if version != "1.0.1" {
			writeFixtureFile(t, filepath.Join(dir, ".antigravity-plugin", "plugin.json"), `{"name":"legion","version":"`+version+`"}`)
		}
		settings := `{"theme":"dark","mcpServers":{"other":{"command":"x"},"legion":{"command":"legion","args":["serve","--stdio"]}}}`
		if deadMCP {
			settings = `{"theme":"dark","mcpServers":{"other":{"command":"x"},"legion":{"command":"C:\\Users\\me\\legion.exe","args":["mcp","server"]}}}`
		}
		writeFixtureFile(t, filepath.Join(f.home, ".gemini", "settings.json"), settings)
		return f
	}
	t.Run("current", func(t *testing.T) {
		got := stateOf(t, "antigravity", setup(t, "1.0.1", false))
		if got.State != StateCurrent || len(got.Stray) != 0 {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("stale copy", func(t *testing.T) {
		got := stateOf(t, "antigravity", setup(t, "0.9.0", false))
		if got.State != StateStale {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("dead mcp entry is stray, working one is not", func(t *testing.T) {
		got := stateOf(t, "antigravity", setup(t, "1.0.1", true))
		if len(got.Stray) != 1 || !strings.Contains(got.Stray[0].Detail, "nonexistent") {
			t.Fatalf("stray = %+v", got.Stray)
		}
	})
}

func TestProbePiPackages(t *testing.T) {
	write := func(f *hostFixture, packages string) {
		writeFixtureFile(f.t, filepath.Join(f.home, ".pi", "agent", "settings.json"), `{"packages":`+packages+`}`)
	}
	rel := func(f *hostFixture, target string) string {
		r, err := filepath.Rel(filepath.Join(f.home, ".pi", "agent"), target)
		if err != nil {
			f.t.Fatal(err)
		}
		raw, _ := json.Marshal(r)
		return string(raw)
	}
	tests := []struct {
		name  string
		setup func(f *hostFixture)
		want  string
	}{
		{"absent", func(f *hostFixture) { write(f, `["npm:pi-intercom"]`) }, StateAbsent},
		{"current relative", func(f *hostFixture) { write(f, `["npm:x",`+rel(f, f.plugin)+`]`) }, StateCurrent},
		{"current object form", func(f *hostFixture) { write(f, `[{"source":`+rel(f, f.plugin)+`}]`) }, StateCurrent},
		{"legacy payload root is stale", func(f *hostFixture) { write(f, `[`+rel(f, f.current)+`]`) }, StateStale},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostFixture(t, "pi")
			tc.setup(f)
			if got := stateOf(t, "pi", f); got.State != tc.want {
				t.Fatalf("state = %s, want %s; %+v", got.State, tc.want, got)
			}
		})
	}
}

func TestRunHostOperationInstallAndRefreshSequences(t *testing.T) {
	tests := []struct {
		name   string
		op     string
		bins   []string
		only   []string
		setup  func(f *hostFixture)
		expect []string
	}{
		{"claude install when absent", OpInstall, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755) },
			[]string{"claude plugin marketplace add {current}", "claude plugin install legion@orthic-labs --scope user"}},
		{"claude install is a no-op when current", OpInstall, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), f.current, true) }, nil},
		{"claude install updates when stale", OpInstall, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { f.claudeStore(f.userEntry("0.9.0"), filepath.Join(f.home, "elsewhere"), true) },
			[]string{"claude plugin marketplace add {current}", "claude plugin marketplace update orthic-labs", "claude plugin update legion@orthic-labs --scope user"}},
		{"claude refresh uses Claude Code's own update", OpRefresh, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), f.current, true) },
			[]string{"claude plugin marketplace add {current}", "claude plugin marketplace update orthic-labs", "claude plugin update legion@orthic-labs --scope user"}},
		{"claude repair removes and reinstalls", OpRepair, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), f.current, true) },
			[]string{"claude plugin marketplace update orthic-labs", "claude plugin uninstall legion@orthic-labs --scope user", "claude plugin install legion@orthic-labs --scope user"}},
		{"claude refresh corrects a marketplace that points at an old folder", OpRefresh, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { f.claudeStore(f.userEntry("0.9.0"), filepath.Join(f.home, "gone"), true) },
			[]string{"claude plugin marketplace add {current}", "claude plugin marketplace update orthic-labs", "claude plugin update legion@orthic-labs --scope user"}},
		{"claude repair installs when absent", OpRepair, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755) },
			[]string{"claude plugin marketplace add {current}", "claude plugin install legion@orthic-labs --scope user"}},
		{"codex repair removes and reinstalls", OpRepair, []string{"codex"}, []string{"codex"}, func(f *hostFixture) { f.codexConfig(f.current, "true") },
			[]string{"codex plugin marketplace add {current}", "codex plugin remove legion@legion", "codex plugin add legion@legion"}},
		{"claude uninstall", OpUninstall, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { f.claudeStore(f.userEntry("1.0.1"), f.current, true) },
			[]string{"claude plugin uninstall legion@orthic-labs --scope user", "claude plugin marketplace remove orthic-labs"}},
		{"claude uninstall when absent does nothing", OpUninstall, []string{"claude"}, []string{"claude"}, func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755) }, nil},
		{"codex install", OpInstall, []string{"codex"}, []string{"codex"}, func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".codex"), 0o755) },
			[]string{"codex plugin marketplace add {current}", "codex plugin add legion@legion"}},
		{"codex refresh when stale adds again and removes nothing", OpInstall, []string{"codex"}, []string{"codex"}, func(f *hostFixture) { f.codexConfig(f.current, "true") },
			[]string{"codex plugin marketplace add {current}", "codex plugin add legion@legion"}},
		{"codex refresh removes nothing", OpRefresh, []string{"codex"}, []string{"codex"}, func(f *hostFixture) { f.codexConfig(f.current, "true") },
			[]string{"codex plugin marketplace add {current}", "codex plugin add legion@legion"}},
		{"agy refresh recopies", OpRefresh, []string{"agy"}, []string{"agy"}, func(f *hostFixture) {
			f.copyPlugin(filepath.Join(f.home, ".gemini", "config", "plugins", "legion"), ".antigravity-plugin/plugin.json", "hooks.json", "rules/AGENTS.md")
		}, []string{"agy plugin uninstall legion", "agy plugin install {plugin}"}},
		{"agy alias selects antigravity", OpInstall, []string{"agy"}, []string{"agy"}, func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".gemini"), 0o755) },
			[]string{"agy plugin install {plugin}"}},
		{"pi install", OpInstall, []string{"pi"}, []string{"pi"}, func(f *hostFixture) { os.MkdirAll(filepath.Join(f.home, ".pi"), 0o755) },
			[]string{"pi install {plugin}"}},
		{"muse alone runs no Claude Code command", OpInstall, []string{"muse"}, []string{"muse"}, func(f *hostFixture) {},
			nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostFixture(t, tc.bins...)
			tc.setup(f)
			res, err := RunHostOperation(DefaultHosts(), f.env, tc.op, HostOperationOptions{Only: tc.only, Confirm: true})
			if err != nil {
				t.Fatal(err)
			}
			if res.Status != "complete" {
				t.Fatalf("status = %s: %+v", res.Status, res.Steps)
			}
			var want []string
			for _, w := range tc.expect {
				w = strings.ReplaceAll(w, "{current}", f.current)
				w = strings.ReplaceAll(w, "{plugin}", f.plugin)
				want = append(want, w)
			}
			got := f.runner.joined()
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Fatalf("commands\n got %q\nwant %q", got, want)
			}
		})
	}
}

func TestRunHostOperationPreviewRunsNothing(t *testing.T) {
	f := newHostFixture(t, "claude", "codex", "agy", "pi")
	for _, d := range []string{".claude", ".codex", ".gemini", ".pi"} {
		os.MkdirAll(filepath.Join(f.home, d), 0o755)
	}
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "planned" || res.Confirmed || len(f.runner.calls) != 0 {
		t.Fatalf("preview acted: %+v calls=%v", res.Status, f.runner.calls)
	}
	planned := 0
	for _, s := range res.Steps {
		if s.Kind == "command" && s.Status == "planned" {
			planned++
		}
	}
	if planned == 0 {
		t.Fatalf("preview planned no commands: %+v", res.Steps)
	}
}

func TestRunHostOperationSharedStoreCoversMuse(t *testing.T) {
	f := newHostFixture(t, "claude", "muse")
	os.MkdirAll(filepath.Join(f.home, ".claude"), 0o755)
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude-code", "muse"}, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range f.runner.joined() {
		if strings.HasPrefix(c, "muse ") {
			t.Fatalf("muse ran its own commands despite the shared store: %v", f.runner.joined())
		}
	}
	found := false
	for _, s := range res.Steps {
		if s.Host == "muse" && s.Kind == "skip" && strings.Contains(s.Detail, "shared with claude-code") {
			found = true
		}
	}
	if !found {
		t.Fatalf("muse skip not reported: %+v", res.Steps)
	}
}

func TestRunHostOperationFailuresAndTolerance(t *testing.T) {
	t.Run("tolerated failure continues", func(t *testing.T) {
		f := newHostFixture(t, "claude")
		f.claudeStore(f.userEntry("1.0.1"), f.current, true)
		f.runner.results["plugin uninstall legion@orthic-labs --scope user"] = HostRunResult{ExitCode: 1, Output: "not installed"}
		res, err := RunHostOperation(DefaultHosts(), f.env, OpRepair, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
		if err != nil || res.Status != "complete" {
			t.Fatalf("err=%v status=%s steps=%+v", err, res.Status, res.Steps)
		}
		tolerated := 0
		for _, s := range res.Steps {
			if s.Status == "tolerated" {
				tolerated++
			}
		}
		if tolerated != 1 {
			t.Fatalf("tolerated = %d: %+v", tolerated, res.Steps)
		}
	})
	t.Run("hard failure stops the host and fails the run", func(t *testing.T) {
		f := newHostFixture(t, "codex", "pi")
		os.MkdirAll(filepath.Join(f.home, ".codex"), 0o755)
		os.MkdirAll(filepath.Join(f.home, ".pi"), 0o755)
		f.runner.results["plugin add legion@legion"] = HostRunResult{ExitCode: 3, Output: "boom"}
		res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"codex", "pi"}, Confirm: true})
		if err != nil {
			t.Fatal(err)
		}
		if res.Status != "failed" {
			t.Fatalf("status = %s", res.Status)
		}
		ranPi := false
		for _, c := range f.runner.joined() {
			ranPi = ranPi || strings.HasPrefix(c, "pi ")
		}
		if !ranPi {
			t.Fatalf("one host's failure must not stop the others: %v", f.runner.joined())
		}
	})
	t.Run("command error without exit code fails", func(t *testing.T) {
		f := newHostFixture(t, "pi")
		os.MkdirAll(filepath.Join(f.home, ".pi"), 0o755)
		f.runner.results["install "+f.plugin] = HostRunResult{ExitCode: -1, Err: fmt.Errorf("exec failed")}
		res, _ := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"pi"}, Confirm: true})
		if res.Status != "failed" {
			t.Fatalf("status = %s", res.Status)
		}
	})
}

func TestRunHostOperationRefusals(t *testing.T) {
	f := newHostFixture(t, "claude")
	specs := DefaultHosts()
	if _, err := RunHostOperation(specs, f.env, "bogus", HostOperationOptions{}); err == nil {
		t.Fatal("unknown operation accepted")
	}
	if _, err := RunHostOperation(specs, f.env, OpInstall, HostOperationOptions{Only: []string{"emacs"}}); err == nil || !strings.Contains(err.Error(), "unsupported client") {
		t.Fatalf("unknown client error = %v", err)
	}
	noCurrent := f.env
	noCurrent.Current = ""
	if _, err := RunHostOperation(specs, noCurrent, OpInstall, HostOperationOptions{}); err == nil {
		t.Fatal("missing payload root accepted")
	}
	missingPlugin := f.env
	missingPlugin.Current = t.TempDir()
	if _, err := RunHostOperation(specs, missingPlugin, OpInstall, HostOperationOptions{}); err == nil {
		t.Fatal("missing plugin directory accepted for install")
	}
	noRunner := f.env
	noRunner.Run = nil
	if _, err := RunHostOperation(specs, noRunner, OpInstall, HostOperationOptions{}); err == nil {
		t.Fatal("missing runner accepted")
	}
}

func TestRunHostOperationSkipsUndetectedAndManualHosts(t *testing.T) {
	f := newHostFixture(t) // nothing installed
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "complete" || len(f.runner.calls) != 0 {
		t.Fatalf("status=%s calls=%v", res.Status, f.runner.calls)
	}
	if len(res.Steps) != len(DefaultHosts()) {
		t.Fatalf("every host must be accounted for: %d steps for %d hosts", len(res.Steps), len(DefaultHosts()))
	}
	for _, s := range res.Steps {
		if s.Status != "skipped" {
			t.Fatalf("step %+v was not skipped", s)
		}
	}
}

func TestRunHostOperationRemovesStrayState(t *testing.T) {
	f := newHostFixture(t, "claude")
	userKept := f.userEntry("1.0.1")
	entries := strings.TrimSuffix(userKept, "]") + `,{"scope":"project","projectPath":"D:\\proj","version":"1.0.1"}]`
	f.claudeStore(entries, f.current, true)
	store := filepath.Join(f.home, ".claude", "plugins", "installed_plugins.json")
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}, Confirm: true})
	if err != nil || res.Status != "complete" {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	raw, err := os.ReadFile(store)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "project") {
		t.Fatalf("project-scope registration survived:\n%s", raw)
	}
	var doc struct {
		Plugins map[string][]struct {
			Scope string `json:"scope"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Plugins["legion@orthic-labs"]) != 1 || doc.Plugins["legion@orthic-labs"][0].Scope != "user" || len(doc.Plugins["other@x"]) != 1 {
		t.Fatalf("store content wrong: %s", raw)
	}
	if strings.Index(string(raw), `"other@x"`) > strings.Index(string(raw), `"legion@orthic-labs"`) {
		t.Fatalf("key order changed:\n%s", raw)
	}
	backups, _ := filepath.Glob(store + ".legion-backup-*")
	if len(backups) != 1 {
		t.Fatalf("expected one backup, got %v", backups)
	}
}

func TestRemoveStrayDeadMCPKeepsWorkingEntry(t *testing.T) {
	tests := []struct {
		name     string
		settings string
		wantGone bool
	}{
		{"dead entry removed", `{"mcpServers":{"legion":{"command":"legion","args":["mcp","server"]},"keep":{"command":"x"}},"a":1}`, true},
		{"working entry kept", `{"mcpServers":{"legion":{"command":"legion","args":["serve","--stdio"]}}}`, false},
		{"other program named legion-ish kept", `{"mcpServers":{"legion":{"command":"legion-other","args":["mcp","server"]}}}`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostFixture(t, "agy")
			path := filepath.Join(f.home, ".gemini", "settings.json")
			writeFixtureFile(t, path, tc.settings)
			spec, _ := FindHost(DefaultHosts(), "agy")
			changed, err := RemoveStray(spec, f.env)
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := os.ReadFile(path)
			gone := !strings.Contains(string(raw), `"legion"`)
			if gone != tc.wantGone || (len(changed) == 1) != tc.wantGone {
				t.Fatalf("gone=%v changed=%v content=%s", gone, changed, raw)
			}
			if tc.wantGone && (!strings.Contains(string(raw), `"keep"`) || !strings.Contains(string(raw), `"a": 1`)) {
				t.Fatalf("unrelated settings lost: %s", raw)
			}
			if !tc.wantGone && string(raw) != tc.settings {
				t.Fatalf("file rewritten without a finding: %s", raw)
			}
		})
	}
}

func TestHostWriteWithBackupRefusesChangedFile(t *testing.T) {
	f := newHostFixture(t)
	path := filepath.Join(f.home, "settings.json")
	writeFixtureFile(t, path, `{"a":1}`)
	if err := hostWriteWithBackup(path, []byte(`{"a":2}`), []byte(`{}`), f.env); err == nil {
		t.Fatal("wrote over a file that no longer matched the scan")
	}
	if raw, _ := os.ReadFile(path); string(raw) != `{"a":1}` {
		t.Fatalf("file modified: %s", raw)
	}
}

func TestDefaultHostsListIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range DefaultHosts() {
		if s.ID == "" || s.DisplayName == "" || s.Mechanism == "" || seen[s.ID] {
			t.Fatalf("bad or duplicate spec %+v", s)
		}
		seen[s.ID] = true
		if s.ManualReason == "" {
			if s.Binary == "" || s.OwnedFile == nil && (len(s.Install) == 0 || len(s.Refresh) == 0 || len(s.Uninstall) == 0) {
				t.Errorf("%s lacks a binary or an install, refresh or uninstall step", s.ID)
			}
			if _, ok := hostProbes[s.Probe.Kind]; !ok {
				t.Errorf("%s has no probe %q", s.ID, s.Probe.Kind)
			}
		}
		for _, list := range [][]HostCommand{s.Install, s.Refresh, s.Uninstall} {
			for _, c := range list {
				if len(c.Argv) < 2 || c.Argv[0] != s.Binary {
					t.Errorf("%s command %v does not start with its binary", s.ID, c.Argv)
				}
			}
		}
	}
	for _, want := range []string{"claude-code", "codex", "antigravity", "pi", "muse", "cursor", "devin"} {
		if !seen[want] {
			t.Errorf("descriptor list lacks %s", want)
		}
	}
	if spec, ok := FindHost(DefaultHosts(), "agy"); !ok || spec.ID != "antigravity" {
		t.Fatalf("agy alias = %+v %v", spec, ok)
	}
}

func TestDiscoverIncludesMuseWithoutSessionMarker(t *testing.T) {
	var museFound bool
	for _, c := range Discover(Evidence{Environment: map[string]string{"CODEX_THREAD_ID": "t"}}) {
		if c.ID == "muse" {
			museFound = true
			if c.Detected {
				t.Fatal("muse detected without a session marker")
			}
		}
		if c.ID == "codex" && !c.Detected {
			t.Fatal("codex session marker not honored")
		}
	}
	if !museFound {
		t.Fatal("muse missing from discovery")
	}
}

func TestDetectCurrentFromExecutable(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "bin"), 0o755)
	os.MkdirAll(filepath.Join(root, "plugin"), 0o755)
	if got := DetectCurrentFromExecutable(filepath.Join(root, "bin", "legion.exe")); got != root {
		t.Fatalf("got %q", got)
	}
	if got := DetectCurrentFromExecutable(filepath.Join(root, "elsewhere", "legion.exe")); got != "" {
		t.Fatalf("non-bin executable accepted: %q", got)
	}
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "bin"), 0o755)
	if got := DetectCurrentFromExecutable(filepath.Join(other, "bin", "legion.exe")); got != "" {
		t.Fatalf("payload without plugin accepted: %q", got)
	}
}

func TestRunHostOperationRemovesPiLegacyPayloadRootEntry(t *testing.T) {
	f := newHostFixture(t, "pi")
	settings := filepath.Join(f.home, ".pi", "agent", "settings.json")
	rel, err := filepath.Rel(filepath.Dir(settings), f.current)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(rel)
	writeFixtureFile(t, settings, `{"theme":"dark","packages":["npm:pi-intercom",`+string(raw)+`]}`)
	res, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"pi"}, Confirm: true})
	if err != nil || res.Status != "complete" {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	want := []string{"pi remove " + f.plugin, "pi install " + f.plugin}
	if got := f.runner.joined(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("commands\n got %q\nwant %q", got, want)
	}
	after, _ := os.ReadFile(settings)
	var doc struct {
		Theme    string   `json:"theme"`
		Packages []string `json:"packages"`
	}
	if err := json.Unmarshal(after, &doc); err != nil {
		t.Fatalf("settings no longer parse: %v\n%s", err, after)
	}
	pluginRel, _ := filepath.Rel(filepath.Dir(settings), f.plugin)
	if doc.Theme != "dark" || len(doc.Packages) != 2 || doc.Packages[0] != "npm:pi-intercom" || doc.Packages[1] != pluginRel {
		t.Fatalf("settings = %s", after)
	}
	if backups, _ := filepath.Glob(settings + ".legion-backup-*"); len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
}

func TestPiStrayLeavesPluginDirectoryEntryAlone(t *testing.T) {
	f := newHostFixture(t, "pi")
	settings := filepath.Join(f.home, ".pi", "agent", "settings.json")
	rel, _ := filepath.Rel(filepath.Dir(settings), f.plugin)
	raw, _ := json.Marshal(rel)
	writeFixtureFile(t, settings, `{"packages":[`+string(raw)+`]}`)
	spec, _ := FindHost(DefaultHosts(), "pi")
	if found := FindStray(spec, f.env); len(found) != 0 {
		t.Fatalf("the plugin directory entry is not stray: %+v", found)
	}
	if changed, err := RemoveStray(spec, f.env); err != nil || len(changed) != 0 {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
}

func TestAProgramIsReachedByReadingItsLinks(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(base, "packages", "releases", "0.179.0", "bin", "codex.exe")
	writeFixtureFile(t, exe, "")
	if err := os.MkdirAll(filepath.Join(base, "Programs"), 0o755); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		filepath.Join(base, "packages", "current"): filepath.Join("releases", "0.179.0"),
		filepath.Join(base, "Programs", "bin"):     filepath.Join(base, "packages", "current", "bin"),
		filepath.Join(base, "loop"):                "loop",
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	if got := followLinks(filepath.Join(base, "Programs", "bin", "codex.exe")); got != exe {
		t.Fatalf("the links lead to %q, want %q", got, exe)
	}
	if got := reachableProgram(filepath.Join(base, "loop", "codex.exe")); got != "" {
		t.Fatalf("a loop leads to %q", got)
	}
}

func TestCodexPackagesAreLookedForInCodexHome(t *testing.T) {
	f := newHostFixture(t)
	codexHome := t.TempDir()
	f.env.ConfigRoots = map[string]string{".codex": codexHome}
	elsewhere := filepath.Join(f.home, ".codex", "packages", "standalone", "releases", "0.99.0", "bin", "codex.exe")
	exe := filepath.Join(codexHome, "packages", "standalone", "releases", "0.179.0", "bin", "codex.exe")
	writeFixtureFile(t, elsewhere, "")
	writeFixtureFile(t, exe, "")
	if got := stateOf(t, "codex", f).Binary; got != exe {
		t.Fatalf("binary = %q, want %q", got, exe)
	}
}

func TestTheRegistrationPathPutsTheChosenProgramBeforeALeftover(t *testing.T) {
	f := newHostFixture(t)
	leftover := filepath.Join(f.home, "AppData", "Local", "OpenAI", "Codex", "bin", "codex.exe")
	exe := filepath.Join(f.home, ".codex", "packages", "standalone", "releases", "0.179.0", "bin", "codex.exe")
	writeFixtureFile(t, leftover, "")
	writeFixtureFile(t, exe, "")
	t.Setenv("PATH", filepath.Dir(leftover))
	f.env.LookPath = func(string) (string, error) { return leftover, nil }
	want := filepath.Dir(exe) + string(os.PathListSeparator) + filepath.Dir(leftover)
	if path, unselected := RegistrationPath(f.env); path != want || len(unselected) != 0 {
		t.Fatalf("path = %q, want %q; unselected %+v", path, want, unselected)
	}
}

func TestAProgramOfTheWorkingDirectoryIsNotTaken(t *testing.T) {
	f := newHostFixture(t)
	exe := filepath.Join(f.home, ".codex", "packages", "standalone", "releases", "0.179.0", "bin", "codex.exe")
	writeFixtureFile(t, exe, "")
	f.env.LookPath = func(string) (string, error) { return "codex.exe", exec.ErrDot }
	if got := stateOf(t, "codex", f).Binary; got != exe {
		t.Fatalf("binary = %q, want %q", got, exe)
	}
}

func TestTheRegistrationPathNamesACodexThatCannotBeSelected(t *testing.T) {
	f := newHostFixture(t)
	for _, family := range []string{"standalone", "app-server-daemon"} {
		writeFixtureFile(t, filepath.Join(f.home, ".codex", "packages", family, "current", "bin", "codex.exe"), "")
	}
	leftover := filepath.Join(f.home, "AppData", "Local", "OpenAI", "Codex", "bin", "codex.exe")
	writeFixtureFile(t, leftover, "")
	t.Setenv("PATH", filepath.Dir(leftover)+string(os.PathListSeparator)+"/usr/bin")
	f.env.LookPath = func(string) (string, error) { return leftover, nil }
	path, unselected := RegistrationPath(f.env)
	if path != "/usr/bin" || len(unselected) != 1 || unselected[0].ID != "codex" || !strings.Contains(unselected[0].Reason, "put the intended codex on PATH") {
		t.Fatalf("path %q, unselected %+v", path, unselected)
	}
}

func TestACurrentWhoseReleaseIsGoneStillNamesItsFamily(t *testing.T) {
	f := newHostFixture(t)
	packages := filepath.Join(f.home, ".codex", "packages")
	release := filepath.Join(packages, "standalone", "releases", "0.179.0-x86_64-pc-windows-msvc", "bin", "codex.exe")
	writeFixtureFile(t, release, "")
	if err := os.Symlink(filepath.Join("releases", "0.178.0"), filepath.Join(packages, "standalone", "current")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	if got := stateOf(t, "codex", f); got.Binary != followLinks(release) && got.Binary != release {
		t.Fatalf("binary = %q (%s), want the family's newest release %q", got.Binary, got.Reason, release)
	}
	writeFixtureFile(t, filepath.Join(packages, "app-server-daemon", "current", "bin", "codex.exe"), "")
	if got := stateOf(t, "codex", f); got.Binary != "" || !strings.Contains(got.Reason, "put the intended codex on PATH") {
		t.Fatalf("another family was taken instead: %+v", got)
	}
}

func TestCodexProgramSelection(t *testing.T) {
	const (
		legacy       = "AppData/Local/OpenAI/Codex/bin/codex.exe"
		stale        = ".codex/packages/standalone/releases/0.99.0/bin/codex.exe"
		release      = ".codex/packages/standalone/releases/0.179.0-x86_64-pc-windows-msvc/bin/codex.exe"
		preview      = ".codex/packages/standalone/releases/0.180.0-alpha.1-x86_64-pc-windows-msvc/bin/codex.exe"
		command      = "AppData/Local/Programs/OpenAI/Codex/bin/codex.exe"
		current      = ".codex/packages/standalone/current/bin/codex.exe"
		otherRelease = ".codex/packages/app-server-daemon/releases/1.0.0/bin/codex.exe"
		otherCurrent = ".codex/packages/app-server-daemon/current/bin/codex.exe"
	)
	tests := []struct {
		name    string
		places  []string
		want    string
		blocked string
		problem bool
		onPath  string
	}{
		{name: "legacy without packages", places: []string{legacy}, want: legacy},
		{name: "version beats stale timestamp", places: []string{legacy, release, stale}, want: release},
		{name: "a preview is not the newest stable release", places: []string{release, preview}, want: release},
		{name: "the installer's command settles two families", places: []string{legacy, otherCurrent, current, command}, want: command},
		{name: "current beats archives", places: []string{release, otherRelease, current, stale}, want: current},
		{name: "competing family releases", places: []string{legacy, release, otherRelease}, problem: true},
		{name: "competing family currents", places: []string{legacy, current, otherCurrent}, problem: true},
		{name: "PATH beats ambiguity", places: []string{current, otherCurrent}, onPath: "/opt/tools/codex"},
		{name: "a leftover on PATH does not hide the package", places: []string{legacy, release}, onPath: legacy, want: release},
		{name: "a leftover on PATH does not settle an ambiguity", places: []string{legacy, current, otherCurrent}, onPath: legacy, problem: true},
		{name: "a leftover on PATH is used when no package is installed", places: []string{legacy}, onPath: legacy, want: legacy},
		{name: "unusable current limits fallback to its family", places: []string{release, otherRelease}, blocked: current, want: release},
		{name: "unusable current without matching release refuses legacy", places: []string{legacy, otherRelease}, blocked: current, problem: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostFixture(t)
			if tc.onPath != "" {
				on := tc.onPath
				if !strings.HasPrefix(on, "/") {
					on = filepath.Join(f.home, filepath.FromSlash(on))
				}
				f.env.LookPath = func(string) (string, error) { return on, nil }
			}
			for i, place := range tc.places {
				p := filepath.Join(f.home, filepath.FromSlash(place))
				writeFixtureFile(t, p, "")
				when := time.Unix(int64(1000+i), 0)
				if err := os.Chtimes(p, when, when); err != nil {
					t.Fatal(err)
				}
			}
			if tc.blocked != "" {
				if err := os.MkdirAll(filepath.Join(f.home, filepath.FromSlash(tc.blocked)), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			got := stateOf(t, "codex", f)
			if tc.problem {
				if got.Binary != "" || got.State != StateAbsent || !strings.Contains(got.Reason, "put the intended codex on PATH") {
					t.Fatalf("ambiguous installation did not produce an actionable status: %+v", got)
				}
				op, err := RunHostOperation(DefaultHosts(), f.env, OpRefresh, HostOperationOptions{Only: []string{"codex"}, Confirm: true})
				if err != nil || op.Status != "failed" || len(f.runner.calls) != 0 || len(op.Steps) != 1 || op.Steps[0].Status != "failed" {
					t.Fatalf("ambiguous refresh: %+v, calls %v, err %v", op, f.runner.calls, err)
				}
				return
			}
			want := tc.onPath
			if tc.want != "" {
				want = filepath.Join(f.home, filepath.FromSlash(tc.want))
			}
			if got.Binary != want && got.Binary != followLinks(want) {
				t.Fatalf("binary = %q, want %q", got.Binary, want)
			}
		})
	}
}
