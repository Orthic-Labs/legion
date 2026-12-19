package lgtask

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/state"
)

// testEnv is an Env on temporary directories with a controllable environment.
type testEnv struct {
	*Env
	out, errOut *bytes.Buffer
	vars        map[string]string
	proj        string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	te := &testEnv{out: &bytes.Buffer{}, errOut: &bytes.Buffer{}, vars: map[string]string{}, proj: t.TempDir()}
	home := t.TempDir()
	te.Env = &Env{
		Stdin:         strings.NewReader(""),
		Stdout:        te.out,
		Stderr:        te.errOut,
		Getenv:        func(k string) string { return te.vars[k] },
		Cwd:           te.proj,
		Home:          home,
		Driver:        &sqlite.Driver{},
		Terminal:      func() bool { return false },
		StdinTerminal: func() bool { return false },
		Decider:       UnavailableDecider{},
		Classifier:    UnavailableClassifier{},
		Now:           func() time.Time { return time.Unix(1_800_000_000, 0) },
	}
	return te
}

func (te *testEnv) reset() { te.out.Reset(); te.errOut.Reset() }

func TestParseArgs(t *testing.T) {
	spec := cmdSpec{
		Pos: []posSpec{{Dest: "title"}},
		Opts: []optSpec{
			{Dest: "accept", Flags: []string{"--accept"}, Kind: kindAppend},
			{Dest: "force", Flags: []string{"--force"}, Kind: kindFlag},
			{Dest: "run", Flags: []string{"--run"}, Kind: kindValue, Type: "int"},
			{Dest: "mode", Flags: []string{"--mode"}, Kind: kindValue, Choices: []string{"a", "b"}},
		},
	}
	tests := []struct {
		name    string
		args    []string
		wantErr string
		check   func(*testing.T, *parsedArgs)
	}{
		{name: "positional and repeatable", args: []string{"title", "--accept", "x", "--accept=y", "--force"}, check: func(t *testing.T, p *parsedArgs) {
			if p.Str("title") != "title" || !p.Flag("force") || strings.Join(p.List("accept"), ",") != "x,y" {
				t.Fatalf("parsed %+v", p)
			}
		}},
		{name: "int option", args: []string{"t", "--run", "42"}, check: func(t *testing.T, p *parsedArgs) {
			if p.Int("run") != 42 {
				t.Fatalf("run = %d", p.Int("run"))
			}
		}},
		{name: "negative int is a value", args: []string{"t", "--run", "-3"}, check: func(t *testing.T, p *parsedArgs) {
			if p.Int("run") != -3 {
				t.Fatalf("run = %d", p.Int("run"))
			}
		}},
		{name: "missing positional", args: []string{"--force"}, wantErr: "the following arguments are required: title"},
		{name: "bad int", args: []string{"t", "--run", "x"}, wantErr: "invalid int value"},
		{name: "bad choice", args: []string{"t", "--mode", "z"}, wantErr: "invalid choice"},
		{name: "unknown option", args: []string{"t", "--nope"}, wantErr: "unrecognized arguments"},
		{name: "option without value", args: []string{"t", "--accept"}, wantErr: "expected one argument"},
		{name: "flag with value", args: []string{"t", "--force=1"}, wantErr: "ignored explicit argument"},
		{name: "extra positional", args: []string{"a", "b"}, wantErr: "unrecognized arguments: b"},
		{name: "abbreviation refused", args: []string{"t", "--for"}, wantErr: "unrecognized arguments"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p, err := parseArgs(tc.args, spec)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tc.check(t, p)
		})
	}
}

func TestTypeOK(t *testing.T) {
	tests := []struct {
		tag   string
		value any
		want  bool
	}{
		{"enum:local|managed", "local", true},
		{"enum:local|managed", "other", false},
		{"enum:local|managed", 3, false},
		{"liststr?", nil, true},
		{"liststr?", []any{"a", "b"}, true},
		{"liststr?", []any{"a", 1}, false},
		{"liststr?", "a", false},
	}
	for _, tc := range tests {
		if got := TypeOK(tc.tag, tc.value); got != tc.want {
			t.Errorf("TypeOK(%q, %#v) = %v, want %v", tc.tag, tc.value, got, tc.want)
		}
	}
}

