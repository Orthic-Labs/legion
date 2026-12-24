package lifecycle

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
	"modernc.org/sqlite"
)

func openTestStore(t *testing.T, writer string) *Store {
	t.Helper()
	ctx := context.Background()
	st, err := state.CreateOrOpenRepo(ctx, &sqlite.Driver{}, state.HostPlatform(), t.TempDir(), t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return Wrap(ctx, st, writer)
}

func TestAllowedTable(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
		{"", "active", true},
		{"", "verified", false},
		{"active", "verifying", true},
		{"verifying", "verified", true},
		{"verified", "complete", true},
		{"complete", "active", false},
		{"complete", "complete", false},
		{"active", "verified", false},
		{"halted", "active", true},
		{"blocked", "failed", false},
	}
	for _, tc := range tests {
		if got := Allowed(tc.from, tc.to); got != tc.want {
			t.Errorf("Allowed(%q, %q) = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}

func TestRoute(t *testing.T) {
	tests := []struct {
		from, to string
		want     []string
		ok       bool
	}{
		{"active", "active", []string{}, true},
		{"active", "verified", []string{"verifying", "verified"}, true},
		{"verified", "active", []string{"active"}, true},
		{"", "active", []string{"active"}, true},
		{"complete", "active", nil, false},
		{"active", "complete", []string{"verifying", "verified", "complete"}, true},
	}
	for _, tc := range tests {
		got, ok := Route(tc.from, tc.to)
		if ok != tc.ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Route(%q, %q) = %v, %v; want %v, %v", tc.from, tc.to, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCriteriaDigest(t *testing.T) {
	if got := CriteriaDigest(nil); got != "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945" {
		t.Fatalf("empty digest = %s", got)
	}
	a := ParseCriterion("tests pass :: go test ./...", 1)
	b := ParseCriterion("docs read well", 2)
	if CriteriaDigest([]Criterion{a, b}) != CriteriaDigest([]Criterion{b, a}) {
		t.Fatal("digest depends on criterion order")
	}
	confirmed := Criterion{"id": "ac2", "text": "docs read well", "cmd": nil, "confirmed": true}
	if CriteriaDigest([]Criterion{b}) != CriteriaDigest([]Criterion{confirmed}) {
		t.Fatal("confirming a criterion changed the digest")
	}
	changed := ParseCriterion("tests pass :: go test ./internal/...", 1)
	if CriteriaDigest([]Criterion{a}) == CriteriaDigest([]Criterion{changed}) {
		t.Fatal("changing a command kept the digest")
	}
}

func TestParseCriterion(t *testing.T) {
	c := ParseCriterion("  works  ::  make check ", 3)
	if CritString(c, "id") != "ac3" || CritString(c, "text") != "works" || CritString(c, "cmd") != "make check" {
		t.Fatalf("parsed %#v", c)
	}
	manual := ParseCriterion("looks right", 1)
	if manual["cmd"] != nil {
		t.Fatalf("manual criterion has cmd %#v", manual["cmd"])
	}
}

func TestDispatchRequested(t *testing.T) {
	tests := []struct {
		prompt string
		want   bool
	}{
		{"/dispatch fix the bug", true},
		{"/legion:dispatch", true},
		{"  /Dispatch\nplan", true},
		{"/dispatch guide", false},
		{"/dispatch   guide me", false},
		{"/dispatch guidelines", true},
		{"/dispatcher", false},
		{"/build this in parallel", true},
		{"/legion:build it supervised please", true},
		{"/build this alone", false},
		{"/buildparallel", false},
		{"dispatch", false},
		{"", false},
	}
	for _, tc := range tests {
		if got := DispatchRequested(tc.prompt); got != tc.want {
			t.Errorf("DispatchRequested(%q) = %v, want %v", tc.prompt, got, tc.want)
		}
	}
}

func TestClassifyChange(t *testing.T) {
	list := func(items ...any) any { return items }
	tests := []struct {
		name      string
		key       string
		protected bool
		before    any
		after     any
		want      string
	}{
		{"unprotected key is free", "router.enabled", false, true, false, ""},
		{"no change is free", "checks.enabled", true, true, true, ""},
		{"turning a check on tightens", "checks.enabled", true, false, true, ""},
		{"turning a check off loosens", "checks.enabled", true, true, false, "config.loosen"},
		{"list growth tightens", "gate.protected_branches", true, list("main"), list("main", "prod"), ""},
		{"list shrink loosens", "gate.protected_branches", true, list("main", "prod"), list("main"), "config.loosen"},
		{"verify ignore shrink tightens", "verify.ignore", true, list("a", "b"), list("a"), ""},
		{"verify ignore growth loosens", "verify.ignore", true, list("a"), list("a", "b"), "config.loosen"},
		{"ttl up tightens", "budget.dedupe_ttl_h", true, json.Number("12"), json.Number("24"), ""},
		{"ttl down loosens", "budget.dedupe_ttl_h", true, json.Number("12"), json.Number("1"), "config.loosen"},
		{"loop limit down tightens", "loops.repeat_n", true, 3, 2, ""},
		{"loop limit up loosens", "loops.repeat_n", true, 3, 4, "config.loosen"},
		{"enum stricter tightens", "push.policy", true, "by_depth", "r3", ""},
		{"enum looser loosens", "push.policy", true, "r3", "by_depth", "config.loosen"},
		{"enum unknown value loosens", "push.policy", true, "by_depth", "bogus", "config.loosen"},
		{"receipt keys are receipt changes", "receipt.pins", true, nil, map[string]any{"k": "v"}, "receipt.change"},
		{"signer command is unsign", "signer.command", true, nil, list("x"), "signer.unsign"},
		{"unlisted protected key loosens", "ladder.R0.cmd", true, nil, "make", "config.loosen"},
		{"number types compare by value", "loops.repeat_n", true, json.Number("3"), 3.0, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyChange(tc.key, tc.protected, tc.before, tc.after); got != tc.want {
				t.Fatalf("ClassifyChange(%s) = %q, want %q", tc.key, got, tc.want)
			}
		})
	}
}

func TestSignerActionDigest(t *testing.T) {
	base := SignerActionDigest("guard.unfreeze", "repo", map[string]any{}, "on", nil)
	if base != SignerActionDigest("guard.unfreeze", "repo", nil, "on", nil) {
		t.Fatal("nil args and empty args differ")
	}
	for name, other := range map[string]string{
		"action": SignerActionDigest("guard.careful_off", "repo", nil, "on", nil),
		"repo":   SignerActionDigest("guard.unfreeze", "other", nil, "on", nil),
		"before": SignerActionDigest("guard.unfreeze", "repo", nil, "off", nil),
		"after":  SignerActionDigest("guard.unfreeze", "repo", nil, "on", "x"),
	} {
		if other == base {
			t.Errorf("changing %s kept the digest", name)
		}
	}
	if len(base) != 64 {
		t.Fatalf("digest length %d", len(base))
	}
}

func TestStoreTransitions(t *testing.T) {
	st := openTestStore(t, "lg-task")
	task, err := st.CreateTask(CreateParams{ID: "t1", Title: "first", Criteria: []Criterion{ParseCriterion("a", 1)}, Scope: []string{"src"}})
	if err != nil {
		t.Fatal(err)
	}
	if !task.Active || task.Implicit || task.Title != "first" || len(task.Criteria) != 1 || task.Scope[0] != "src" {
		t.Fatalf("task = %#v", task)
	}
	if got, _ := st.StateOf("t1"); got != "active" {
		t.Fatalf("state = %q", got)
	}

	tests := []struct {
		name    string
		to      string
		blocker string
		wantErr string
		wantNow string
	}{
		{"illegal skip refused", "verified", "", "lifecycle transition refused: active to verified", "active"},
		{"blocked needs blocker", "blocked", "", "blocked needs a named blocker", "active"},
		{"blocked with blocker", "blocked", "waiting on owner", "", "blocked"},
		{"back to active", "active", "", "", "active"},
		{"verifying", "verifying", "", "", "verifying"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := st.Transition("t1", tc.to, "test", TransitionOpts{Blocker: tc.blocker})
			if tc.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantErr != "" {
				if err == nil || !IsRefused(err) || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want refused %q", err, tc.wantErr)
				}
			}
			if got, _ := st.StateOf("t1"); got != tc.wantNow {
				t.Fatalf("state = %q, want %q", got, tc.wantNow)
			}
		})
	}
	hist, err := st.History("t1")
	if err != nil || len(hist) != 4 {
		t.Fatalf("history = %d rows, err %v; refused moves must leave no row", len(hist), err)
	}
}

func TestStoreOneActiveTaskAndClose(t *testing.T) {
	st := openTestStore(t, "lg-task")
	if _, err := st.CreateTask(CreateParams{ID: "t1", Title: "one"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTask(CreateParams{ID: "t2", Title: "two"}); err == nil {
		t.Fatal("a second active task was accepted")
	}
	if err := st.CloseTask("t1", "replaced"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateTask(CreateParams{ID: "t2", Title: "two"}); err != nil {
		t.Fatalf("task after close: %v", err)
	}
	tasks, err := st.ListTasks()
	if err != nil || len(tasks) != 2 || tasks[0].Status != "closed" || tasks[0].ClosedState == nil || *tasks[0].ClosedState != "replaced" {
		t.Fatalf("tasks = %#v err %v", tasks, err)
	}
}

func TestSupervisedTaskNeedsCriteria(t *testing.T) {
	st := openTestStore(t, "lg-task")
	_, err := st.CreateTask(CreateParams{ID: "t1", Title: "x", Supervised: true})
	if err == nil || !IsRefused(err) || !strings.Contains(err.Error(), "supervision requires an --accept criterion") {
		t.Fatalf("err = %v", err)
	}
	if _, err := st.CreateTask(CreateParams{ID: "t1", Title: "x", Supervised: true, Criteria: []Criterion{ParseCriterion("job", 1)}}); err != nil {
		t.Fatal(err)
	}
	ok, err := st.Supervised("t1")
	if err != nil || !ok {
		t.Fatalf("supervised = %v, %v", ok, err)
	}
	// Completion of a supervised task is refused until supervision passed.
	if _, err := st.Transition("t1", "verifying", "x", TransitionOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Transition("t1", "verified", "x", TransitionOpts{}); err == nil || !strings.Contains(err.Error(), "supervision pending prevents completion") {
		t.Fatalf("verified without supervision: %v", err)
	}
}

func TestImplicitTask(t *testing.T) {
	st := openTestStore(t, "lg-task")
	first, err := st.EnsureImplicitTask("main", 0)
	if err != nil || first.ID != "branch:main#1" || !first.Implicit {
		t.Fatalf("first = %#v, %v", first, err)
	}
	again, err := st.EnsureImplicitTask("main", 0)
	if err != nil || again.ID != first.ID {
		t.Fatalf("active implicit task was not reused: %#v", again)
	}
	if err := st.CloseTask(first.ID, "complete"); err != nil {
		t.Fatal(err)
	}
	next, err := st.EnsureImplicitTask("", 1)
	if err != nil || next.ID != "branch:detached#1" || next.Depth != 1 {
		t.Fatalf("next = %#v, %v", next, err)
	}
}

func TestMoveIsBestEffort(t *testing.T) {
	st := openTestStore(t, "lg-task")
	if _, err := st.CreateTask(CreateParams{ID: "t1", Title: "x"}); err != nil {
		t.Fatal(err)
	}
	if st.Move("t1", "active", "no change") {
		t.Fatal("moving to the current state reported a change")
	}
	if st.Move("t1", "complete", "illegal") {
		t.Fatal("an illegal move was accepted by the trigger")
	}
	if !st.Move("t1", "halted", "stop") {
		t.Fatal("a legal move failed")
	}
}

func TestSetCriteriaAndManualOpen(t *testing.T) {
	st := openTestStore(t, "lg-task")
	manual := ParseCriterion("owner looks", 1)
	task, err := st.CreateTask(CreateParams{ID: "t1", Title: "x", Criteria: []Criterion{manual}})
	if err != nil {
		t.Fatal(err)
	}
	if got := ManualOpen(task); len(got) != 1 {
		t.Fatalf("manual open = %v", got)
	}
	manual["confirmed"] = true
	if err := st.SetCriteria("t1", []Criterion{manual}, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	fresh, _ := st.GetTask("t1")
	if len(ManualOpen(fresh)) != 0 || fresh.Scope[0] != "a" {
		t.Fatalf("fresh = %#v", fresh)
	}
	if fresh.CriteriaDigest != task.CriteriaDigest {
		t.Fatal("confirming changed the criteria digest")
	}
}

func TestWriterAllowListIsEnforced(t *testing.T) {
	st := openTestStore(t, "pre_tool")
	if _, err := st.CreateTask(CreateParams{ID: "t1", Title: "x"}); err == nil {
		t.Fatal("pre_tool wrote tasks")
	}
}

func TestOwnerAuthorizeTerminalAndRefusal(t *testing.T) {
	st := openTestStore(t, "lg-task")
	if ok, why := st.OwnerAuthorize("/p", nil, false, "nope.action", nil, nil, nil); ok || !strings.Contains(why, "unknown owner action") {
		t.Fatalf("unknown action: %v %q", ok, why)
	}
	ok, why := st.OwnerAuthorize("/p", nil, false, "task.off", map[string]any{"task": "t1"}, nil, nil)
	if ok || !strings.Contains(why, "legion task off runs only from the owner's terminal") {
		t.Fatalf("non-terminal: %v %q", ok, why)
	}
	ok, why = st.OwnerAuthorize("/p", nil, true, "task.off", map[string]any{"task": "t1"}, nil, nil)
	if !ok || why != "terminal" {
		t.Fatalf("terminal: %v %q", ok, why)
	}
	rows, err := st.Rows("SELECT mode, status FROM signatures ORDER BY id")
	if err != nil || len(rows) != 2 || rows[0].Str("status") != "refused" || rows[1].Str("status") != "consumed" {
		t.Fatalf("signature rows = %v err %v", rows, err)
	}
}

// TestHelperSigner is the signer command of the signed-mode tests; it only
// acts when run as a child of the test binary with LEGION_TEST_SIGNER set.
func TestHelperSigner(t *testing.T) {
	mode := os.Getenv("LEGION_TEST_SIGNER")
	if mode == "" {
		return
	}
	now := time.Now().Unix()
	switch mode {
	case "grant":
		os.Stdout.WriteString(`{"ok": true, "device": "d1", "key": "k1", "nonce": "n-` + state.SHA256Hex(time.Now().String())[:8] +
			`", "signature": "sig", "issued": ` + strconv.FormatInt(now-1, 10) + `, "expires": ` + strconv.FormatInt(now+60, 10) + "}\n")
		os.Exit(0)
	case "refuse":
		os.Stdout.WriteString(`{"ok": false, "reason": "owner said no"}` + "\n")
		os.Exit(3)
	case "garbage":
		os.Stdout.WriteString("not json\n")
		os.Exit(0)
	case "long":
		os.Stdout.WriteString(`{"ok": true, "device": "d", "key": "k", "nonce": "n", "signature": "s", "issued": ` + strconv.FormatInt(now, 10) + `, "expires": ` + strconv.FormatInt(now+500, 10) + "}\n")
		os.Exit(0)
	}
	os.Exit(9)
}

func signedConfig() map[string]any {
	return map[string]any{"signer": map[string]any{
		"mode":    "signed",
		"command": []any{os.Args[0], "-test.run=^TestHelperSigner$"},
	}}
}

func TestSignerRoundTrip(t *testing.T) {
	tests := []struct {
		mode       string
		wantOK     bool
		wantReason string
	}{
		{"grant", true, ""},
		{"refuse", false, "owner said no"},
		{"garbage", false, "signer-bad-output"},
		{"long", false, "signature-lifetime"},
	}
	for _, tc := range tests {
		t.Run(tc.mode, func(t *testing.T) {
			t.Setenv("LEGION_TEST_SIGNER", tc.mode)
			res := VerifySignature("digest", signedConfig(), "task.off", "req", "legion:x")
			if res.OK != tc.wantOK || res.Reason != tc.wantReason {
				t.Fatalf("result = %#v", res)
			}
		})
	}
	if res := VerifySignature("d", map[string]any{}, "a", "r", "c"); res.OK || res.Reason != "unsigned" {
		t.Fatalf("unsigned config: %#v", res)
	}
	if res := RunSignerCommand(nil, nil, 0); res.Reason != "no-signer-command" {
		t.Fatalf("no command: %#v", res)
	}
	if res := RunSignerCommand([]string{"definitely-not-a-command-legion"}, state.OMap{}, time.Second); res.OK || !strings.HasPrefix(res.Reason, "signer-failed") {
		t.Fatalf("missing command: %#v", res)
	}
	// The same when the search outlasts the timeout.
	if res := RunSignerCommand([]string{"definitely-not-a-command-legion"}, state.OMap{}, time.Nanosecond); res.OK || !strings.HasPrefix(res.Reason, "signer-failed") {
		t.Fatalf("missing command after the timeout: %#v", res)
	}
}

func TestOwnerAuthorizeSigned(t *testing.T) {
	st := openTestStore(t, "lg-task")
	t.Setenv("LEGION_TEST_SIGNER", "grant")
	ok, why := st.OwnerAuthorize("/p", signedConfig(), false, "task.off", map[string]any{"task": "t1"}, nil, nil)
	if !ok || why != "signed" {
		t.Fatalf("signed grant: %v %q", ok, why)
	}
	t.Setenv("LEGION_TEST_SIGNER", "refuse")
	ok, why = st.OwnerAuthorize("/p", signedConfig(), true, "task.off", map[string]any{"task": "t1"}, nil, nil)
	if ok || why != "the owner signer declined: owner said no" {
		t.Fatalf("signed refusal: %v %q", ok, why)
	}
	rows, err := st.Rows("SELECT mode, status FROM signatures ORDER BY id")
	if err != nil || len(rows) != 2 || rows[0].Str("status") != "consumed" || rows[1].Str("status") != "refused" {
		t.Fatalf("signature rows = %v err %v", rows, err)
	}
}

func TestNewRequestID(t *testing.T) {
	a, b := NewRequestID(), NewRequestID()
	if len(a) != 32 || a == b || a[12] != '4' {
		t.Fatalf("ids %q %q", a, b)
	}
}
