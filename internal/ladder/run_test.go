package ladder

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadVerdict(t *testing.T) {
	proj := t.TempDir()
	cfg := localCfg(map[string]any{"ladder": map[string]any{"R0": map[string]any{"source": "verdict", "verdict_file": ".verdicts/{commit}.json"}}})
	commit := "0123456789abcdef0123456789abcdef01234567"

	if _, why, _ := ReadVerdict(proj, localCfg(nil), commit, "T"); why != "no-verdict" {
		t.Fatalf("no verdict_file: %q", why)
	}
	if _, why, _ := ReadVerdict(proj, cfg, commit, "T"); why != "no-verdict" {
		t.Fatalf("missing file: %q", why)
	}
	tests := []struct {
		name    string
		file    string
		body    string
		wantWhy string
	}{
		{"valid full commit", commit, `{"schema":"rightkit.class-a-verdict/1","status":"pass","commit":"x","scans":[]}`, ""},
		{"valid short commit name", commit[:7], `{"status":"pass","commit":"x"}`, ""},
		{"not json", commit, `nope`, "bad-verdict"},
		{"wrong schema", commit, `{"schema":"other","status":"pass","commit":"x"}`, "bad-verdict"},
		{"scans not a list", commit, `{"status":"pass","commit":"x","scans":{}}`, "bad-verdict"},
		{"no status", commit, `{"commit":"x"}`, "bad-verdict"},
		{"no commit", commit, `{"status":"pass"}`, "bad-verdict"},
		{"array", commit, `[]`, "bad-verdict"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, ".verdicts", tc.file+".json"), tc.body)
			data, why, full := ReadVerdict(dir, cfg, commit, "T")
			if why != tc.wantWhy || (why == "" && (data == nil || full == "")) || (why != "" && data != nil) {
				t.Fatalf("data %v why %q full %q", data, why, full)
			}
		})
	}
}

func TestEvalR0Verdict(t *testing.T) {
	commit := "abcdefabcdefabcdefabcdefabcdefabcdefabcd"
	cfg := localCfg(map[string]any{"ladder": map[string]any{"R0": map[string]any{"source": "verdict", "verdict_file": "v/{commit}.json"}}})
	tests := []struct {
		name       string
		body       string
		dirty      []string
		wantResult string
		wantReason string
		wantScans  []string
	}{
		{"dirty tree", `{"status":"pass","commit":"` + commit + `"}`, []string{"src/a.go", "README.md"}, "not-run", "dirty-tree", nil},
		{"verdict passes", `{"status":"pass","commit":"` + commit + `","scans":[{"id":"s1","status":"pass"}]}`, nil, "pass", "", nil},
		{"verdict for another commit", `{"status":"pass","commit":"other"}`, nil, "not-run", "unbound", nil},
		{"failed scan", `{"status":"fail","commit":"` + commit + `","scans":[{"id":"s1","status":"pass"},{"id":"s2","status":"fail"}]}`, nil, "fail", "class-a-failed", []string{"s2"}},
		{"overall pass with a failed scan is a fail", `{"status":"pass","commit":"` + commit + `","scans":[{"id":"s9","status":"fail"}]}`, nil, "fail", "class-a-failed", []string{"s9"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			writeFile(t, filepath.Join(proj, "v", commit+".json"), tc.body)
			env := &fakeEnv{head: commit, headTree: "HT", dirty: tc.dirty}
			r, det := EvalR0Verdict(env, proj, cfg)
			if r.Result != tc.wantResult || (tc.wantReason != "" && r.ReasonText() != tc.wantReason) {
				t.Fatalf("rung = %#v", r)
			}
			if tc.wantResult == "pass" && (r.Issuer != "gate" || !r.IssuerVerified || r.StartedAt == nil) {
				t.Fatalf("pass must be issued by the gate and verified: %#v", r)
			}
			if tc.wantReason == "dirty-tree" && !strings.Contains(strings.Join(det.Dirty, ","), "src/a.go") {
				t.Fatalf("dirty detail = %v", det.Dirty)
			}
			if tc.wantScans != nil && strings.Join(det.FailedScans, ",") != strings.Join(tc.wantScans, ",") {
				t.Fatalf("failed scans = %v", det.FailedScans)
			}
		})
	}
}

