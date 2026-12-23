package triage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Quota after 10 of 25 issues, then a killed coordinator: the same run finishes on its own,
// judges only what is missing, spends no retry on quota and holds a duplicate cycle open.
func TestSupervisedModelWorkerSurvivesQuotaAndCoordinatorKill(t *testing.T) {
	if err := checkWorkerCommand("required"); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	const repo = "Orthic-Labs/fake-worker"
	state := FileFakeState{Repo: repo, States: map[int]string{}}
	for i := 1; i <= 25; i++ {
		state.Issues = append(state.Issues, IssueSummary{Repo: repo, Number: i, Title: fmt.Sprintf("synthetic %d", i), State: "OPEN"})
		state.States[i] = "OPEN"
	}
	fakePath := filepath.Join(dir, "fake.json")
	if err := WriteFileFakeState(fakePath, state); err != nil {
		t.Fatal(err)
	}
	// Fake model: logs every issue it judges, refuses the third call for quota, then recovers.
	claude := filepath.Join(dir, "claude")
	script := `#!/usr/bin/env python3
import json,sys,os,time,re
d=os.path.dirname(os.path.abspath(__file__))
items=json.loads(sys.stdin.read().split("\n\n")[-1].split("\n")[-1])
n=len(open(d+"/calls").readlines()) if os.path.exists(d+"/calls") else 0
open(d+"/calls","a").write("%f\n"%time.time())
if n==2:
    print(json.dumps({"is_error":True,"result":"Claude usage limit reached"})); sys.exit(1)
time.sleep(0.4)
out=[]
for it in items:
    k=it["issueNumber"]; open(d+"/judged","a").write("%d\n"%k)
    j={"issueNumber":k,"disposition":"keep_open","notes":"n"}
    if k in (1,2): j={"issueNumber":k,"disposition":"superseded_by","proposedTarget":"#%d"%(3-k),"evidenceUrl":"https://example.invalid","notes":"cycle"}
    out.append(j)
print(json.dumps({"is_error":False,"result":"","structured_output":{"judgments":out}}))
`
	if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_TRIAGE_HELPER_PROCESS", "1")
	worker := fmt.Sprintf("'%s' -test.run=TestHelperTriageCoordinatorProcess -- worker --chunk 5 --claude-bin '%s'", exe, claude)

	killed := make(chan bool, 1)
	go func() {
		for ctx.Err() == nil {
			time.Sleep(20 * time.Millisecond)
			log, _ := os.ReadFile(filepath.Join(dir, "supervisor.jsonl"))
			st, err := OpenStore(dir)
			if err != nil {
				continue
			}
			rep, err := st.Reconcile(ctx, time.Now().UnixMilli())
			st.Close()
			if err != nil || rep.AcceptedCount < 10 || rep.Complete || !strings.Contains(string(log), "quota_pause") {
				continue
			}
			for _, line := range strings.Split(string(log), "\n") {
				var ev SupervisorEvent
				if json.Unmarshal([]byte(line), &ev) == nil && ev.Event == "spawn" && ev.ChildPID > 0 {
					p, _ := os.FindProcess(ev.ChildPID)
					_ = p.Kill()
					killed <- true
					return
				}
			}
		}
	}()

	rep, err := RunProcessSupervisor(ctx, ProcessSupervisorConfig{
		RunDir: dir, Repo: repo, RunID: "quota-25", FakeProvider: fakePath, WorkerCmd: worker,
		BatchSize: 10, Concurrency: 1, LeaseTTL: time.Second, CoordTTL: time.Second,
		QuotaBackoff: 2 * time.Second, BinaryPath: exe,
		BinaryArgs: []string{"-test.run=TestHelperTriageCoordinatorProcess", "--"},
	})
	if err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "supervisor.jsonl"))
	t.Logf("restart log:\n%s", log)
	select {
	case <-killed:
	default:
		t.Fatal("coordinator was never killed")
	}
	if !rep.Complete || rep.AcceptedCount != 25 || rep.BlockedCount != 0 {
		t.Fatalf("report: %+v", rep)
	}
	if !strings.Contains(string(log), "quota_pause") {
		t.Fatal("no quota pause recorded")
	}
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	at := strings.Fields(string(calls))
	refused, _ := strconv.ParseFloat(at[2], 64)
	next, _ := strconv.ParseFloat(at[3], 64)
	if next-refused < 2 {
		t.Fatalf("quota pause lost across restart: next model call after %.2fs", next-refused)
	}
	judged, _ := os.ReadFile(filepath.Join(dir, "judged"))
	seen := map[string]int{}
	for _, n := range strings.Fields(string(judged)) {
		seen[n]++
	}
	redone := 0
	for _, c := range seen {
		redone += c - 1
	}
	// The 1 <-> 2 duplicate cycle stays open: neither side is eligible to close.
	st, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	plan, err := st.PreviewGraph(ctx, &FileFakeProvider{Path: fakePath}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range plan.OrderedApply {
		if (row.IssueNumber == 1 || row.IssueNumber == 2) && row.Disposition == DispSupersededBy {
			t.Fatalf("cycle member #%d is still in the apply order", row.IssueNumber)
		}
	}
	// Only the chunk in flight when the coordinator died may be judged twice.
	if len(seen) != 25 || redone > 10 {
		t.Fatalf("judged %d distinct, %d repeats", len(seen), redone)
	}
}

