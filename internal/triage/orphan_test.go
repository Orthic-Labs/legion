package triage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestHelperTriageSupervisor is a supervisor in its own process, so a test can kill it alone.
func TestHelperTriageSupervisor(t *testing.T) {
	raw := os.Getenv("LEGION_TRIAGE_HELPER_SUPERVISOR")
	if raw == "" {
		return
	}
	var cfg ProcessSupervisorConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := RunProcessSupervisor(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

// Only the supervisor dies; its coordinator lives on with leased work and a saved chunk.
// The replacement must change none of it, and finishes the run once the orphan is done.
func TestReplacementSupervisorLeavesLiveCoordinatorAlone(t *testing.T) {
	if err := checkWorkerCommand("required"); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()
	const repo = "Orthic-Labs/fake-orphan"
	state := FileFakeState{Repo: repo, States: map[int]string{}}
	for i := 1; i <= 10; i++ {
		state.Issues = append(state.Issues, IssueSummary{Repo: repo, Number: i, Title: fmt.Sprintf("synthetic %d", i), State: "OPEN"})
		state.States[i] = "OPEN"
	}
	fakePath := filepath.Join(dir, "fake.json")
	if err := WriteFileFakeState(fakePath, state); err != nil {
		t.Fatal(err)
	}
	// Fake model: answers the first chunk, then holds the rest until "release" exists.
	claude := filepath.Join(dir, "claude")
	script := `#!/usr/bin/env python3
import json,os,sys,time
d=os.path.dirname(os.path.abspath(__file__))
items=json.loads(sys.stdin.read().strip().split("\n")[-1])
while os.path.exists(d+"/judged") and not os.path.exists(d+"/release"): time.sleep(0.05)
for it in items: open(d+"/judged","a").write("%d\n"%it["issueNumber"])
out=[{"issueNumber":it["issueNumber"],"disposition":"keep_open","notes":"n"} for it in items]
print(json.dumps({"is_error":False,"result":"","structured_output":{"judgments":out}}))
`
	if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.WriteFile(filepath.Join(dir, "release"), nil, 0o644) }()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_TRIAGE_HELPER_PROCESS", "1")
	cfg := ProcessSupervisorConfig{
		RunDir: dir, Repo: repo, RunID: "orphan-10", FakeProvider: fakePath,
		WorkerCmd: fmt.Sprintf("'%s' -test.run=TestHelperTriageCoordinatorProcess -- worker --chunk 5 --claude-bin '%s'", exe, claude),
		BatchSize: 10, Concurrency: 1, LeaseTTL: 3 * time.Second, CoordTTL: 3 * time.Second, BinaryPath: exe,
		BinaryArgs: []string{"-test.run=TestHelperTriageCoordinatorProcess", "--"},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	first := exec.CommandContext(ctx, exe, "-test.run=^TestHelperTriageSupervisor$")
	first.Env = append(os.Environ(), "LEGION_TRIAGE_HELPER_SUPERVISOR="+string(raw))
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	saved := func() string {
		files, _ := filepath.Glob(filepath.Join(dir, "batches", "*.out.json"))
		var all strings.Builder
		for _, f := range files {
			b, _ := os.ReadFile(f)
			all.Write(b)
		}
		return all.String()
	}
	for {
		var receipts []Receipt
		if json.Unmarshal([]byte(saved()), &receipts) == nil && len(receipts) == 5 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("orphan never saved a chunk")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := first.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = first.Wait()

	rows := func() string {
		st, err := OpenStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		items, err := st.ListItems(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, it := range items {
			fmt.Fprintf(&b, "#%d %s attempt=%d tries=%d\n", it.IssueNumber, it.State, it.AttemptID, it.Attempts)
		}
		return b.String()
	}
	before, savedBefore := rows(), saved()
	if strings.Count(before, string(StateLeased)) != 10 {
		t.Fatalf("expected 10 leased rows:\n%s", before)
	}

	type result struct {
		rep ReconcileReport
		err error
	}
	done := make(chan result, 1)
	go func() {
		rep, err := RunProcessSupervisor(ctx, cfg)
		done <- result{rep, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("replacement returned while the orphan was live: %+v %v\n%s", r.rep, r.err, rows())
	case <-time.After(4 * time.Second): // longer than both TTLs: only the orphan's heartbeat holds them
	}
	if after := rows(); after != before {
		t.Fatalf("replacement changed the live coordinator's rows:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if saved() != savedBefore {
		t.Fatal("replacement changed the live coordinator's receipts")
	}

	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil {
		t.Fatal(r.err)
	}
	if !r.rep.Complete || r.rep.AcceptedCount != 10 || r.rep.BlockedCount != 0 {
		t.Fatalf("report: %+v", r.rep)
	}
	judged, _ := os.ReadFile(filepath.Join(dir, "judged"))
	if n := len(strings.Fields(string(judged))); n != 10 {
		t.Fatalf("judged %d issues, want 10 with no repeats", n)
	}
}
