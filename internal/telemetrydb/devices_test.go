package telemetrydb

import (
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

func recordOf(origin, run, kind string, at time.Time, outcome string) rundb.Record {
	r := rundb.Record{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "1", OriginID: origin, EventID: run + kind, Kind: "legion.hook" + kind,
		RunID: run, SessionID: "s", At: rundb.Stamp(at), Evidence: rundb.Observed, Repo: "r", Outcome: outcome, Data: []byte(`{"name":"gate"}`)}
	if outcome == rundb.Fail {
		r.Data = []byte(`{"name":"gate","says":"no such table: turns"}`)
	}
	return r
}

func put(t *testing.T, home string, all ...rundb.Record) {
	t.Helper()
	for _, r := range all {
		if err := rundb.Append(telemetry.Journal(home).File("s", time.Now()), r); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAPassClearsOnlyTheFaultOfItsOwnDevice(t *testing.T) {
	began := time.Now().Add(-time.Hour)
	for _, c := range []struct {
		failed, passed string
		open           int
	}{{"far", "far", 0}, {"here", "far", 1}, {"far", "here", 1}, {"here", "here's profile", 0}} {
		for _, first := range []string{"the failure", "the pass"} {
			home := t.TempDir()
			fail, pass := recordOf(c.failed, "one", telemetry.Finished, began, rundb.Fail), recordOf(c.passed, "two", telemetry.Finished, began.Add(time.Minute), rundb.Pass)
			if first == "the pass" {
				fail, pass = pass, fail
			}
			put(t, home, fail)
			for range 2 { // what the first sync stored counts in the second
				s, _, err := open(Homes{home}, map[string]bool{"here": true, "here's profile": true}, &Took{}).Sync(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				f, err := facts(t.Context(), s.DB)
				if closed := s.Close(); err != nil || closed != nil {
					t.Fatal(err, closed)
				}
				if f.Runs == 2 && (f.OpenProblems != c.open || f.OpenProblems+f.Recovered != 1) {
					t.Errorf("failed on %s, passed later on %s, %s read first: %+v", c.failed, c.passed, first, f)
				}
				if f.Runs == 1 {
					put(t, home, pass)
				}
			}
		}
	}
}

// Only an id that Gate gave ties a run to Gate, and two ids tie it to none.
func TestARunIsTiedToGateByItsExactIdOnly(t *testing.T) {
	at := time.Now().Add(-time.Hour)
	for _, c := range []struct{ start, end, want string }{{"", "", ""}, {"g1", "", "g1"}, {"", "g1", "g1"}, {"g1", "g1", "g1"}, {"g1", "g2", ""}, {"g2", "g1", ""}} {
		start, end := recordOf("here", "one", telemetry.Started, at, ""), recordOf("here", "one", telemetry.Finished, at.Add(time.Second), rundb.Pass)
		start.GateRunID, end.GateRunID = c.start, c.end
		for how, order := range map[string][]rundb.Record{"start first": {start, end}, "end first": {end, start}} {
			for _, each := range []bool{true, false} {
				home := t.TempDir()
				for _, r := range order {
					put(t, home, r)
					if each {
						ask1(t, home, 0, "sync")
					}
				}
				ask1(t, home, 0, "sync")
				s, err := Open(Homes{home}, &Took{}).Read(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				var got string
				err = s.DB.QueryRow("select gate_run_id from runs").Scan(&got)
				if closed := s.Close(); err != nil || closed != nil {
					t.Fatal(err, closed)
				}
				if got != c.want {
					t.Errorf("start %q, end %q, %s, one by one %v: tied to %q, not %q", c.start, c.end, how, each, got, c.want)
				}
			}
		}
	}
}
