package regression

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test program stand in for a project's own check: it reads
// app.txt in the copy it is started in.
func TestMain(m *testing.M) {
	switch os.Getenv("REGRESSION_CHECK_ROLE") {
	case "":
		os.Exit(m.Run())
	case "check":
		mode := os.Getenv("REGRESSION_VARIANT")
		if slices.Contains(os.Args, "setup") {
			if mode == "wrong-phase" {
				fmt.Println("the primary key was lost")
			}
			os.Exit(0)
		}
		if slices.Contains(os.Args, "cleanup") {
			if mode == "bad-cleanup" {
				os.Exit(2)
			}
			_ = os.WriteFile(os.Getenv("REGRESSION_CLEANED"), []byte("yes"), 0o600)
			os.Exit(0)
		}
		raw, _ := os.ReadFile("app.txt")
		extra, _ := os.ReadFile("check.txt")
		fmt.Printf("check file: %s\ntoken = 'abcdefghijklmnop1234'\n", extra)
		state := strings.TrimSpace(string(raw))
		if mode == "source-change" {
			_ = os.WriteFile("app.txt", []byte("something else"), 0600)
		}
		if mode == "rewrite-check" {
			_ = os.WriteFile("check.txt", []byte("old"), 0600)
		}
		if state != "hang" {
			writeObservation(state, mode)
		}
		if mode == "wrong-phase" && state == "bug" {
			os.Exit(1)
		}
		switch state {
		case "bug":
			fmt.Println("the primary key was lost")
			os.Exit(1)
		case "crash":
			fmt.Println("network down")
			os.Exit(3)
		case "hang":
			time.Sleep(time.Minute)
		}
		fmt.Println("1 check passed")
		os.Exit(0)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func commit(t *testing.T, repo string, files map[string]string) string {
	t.Helper()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "state")
	return git(t, repo, "rev-parse", "HEAD")
}

func testCase(id, broken, fixed string) Case {
	self, _ := os.Executable()
	return Case{ID: id, Cause: "cause of " + id, Platform: "any", Trigger: "press the key", Expected: "it stays", Observed: "it goes",
		Entry: "main", Broken: broken, Fixed: fixed, Impact: "high", Recurrence: 1, Sources: []string{"issue 1"},
		Check: &Check{Test: "shortcut-preserved", Command: []string{self, "{case}", "{test}", "{result}"}, Files: []string{"check.txt"}, Failure: "the primary key was lost", Passed: "1 check passed", Timeout: 60}}
}

type project struct {
	t                   *testing.T
	repo, dir, register string
}

// newProject makes a repository whose app.txt goes from first to "ok".
func newProject(t *testing.T, first string, change func(*Case)) project {
	t.Helper()
	t.Setenv("REGRESSION_CHECK_ROLE", "check")
	t.Setenv("REGRESSION_CLEANED", filepath.Join(t.TempDir(), "cleaned"))
	// Every copy lands here, so the test can see that none is left behind.
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TEMP", temp)
	t.Setenv("TMP", temp)
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	broken := commit(t, repo, map[string]string{"app.txt": first})
	fixed := commit(t, repo, map[string]string{"app.txt": "ok"})
	commit(t, repo, map[string]string{"check.txt": "newest"})
	c := testCase("R1", broken, fixed)
	if change != nil {
		change(&c)
	}
	p := project{t, repo, t.TempDir(), filepath.Join(t.TempDir(), "register.json")}
	p.write(Register{Schema: 1, Project: "demo", Version: "1", Cases: []Case{c}})
	return p
}

func (p project) write(r Register) {
	p.t.Helper()
	if err := writeJSON(p.register, r); err != nil {
		p.t.Fatal(err)
	}
	if code, out := p.run("freeze"); code != 0 {
		p.t.Fatalf("freeze: %d %s", code, out)
	}
}

func (p project) run(sub string, args ...string) (int, string) {
	p.t.Helper()
	all := []string{sub, "--register", p.register}
	if sub != "check" && sub != "freeze" {
		all = append(all, "--repo", p.repo, "--results", p.dir)
		if sub != "mark" {
			all = append(all, "--current", "HEAD")
		}
	}
	var out bytes.Buffer
	code := RunCLI(append(all, args...), &out, &out, func(string) (func(), error) { return func() {}, nil })
	return code, out.String()
}

func (p project) report(args ...string) Report {
	p.t.Helper()
	_, out := p.run("report", append(args, "--json")...)
	var r Report
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		p.t.Fatalf("%v\n%s", err, out)
	}
	return r
}

func (p project) wantRejected(because string) {
	p.t.Helper()
	r := p.report()
	if r.Direct != 0 || r.Rows[0].State != "rejected" || !strings.Contains(r.Rows[0].Why, because) {
		p.t.Fatalf("want rejected because %q, got %+v", because, r.Rows[0])
	}
}

