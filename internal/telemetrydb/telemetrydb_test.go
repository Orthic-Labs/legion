package telemetrydb

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"github.com/bogusyogi/rightkit/rundb/store"
	"github.com/bogusyogi/rightkit/rundb/store/storetest"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

func facts(ctx context.Context, db *sql.DB) (f storetest.Facts, err error) {
	return f, db.QueryRowContext(ctx, `select count(*), count(*) filter (where outcome = 'pass'), count(*) filter (where outcome = 'fail'),
			count(*) filter (where outcome = 'interrupted'), count(*) filter (where outcome = 'unknown'),
			(select count(*) from problems where state = 'open'), (select count(*) from problems where state = 'recovered'),
			(select count(*) from quarantine), count(*) filter (where gate_run_id <> '') from runs`).
		Scan(&f.Runs, &f.Passed, &f.Failed, &f.Interrupted, &f.Open, &f.OpenProblems, &f.Recovered, &f.Quarantined, &f.Linked)
}

func dump(ctx context.Context, db *sql.DB) (string, error) {
	var out strings.Builder
	for _, table := range []string{"runs", "steps", "actions", "outputs", "model_calls", "faults", "passes", "problems", "events", "quarantine", "torn", "daily", "handovers"} {
		rows, err := db.QueryContext(ctx, "select * from "+table)
		if err != nil {
			return "", err
		}
		columns, err := rows.Columns()
		var lines []string
		for err == nil && rows.Next() {
			row, to := make([]any, len(columns)), make([]any, len(columns))
			for i := range row {
				to[i] = &row[i]
			}
			err = rows.Scan(to...)
			lines = append(lines, fmt.Sprint(table, " ", row))
		}
		if err = errors.Join(err, rows.Err(), rows.Close()); err != nil {
			return "", err
		}
		slices.Sort(lines)
		out.WriteString(strings.Join(append(lines, ""), "\n"))
	}
	return out.String(), nil
}

func TestTheSharedSuite(t *testing.T) {
	storetest.Run(t, storetest.Subject{
		New: func(folder string) *store.Store { return open(Homes{folder}, map[string]bool{"here": true}, &Took{}) },
		Feed: func(t *testing.T, folder string, what storetest.Input) {
			storetest.Write(t, filepath.Join(telemetry.Journal(folder).Dir, "2026-01-02", "s.ndjson"), what)
		},
		Facts: facts, Dump: dump,
	})
}

func TestNoHookOpensTheTelemetryDatabase(t *testing.T) {
	for _, dir := range []string{"../hooks", "../hookcli", "../telemetry"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatal(dir, err)
		}
		for _, path := range files {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(path, "_test.go") && (bytes.Contains(raw, []byte("internal/telemetrydb\"")) || bytes.Contains(raw, []byte("rundb/store"))) {
				t.Errorf("%s reaches the telemetry database", path)
			}
		}
	}
}

func hookRun(home, session, name string, end func(*telemetry.Run)) {
	r := telemetry.New(home, time.Now())
	r.Start(telemetry.Who{Source: "hook", Name: name, Harness: "claude", Session: session, Repo: "here", Tool: "Bash"})
	if end != nil {
		end(r)
	}
}

// askLegacy is the journal reader kept as a reference for the original command cases.
func askLegacy(ctx context.Context, homes Homes, what, id string, scope Scope, first, all bool) (a answer, err error) {
	defer func() {
		if err != nil {
			err = store.Explain(Open(homes, nil).Path, err)
		}
	}()
	a.Rules, a.Scope = rundb.Version, scope
	var took Took
	db := Open(homes, &took)
	var opened *store.Session
	if first {
		var report store.Report
		if opened, report, err = db.Sync(ctx); err != nil {
			return a, err
		}
		a.Synced = &synced{Took: took, Recovered: report.Recovered, Restored: report.Restored, SnapshotMade: report.SnapshotMade}
		if report.SnapshotProblem != nil {
			a.Synced.SnapshotProblem = report.SnapshotProblem.Error()
		}
		if report.SnapshotMade { // once a day
			cleaned, err := cleanUp(ctx, opened.DB, db, homes, time.Now())
			if err != nil {
				a.Synced.CleanupProblem = err.Error()
			}
			a.Synced.Cleaned = &cleaned
		}
	} else if opened, err = db.Read(ctx); err != nil {
		return a, err
	}
	defer func() { err = errors.Join(err, opened.Close()) }()
	if opened.Snapshot {
		a.Snapshot = rundb.Stamp(opened.At)
	}
	if a.SyncedAt, err = lastSync(ctx, opened.DB); err != nil {
		return a, err
	}
	if a.Detail, err = detailFrom(ctx, opened.DB); err != nil {
		return a, err
	}
	if a.Waiting, err = Waiting(ctx, opened.DB, homes); err != nil {
		return a, err
	}
	if s := a.Synced; s != nil && s.Restored != nil {
		if err = opened.DB.QueryRowContext(ctx, "select coalesce(min(at), '') from runs").Scan(&s.FirstAt); err != nil {
			return a, err
		}
	}
	return a.query(ctx, opened.DB, homes, what, id, all)
}

