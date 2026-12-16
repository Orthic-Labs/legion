package evidence

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
	"modernc.org/sqlite"
)

// stubEnv answers repository questions from fields; everything else is GitEnv
// and finds nothing in a directory that is not a repository.
type stubEnv struct {
	ladder.GitEnv
	home, head, headTree, tree string
}

func (s *stubEnv) Home() string                         { return s.home }
func (s *stubEnv) HeadSHA(string) string                { return s.head }
func (s *stubEnv) HeadTree(string) string               { return s.headTree }
func (s *stubEnv) MergeBase(string) string              { return s.head }
func (s *stubEnv) ChangedPaths(string, string) []string { return nil }
func (s *stubEnv) ChangedLines(string, string) int      { return 0 }
func (s *stubEnv) DirtyPaths(string) []string           { return nil }
func (s *stubEnv) Git(string, ...string) string         { return "" }
func (s *stubEnv) WorktreeTree(string, []string) string { return s.tree }
func (s *stubEnv) CurrentBranch(string) string          { return "main" }

type stores struct {
	task, verify *lifecycle.Store
}

func openStores(t *testing.T) stores {
	t.Helper()
	ctx := context.Background()
	st, err := state.CreateOrOpenRepo(ctx, &sqlite.Driver{}, state.HostPlatform(), t.TempDir(), t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return stores{task: lifecycle.Wrap(ctx, st, "lg-task"), verify: lifecycle.Wrap(ctx, st, "lg-verify")}
}

func legacyCfg(cmd string) map[string]any {
	return map[string]any{
		"ladder": map[string]any{"mode": "local"},
		"push":   map[string]any{"policy": "by_depth", "qualification": "local"},
		"verify": map[string]any{
			"timeout_s": 30, "ignore": []any{"*.md"},
			"commands": []any{map[string]any{"name": "check", "cmd": cmd, "rung": 0, "compiles": false}},
		},
	}
}

func TestPolicyDigest(t *testing.T) {
	base := map[string]any{
		"ladder": map[string]any{"mode": "local"}, "push": map[string]any{"policy": "by_depth"},
		"receipt": map[string]any{"verify_cmd": []any{"x"}, "pins": map[string]any{"key_id": "a"}},
		"verify":  map[string]any{"commands": []any{}},
	}
	d := PolicyDigest(base)
	if len(d) != 64 {
		t.Fatalf("digest %q", d)
	}
	pinsChanged := map[string]any{
		"ladder": base["ladder"], "push": base["push"], "verify": base["verify"],
		"receipt": map[string]any{"verify_cmd": []any{"x"}, "pins": map[string]any{"key_id": "b"}},
	}
	if PolicyDigest(pinsChanged) != d {
		t.Fatal("receipt pins must not change the policy digest")
	}
	verifyChanged := map[string]any{
		"ladder": base["ladder"], "push": base["push"], "receipt": base["receipt"],
		"verify": map[string]any{"commands": []any{"make"}},
	}
	if PolicyDigest(verifyChanged) == d {
		t.Fatal("verify.commands must change the policy digest")
	}
	unrelated := map[string]any{"ladder": base["ladder"], "push": base["push"], "receipt": base["receipt"], "verify": base["verify"], "router": map[string]any{"enabled": false}}
	if PolicyDigest(unrelated) != d {
		t.Fatal("unrelated keys changed the digest")
	}
}

func TestEnvDigest(t *testing.T) {
	proj := t.TempDir()
	cfg := map[string]any{"budget": map[string]any{"dedupe_env": []any{"LEGION_TEST_ENV_DIGEST"}}}
	empty := EnvDigest(proj, cfg)
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(proj, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name   string
		mutate func()
	}{
		{"toolchain file", func() { write("rust-toolchain.toml", "[toolchain]\nchannel = \"1.80\"\n") }},
		{"nvmrc", func() { write(".nvmrc", "20\n") }},
		{"package manager", func() { write("package.json", `{"packageManager":"pnpm@9"}`) }},
		{"requires-python", func() { write("pyproject.toml", "[project]\nrequires-python = \">=3.11\"\n") }},
		{"watched variable", func() { t.Setenv("LEGION_TEST_ENV_DIGEST", "1") }},
	}
	last := empty
	for _, tc := range tests {
		tc.mutate()
		got := EnvDigest(proj, cfg)
		if got == last {
			t.Errorf("%s did not change the env digest", tc.name)
		}
		last = got
	}
	write("package.json", `{"packageManager":"pnpm@9","scripts":{"x":"y"}}`)
	if EnvDigest(proj, cfg) != last {
		t.Error("unrelated package.json fields changed the env digest")
	}
}

func TestFreshness(t *testing.T) {
	tests := []struct {
		cfg  map[string]any
		want int64
	}{
		{nil, 86400},
		{map[string]any{"ladder": map[string]any{"freshness_s": json.Number("60")}}, 60},
		{map[string]any{"ladder": map[string]any{"freshness_s": 120}}, 120},
		{map[string]any{"ladder": map[string]any{"freshness_s": 0}}, 86400},
		{map[string]any{"ladder": map[string]any{"freshness_s": true}}, 86400},
		{map[string]any{"ladder": map[string]any{"freshness_s": "9"}}, 86400},
	}
	for _, tc := range tests {
		if got := Freshness(tc.cfg); got != tc.want {
			t.Errorf("Freshness(%v) = %d, want %d", tc.cfg, got, tc.want)
		}
	}
}

func TestInvalidReasonsAndSatisfies(t *testing.T) {
	rec := Record{
		Revision: "r", Tree: "t", CriteriaDigest: "c", PolicyDigest: "p", EnvDigest: "e", TS: 1000, FreshnessS: 100,
		Rungs: ladder.RungSet{
			"R0": {Result: "pass", Issuer: "gate", IssuerVerified: true},
			"R1": {Result: "pass", Issuer: "self", IssuerVerified: false},
			"R2": {Result: "fail", Issuer: "legion", IssuerVerified: true},
			"R3": {Result: "not-run", Issuer: "self"},
		},
	}
	same := Current{Revision: "r", Tree: "t", CriteriaDigest: "c", PolicyDigest: "p", EnvDigest: "e"}
	tests := []struct {
		name string
		cur  Current
		at   int64
		inv  *int64
		want []string
	}{
		{"valid", same, 1050, nil, nil},
		{"expired", same, 1101, nil, []string{"expired"}},
		{"tree moved", Current{Revision: "r", Tree: "T2", CriteriaDigest: "c", PolicyDigest: "p", EnvDigest: "e"}, 1050, nil, []string{"tree"}},
		{"everything moved", Current{}, 1050, nil, []string{"revision", "tree", "criteria_digest", "policy_digest", "env_digest"}},
		{"invalidated", same, 1050, func() *int64 { n := int64(5); return &n }(), []string{"invalidated"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := rec
			r.InvalidatedAt = tc.inv
			if got := InvalidReasons(r, tc.cur, tc.at); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	if !Satisfies(rec, []string{"R0"}, true) || !Satisfies(rec, []string{"R0", "R1"}, false) {
		t.Fatal("passing rungs rejected")
	}
	if Satisfies(rec, []string{"R0", "R1"}, true) {
		t.Fatal("an unverified issuer satisfied a verified requirement")
	}
	if Satisfies(rec, []string{"R2"}, false) || Satisfies(rec, []string{"R3"}, false) {
		t.Fatal("a failed or unrun rung satisfied")
	}
}

func TestValidate(t *testing.T) {
	good := Record{
		Issuer: "gate", IssuerVerified: true, HighestRung: 0, Status: "verified@R0, R2 R3 not run",
		Rungs: ladder.RungSet{
			"R0": {Result: "pass", Source: "verdict", Issuer: "gate", IssuerVerified: true},
			"R1": {Result: "not-run", Source: "seam", Issuer: "self"},
			"R2": {Result: "not-run", Source: "command", Issuer: "self"},
			"R3": {Result: "not-run", Source: "command", Issuer: "self"},
		},
	}
	if errs := Validate(good); len(errs) != 0 {
		t.Fatalf("good record: %v", errs)
	}
	tests := []struct {
		name   string
		mutate func(*Record)
		want   string
	}{
		{"self pass", func(r *Record) { r.Rungs["R0"] = ladder.Rung{Result: "pass", Source: "command", Issuer: "self"} }, "R0 passes without a verified issuer"},
		{"wrong highest", func(r *Record) { r.HighestRung = 2 }, "highest_rung 2 but the highest pass is 0"},
		{"bad status", func(r *Record) { r.Status = "all good" }, "status text all good"},
		{"issuer mismatch", func(r *Record) { r.Issuer = "legion" }, "record issuer is not the issuer of the highest proven rung"},
		{"pending reason", func(r *Record) { r.Rungs["R2"] = ladder.Rung{Result: "pending", Source: "receipt", Issuer: "self"} }, "R2 pending without no-receipt"},
		{"bad result", func(r *Record) { r.Rungs["R3"] = ladder.Rung{Result: "maybe", Source: "command", Issuer: "self"} }, "R3.result"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := good
			r.Rungs = ladder.RungSet{}
			for k, v := range good.Rungs {
				r.Rungs[k] = v
			}
			tc.mutate(&r)
			errs := Validate(r)
			if !strings.Contains(strings.Join(errs, "|"), tc.want) {
				t.Fatalf("errors %v lack %q", errs, tc.want)
			}
		})
	}
}

func TestRecordEvidenceRoundTrip(t *testing.T) {
	s := openStores(t)
	task, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	reason := "no-receipt"
	rec := Record{
		TaskID: task.ID, Revision: "r1", Tree: "tree1", CriteriaDigest: "c", PolicyDigest: "p", EnvDigest: "e", TS: time.Now().Unix(), FreshnessS: 100,
		Issuer: "gate", IssuerVerified: true, HighestRung: 0, Status: "verified@R0, R2 not run",
		Rungs: ladder.RungSet{
			"R0": {Result: "pass", Source: "verdict", Issuer: "gate", IssuerVerified: true},
			"R1": {Result: "not-run", Source: "seam", Issuer: "self"},
			"R2": {Result: "pending", Reason: &reason, Source: "receipt", Issuer: "self"},
			"R3": {Result: "not-run", Source: "command", Issuer: "self"},
		},
	}
	id1, err := RecordEvidence(s.verify, &rec)
	if err != nil || id1 == 0 {
		t.Fatalf("record: %d %v", id1, err)
	}
	got, err := Latest(s.verify, "t1", "")
	if err != nil || got == nil {
		t.Fatalf("latest: %v %v", got, err)
	}
	if *got.ID != id1 || got.Revision != "r1" || got.Rungs["R2"].Result != "pending" || got.Rungs["R2"].ReasonText() != "no-receipt" ||
		!got.Rungs["R0"].IssuerVerified || got.InvalidatedAt != nil || got.HighestRung != 0 {
		t.Fatalf("round trip lost data: %#v", got)
	}
	// The same tree again keeps the older record valid; another tree invalidates it.
	rec2 := rec
	rec2.Tree = "tree2"
	id2, err := RecordEvidence(s.verify, &rec2)
	if err != nil || id2 <= id1 {
		t.Fatalf("second record %d %v", id2, err)
	}
	rows, err := s.verify.Rows("SELECT id, invalidated_at FROM evidence ORDER BY id")
	if err != nil || len(rows) != 2 || rows[0].Null("invalidated_at") || !rows[1].Null("invalidated_at") {
		t.Fatalf("invalidation rows = %v err %v", rows, err)
	}
	byTree, err := Latest(s.verify, "", "tree1")
	if err != nil || byTree == nil || *byTree.ID != id1 {
		t.Fatalf("latest by tree = %v %v", byTree, err)
	}
	// Only lg-verify may write evidence.
	if _, err := RecordEvidence(s.task, &rec); err == nil {
		t.Fatal("lg-task wrote evidence")
	}
}

func TestApplyOutcome(t *testing.T) {
	tests := []struct {
		name      string
		criteria  []lifecycle.Criterion
		start     []string // transitions to apply first
		target    string
		wantState string
		wantNote  string
	}{
		{"verified with no manual criteria completes", nil, nil, "verified", "complete", ""},
		{"verified with manual criteria waits for the owner", []lifecycle.Criterion{lifecycle.ParseCriterion("looks right", 1)}, nil, "verified", "pending-acceptance", ""},
		{"active stays active", nil, nil, "active", "active", ""},
		{"failed is routed through verifying", nil, nil, "failed", "failed", ""},
		{"awaiting-run is routed", nil, nil, "awaiting-run", "awaiting-run", ""},
		{"blocked task is left alone", nil, []string{"blocked"}, "verified", "blocked", "state blocked is left by its own transition"},
		{"halted task is left alone", nil, []string{"halted"}, "verified", "halted", "state halted is left by its own transition"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := openStores(t)
			task, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x", Criteria: tc.criteria})
			if err != nil {
				t.Fatal(err)
			}
			for _, to := range tc.start {
				if _, err := s.task.Transition("t1", to, "setup", lifecycle.TransitionOpts{Blocker: "waiting"}); err != nil {
					t.Fatal(err)
				}
			}
			got, note, err := ApplyOutcome(s.verify, task, tc.target, "why", nil)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.wantState || note != tc.wantNote {
				t.Fatalf("got %q %q want %q %q", got, note, tc.wantState, tc.wantNote)
			}
			if now, _ := s.verify.StateOf("t1"); now != tc.wantState {
				t.Fatalf("stored state %q want %q", now, tc.wantState)
			}
		})
	}
}

func TestApplyOutcomePendingAcceptanceCompletesOnConfirmation(t *testing.T) {
	s := openStores(t)
	manual := lifecycle.ParseCriterion("looks right", 1)
	task, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x", Criteria: []lifecycle.Criterion{manual}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := ApplyOutcome(s.verify, task, "verified", "ok", nil); err != nil || got != "pending-acceptance" {
		t.Fatalf("first outcome %q %v", got, err)
	}
	if got, _, err := ApplyOutcome(s.verify, task, "verified", "ok", nil); err != nil || got != "pending-acceptance" {
		t.Fatalf("manual criteria still open must hold: %q %v", got, err)
	}
	manual["confirmed"] = true
	if err := s.task.SetCriteria("t1", []lifecycle.Criterion{manual}, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, err := ApplyOutcome(s.verify, task, "verified", "ok", nil); err != nil || got != "complete" {
		t.Fatalf("confirmed criteria must complete: %q %v", got, err)
	}
}

func TestCheckAfterFailureArgs(t *testing.T) {
	tests := []struct {
		name     string
		issue    string
		cause    string
		static   string
		noStatic string
		receipts []string
		fix      string
		want     []string
	}{
		{"static ok", "#12", "root cause", "scan-1", "", nil, "", nil},
		{"owner repo issue", "Orthic-Labs/legion#181", "c", "scan-1", "", nil, "", nil},
		{"no-static ok", "#1", "c", "", "JOB_GAP", []string{"r.json"}, "abc1234", nil},
		{"external fix ok", "#1", "c", "", "STOP", []string{"r"}, "other@abc1234", nil},
		{"bad issue", "12", "c", "s", "", nil, "", []string{"issue must look like #123 or owner/repo#123"}},
		{"empty cause", "#1", "", "s", "", nil, "", []string{"cause must be 1 to 2000 characters"}},
		{"neither", "#1", "c", "", "", nil, "", []string{"give exactly one of --static <scan id> or --no-static <class>"}},
		{"both", "#1", "c", "s", "JOB_GAP", []string{"r"}, "abc1234", []string{"give exactly one of --static <scan id> or --no-static <class>"}},
		{"bad class no receipts no fix", "#1", "c", "", "NOPE", nil, "zz", []string{
			"--no-static is one of JOB_GAP, STOP, CACHE_MISS", "--no-static needs at least one --receipt", "--fix is a commit sha or <repo>@<sha>"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckAfterFailureArgs(tc.issue, tc.cause, tc.static, tc.noStatic, tc.receipts, tc.fix)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	if got := CheckAfterFailureArgs("#1", strings.Repeat("x", 2001), "s", "", nil, ""); len(got) != 1 {
		t.Fatalf("overlong cause accepted: %v", got)
	}
}

func TestEvaluateTaskAndStatus(t *testing.T) {
	s := openStores(t)
	proj := t.TempDir()
	env := &stubEnv{home: t.TempDir(), head: "abc", headTree: "HT", tree: "T1"}
	task, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x"})
	if err != nil {
		t.Fatal(err)
	}

	// A passing check verifies the task and completes it.
	cfg := legacyCfg("exit 0")
	ev := EvaluateTask(env, proj, cfg, s.verify, task, "completion", nil)
	if ev.Target != "verified" || ev.Record.Status != "verified@R0" || !ev.Legacy || !reflect.DeepEqual(ev.Required, []string{"R0"}) {
		t.Fatalf("evaluation = %#v", ev)
	}
	if ev.Record.Rungs["R0"].Result != "pass" || ev.Record.Rungs["R0"].Issuer != "legion" || ev.Record.Rungs["R1"].ReasonText() != "unavailable" {
		t.Fatalf("rungs = %#v", ev.Record.Rungs)
	}
	id, err := RecordEvidence(s.verify, &ev.Record)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := ApplyOutcome(s.verify, task, ev.Target, ev.Why, &id); err != nil || got != "complete" {
		t.Fatalf("apply: %q %v", got, err)
	}
	st, err := ReadStatus(env, proj, cfg, s.verify, "completion")
	if err != nil {
		t.Fatal(err)
	}
	if !st.Satisfied || st.Exit != 0 || st.Status != "verified@R0" || len(st.Invalid) != 0 || !st.HaveRev || st.Lifecycle != "complete" {
		t.Fatalf("status = %#v", st)
	}
	m := st.Map()
	if m["exit"] != 0 || m["task"] != "t1" || m["satisfied"] != true || m["revision"] != "abc" {
		t.Fatalf("status map = %#v", m)
	}

	// Moving the tree makes the evidence stale; the status says why.
	env.tree = "T2"
	st, err = ReadStatus(env, proj, cfg, s.verify, "completion")
	if err != nil {
		t.Fatal(err)
	}
	if st.Satisfied || st.Exit != 4 || !reflect.DeepEqual(st.Invalid, []string{"tree"}) || st.HaveRev {
		t.Fatalf("stale status = %#v", st)
	}

	// A failing check fails the evaluation.
	failing := EvaluateTask(env, proj, legacyCfg("exit 7"), s.verify, task, "completion", nil)
	if failing.Target != "failed" || failing.Record.Rungs["R0"].Result != "fail" || failing.Record.HighestRung != -1 {
		t.Fatalf("failing evaluation = %#v", failing)
	}

	// Nothing configured: no rung is required, so there is nothing to verify.
	bare := map[string]any{"ladder": map[string]any{"mode": "local"}, "push": map[string]any{}, "verify": map[string]any{}}
	idle := EvaluateTask(env, proj, bare, s.verify, task, "completion", nil)
	if len(idle.Required) != 0 || idle.Target != "verified" {
		t.Fatalf("idle evaluation = %#v", idle)
	}
}

func TestEvaluateTaskPartialRung(t *testing.T) {
	s := openStores(t)
	env := &stubEnv{home: t.TempDir(), head: "abc", headTree: "HT", tree: "T1"}
	task, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x"})
	if err != nil {
		t.Fatal(err)
	}
	ev := EvaluateTask(env, t.TempDir(), legacyCfg("exit 0"), s.verify, task, "completion", []string{"R0"})
	if !ev.Partial || ev.Record.Rungs["R0"].Result != "pass" || ev.Record.Rungs["R2"].ReasonText() != "not-evaluated" {
		t.Fatalf("partial evaluation = %#v", ev)
	}
}

func TestRelevantEdit(t *testing.T) {
	env := &stubEnv{}
	cfg := map[string]any{"verify": map[string]any{"ignore": []any{"*.md"}}}
	tests := []struct {
		name  string
		paths []string
		want  bool
	}{
		{"state dir ignored", []string{".legion/config.json"}, false},
		{"ignored glob", []string{"README.md"}, false},
		{"unavailable seam is conservative", []string{"src/a.go"}, true},
		{"nothing changed", nil, false},
	}
	for _, tc := range tests {
		if got := RelevantEdit(env, t.TempDir(), cfg, tc.paths, "T"); got != tc.want {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}

func TestInvalidateOnEdit(t *testing.T) {
	ctx := context.Background()
	s := openStores(t)
	if _, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	post := lifecycle.Wrap(ctx, s.task.S, "post_tool")
	env := &stubEnv{}
	cfg := map[string]any{"verify": map[string]any{"ignore": []any{"*.md"}}}
	if prev, err := InvalidateOnEdit(env, post, t.TempDir(), cfg, []string{"a.go"}); err != nil || prev != "" {
		t.Fatalf("an active task is not reopened: %q %v", prev, err)
	}
	if _, err := s.task.Transition("t1", "verifying", "x", lifecycle.TransitionOpts{}); err != nil {
		t.Fatal(err)
	}
	if prev, err := InvalidateOnEdit(env, post, t.TempDir(), cfg, []string{"README.md"}); err != nil || prev != "" {
		t.Fatalf("an ignored edit reopened the task: %q %v", prev, err)
	}
	if prev, err := InvalidateOnEdit(env, post, t.TempDir(), cfg, []string{"a.go"}); err != nil || prev != "verifying" {
		t.Fatalf("a relevant edit must reopen: %q %v", prev, err)
	}
	if now, _ := post.StateOf("t1"); now != "active" {
		t.Fatalf("state = %q", now)
	}
}

func TestNewIntentAndAfterFailureRecords(t *testing.T) {
	s := openStores(t)
	if _, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	id, err := NewIntent(s.task, "repokey", "gate:test", "abc1234", "compile", map[string]string{"ac1": "pass"}, "t1", "sess")
	if err != nil || id == 0 {
		t.Fatalf("intent %d %v", id, err)
	}
	row, err := s.task.Row("SELECT * FROM run_records WHERE id = ?", id)
	if err != nil || row.Str("type") != "intent" || row.Str("predictions_json") != `{"ac1":"pass"}` || row.Str("status") != "open" {
		t.Fatalf("intent row = %v %v", row, err)
	}
	if _, err := NewIntent(s.task, "repokey", "gate:test", "abc1234", "bogus", nil, "", ""); err == nil {
		t.Fatal("an unknown purpose was accepted by the CHECK constraint")
	}
	// An after-failure record needs a run; seed one through the run_halt writer.
	haltStore := lifecycle.Wrap(context.Background(), s.task.S, "run_halt")
	runID, err := haltStore.Insert("runs", map[string]any{
		"repo_key": "repokey", "kind": "gate:test", "dedupe_key": "d", "commit_sha": "abc1234", "status": "failed",
		"source": "submission", "submitted_at": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, _ := s.task.Row("SELECT * FROM runs WHERE id = ?", runID)
	rid, err := NewAfterFailure(s.task, run, "#9", "the cause", "scan-1", "", nil, "", "t1", "sess")
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := s.task.Row("SELECT * FROM run_records WHERE id = ?", rid)
	if rec.Str("class") != "static" || rec.Str("static_check_id") != "scan-1" || !rec.Null("fix_commit") || rec.Str("commit_sha") != "abc1234" {
		t.Fatalf("after-failure row = %v", rec)
	}
	rid2, err := NewAfterFailure(s.task, run, "#9", "the cause", "", "JOB_GAP", []string{"a.json"}, "deadbee", "", "")
	if err != nil {
		t.Fatal(err)
	}
	rec2, _ := s.task.Row("SELECT * FROM run_records WHERE id = ?", rid2)
	if rec2.Str("class") != "no-static-check" || rec2.Str("receipts_json") != `["a.json"]` || rec2.Str("fix_commit") != "deadbee" {
		t.Fatalf("no-static row = %v", rec2)
	}
}

func TestAcceptAfterFailureStatic(t *testing.T) {
	ctx := context.Background()
	s := openStores(t)
	proj := t.TempDir()
	failed := "0123456789abcdef0123456789abcdef01234567"
	cfg := map[string]any{"ladder": map[string]any{"R0": map[string]any{"verdict_file": "v/{commit}.json"}}}
	env := &stubEnv{}
	// Each acceptance opens, and closes, its own connection like the CLI does.
	open := func(writer string) (*lifecycle.Store, error) {
		st, err := state.OpenExisting(ctx, &sqlite.Driver{}, s.task.Path(), "repo", state.PrepareRepoSchema)
		if err != nil {
			return nil, err
		}
		return lifecycle.Wrap(ctx, st, writer), nil
	}

	halt := lifecycle.Wrap(ctx, s.task.S, "run_halt")
	if _, err := s.task.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := halt.Transition("t1", "halted", "three failures", lifecycle.TransitionOpts{}); err != nil {
		t.Fatal(err)
	}
	runID, err := halt.Insert("runs", map[string]any{
		"repo_key": "k", "kind": "gate:test", "dedupe_key": "d", "commit_sha": failed, "status": "failed",
		"source": "submission", "submitted_at": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	run, _ := s.task.Row("SELECT * FROM runs WHERE id = ?", runID)

	// Without a verdict naming the scan the record is rejected.
	rid, err := NewAfterFailure(s.task, run, "#9", "cause", "scan-1", "", nil, "", "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	ok, why, err := AcceptAfterFailure(env, open, proj, cfg, rid)
	if err != nil || ok || !strings.Contains(why, "no Class A verdict for the failed commit 0123456") {
		t.Fatalf("rejection: %v %q %v", ok, why, err)
	}
	if st, _ := s.task.StateOf("t1"); st != "halted" {
		t.Fatalf("a rejected record released the halt: %q", st)
	}

	// With the verdict listing the scan as failed it is accepted and the halt is released.
	if err := os.MkdirAll(filepath.Join(proj, "v"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"status":"fail","commit":"` + failed + `","scans":[{"id":"scan-1","status":"fail"}]}`
	if err := os.WriteFile(filepath.Join(proj, "v", failed+".json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rid2, err := NewAfterFailure(s.task, run, "#9", "cause", "scan-1", "", nil, "", "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	ok, why, err = AcceptAfterFailure(env, open, proj, cfg, rid2)
	if err != nil || !ok || why != "" {
		t.Fatalf("acceptance: %v %q %v", ok, why, err)
	}
	if st, _ := s.task.StateOf("t1"); st != "active" {
		t.Fatalf("an accepted record must release the run_halt halt: %q", st)
	}
	row, _ := s.task.Row("SELECT status FROM run_records WHERE id = ?", rid2)
	plans, _ := s.task.Rows("SELECT * FROM run_records WHERE type = 'plan_failure'")
	if row.Str("status") != "accepted" || len(plans) != 1 || plans[0].Str("static_check_id") != "scan-1" {
		t.Fatalf("records: %v %v", row, plans)
	}
	if ok, why, _ := AcceptAfterFailure(env, open, proj, cfg, 9999); ok || !strings.Contains(why, "does not exist") {
		t.Fatalf("missing record: %v %q", ok, why)
	}
}

func TestExternalFixOK(t *testing.T) {
	proj := t.TempDir()
	if ok, why := ExternalFixOK(proj, "nope"); ok || why != "fix is not <repo>@<sha>" {
		t.Fatalf("bad spec: %v %q", ok, why)
	}
	if ok, why := ExternalFixOK(proj, "missing-repo@abc1234"); ok || why != "repository missing-repo was not found" {
		t.Fatalf("missing repo: %v %q", ok, why)
	}
}

func TestOracleValidated(t *testing.T) {
	s := openStores(t)
	ctx := context.Background()
	add := func(data string) {
		if _, err := s.task.S.Exec(ctx, "anyone", "INSERT INTO events (ts, kind, data_json) VALUES (?, 'oracle_validation', ?)", 1, data); err != nil {
			t.Fatal(err)
		}
	}
	if OracleValidated(s.verify, "T") {
		t.Fatal("no events validate nothing")
	}
	add(`{"tree":"T","verdict":"fail"}`)
	add(`not json`)
	add(`{"tree":"OTHER","verdict":"pass"}`)
	if OracleValidated(s.verify, "T") {
		t.Fatal("a failing or foreign validation passed the tree")
	}
	add(`{"tree":"T","verdict":"pass"}`)
	if !OracleValidated(s.verify, "T") {
		t.Fatal("a passing validation was not seen")
	}
}

func TestNoTestsRanReadsTheRunnersOwnWords(t *testing.T) {
	for text, want := range map[string]bool{
		"ok  \texample/pkg\t0.01s [no tests to run]\n":               true,
		"?   \texample/pkg\t[no test files]\n":                       true,
		"running 0 tests\n\ntest result: ok. 0 passed; 0 failed\n":   true,
		"collected 0 items\n\n==== no tests ran in 0.01s ====\n":     true,
		"ok  \texample/a\t0.01s\n?   \texample/b\t[no test files]\n": false,
		"running 3 tests\ntest result: ok. 3 passed\n":               false,
		"collected 4 items\n\n4 passed in 0.1s\n":                    false,
		"built fine\n": false,
		"ok  \texample/a\t(cached)\nok  \texample/b\t0.1s [no tests to run]\n": false,
	} {
		if got := NoTestsRan(text); got != want {
			t.Errorf("NoTestsRan(%q) = %v, want %v", text, got, want)
		}
	}
}