func TestReplayProvesACaseWithoutTouchingTheCheckout(t *testing.T) {
	p := newProject(t, "bug", nil)
	if code, out := p.run("replay"); code != 0 {
		t.Fatalf("replay: %d\n%s", code, out)
	}
	if r := p.report(); r.Direct != 1 || r.Total != 1 || !r.Met {
		t.Fatalf("report %+v", r)
	}
	log, err := os.ReadFile(filepath.Join(p.dir, "evidence", "R1-broken.log"))
	if err != nil || !strings.Contains(string(log), "check file: newest") {
		t.Fatalf("the broken copy did not get the current check: %v\n%s", err, log)
	}
	if strings.Contains(string(log), "abcdefghijklmnop1234") {
		t.Fatal("a secret is in the evidence")
	}
	if status := git(t, p.repo, "status", "--porcelain"); status != "" {
		t.Fatalf("the checkout changed: %s", status)
	}
	if left, _ := os.ReadDir(os.TempDir()); len(left) != 0 {
		t.Fatalf("copies left behind: %v", left)
	}
}

func TestAFailureForAnotherReasonIsNotEvidence(t *testing.T) {
	p := newProject(t, "crash", nil)
	if code, _ := p.run("replay"); code != 1 {
		t.Fatalf("replay exit %d, want 1", code)
	}
	p.wantRejected("another reason")
}

func TestACheckThatPassesOnTheBrokenRevisionIsNotEvidence(t *testing.T) {
	p := newProject(t, "ok again", nil)
	p.run("replay")
	p.wantRejected("does not catch")
}