func TestEvalR0Preflight(t *testing.T) {
	commit := "abcdefabcdefabcdefabcdefabcdefabcdefabcd"
	cfg := localCfg(map[string]any{"ladder": map[string]any{"R0": map[string]any{"source": "verdict", "verdict_file": "gh/verdicts/k/{commit}.json"}}})
	pre := func(c, tree, status string) string {
		return `{"schema":"rustright.preflight/1","commit":"` + c + `","tree":"` + tree + `","status":"` + status + `","checks":[{"id":"standard","status":"` + status + `"}]}`
	}
	tests := []struct {
		name       string
		body       string
		legacy     string
		wantResult string
		wantReason string
	}{
		{"pass", pre(commit, "HT", "pass"), "", "pass", ""},
		{"status fail", pre(commit, "HT", "fail"), "", "fail", "class-a-failed"},
		{"commit mismatch", pre("other", "HT", "pass"), "", "not-run", "unbound"},
		{"tree mismatch", pre(commit, "OTHER", "pass"), "", "not-run", "unbound"},
		{"legacy fallback", "", `{"status":"pass","commit":"` + commit + `"}`, "pass", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			if tc.body != "" {
				writeFile(t, filepath.Join(proj, "gh", "results", "k", commit, "preflight.json"), tc.body)
			}
			if tc.legacy != "" {
				writeFile(t, filepath.Join(proj, "gh", "verdicts", "k", commit+".json"), tc.legacy)
			}
			r, _ := EvalR0Verdict(&fakeEnv{head: commit, headTree: "HT"}, proj, cfg)
			if r.Result != tc.wantResult || (tc.wantReason != "" && r.ReasonText() != tc.wantReason) {
				t.Fatalf("rung = %#v", r)
			}
		})
	}
}

func TestRunEntries(t *testing.T) {
	cfg := localCfg(nil)
	cheap := func(name, cmd string) Entry { return Entry{Name: name, Cmd: cmd, Rung: 0, Compiles: false} }
	tests := []struct {
		name       string
		entries    []Entry
		trees      []string
		wantResult string
		wantReason string
		wantRuns   int
	}{
		{"no entries", nil, nil, "not-run", "unavailable", 0},
		{"passes", []Entry{cheap("a", "exit 0")}, nil, "pass", "", 1},
		{"stops at first failure", []Entry{cheap("a", "exit 3"), cheap("b", "exit 0")}, nil, "fail", "command-failed", 1},
		{"heavy command not started", []Entry{{Name: "h", Cmd: "exit 0", Rung: 0, Compiles: true}}, nil, "not-run", "local-not-enabled", 0},
		{"tree changed during run", []Entry{cheap("a", "exit 0")}, []string{"T1", "T2"}, "not-run", "changed-during-run", 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			proj := t.TempDir()
			env := &fakeEnv{trees: tc.trees}
			r, det := RunEntries(env, proj, cfg, tc.entries, "R0", "T")
			if r.Result != tc.wantResult || (tc.wantReason != "" && r.ReasonText() != tc.wantReason) {
				t.Fatalf("rung = %#v", r)
			}
			if len(det.Commands) != tc.wantRuns {
				t.Fatalf("ran %d commands, want %d", len(det.Commands), tc.wantRuns)
			}
			if tc.wantResult == "fail" {
				if det.Commands[0].Code != 3 || len(det.FailedOutput) != 1 || det.Commands[0].Log == "" {
					t.Fatalf("failure detail = %#v", det)
				}
				if r.Issuer != "legion" || !r.IssuerVerified {
					t.Fatalf("local command results are issued by legion: %#v", r)
				}
			}
		})
	}
}