func TestLoadConfigLayersAndProblems(t *testing.T) {
	te := newTestEnv(t)
	writeJSON := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Defaults with no files: nothing is ignored.
	cfg, problems := te.LoadConfig(te.proj)
	if len(problems.InvalidFiles)+len(problems.InvalidKeys)+len(problems.UnknownKeys) != 0 || problems.ManagedInvalid {
		t.Fatalf("clean config reported %+v", problems)
	}
	if got := state.CfgGet(cfg, "signer.mode", ""); got != "unsigned" {
		t.Fatalf("default signer.mode = %v", got)
	}
	// The repository layer overrides the user layer; bad entries are ignored and named.
	writeJSON(te.UserConfigPath(), `{"ladder": {"mode": "local"}, "nonsense": 1}`)
	writeJSON(RepoConfigPath(te.proj), `{"signer": {"mode": "bogus"}, "ladder": {"mode": "managed"}}`)
	cfg, problems = te.LoadConfig(te.proj)
	if !contains(problems.InvalidKeys, "signer.mode") {
		t.Errorf("signer.mode not reported invalid: %+v", problems)
	}
	if !contains(problems.UnknownKeys, "nonsense") {
		t.Errorf("nonsense not reported unknown: %+v", problems)
	}
	if !problems.ManagedInvalid {
		t.Errorf("managed mode without verdict and receipts must be reported")
	}
	if got := state.CfgGet(cfg, "ladder.mode", ""); got != "local" {
		t.Errorf("an invalid managed ladder must fall back to local, got %v", got)
	}
	if signerMode(cfg) != "unsigned" {
		t.Errorf("an invalid signer.mode must leave the host unsigned")
	}
	// A file that is not JSON is named and ignored.
	writeJSON(RepoConfigPath(te.proj), `{not json`)
	_, problems = te.LoadConfig(te.proj)
	if len(problems.InvalidFiles) != 1 || problems.InvalidFiles[0] != RepoConfigPath(te.proj) {
		t.Errorf("invalid file not reported: %+v", problems)
	}
}

// TestOrdersListIsScopedToTheCallingSession is the two-session test of issue
// #181: an order captured in one session is never visible to another.
func TestOrdersListIsScopedToTheCallingSession(t *testing.T) {
	te := newTestEnv(t)
	ctx := context.Background()
	repo := state.RepoScopeKey(te.Project(), state.GitCommonDir(te.Project()))
	st, err := state.OpenUser(ctx, te.Driver, te.Home)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.EnsureOrderScope(ctx, st); err != nil {
		t.Fatal(err)
	}
	for _, o := range []state.Order{
		{T: 1, Session: "sess-a", Repo: repo, Text: "alpha order for A"},
		{T: 2, Session: "sess-b", Repo: repo, Text: "beta order for B"},
		{T: 3, Session: "sess-a", Repo: "0123456789abcdef", Text: "alpha order in another repository"},
	} {
		if _, err := state.InsertOrder(ctx, st, state.OrdersWriter, o); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()

	tests := []struct {
		name         string
		session      string
		args         []string
		want, forbid []string
	}{
		{"session A here", "sess-a", []string{"list", "--here"}, []string{"alpha order for A", "session sess-a"}, []string{"beta order for B", "another repository"}},
		{"session B here", "sess-b", []string{"list", "--here"}, []string{"beta order for B", "session sess-b"}, []string{"alpha order for A"}},
		{"unrelated session here", "sess-c", []string{"list", "--here"}, []string{"no standing orders"}, []string{"alpha", "beta"}},
		{"owner sees all with a scope shown", "", []string{"list"}, []string{"alpha order for A", "beta order for B", "session sess-b, repo " + repo}, nil},
		{"session filter", "", []string{"list", "--session", "sess-b"}, []string{"beta order for B"}, []string{"alpha"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			te.reset()
			te.vars["CLAUDE_SESSION_ID"] = tc.session
			if code := RunOrders(te.Env, tc.args); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, te.errOut.String())
			}
			out := te.out.String()
			for _, w := range tc.want {
				if !strings.Contains(out, w) {
					t.Errorf("output lacks %q:\n%s", w, out)
				}
			}
			for _, f := range tc.forbid {
				if strings.Contains(out, f) {
					t.Errorf("output must not contain %q:\n%s", f, out)
				}
			}
		})
	}
}