func TestAnInterruptedReplayDropsTheOldProofAndCleansUp(t *testing.T) {
	self, _ := os.Executable()
	p := newProject(t, "hang", func(c *Case) { c.Check.Timeout, c.Check.Cleanup = 1, []string{self, "cleanup"} })
	started := time.Now()
	p.run("replay")
	if took := time.Since(started); took > 40*time.Second {
		t.Fatalf("the check was not stopped: %s", took)
	}
	p.wantRejected("ran out of time")
	if _, err := os.Stat(os.Getenv("REGRESSION_CLEANED")); err != nil {
		t.Fatal("the cleanup did not run after the timeout")
	}

	register, _ := loadFrozen(p.register)
	c := register.Cases[0]
	results := Results{Schema: 1, Cases: map[string]Result{"R1": {Runs: map[string]Run{"fixed": {}, "current": {}}}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := replayer{ctx: ctx, repo: p.repo, dir: p.dir, current: git(t, p.repo, "rev-parse", "HEAD"), out: &bytes.Buffer{}}
	if err := r.replay(c, results); err == nil {
		t.Fatal("an interrupted replay reported success")
	}
	stored, err := loadResults(p.dir)
	if err != nil || len(stored.Cases["R1"].Runs) != 1 || !strings.Contains(stored.Cases["R1"].Runs["broken"].Stopped, "interrupted") {
		t.Fatalf("old proof kept after an interruption: %+v %v", stored, err)
	}
}

func TestStaleMissingOrEditedEvidenceStopsCounting(t *testing.T) {
	p := newProject(t, "bug", nil)
	p.run("replay")
	log := filepath.Join(p.dir, "evidence", "R1-fixed.log")
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(log, append(raw, "1 check passed"...), 0o600); err != nil {
		t.Fatal(err)
	}
	p.wantRejected("changed after the run")
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}
	p.wantRejected("missing")
	if err := os.WriteFile(log, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := p.report(); r.Direct != 1 {
		t.Fatalf("restored evidence is not accepted: %+v", r.Rows)
	}
	commit(t, p.repo, map[string]string{"app.txt": "ok, newer"})
	p.wantRejected("another revision")
}

func TestAChangedCheckNeedsNewRuns(t *testing.T) {
	p := newProject(t, "bug", nil)
	p.run("replay")
	register, _ := loadFrozen(p.register)
	register.Cases[0].Check.Passed = "passed"
	p.write(register) // a check is not part of the denominator: no new version
	p.wantRejected("the check changed")
}

func TestGateBuildsAreRecordedNotReplayed(t *testing.T) {
	p := newProject(t, "bug", func(c *Case) { c.Check.Command = []string{"go", "test", "./..."} })
	commit(t, p.repo, map[string]string{".gate.toml": ""})
	if code, out := p.run("replay"); code != 1 || !strings.Contains(out, "through Gate") {
		t.Fatalf("%d %s", code, out)
	}
	for _, run := range [][3]string{{"broken", "1", "the primary key was lost"}, {"fixed", "0", "1 check passed"}, {"current", "0", "1 check passed"}} {
		log := filepath.Join(t.TempDir(), "gate.log")
		if err := os.WriteFile(log, []byte(run[2]), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, out := p.run("record", "--case", "R1", "--run", run[0], "--exit", run[1], "--log", log); code != 0 {
			t.Fatalf("%v: %d %s", run, code, out)
		}
		if run[0] == "broken" {
			if report := p.report(); report.Direct != 0 || !strings.Contains(report.Rows[0].Why, "unverified") {
				t.Fatal("import was attributed to a run")
			}
		}
	}
	if r := p.report(); r.Direct != 0 {
		t.Fatalf("%+v", r.Rows)
	}
}

// Forty cases need 36 direct ones; no pin, partial or blocked case fills the gap.
func TestTheTargetCountsDirectCasesOnly(t *testing.T) {
	p := newProject(t, "bug", nil)
	register, _ := loadFrozen(p.register)
	one := register.Cases[0]
	register.Version, register.Cases = "2", nil
	for i := range 40 {
		c := one
		c.ID, c.Cause = fmt.Sprintf("R%d", i+1), fmt.Sprintf("cause %d", i+1)
		register.Cases = append(register.Cases, c)
	}
	p.write(register)
	var selected []string
	for i := range 35 {
		selected = append(selected, "--case", fmt.Sprintf("R%d", i+1))
	}
	if code, out := p.run("replay", selected...); code != 0 {
		t.Fatal(out)
	}
	for i, state := range []string{"rollback", "partial", "blocked"} {
		if code, out := p.run("mark", "--case", fmt.Sprintf("R%d", 36+i), "--state", state, "--note", "why"); code != 0 {
			t.Fatalf("mark %s: %d %s", state, code, out)
		}
	}
	r := p.report()
	want := map[string]int{"direct": 35, "rollback": 1, "partial": 1, "blocked": 1, "untested": 2}
	if r.Required != 36 || r.Gap != 1 || r.Met || !reflect.DeepEqual(r.Counts, want) || r.Rows[0].State == "direct" {
		t.Fatalf("%+v", r)
	}
	base := filepath.Join(t.TempDir(), "base.json")
	if err := writeJSON(base, r); err != nil {
		t.Fatal(err)
	}
	results, _ := loadResults(p.dir)
	results.Cases["R40"] = results.Cases["R1"]
	if err := results.save(p.dir); err != nil {
		t.Fatal(err)
	}
	if r := p.report(); r.Direct != 35 || r.Counts["rejected"] != 1 {
		t.Fatal("receipt from another case counted")
	}
	if code, out := p.run("replay", "--case", "R40"); code != 0 {
		t.Fatal(out)
	}
	if code, out := p.run("report", "--baseline", base); code != 0 || !strings.Contains(out, "36 of 40") || !strings.Contains(out, "change +1") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestAnEmptyRegisterIsUnmeasured(t *testing.T) {
	p := newProject(t, "bug", nil)
	p.write(Register{Schema: 1, Project: "demo", Version: "2", Unknown: []Aside{{"U1", "never reproduced"}}})
	if code, out := p.run("report"); code != 1 || !strings.Contains(out, "Unmeasured") {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestTheRegisterRefusesDuplicatesAndSilentChanges(t *testing.T) {
	p := newProject(t, "bug", nil)
	register, _ := loadFrozen(p.register)
	twice := register
	other := register.Cases[0]
	other.Cause = "another"
	twice.Cases = append(slices.Clone(register.Cases), other)
	if got := strings.Join(twice.problems(), "\n"); !strings.Contains(got, "duplicate ID") {
		t.Fatal(got)
	}
	other = register.Cases[0]
	other.ID = "R2"
	twice.Cases = append(slices.Clone(register.Cases), other)
	if got := strings.Join(twice.problems(), "\n"); !strings.Contains(got, "same cause and platform as R1") {
		t.Fatal(got)
	}
	other.Platform = "macos"
	twice.Cases[1] = other
	if got := twice.problems(); len(got) != 0 {
		t.Fatalf("a failure of another platform is a case of its own: %v", got)
	}
	if err := writeJSON(p.register, twice); err != nil {
		t.Fatal(err)
	}
	if code, out := p.run("report"); code != 2 || !strings.Contains(out, "changed after version 1") {
		t.Fatalf("%d %s", code, out)
	}
	if code, out := p.run("freeze"); code != 2 || !strings.Contains(out, "new version") {
		t.Fatalf("%d %s", code, out)
	}
}

// The schema and the example that ship with the skill say what the program reads.
func TestTheSkillsSchemaAndExampleMatchTheProgram(t *testing.T) {
	folder := filepath.Join("..", "..", "skill-library", "library", "engineering", "test", "references", "regression")
	if _, err := loadRegister(filepath.Join(folder, "register.example.json")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(folder, "register.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	type node struct {
		Properties map[string]*node
		Items      *node
	}
	var schema node
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	one := schema.Properties["cases"].Items
	for _, pair := range []struct {
		value any
		node  *node
	}{{Register{}, &schema}, {Case{}, one}, {Check{}, one.Properties["check"]}, {Aside{}, schema.Properties["excluded"].Items}} {
		var fields, named []string
		for f := range reflect.TypeOf(pair.value).NumField() {
			fields = append(fields, strings.Split(reflect.TypeOf(pair.value).Field(f).Tag.Get("json"), ",")[0])
		}
		for name := range pair.node.Properties {
			named = append(named, name)
		}
		slices.Sort(fields)
		slices.Sort(named)
		if !slices.Equal(fields, named) {
			t.Fatalf("%T: program %v, schema %v", pair.value, fields, named)
		}
	}
}