func TestEvaluateStopsAfterFailure(t *testing.T) {
	proj := t.TempDir()
	cfg := localCfg(nil)
	entries := []Entry{
		{Name: "a", Cmd: "exit 4", Rung: 0},
		{Name: "b", Cmd: "exit 0", Rung: 2},
	}
	env := &fakeEnv{}
	rs, det := Evaluate(env, proj, cfg, "T", []string{"R0", "R2"}, "not-required", entries, nil, nil)
	if rs["R0"].Result != "fail" {
		t.Fatalf("R0 = %#v", rs["R0"])
	}
	if rs["R1"].ReasonText() != "not-required" {
		t.Fatalf("R1 reason = %s", rs["R1"].ReasonText())
	}
	if rs["R2"].Result != "not-run" || rs["R2"].ReasonText() != "earlier-rung-failed" {
		t.Fatalf("R2 = %#v", rs["R2"])
	}
	if len(det["R0"].Commands) != 1 || det["R2"].Commands != nil {
		t.Fatalf("details = %#v", det)
	}
}

func TestEvaluateR1FromDiagnostics(t *testing.T) {
	env := &fakeEnv{}
	cfg := localCfg(nil)
	ok := map[string]any{"status": "ok", "items": []any{}}
	bad := map[string]any{"status": "ok", "items": []any{map[string]any{"severity": "error", "message": "x"}}}
	gone := map[string]any{"status": "unavailable", "reason": "no provider"}
	for name, tc := range map[string]struct {
		diag map[string]any
		want string
	}{"clean": {ok, "pass"}, "errors": {bad, "fail"}, "unavailable": {gone, "not-run"}} {
		r, _ := EvalR1(env, t.TempDir(), cfg, nil, tc.diag, "T")
		if r.Result != tc.want {
			t.Errorf("%s: %#v", name, r)
		}
	}
}

// TestHelperReceipt stands in for receipt.verify_cmd; it only acts as a child
// of the test binary with LEGION_TEST_RECEIPT set to the JSON to print.
func TestHelperReceipt(t *testing.T) {
	out := os.Getenv("LEGION_TEST_RECEIPT")
	if out == "" {
		return
	}
	if out == "fail" {
		os.Exit(1)
	}
	os.Stdout.WriteString(out + "\n")
	os.Exit(0)
}

func receiptCfg(extra map[string]any) map[string]any {
	receipt := map[string]any{
		"verify_cmd": []any{os.Args[0], "-test.run=^TestHelperReceipt$", "--", "{receipt}", "{job_id}"},
		"pins":       map[string]any{},
	}
	for k, v := range extra {
		receipt[k] = v
	}
	return localCfg(map[string]any{
		"receipt": receipt,
		"ladder":  map[string]any{"R3": map[string]any{"source": "receipt"}},
	})
}

func payloadJSON(status string, exit int, tree string) string {
	body := map[string]any{
		"ok": true,
		"payload": map[string]any{
			"result":        map[string]any{"status": status, "exitCode": exit},
			"descendants":   map[string]any{"status": "tree-contained"},
			"inputBoundary": map[string]any{"status": "intact"},
			"gate":          map[string]any{"tree": tree},
		},
	}
	raw, _ := json.Marshal(body)
	return string(raw)
}

func runRows(rows ...state.Row) fakeRows {
	return func(query string, args ...any) []state.Row {
		switch {
		case strings.Contains(query, "receipt_path IS NOT NULL"):
			return rows
		case strings.Contains(query, "status = 'submitted'"):
			var out []state.Row
			for _, r := range rows {
				if r.Str("status") == "submitted" {
					out = append(out, r)
				}
			}
			return out
		}
		return nil
	}
}

