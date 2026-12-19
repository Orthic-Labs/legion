package lgtask

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

// statsFixture writes the store rows and the decision-model log that the
// Python bin/lg-stats outputs below were captured from. Ages are relative to
// the test clock (1_800_000_000), like the capture's time.time().
func statsFixture(t *testing.T, te *testEnv) {
	t.Helper()
	const hour, day = 3600, 86400
	now := te.Env.now().Unix()
	ctx := te.Env.ctx()
	st, err := state.OpenRepo(ctx, te.Env.Driver, te.Env.Home, te.Env.Project())
	if err != nil {
		t.Fatal(err)
	}
	events := []struct {
		kind string
		age  int64
		data string
	}{
		{"squeeze", 2 * hour, `{"saved": 1234567}`}, {"squeeze", 2 * hour, `{"saved": 3}`},
		{"squeeze", 3 * day, `{"saved": 8900}`}, {"squeeze", 30 * day, `{"saved": 100}`},
		{"gate", 2 * hour, `{"decision": "deny", "code": "push_policy"}`}, {"gate", 2 * hour, `{"decision": "deny", "code": "push_policy"}`},
		{"gate", 2 * hour, `{"decision": "allow"}`}, {"gate", 3 * day, `{"decision": "deny", "code": "alpha"}`},
		{"route", 2 * hour, `{}`}, {"route", 2 * hour, `{}`}, {"loop", 3 * day, `{}`}, {"budget", 30 * day, `{}`},
		{"stop_unverified", 2 * hour, `{}`}, {"screen", 2 * hour, `{}`},
		{"edit", 2 * hour, `{}`}, {"edit", 2 * hour, `{}`}, {"edit", 2 * hour, `{}`},
		{"model_switch", 3 * day, `{}`}, {"run_halt_deny", 2 * hour, `{}`},
		{"raw_build_seen", 2 * hour, `{}`}, {"raw_build_seen", 2 * hour, `{}`},
	}
	for _, ev := range events {
		if _, err := st.Exec(ctx, "events", "INSERT INTO events (ts, kind, data_json) VALUES (?, ?, ?)", now-ev.age, ev.kind, ev.data); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()

	user, err := state.OpenUser(ctx, te.Env.Driver, te.Env.Home)
	if err != nil {
		t.Fatal(err)
	}
	for _, he := range []struct {
		age  int64
		repo string
	}{{2 * hour, te.Env.Project()}, {2 * hour, te.Env.Project()}, {30 * day, te.Env.Project()}, {2 * hour, "/elsewhere"}} {
		if _, err := user.Exec(ctx, "dispatcher", "INSERT INTO hook_errors (ts, harness, event, module, repo, op_class, error, outcome) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			now-he.age, "h", "e", "m", he.repo, "other", "x", "allowed"); err != nil {
			t.Fatal(err)
		}
	}
	user.Close()

	rec := func(age int64, rest string) string { return fmt.Sprintf(`{"ts": %d, %s}`, now-age, rest) }
	lines := []string{
		rec(2*hour, `"ms": 100, "cost": 0.0012, "label": "router"`),
		rec(2*hour, `"ms": 300, "cost": 0.0034`),
		rec(2*hour, `"ms": 200, "cost": 0.5, "label": "router"`),
		"not json", "",
		rec(2*hour, `"cache": true`),
		rec(2*hour, `"error": "boom"`),
		rec(3*day, `"ms": 900, "cost": 1.0`),
		rec(2*hour, `"shadow": true, "label": "stop", "answers": {"done": {"p": 0.9}, "risky": {"p": 0.1}, "kind": {"choice": "fix"}}`),
		rec(2*hour, `"shadow": true, "label": "stop", "answers": {"done": {"p": 0.5}, "risky": {"p": 0.1}, "kind": {"choice": "feat"}}`),
		rec(2*hour, `"shadow": true, "label": "stop", "answers": {"done": {"p": 0.95}, "kind": {"choice": "fix"}, "depth": {"level": "L2"}}`),
		rec(5*hour, `"shadow": true, "label": "stop", "answers": {"done": {"p": 0.85}, "depth": {"level": "L1"}}`),
		rec(3*day, `"shadow": true, "label": "stop", "answers": {"done": {"p": 0.1}}`),
	}
	for _, l := range lines {
		if l != "" && l != "not json" {
			var probe map[string]any
			if err := json.Unmarshal([]byte(l), &probe); err != nil {
				t.Fatalf("fixture line %q: %v", l, err)
			}
		}
	}
	dir := filepath.Join(te.Env.Home, ".legion", "cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "decide-usage.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

const statsLabelLines = "router hints: 2\n" +
	"loop nudges: 1\n" +
	"scope-budget nudges: 1\n" +
	"stops allowed unverified: 1\n" +
	"injection flags: 1\n" +
	"edit guards: 3\n" +
	"model-switch prompts: 1\n" +
	"run halts and dedupes: 1\n" +
	"raw builds seen: 2\n"

// TestStatsMatchesPython pins bin/lg-stats output, captured from the Python
// tool on the same fixture: thousands separators, sorted gate counts, every
// label line, the --since cut-offs, hook errors, the decision-model summary
// and the shadow tally (ties keep first-seen order).
func TestStatsMatchesPython(t *testing.T) {
	te := newTestEnv(t)
	statsFixture(t, te)

	all := "squeeze: 4 outputs, 1,243,570 chars removed (~310,892 tokens kept out of context)\n" +
		"gate: allow/-=1, deny/alpha=1, deny/push_policy=2\n" +
		statsLabelLines +
		"hook errors (failed open or denied): 3\n" +
		"decision model: 9 calls, 1 cache hits, 1 errors, p50 300 ms, reported $1.5046\n" +
		"shadow mode: 5 answers logged, none acted on\n" +
		"  stop/depth: L2=1, L1=1\n" +
		"  stop/done: yes=3, unsure=1, no=1\n" +
		"  stop/kind: fix=2, feat=1\n" +
		"  stop/risky: no=2\n"
	for _, args := range [][]string{nil, {"--shadow"}} {
		if got := te.mustRun(t, RunStats, args...); got != all {
			t.Fatalf("lg-stats %v:\n got %q\nwant %q", args, got, all)
		}
	}

	day := "squeeze: 2 outputs, 1,234,570 chars removed (~308,642 tokens kept out of context)\n" +
		"gate: allow/-=1, deny/push_policy=2\n" +
		"router hints: 2\n" +
		"stops allowed unverified: 1\n" +
		"injection flags: 1\n" +
		"edit guards: 3\n" +
		"run halts and dedupes: 1\n" +
		"raw builds seen: 2\n" +
		"hook errors (failed open or denied): 2\n" +
		"decision model: 7 calls, 1 cache hits, 1 errors, p50 200 ms, reported $0.5046\n" +
		"shadow mode: 4 answers logged, none acted on\n" +
		"  stop/depth: L2=1, L1=1\n" +
		"  stop/done: yes=3, unsure=1\n" +
		"  stop/kind: fix=2, feat=1\n" +
		"  stop/risky: no=2\n"
	if got := te.mustRun(t, RunStats, "--since", "24h"); got != day {
		t.Fatalf("--since 24h:\n got %q\nwant %q", got, day)
	}
	if got := te.mustRun(t, RunStats, "--since", "24h", "--shadow"); got != day {
		t.Fatalf("--since 24h --shadow:\n got %q\nwant %q", got, day)
	}

	week := "squeeze: 3 outputs, 1,243,470 chars removed (~310,867 tokens kept out of context)\n" +
		"gate: allow/-=1, deny/alpha=1, deny/push_policy=2\n" +
		"router hints: 2\n" +
		"loop nudges: 1\n" +
		"stops allowed unverified: 1\n" +
		"injection flags: 1\n" +
		"edit guards: 3\n" +
		"model-switch prompts: 1\n" +
		"run halts and dedupes: 1\n" +
		"raw builds seen: 2\n" +
		"hook errors (failed open or denied): 2\n" +
		"decision model: 9 calls, 1 cache hits, 1 errors, p50 300 ms, reported $1.5046\n" +
		"shadow mode: 5 answers logged, none acted on\n" +
		"  stop/depth: L2=1, L1=1\n" +
		"  stop/done: yes=3, unsure=1, no=1\n" +
		"  stop/kind: fix=2, feat=1\n" +
		"  stop/risky: no=2\n"
	if got := te.mustRun(t, RunStats, "--since", "7d"); got != week {
		t.Fatalf("--since 7d:\n got %q\nwant %q", got, week)
	}
}

// TestStatsEmpty pins the output with no store rows, no hook errors and no
// decision-model log: the squeeze line alone, with or without --shadow.
func TestStatsEmpty(t *testing.T) {
	te := newTestEnv(t)
	want := "squeeze: 0 outputs, 0 chars removed (~0 tokens kept out of context)\n"
	for _, args := range [][]string{nil, {"--shadow"}} {
		if got := te.mustRun(t, RunStats, args...); got != want {
			t.Fatalf("lg-stats %v: got %q want %q", args, got, want)
		}
	}
}

func TestStatsHelp(t *testing.T) {
	te := newTestEnv(t)
	want := "legion stats            this project: squeezes, gate verdicts, router hints, loop nudges, stop blocks, hook errors, decision-model usage\n" +
		"legion stats --since 24h | 7d\n" +
		"legion stats --shadow   what the decision model would have decided while in shadow mode\n"
	for _, flag := range []string{"--help", "-h"} {
		if got := te.mustRun(t, RunStats, flag); got != want {
			t.Fatalf("%s: got %q", flag, got)
		}
	}
}

func TestStatsCommas(t *testing.T) {
	cases := map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1234: "-1,234", -5: "-5"}
	for n, want := range cases {
		if got := statsCommas(n); got != want {
			t.Errorf("statsCommas(%d) = %q, want %q", n, got, want)
		}
	}
	// Python's saved // 4 floors toward negative infinity.
	if floorDiv(-5, 4) != -2 || floorDiv(5, 4) != 1 || floorDiv(-8, 4) != -2 {
		t.Errorf("floorDiv is not floor division")
	}
}
