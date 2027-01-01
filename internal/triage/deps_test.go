package triage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const depsRepo = "example/deps"

func depsProvider(t *testing.T, bodies map[int]string, outside map[int]string) string {
	t.Helper()
	state := FileFakeState{Repo: depsRepo, States: map[int]string{}, Bodies: map[int]string{}}
	nums := make([]int, 0, len(bodies))
	for n := range bodies {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	for _, n := range nums {
		state.Issues = append(state.Issues, IssueSummary{Repo: depsRepo, Number: n, Title: fmt.Sprintf("ticket %d", n)})
		state.States[n], state.Bodies[n] = "OPEN", bodies[n]
	}
	for n, s := range outside {
		state.States[n] = s
	}
	path := filepath.Join(t.TempDir(), "provider.json")
	if err := WriteFileFakeState(path, state); err != nil {
		t.Fatal(err)
	}
	return path
}

func itemsByNumber(t *testing.T, st *Store) map[int]ItemRow {
	t.Helper()
	rows, err := st.ListItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[int]ItemRow{}
	for _, r := range rows {
		out[r.IssueNumber] = r
	}
	return out
}

func TestDependenciesOrderTheRunAndRequeueReopensWhatWaited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	provider := depsProvider(t, map[int]string{
		1: "**Depends on:** #5",
		2: "Blocked by: https://github.com/example/deps/issues/1",
		3: "Depends on: #90",
		4: "Depends on: #91\nThis text mentions #3 only.",
		5: "Depends on: none",
	}, map[int]string{90: "OPEN", 91: "CLOSED"})
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var order []int
	var feedback string
	five := DispKeepOpen
	run := func() ReconcileReport {
		rep, err := RunDriverOnce(ctx, st, &FileFakeProvider{Path: provider}, func(_ context.Context, b WorkerBatch) ([]Receipt, error) {
			it := b.Items[0]
			order = append(order, it.IssueNumber)
			disp := DispImplemented
			if it.IssueNumber == 5 {
				disp, feedback = five, it.Feedback
			}
			r := Receipt{Repo: it.Repo, IssueNumber: it.IssueNumber, AttemptID: it.AttemptID, Disposition: disp}
			if disp == DispImplemented {
				r.IssueContentDigest, r.EvidenceURL = it.IssueContentDigest, "scratch:integrated"
			}
			return []Receipt{r}, nil
		}, DriverConfig{Repo: depsRepo, BatchSize: 1, Concurrency: 1, Deps: DepsFromBody})
		if err != nil || !rep.Complete {
			t.Fatalf("report=%+v error=%v", rep, err)
		}
		return rep
	}

	rep := run()
	if !slices.Equal(order, []int{5, 4}) || rep.BlockedCount != 3 {
		t.Fatalf("order=%v report=%+v", order, rep)
	}
	rows := itemsByNumber(t, st)
	for n, want := range map[int]string{1: "#5 (keep_open)", 2: "#1 (waiting too)", 3: "#90 (open, outside this run)"} {
		if r := rows[n]; !r.Waiting || r.Attempts != 0 || !strings.Contains(r.Blocker, want) {
			t.Fatalf("#%d: %+v", n, r)
		}
	}

	five = DispImplemented
	if n, err := st.Requeue(ctx, &FileFakeProvider{Path: provider}, depsRepo, []int{5}, "scope corrected", 0); err != nil || n != 4 {
		t.Fatalf("opened %d: %v", n, err)
	}
	order = nil
	rep = run()
	if !slices.Equal(order, []int{5, 1, 2}) || feedback != "scope corrected" || rep.AcceptedCount != 4 || rep.BlockedCount != 1 {
		t.Fatalf("order=%v feedback=%q report=%+v", order, feedback, rep)
	}
}