func TestEvalReceipts(t *testing.T) {
	proj := t.TempDir()
	env := &fakeEnv{}
	row := func(tree, kind string) state.Row {
		return state.Row{"id": int64(5), "receipt_path": "r/one.json", "kind": kind, "tree": tree, "job_id": "job-7"}
	}
	tests := []struct {
		name       string
		helper     string
		rows       []state.Row
		wantResult string
		wantReason string
		wantIssuer string
	}{
		{"verified and bound", payloadJSON("SUCCEEDED", 0, "T"), []state.Row{row("T", "gate:test")}, "pass", "", "broker"},
		{"failed run", payloadJSON("FAILED", 1, "T"), []state.Row{row("T", "gate:test")}, "fail", "run-failed", "broker"},
		{"bound to another tree", payloadJSON("SUCCEEDED", 0, "OTHER"), []state.Row{row("T", "gate:test")}, "not-run", "unbound", "broker"},
		{"verifier refuses", "fail", []state.Row{row("T", "gate:test")}, "not-run", "receipt-unverified", "self"},
		{"verifier says not ok", `{"ok": false}`, []state.Row{row("T", "gate:test")}, "not-run", "receipt-unverified", "self"},
		{"wrong kind skipped", payloadJSON("SUCCEEDED", 0, "T"), []state.Row{row("T", "cargo:test")}, "not-run", "no-receipt", "self"},
		{"no receipts", payloadJSON("SUCCEEDED", 0, "T"), nil, "not-run", "no-receipt", "self"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LEGION_TEST_RECEIPT", tc.helper)
			r, _ := EvalReceipts(env, proj, receiptCfg(nil), "R3", "T", runRows(tc.rows...))
			if r.Result != tc.wantResult || r.ReasonText() != orNone(tc.wantReason) || r.Issuer != tc.wantIssuer {
				t.Fatalf("rung = %#v", r)
			}
			if tc.wantResult == "pass" {
				if r.ReceiptPath == nil || *r.ReceiptPath != "r/one.json" || r.JobID == nil || *r.JobID != "job-7" || !r.IssuerVerified {
					t.Fatalf("receipt bookkeeping wrong: %#v", r)
				}
			}
		})
	}
}

func orNone(s string) string {
	if s == "" {
		return "None"
	}
	return s
}

func TestEvalReceiptsPendingAndNewerRun(t *testing.T) {
	proj := t.TempDir()
	env := &fakeEnv{}
	t.Setenv("LEGION_TEST_RECEIPT", payloadJSON("FAILED", 1, "T"))
	failedRow := state.Row{"id": int64(5), "receipt_path": "r/one.json", "kind": "gate:test", "tree": "T", "job_id": "j", "status": "failed"}
	newer := state.Row{"id": int64(9), "kind": "gate:test", "tree": "T", "status": "submitted"}
	rows := func(query string, args ...any) []state.Row {
		switch {
		case strings.Contains(query, "receipt_path IS NOT NULL"):
			return []state.Row{failedRow}
		case strings.Contains(query, "id > ?"):
			if args[1].(int64) < 9 {
				return []state.Row{newer}
			}
			return nil
		case strings.Contains(query, "status = 'submitted'"):
			return []state.Row{newer}
		}
		return nil
	}
	r, _ := EvalReceipts(env, proj, receiptCfg(nil), "R3", "T", fakeRows(rows))
	if r.Result != "pending" || r.ReasonText() != "no-receipt" {
		t.Fatalf("a newer submitted run must keep the rung pending: %#v", r)
	}
	// With nothing recorded but a submitted run, the rung is pending.
	r, _ = EvalReceipts(env, proj, receiptCfg(nil), "R3", "T", fakeRows(func(q string, a ...any) []state.Row {
		if strings.Contains(q, "status = 'submitted'") && !strings.Contains(q, "id > ?") {
			return []state.Row{newer}
		}
		return nil
	}))
	if r.Result != "pending" {
		t.Fatalf("submitted without receipt: %#v", r)
	}
}