func TestOrdersDropVerbs(t *testing.T) {
	te := newTestEnv(t)
	ctx := context.Background()
	st, err := state.OpenUser(ctx, te.Driver, te.Home)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.EnsureOrderScope(ctx, st); err != nil {
		t.Fatal(err)
	}
	id, err := state.InsertOrder(ctx, st, state.OrdersWriter, state.Order{T: 1, Session: "s", Text: "keep it short"})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()

	te.reset()
	if code := RunOrders(te.Env, []string{"drop", itoa(id)}); code != 2 || !strings.Contains(te.errOut.String(), "runs from your own terminal") {
		t.Fatalf("drop away from a terminal must be refused: exit %d, stderr %q", code, te.errOut.String())
	}
	te.Env.Terminal = func() bool { return true }
	te.reset()
	if code := RunOrders(te.Env, []string{"drop", "999"}); code != 3 || !strings.Contains(te.errOut.String(), "not live: #999") {
		t.Fatalf("dropping an absent order: exit %d, stderr %q", code, te.errOut.String())
	}
	te.reset()
	if code := RunOrders(te.Env, []string{"show", "x"}); code != 2 {
		t.Fatalf("show with a bad number: exit %d", code)
	}
	te.reset()
	if code := RunOrders(te.Env, []string{"bogus"}); code != 2 {
		t.Fatalf("unknown verb: exit %d", code)
	}
	te.reset()
	if code := RunOrders(te.Env, []string{"drop", itoa(id)}); code != 0 || !strings.Contains(te.out.String(), "dropped #"+itoa(id)) {
		t.Fatalf("drop: exit %d, out %q, err %q", code, te.out.String(), te.errOut.String())
	}
	te.reset()
	if code := RunOrders(te.Env, []string{"drop", itoa(id)}); code != 3 {
		t.Fatalf("dropping twice must fail, exit %d", code)
	}
	te.reset()
	if code := RunOrders(te.Env, []string{"list"}); code != 0 || !strings.Contains(te.out.String(), "no standing orders") {
		t.Fatalf("list after drop: exit %d, out %q", code, te.out.String())
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestTaskArgumentErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		err  string
	}{
		{"no command", nil, 2, "usage: legion task"},
		{"unknown command", []string{"frobnicate"}, 2, "invalid choice"},
		{"new without a title", []string{"new"}, 2, "the following arguments are required: title"},
		{"intent without its options", []string{"intent"}, 2, "required"},
		{"after-failure bad run", []string{"after-failure", "--run", "x", "--issue", "i", "--cause", "c"}, 2, "invalid int value"},
		{"finding bad subcommand", []string{"finding", "zap"}, 2, "invalid choice"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			te := newTestEnv(t)
			if code := RunTask(te.Env, tc.args); code != tc.code {
				t.Fatalf("exit %d, want %d (stderr %q)", code, tc.code, te.errOut.String())
			}
			if !strings.Contains(te.errOut.String(), tc.err) {
				t.Fatalf("stderr %q lacks %q", te.errOut.String(), tc.err)
			}
		})
	}
}

func TestTaskListOnAnEmptyRepository(t *testing.T) {
	te := newTestEnv(t)
	if code := RunTask(te.Env, []string{"list"}); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, te.errOut.String())
	}
	if te.out.Len() != 0 {
		t.Fatalf("an empty repository lists nothing, got %q", te.out.String())
	}
}

func TestDoctorReport(t *testing.T) {
	te := newTestEnv(t)
	te.PluginRoot = t.TempDir() // no hooks/hooks.json: wiring is an error
	code := RunDoctor(te.Env, nil)
	out := te.out.String()
	if code != 1 {
		t.Fatalf("a plugin root without hooks.json must fail, exit %d:\n%s", code, out)
	}
	for _, want := range []string{"runtime", "error", "wiring", "hooks/hooks.json", "signer", "lg-doctor: "} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "python") {
		t.Errorf("the Go doctor must not check Python:\n%s", out)
	}
}