// The coordinator dies after the worker saved receipts but before they were accepted:
// the restart must accept them from disk, not ask the model again.
func TestRestartAcceptsSavedReceiptsWithoutRejudging(t *testing.T) {
	if err := checkWorkerCommand("required"); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()
	const repo = "Orthic-Labs/fake-saved"
	state := FileFakeState{Repo: repo, States: map[int]string{}}
	for i := 1; i <= 10; i++ {
		state.Issues = append(state.Issues, IssueSummary{Repo: repo, Number: i, Title: fmt.Sprintf("synthetic %d", i), State: "OPEN"})
		state.States[i] = "OPEN"
	}
	fakePath := filepath.Join(dir, "fake.json")
	if err := WriteFileFakeState(fakePath, state); err != nil {
		t.Fatal(err)
	}
	// The second model call hangs long enough for the coordinator to die with five receipts on disk.
	claude := filepath.Join(dir, "claude")
	script := `#!/usr/bin/env python3
import json,sys,os,time
d=os.path.dirname(os.path.abspath(__file__))
items=json.loads(sys.stdin.read().strip().split("\n")[-1])
for it in items: open(d+"/judged","a").write("%d\n"%it["issueNumber"])
if items[0]["issueNumber"]==6 and not os.path.exists(d+"/hung"):
    open(d+"/hung","w").close(); time.sleep(3); sys.exit(1)
print(json.dumps({"is_error":False,"structured_output":{"judgments":[{"issueNumber":i["issueNumber"],"disposition":"keep_open","notes":"n"} for i in items]}}))
`
	if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEGION_TRIAGE_HELPER_PROCESS", "1")
	worker := fmt.Sprintf("'%s' -test.run=TestHelperTriageCoordinatorProcess -- worker --chunk 5 --claude-bin '%s'", exe, claude)

	killed := make(chan bool, 1)
	go func() {
		for ctx.Err() == nil {
			time.Sleep(20 * time.Millisecond)
			if _, err := os.Stat(filepath.Join(dir, "hung")); err != nil {
				continue
			}
			log, _ := os.ReadFile(filepath.Join(dir, "supervisor.jsonl"))
			for _, line := range strings.Split(string(log), "\n") {
				var ev SupervisorEvent
				if json.Unmarshal([]byte(line), &ev) == nil && ev.Event == "spawn" && ev.ChildPID > 0 {
					p, _ := os.FindProcess(ev.ChildPID)
					_ = p.Kill()
					killed <- true
					return
				}
			}
		}
	}()

	rep, err := RunProcessSupervisor(ctx, ProcessSupervisorConfig{
		RunDir: dir, Repo: repo, RunID: "saved-10", FakeProvider: fakePath, WorkerCmd: worker,
		BatchSize: 10, Concurrency: 1, LeaseTTL: time.Second, CoordTTL: time.Second,
		BinaryPath: exe, BinaryArgs: []string{"-test.run=TestHelperTriageCoordinatorProcess", "--"},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-killed:
	default:
		t.Fatal("coordinator was never killed")
	}
	if !rep.Complete || rep.AcceptedCount != 10 {
		t.Fatalf("report: %+v", rep)
	}
	judged, _ := os.ReadFile(filepath.Join(dir, "judged"))
	seen := map[string]int{}
	for _, n := range strings.Fields(string(judged)) {
		seen[n]++
	}
	for i := 1; i <= 5; i++ {
		if c := seen[strconv.Itoa(i)]; c != 1 {
			t.Fatalf("issue %d was sent to the model %d times, want 1", i, c)
		}
	}
}

// A second supervisor on a live run must be refused before it touches receipts or leases.
func TestSecondSupervisorLeavesLiveRunUntouched(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	unlock, err := lockRun(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = RunProcessSupervisor(ctx, ProcessSupervisorConfig{RunDir: dir, Repo: "o/r", FakeProvider: "unused"})
	if err == nil || !strings.Contains(err.Error(), "already supervising") {
		t.Fatalf("second supervisor was not refused: %v", err)
	}
	if _, serr := os.Stat(filepath.Join(dir, "supervisor.jsonl")); serr == nil {
		t.Fatal("refused supervisor still spawned a coordinator")
	}
	unlock()
	again, err := lockRun(dir)
	if err != nil {
		t.Fatalf("lock not released: %v", err)
	}
	again()
}