func TestVerifyReceiptPlaceholders(t *testing.T) {
	proj := t.TempDir()
	t.Setenv("LEGION_TEST_RECEIPT", payloadJSON("SUCCEEDED", 0, "T"))
	if ok, _, why := VerifyReceipt(proj, localCfg(nil), "x", nil); ok || why != "no verify_cmd" {
		t.Fatalf("no verify_cmd: %v %q", ok, why)
	}
	// {job_id} has no value without a row or provenance.
	if ok, _, why := VerifyReceipt(proj, receiptCfg(nil), "x", nil); ok || why != "missing job_id" {
		t.Fatalf("missing job id: %v %q", ok, why)
	}
	receipt := filepath.Join(proj, "r.json")
	writeFile(t, receipt, `{"receipt":{"provenance":{"payload":{"jobId":"from-receipt"}}}}`)
	ok, payload, why := VerifyReceipt(proj, receiptCfg(nil), receipt, nil)
	if !ok || why != "" || PayloadTree(payload) != "T" {
		t.Fatalf("verify with provenance job id: %v %v %q", ok, payload, why)
	}
	t.Setenv("LEGION_TEST_RECEIPT", "not json")
	if ok, _, why := VerifyReceipt(proj, receiptCfg(nil), receipt, nil); ok || why != "verify_cmd output is not JSON" {
		t.Fatalf("bad output: %v %q", ok, why)
	}
	t.Setenv("LEGION_TEST_RECEIPT", "fail")
	if ok, _, why := VerifyReceipt(proj, receiptCfg(nil), receipt, nil); ok || why != "verify_cmd exit 1" {
		t.Fatalf("exit status: %v %q", ok, why)
	}
}

func TestPayloadOK(t *testing.T) {
	good := map[string]any{
		"result":        map[string]any{"status": "SUCCEEDED", "exitCode": json.Number("0")},
		"descendants":   map[string]any{"status": "tree-contained"},
		"inputBoundary": map[string]any{"status": "unrequested"},
	}
	if !PayloadOK(good) {
		t.Fatal("good payload rejected")
	}
	mutations := map[string]func(map[string]any){
		"failed status": func(p map[string]any) { p["result"].(map[string]any)["status"] = "FAILED" },
		"exit code":     func(p map[string]any) { p["result"].(map[string]any)["exitCode"] = json.Number("2") },
		"descendants":   func(p map[string]any) { p["descendants"].(map[string]any)["status"] = "escaped" },
		"boundary":      func(p map[string]any) { p["inputBoundary"].(map[string]any)["status"] = "broken" },
		"missing key":   func(p map[string]any) { delete(p, "inputBoundary") },
	}
	for name, mutate := range mutations {
		clone, _ := state.DecodeJSON(state.Canon(good))
		p := clone.(map[string]any)
		mutate(p)
		if PayloadOK(p) {
			t.Errorf("%s: payload accepted", name)
		}
	}
}

// TestHelperCI stands in for ladder.R3.ci_cmd; it prints LEGION_TEST_CI, or
// exits 2 when that is "exit2". It only acts as a child of the test binary.
func TestHelperCI(t *testing.T) {
	out := os.Getenv("LEGION_TEST_CI")
	if out == "" {
		return
	}
	if out == "exit2" {
		os.Exit(2)
	}
	os.Stdout.WriteString(out + "\n")
	os.Exit(0)
}

func TestEvalCI(t *testing.T) {
	env := &fakeEnv{headTree: "HT"}
	cfg := localCfg(map[string]any{"ladder": map[string]any{"R3": map[string]any{
		"ci_cmd": `"` + os.Args[0] + `" -test.run=TestHelperCI`,
	}}})
	proj := t.TempDir()
	tests := []struct {
		name       string
		output     string
		wantResult string
		wantReason string
	}{
		{"ci green for tree", `{"ok":true,"verified":true,"tree":"T","run":42}`, "pass", ""},
		{"ci green for head tree", `{"ok":true,"verified":true,"tree":"HT"}`, "pass", ""},
		{"ci green for other tree", `{"ok":true,"verified":true,"tree":"X"}`, "not-run", "unbound"},
		{"ci not verified", `{"ok":true,"verified":false,"tree":"T"}`, "pending", "no-receipt"},
		{"ci not ok", `{"ok":false}`, "pending", "no-receipt"},
		{"ci output not json", `nothing`, "pending", "no-receipt"},
		{"ci command fails", `exit2`, "pending", "no-receipt"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LEGION_TEST_CI", tc.output)
			r, _ := EvalCI(env, proj, cfg, "T")
			if r.Result != tc.wantResult || r.ReasonText() != orNone(tc.wantReason) {
				t.Fatalf("rung = %#v", r)
			}
			if tc.wantResult == "pass" && (r.Issuer != "ci" || !r.IssuerVerified) {
				t.Fatalf("ci pass must be issued by ci: %#v", r)
			}
		})
	}
}