func TestDoctorWiringChecksEveryEvent(t *testing.T) {
	root := t.TempDir()
	events := map[string]any{}
	for _, name := range doctorClaudeEvents {
		events[name] = []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "legion-hook claude " + name}}}}
	}
	write := func(hooks map[string]any) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, "hooks"), 0o755); err != nil {
			t.Fatal(err)
		}
		text := state.PyJSON(state.OMap{{Key: "hooks", Value: hooks}}, state.DefaultStyle)
		if err := os.WriteFile(filepath.Join(root, "hooks", "hooks.json"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	te := newTestEnv(t)
	te.PluginRoot = root

	rep := &doctorReport{}
	write(events)
	te.doctorWiring(rep)
	if len(rep.rows) != 1 || rep.rows[0].Level != "ok" {
		t.Fatalf("full wiring: %+v", rep.rows)
	}

	rep = &doctorReport{}
	delete(events, "Stop")
	events["PreToolUse"] = []any{map[string]any{"hooks": []any{map[string]any{"command": "python run.py"}}}}
	write(events)
	te.doctorWiring(rep)
	if rep.errors() != 2 {
		t.Fatalf("a missing event and a hook not calling legion-hook are two errors: %+v", rep.rows)
	}
}

func TestDoctorJSON(t *testing.T) {
	te := newTestEnv(t)
	te.PluginRoot = ""
	code := RunDoctor(te.Env, []string{"--json"})
	out := strings.TrimSpace(te.out.String())
	if !strings.HasPrefix(out, `{"ok": `) || !strings.Contains(out, `"checks": [`) || !strings.Contains(out, `"area": "runtime"`) {
		t.Fatalf("unexpected JSON shape (exit %d): %s", code, out)
	}
	decoded, err := state.DecodeJSON(out)
	if err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	obj, _ := decoded.(map[string]any)
	if ok, _ := obj["ok"].(bool); ok != (code == 0) {
		t.Fatalf("ok=%v disagrees with exit %d", ok, code)
	}
}

func TestDoctorHookErrors(t *testing.T) {
	te := newTestEnv(t)
	ctx := context.Background()
	user, err := state.OpenUser(ctx, te.Driver, te.Home)
	if err != nil {
		t.Fatal(err)
	}
	now := te.now().Unix()
	for _, row := range []struct {
		ts      int64
		outcome string
	}{{now - 10, "denied"}, {now - 3*86400, "denied"}} {
		if _, err := user.DB.ExecContext(ctx,
			"INSERT INTO hook_errors (ts, harness, event, module, op_class, error, outcome) VALUES (?, 'claude', 'Stop', 'm', 'read', 'boom', ?)",
			row.ts, row.outcome); err != nil {
			t.Fatal(err)
		}
	}
	user.Close()

	rep := &doctorReport{}
	te.doctorErrors(rep)
	if len(rep.rows) < 2 || rep.rows[0].Level != "error" || !strings.Contains(rep.rows[0].Text, "1 hook error(s)") {
		t.Fatalf("only the error inside the last day counts: %+v", rep.rows)
	}
	if rep.rows[1].Level != "info" || !strings.Contains(rep.rows[1].Text, "Stop/m [read] denied: boom") {
		t.Fatalf("detail row: %+v", rep.rows[1])
	}
}

func TestSamePath(t *testing.T) {
	dir := t.TempDir()
	if !samePath(dir, filepath.Join(dir, "x", "..")) {
		t.Errorf("a path equals its cleaned form")
	}
	if samePath(dir, filepath.Join(dir, "x")) {
		t.Errorf("different paths compared equal")
	}
}

func TestGuardUnknownCommandAndHelp(t *testing.T) {
	te := newTestEnv(t)
	if code := RunGuard(te.Env, []string{"nope"}); code != 2 {
		t.Fatalf("unknown guard command: exit %d", code)
	}
	te.reset()
	if code := RunGuard(te.Env, []string{"--help"}); code != 0 || te.out.Len() == 0 {
		t.Fatalf("guard help: exit %d", code)
	}
}