func ask1(t *testing.T, home string, code int, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	if got := runWith(context.Background(), Homes{home}, args, &out, &diag, askLegacy); got != code {
		t.Fatalf("%v: exit %d, not %d: %s", args, got, code, diag.String())
	}
	return out.String() + diag.String()
}

func TestTheCommandsAnswerWhatHappened(t *testing.T) {
	home := t.TempDir()
	if got := ask1(t, home, 1); !strings.Contains(got, "sync") {
		t.Fatalf("a query without a database does not say what to do: %s", got)
	}
	failed := func(r *telemetry.Run) {
		r.Step("gate", time.Minute, telemetry.None, "", false, errors.New("no such table: turns"))
		r.Step("quick", time.Millisecond, telemetry.None, "", false, nil)
		r.End(telemetry.None, "", 0, errors.New("gate: no such table: turns"))
	}
	hookRun(home, "one", "pre_tool", failed)
	hookRun(home, "one", "pre_tool", failed)
	hookRun(home, "two", "stop", func(r *telemetry.Run) {
		r.Step("orders", time.Millisecond, telemetry.Deny, "open-order", true, nil)
		r.End(telemetry.Deny, "open-order", 0, nil)
	})
	if got := ask1(t, home, 0, "sync"); !strings.Contains(got, "Read 6 new records; 0 were known, 0 torn") {
		t.Fatal(got)
	}
	if got := ask1(t, home, 0); !strings.Contains(got, "3 runs since") || !strings.Contains(got, "2 fail, 1 pass") || !strings.Contains(got, "1 deny") || !strings.Contains(got, "Open problems: 1") {
		t.Fatal(got)
	}
	if got := ask1(t, home, 0, "problems"); !strings.Contains(got, "2 x gate, open") || !strings.Contains(got, "no such table: turns") {
		t.Fatal(got)
	}
	if got := ask1(t, home, 0, "session", "two"); !strings.Contains(got, "open-order") || strings.Contains(got, "gate") {
		t.Fatal(got)
	}
	var a answer
	if err := json.Unmarshal([]byte(ask1(t, home, 0, "slow", "--json", "--since", "7d")), &a); err != nil || len(a.Slow) != 4 || a.Slow[0].Name != "gate" {
		t.Fatalf("%v %+v", err, a.Slow)
	}
	hookRun(home, "three", "pre_tool", func(r *telemetry.Run) {
		r.Step("gate", time.Millisecond, telemetry.None, "", false, nil)
		r.End(telemetry.None, "", 0, nil)
	})
	if got := ask1(t, home, 0, "problems"); !strings.Contains(got, "2 x gate, open") || strings.Contains(got, "; 0 KB of the journal is waiting") {
		t.Fatalf("a query read the journal, or hides that it waits: %s", got)
	}
	if got := ask1(t, home, 0, "problems", "--sync"); !strings.Contains(got, "No open problems") {
		t.Fatal(got)
	}
	if got := ask1(t, home, 0, "problems", "--all"); !strings.Contains(got, "2 x gate, recovered") {
		t.Fatal(got)
	}
	for _, wrong := range [][]string{{"session"}, {"nothing"}, {"--since", "soon"}, {"slow", "more"}} {
		ask1(t, home, 2, wrong...)
	}
}

func TestRunsOfEveryHomeAreInOneDatabase(t *testing.T) {
	account, profile := t.TempDir(), t.TempDir()
	hookRun(account, "one", "stop", func(r *telemetry.Run) { r.End(telemetry.None, "", 0, nil) })
	hookRun(profile, "one", "stop", nil)
	var out, diag bytes.Buffer
	if code := runWith(context.Background(), Homes{account, profile}, []string{"--sync"}, &out, &diag, askLegacy); code != 0 {
		t.Fatal(diag.String())
	}
	if got := out.String(); !strings.Contains(got, "Read 3 new records") || !strings.Contains(got, "2 runs since") || !strings.Contains(got, "1 running") || !strings.Contains(got, "; 0 KB of the journal is waiting") {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(profile, ".legion", "telemetry.db")); err == nil {
		t.Fatal("the second home has a database of its own")
	}
}