func TestPlanCountsWhatEachIssueHoldsUp(t *testing.T) {
	ctx := context.Background()
	provider := &FileFakeProvider{Path: depsProvider(t, map[int]string{
		1: "", 2: "Depends on: #1", 3: "Depends on: #2", 4: "", 5: "Depends on: #6", 6: "Depends on: #5", 7: "Depends on: #6",
	}, nil)}
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FreezeIntake(ctx, provider, FreezeOptions{Repo: depsRepo}); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDependencies(ctx, provider, DepsFromBody); err != nil {
		t.Fatal(err)
	}
	plan, err := st.Plan(ctx, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Total != 7 || plan.StartNow != 2 || plan.NeverStarts != 5 || plan.CanFinish != 1 || len(plan.Cycle) != 2 {
		t.Fatalf("plan: %+v", plan)
	}
	for _, p := range plan.Issues {
		if p.Number == 1 && p.Behind != 2 {
			t.Fatalf("#1 holds up %d issues, want 2", p.Behind)
		}
	}

	file := filepath.Join(t.TempDir(), "deps.json")
	if err := os.WriteFile(file, []byte(`{"4":[1],"5":[],"6":[],"7":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordDependencies(ctx, provider, file); err != nil {
		t.Fatal(err)
	}
	if plan, err = st.Plan(ctx, nil); err != nil || plan.StartNow != 4 || len(plan.Cycle) != 0 {
		t.Fatalf("plan from file: %+v %v", plan, err)
	}
}

func TestReceiptsCountOnlyAfterTheCheckAndTheLanding(t *testing.T) {
	if err := checkWorkerCommand("required"); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	provider := depsProvider(t, map[int]string{1: "", 2: "", 3: "Depends on: #2", 4: ""}, nil)
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/usr/bin/env python3\nimport json,os,sys,time\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	worker := write("worker", `
out=[]
for it in json.load(open(os.environ["LEGION_TRIAGE_BATCH_FILE"]))["items"]:
    open(it["workDir"]+"/attempts","a").write(it.get("feedback","-")+"\n")
    n=it["issueNumber"]; d="blocked" if n==4 else "implemented"
    out.append(dict(repo=it["repo"],issueNumber=n,attemptId=it["attemptId"],issueContentDigest=it.get("issueContentDigest", ""),evidenceUrl="scratch:integrated" if d=="implemented" else "",disposition=d,blocker="gave up" if n==4 else "",checkedBy="me"))
json.dump(out,open(os.environ["LEGION_TRIAGE_RECEIPTS_FILE"],"w"))
`)
	verdicts := `
req=json.load(open(os.environ["LEGION_TRIAGE_VERDICT_REQUEST_FILE"])); out=[]
for it in req["items"]:
    ok,why=judge(it); out.append(dict(repo=it["repo"],issueNumber=it["issueNumber"],attemptId=it["attemptId"],accepted=ok,reason=why))
json.dump(out,open(os.environ["LEGION_TRIAGE_VERDICTS_FILE"],"w"))
`
	check := write("check", `
def judge(it): return (it["issueNumber"]!=1 or it["attempt"]>1, "proof does not compare with main")
`+verdicts)
	land := write("land", `
d=os.path.dirname(os.path.abspath(__file__))
def judge(it):
    os.mkdir(d+"/landing"); time.sleep(0.1); os.rmdir(d+"/landing")
    assert it["issueNumber"]!=4
    return (it["issueNumber"]!=2 or it["attempt"]>1, "merge conflict")
`+verdicts)

	st, err := OpenStore(filepath.Join(dir, "run"))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	runDir := filepath.Join(dir, "run")
	rep, err := RunCoordinatorProcess(ctx, CoordinatorProcessConfig{
		RunDir: runDir, Repo: depsRepo, FakeProvider: provider, WorkerCmd: worker, CheckCmd: check, LandCmd: land,
		Deps: DepsFromBody, BatchSize: 1, Concurrency: 2, LeaseTTL: 5 * time.Second, CoordTTL: 5 * time.Second,
	})
	if err != nil || !rep.Complete || rep.AcceptedCount != 3 || rep.BlockedCount != 1 {
		t.Fatalf("report=%+v error=%v", rep, err)
	}
	if rep.Quality.Sampled != 6 || rep.Quality.Disagreed != 1 {
		t.Fatalf("quality: %+v", rep.Quality)
	}
	for n, want := range map[int]string{1: "-\ncheck: proof does not compare with main\n", 2: "-\nland: merge conflict\n", 3: "-\n", 4: "-\n"} {
		got, err := os.ReadFile(filepath.Join(runDir, "work", "example-deps", fmt.Sprint(n), "attempts"))
		if err != nil || string(got) != want {
			t.Fatalf("#%d attempts %q: %v", n, got, err)
		}
	}
	files, err := filepath.Glob(filepath.Join(runDir, "batches", "*.out.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var recs []Receipt
		if err := json.Unmarshal(raw, &recs); err != nil || len(recs) != 1 || recs[0].CheckedBy != "check" {
			t.Fatalf("%s holds an unchecked receipt: %s", f, raw)
		}
	}
}

func TestCheckWithoutAVerdictDoesNotCount(t *testing.T) {
	if err := checkWorkerCommand("required"); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	run := verifiedWorkerRunner(dir, workerCommands{
		worker: `echo '[{"repo":"example/deps","issueNumber":1,"attemptId":7,"disposition":"coded_qualification_pending"}]'`,
		check:  "exit 3", workerTimeout: 10 * time.Second, checkTimeout: 10 * time.Second,
	})
	recs, err := run(context.Background(), WorkerBatch{WorkerID: "w", Items: []AssignedItem{{Repo: depsRepo, IssueNumber: 1, AttemptID: 7}}})
	if err == nil || len(recs) != 1 || !strings.Contains(recs[0].Rejection, "no verdict") {
		t.Fatalf("receipts=%+v error=%v", recs, err)
	}
	if saved, _ := filepath.Glob(filepath.Join(dir, "batches", "*.out.json")); len(saved) != 0 {
		t.Fatalf("an unjudged receipt was saved for recovery: %v", saved)
	}
}