func TestTreeIdentity(t *testing.T) {
	proj := t.TempDir()
	cfg := localCfg(map[string]any{"ladder": map[string]any{"R0": map[string]any{"verdict_file": "v/{commit}.json"}}})
	env := &fakeEnv{head: "c0ffee0123456789c0ffee0123456789c0ffee01", headTree: "HT"}
	if TreeIdentity(env, proj, cfg) {
		t.Fatal("no verdict means no identity")
	}
	writeFile(t, filepath.Join(proj, "v", env.head+".json"), `{"status":"pass","commit":"`+env.head+`","tree":"HT"}`)
	if !TreeIdentity(env, proj, cfg) {
		t.Fatal("matching tree rejected")
	}
	writeFile(t, filepath.Join(proj, "v", env.head+".json"), `{"status":"pass","commit":"`+env.head+`","tree":"OTHER"}`)
	if TreeIdentity(env, proj, cfg) {
		t.Fatal("mismatched tree accepted")
	}
}

func TestGlobFilesRecursive(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "r", "a.json"), "{}")
	writeFile(t, filepath.Join(root, "r", "deep", "b.json"), "{}")
	writeFile(t, filepath.Join(root, "r", "deep", "c.txt"), "{}")
	got := globFiles(filepath.Join(root, "r", "**", "*.json"))
	if len(got) != 2 {
		t.Fatalf("recursive glob = %v", got)
	}
	if one := globFiles(filepath.Join(root, "r", "a.json")); len(one) != 1 {
		t.Fatalf("literal path = %v", one)
	}
	if none := globFiles(filepath.Join(root, "missing", "*.json")); len(none) != 0 {
		t.Fatalf("missing dir = %v", none)
	}
}

func TestTimeoutRunsAreBounded(t *testing.T) {
	cfg := localCfg(map[string]any{"verify": map[string]any{"timeout_s": 1}})
	if got := timeoutOf(cfg); got != time.Second {
		t.Fatalf("timeout = %v", got)
	}
	if got := timeoutOf(localCfg(map[string]any{"verify": map[string]any{"timeout_s": -5}})); got != 900*time.Second {
		t.Fatalf("invalid timeout = %v", got)
	}
}

func TestAMissingCommandOnWindowsIsNotTheCommandsOwnFailure(t *testing.T) {
	notFound := "'no-such-command-here' is not recognized as an internal or external command,\r\noperable program or batch file.\r\n"
	for _, c := range []struct {
		goos   string
		code   int
		stderr string
		want   bool
	}{
		{"windows", 1, notFound, true},
		{"windows", 9009, "", true},
		{"windows", 1, "assertion failed", false},
		{"windows", 2, notFound, false},
		{"linux", 1, notFound, false},
		{"darwin", 9009, "", false},
	} {
		if got := missingCommand(c.goos, c.code, c.stderr); got != c.want {
			t.Errorf("missingCommand(%s, %d, %q) = %v, want %v", c.goos, c.code, c.stderr, got, c.want)
		}
	}
}

func TestWorktreeTreeSeesASameSizeChangeMadeInTheSameSecond(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not installed: %v", err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", full...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	nextSecond := func() {
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second + 30*time.Millisecond)))
	}
	git("init", "-q")
	write("zero\n")
	git("add", "-A")
	git("commit", "-q", "-m", "start")
	env := GitEnv{HomeDir: t.TempDir()}
	for attempt := 0; attempt < 6; attempt++ {
		nextSecond()
		second := time.Now().Unix()
		write("one1\n")
		first := env.WorktreeTree(dir, nil)
		if again := env.WorktreeTree(dir, nil); again != first || first == "" {
			t.Fatalf("an unchanged tree changed its identity: %q then %q", first, again)
		}
		write("two2\n")
		if time.Now().Unix() != second {
			continue
		}
		nextSecond()
		if after := env.WorktreeTree(dir, nil); after == first {
			t.Fatalf("a same-size change made in the second of the last check was missed: tree %s both times", first)
		}
		return
	}
	t.Skip("this machine could not fit two writes and two checks inside one second")
}