func TestTotalsSayWhatTheSingleRunsSay(t *testing.T) {
	home, now := t.TempDir(), time.Now()
	for i := range 90 { // over three days, each run a millisecond longer
		began := now.Add(-time.Duration(i) * 48 * time.Minute)
		ms := float64(i + 10)
		at := func(kind, event string, at time.Time, data any) rundb.Record {
			raw, err := json.Marshal(data)
			if err != nil {
				t.Fatal(err)
			}
			return rundb.Record{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "1", EventID: fmt.Sprint(event, i), Kind: "legion.hook" + kind,
				RunID: fmt.Sprint(i), SessionID: "s", At: rundb.Stamp(at), Evidence: rundb.Observed, Repo: fmt.Sprint("r", i%2), Data: raw}
		}
		end := at(telemetry.Finished, "e", began.Add(time.Duration(ms)*time.Millisecond), telemetry.Ended{Name: "stop"})
		end.Outcome, end.DurationMS = rundb.Pass, &ms
		for _, r := range []rundb.Record{at(telemetry.Started, "s", began, telemetry.Begun{Name: "stop"}), end} {
			if err := rundb.Append(telemetry.Journal(home).File("s", began), r); err != nil {
				t.Fatal(err)
			}
		}
	}
	ask1(t, home, 0, "sync")
	for since, want := range map[string]int{"all": 90, "35h": 44, "47m": 1, "49m": 2} {
		var a answer
		if err := json.Unmarshal([]byte(ask1(t, home, 0, "slow", "--json", "--since", since)), &a); err != nil || len(a.Slow) != 1 || a.Slow[0].Count != want {
			t.Fatalf("since %s: %v %+v, not %d runs", since, err, a.Slow, want)
		}
		got, longest := a.Slow[0], float64(want+9)
		middle := float64(10 + (want+1)/2 - 1)
		if got.Longest != longest || got.Middle < middle*0.95 || got.Middle > middle*1.05 {
			t.Errorf("since %s: %+v, not a middle of %v and a longest of %v", since, got, middle, longest)
		}
	}
	if got := ask1(t, home, 0, "--since", "all", "--repo", "r1"); !strings.Contains(got, "45 runs in all") {
		t.Fatalf("a repository is not found by its name: %s", got)
	}
}

func TestADatabaseThatDoesNotOpenIsNamedAndLeftAlone(t *testing.T) {
	home := t.TempDir()
	hookRun(home, "one", "stop", func(r *telemetry.Run) { r.End(telemetry.None, "", 0, nil) })
	user := filepath.Join(home, ".legion", "user.db")
	if err := os.WriteFile(user, bytes.Repeat([]byte("not a database. "), 600), 0o600); err != nil {
		t.Fatal(err)
	}
	ask1(t, home, 0, "sync")
	before := storetest.Files(t, home)
	if got := ask1(t, home, 0); !strings.Contains(got, "was not read: "+user+": damaged") || !strings.Contains(got, "not a database") {
		t.Fatal(got)
	}
	storetest.Same(t, before, storetest.Files(t, home))
}

func TestALockedDatabaseIsNotCalledDamaged(t *testing.T) {
	home := t.TempDir()
	hookRun(home, "one", "stop", nil)
	ask1(t, home, 0, "sync")
	path := filepath.Join(home, ".legion", "user.db")
	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	other.SetMaxOpenConns(1)
	for _, query := range []string{"create table x (y)", "pragma journal_mode = wal", "pragma locking_mode = exclusive", "insert into x values (1)"} {
		if _, err := other.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	found := broken(t.Context(), Homes{home}, "")
	if len(found) != 1 || found[0].Path != path || found[0].Kind == string(store.Damaged) {
		t.Fatalf("%+v", found)
	}
}

func TestAProblemIsJudgedInTheRepositoryAskedFor(t *testing.T) {
	home, one, two := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{one, two} {
		if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	in := func(repo string, err error) {
		r := telemetry.New(home, time.Now())
		r.Start(telemetry.Who{Source: "hook", Name: "stop", Session: "s", Repo: repo})
		r.Step("gate", time.Millisecond, telemetry.None, "", false, err)
		r.End(telemetry.None, "", 0, err)
		time.Sleep(2 * time.Millisecond) // times are kept in milliseconds
	}
	fault := errors.New("no such table: turns")
	in(one, fault)
	in(two, fault)
	in(two, fault)
	in(one, nil)
	ask1(t, home, 0, "sync")
	if got := ask1(t, home, 0, "problems", "--repo", one); !strings.Contains(got, "No open problems") {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "problems", "--repo", two); !strings.Contains(got, "2 x gate, open") || strings.Contains(got, rundb.RepoOf(one)) {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "problems"); !strings.Contains(got, "3 x gate, open") {
		t.Error(got)
	}
	if got := ask1(t, home, 2, "problems", "--repo", home); !strings.Contains(got, "no Git repository") {
		t.Error(got)
	}
}

// Records of one run come in every order, some twice, read at once or one by one.
func TestTheOrderOfRecordsDoesNotMatter(t *testing.T) {
	at, ms := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), 20.0
	record := func(event, kind string, second int) rundb.Record {
		r := rundb.Record{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "1", OriginID: "here", EventID: event, Kind: "legion.hook" + kind,
			RunID: "r", SessionID: "s", At: rundb.Stamp(at.Add(time.Duration(second) * time.Second)), Evidence: rundb.Observed, Data: []byte(`{"name":"stop"}`)}
		if kind == telemetry.Finished {
			r.Outcome, r.DurationMS = rundb.Pass, &ms
		}
		return r
	}
	a, b := record("a", telemetry.Started, 0), record("b", telemetry.Finished, 1)
	a2, b2 := record("a2", telemetry.Started, 2), record("b2", telemetry.Finished, 3)
	for _, c := range []struct {
		records     []rundb.Record
		quarantined int
	}{{[]rundb.Record{a, b}, 0}, {[]rundb.Record{b, a}, 0}, {[]rundb.Record{a, b, a2, b2}, 2}, {[]rundb.Record{a, a2, b, b2}, 2}, {[]rundb.Record{b, a, b2, a2}, 2}, {[]rundb.Record{a, b, a, b}, 0}} {
		var texts [2]string
		for i := range texts {
			home := t.TempDir()
			db := open(Homes{home}, map[string]bool{"here": true}, &Took{})
			read := func() {
				s, _, err := db.Sync(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				if texts[i], err = dump(t.Context(), s.DB); err != nil {
					t.Fatal(err)
				}
				if f, err := facts(t.Context(), s.DB); err != nil || f.Runs != 1 || i == 0 && (f.Passed != 1 || f.Quarantined != c.quarantined) {
					t.Fatalf("%+v %v", f, err)
				}
			}
			for _, r := range c.records {
				if err := rundb.Append(telemetry.Journal(home).File("s", at), r); err != nil {
					t.Fatal(err)
				}
				if i == 1 {
					read()
				}
			}
			read()
		}
		if texts[0] != texts[1] {
			t.Errorf("at once\n%s--- one by one\n%s", texts[0], texts[1])
		}
	}
}

// An id that is used again is a conflict, also at another time and for another
// run, in the same file or in a later one.
func TestAnIdThatIsUsedAgainIsAConflict(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	home := t.TempDir()
	for i, session := range []string{"s", "s", "later"} {
		r := rundb.Record{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "1", OriginID: "here", EventID: "a", Kind: "legion.hook" + telemetry.Started,
			RunID: fmt.Sprint("r", i), SessionID: "s", At: rundb.Stamp(at.Add(time.Duration(i) * time.Minute)), Evidence: rundb.Observed, Data: []byte(`{"name":"stop"}`)}
		if err := rundb.Append(telemetry.Journal(home).File(session, at), r); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			continue
		}
		s, _, err := open(Homes{home}, map[string]bool{"here": true}, &Took{}).Sync(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if f, err := facts(t.Context(), s.DB); err != nil || f.Runs != 1 || f.Quarantined != i {
			t.Errorf("%+v %v", f, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAJournalFileThatIsGoneIsAGap(t *testing.T) {
	home := t.TempDir()
	hookRun(home, "one", "stop", nil)
	ask1(t, home, 0, "sync")
	if err := os.RemoveAll(telemetry.Journal(home).Dir); err != nil {
		t.Fatal(err)
	}
	if got := ask1(t, home, 0); !strings.Contains(got, "is gone since it was last read") || !strings.Contains(got, "1 running") {
		t.Fatal(got)
	}
}

func TestSince(t *testing.T) {
	now := time.Date(2026, 12, 25, 15, 0, 0, 0, time.Local)
	for text, want := range map[string]time.Time{
		"": time.Date(2026, 12, 25, 0, 0, 0, 0, time.Local), "2026-12-01": time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local),
		"7d": now.AddDate(0, 0, -7), "36h": now.Add(-36 * time.Hour),
	} {
		if got, err := sinceOf(text, now); err != nil || got != rundb.Stamp(want) {
			t.Errorf("%q: %s %v", text, got, err)
		}
	}
	if got, err := sinceOf("all", now); err != nil || got != "" {
		t.Error(got, err)
	}
	for _, text := range []string{"soon", "-3d", "3dd", "-1h"} {
		if _, err := sinceOf(text, now); err == nil {
			t.Errorf("%q is taken", text)
		}
	}
}
