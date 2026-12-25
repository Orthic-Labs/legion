package telemetrydb

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// past writes a run into the journal as if it had been recorded at a time. One
// without an outcome has no end.
func past(t *testing.T, home, session string, at time.Time, outcome string) {
	t.Helper()
	ms, run := 20.0, rundb.NewID()
	r := rundb.Record{Schema: rundb.RecordVersion, Producer: "legion", ProducerVersion: "1", OriginID: "here", Kind: "legion.hook" + telemetry.Started,
		RunID: run, SessionID: session, Repo: `D:\\work\\zebra`, Evidence: rundb.Observed, At: rundb.Stamp(at), EventID: rundb.NewID(), Data: json.RawMessage(`{"name":"stop","source":"hook"}`)}
	file := telemetry.Journal(home).File(session, at)
	if err := rundb.Append(file, r); err != nil {
		t.Fatal(err)
	}
	if outcome != "" {
		r.Kind, r.EventID, r.Outcome, r.DurationMS = "legion.hook"+telemetry.Finished, rundb.NewID(), outcome, &ms
		r.Data = json.RawMessage(`{"name":"stop","source":"hook","steps":[{"name":"gate","ms":3,"outcome":"` + outcome + `","says":"no file /zebra/one/two.go"}],"actions":[{"kind":"gate","code":"x"}]}`)
		if err := rundb.Append(file, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chtimes(file, at, at); err != nil {
		t.Fatal(err)
	}
}

func tree(t *testing.T, home string) map[string]string {
	t.Helper()
	all := map[string]string{}
	if err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if name, _ := filepath.Rel(home, path); !strings.Contains(name, "telemetry.") {
			all[filepath.ToSlash(name)] = rundb.Digest(string(raw))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return all
}

// syncAndClean syncs, with a new snapshot each time, and cleans up as of now.
func syncAndClean(t *testing.T, home string) Cleaned {
	t.Helper()
	db := Open(Homes{home}, &Took{})
	db.SnapshotEvery = time.Nanosecond
	s, report, err := db.Sync(t.Context())
	if err != nil || report.SnapshotProblem != nil {
		t.Fatal(err, report.SnapshotProblem)
	}
	defer s.Close()
	c, err := cleanUp(t.Context(), s.DB, db, Homes{home}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestTheCleanUpRemovesOnlyOldRecordsOfTelemetry(t *testing.T) {
	home, now := t.TempDir(), time.Now().UTC()
	old, older := now.AddDate(0, 0, -20), now.AddDate(0, 0, -30)
	past(t, home, "old", old, rundb.Fail)
	past(t, home, "old", old, rundb.Pass)
	past(t, home, "old", old, "")
	past(t, home, "older", older, rundb.Pass)
	past(t, home, "new", now.Add(-time.Minute), rundb.Pass)
	past(t, home, "new", now.Add(-time.Minute), rundb.Fail)
	day := filepath.Dir(telemetry.Journal(home).File("old", old))
	for _, other := range []string{filepath.Join(day, "notes.txt"), filepath.Join(day, "deeper", "x.ndjson"), filepath.Join(home, ".legion", "state.db"),
		filepath.Join(home, ".legion", "skill-starts.jsonl"), filepath.Join(home, ".legion", "telemetry", "journal", "not a day", "x.ndjson")} {
		if err := os.MkdirAll(filepath.Dir(other), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(other, []byte(other), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := tree(t, home)
	if c := syncAndClean(t, home); c.Files != 0 || c.Runs != 0 {
		t.Fatalf("with one snapshot it removed %+v", c)
	}
	said := ask1(t, home, 0, "--since", "all")
	time.Sleep(5 * time.Millisecond) // a snapshot is named by its time
	if c := syncAndClean(t, home); c.Files != 2 || c.Runs != 4 || c.Problems != 0 {
		t.Fatalf("%+v", c)
	}
	after := tree(t, home)
	for name := range before {
		if gone := strings.HasSuffix(name, "/old.ndjson") || strings.HasSuffix(name, "/older.ndjson"); gone == (after[name] == before[name]) {
			t.Errorf("%s: gone %v", name, after[name] == "")
		}
	}
	if len(after) != len(before)-2 {
		t.Errorf("%v", slices.Sorted(maps.Keys(after)))
	}
	if _, err := os.Stat(filepath.Dir(telemetry.Journal(home).File("older", older))); !os.IsNotExist(err) {
		t.Errorf("the empty folder of a day stays: %v", err)
	}
	got := ask1(t, home, 0, "--sync", "--since", "all")
	line := func(text, with string) string {
		for l := range strings.Lines(text) {
			if strings.Contains(l, with) {
				return l
			}
		}
		return ""
	}
	if want := line(said, "runs in all"); want == "" || line(got, "runs in all") != want {
		t.Errorf("the totals changed\n%s\n%s", want, got)
	}
	if strings.Contains(got, "Coverage gap") || !strings.Contains(got, "2 gate.") || !strings.Contains(got, "Single runs, actions and outputs are kept from "+firstKept(now)) {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "--since", old.AddDate(0, 0, -1).Format(time.DateOnly)); !strings.Contains(got, "5 runs since") {
		t.Errorf("a day whose single runs are gone does not count: %s", got)
	}
	if got := ask1(t, home, 0, "session", "new"); strings.Count(got, "stop") != 2 {
		t.Error(got)
	}
}

func TestTheCleanUpKeepsAFileThatNoSnapshotHolds(t *testing.T) {
	home, old := t.TempDir(), time.Now().UTC().AddDate(0, 0, -20)
	past(t, home, "a", old, rundb.Pass)
	past(t, home, "b", old, rundb.Pass)
	syncAndClean(t, home)
	time.Sleep(5 * time.Millisecond)
	db := Open(Homes{home}, &Took{})
	db.SnapshotEvery = time.Nanosecond
	s, _, err := db.Sync(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	past(t, home, "b", old.Add(time.Second), rundb.Pass) // after the last sync
	past(t, home, "c", old, rundb.Pass)
	c, err := cleanUp(t.Context(), s.DB, db, Homes{home}, time.Now())
	if err != nil || c.Files != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	files, err := Homes{home}.files()
	if err != nil || len(files) != 2 {
		t.Fatalf("%v %v", files, err)
	}
	if got := ask1(t, home, 0, "--sync", "--since", "all"); !strings.Contains(got, "Read 4 new records; 0 were known") || !strings.Contains(got, "4 runs in all") || !strings.Contains(got, " 0 quarantined") {
		t.Error(got)
	}
}

func TestAnExportHoldsTheRecordsOfItsScope(t *testing.T) {
	home, now := t.TempDir(), time.Now().UTC()
	past(t, home, "one", now.AddDate(0, 0, -3), rundb.Pass)
	past(t, home, "two", now.Add(-time.Minute), rundb.Fail)
	folder := filepath.Join(t.TempDir(), "out")
	if got := ask1(t, home, 0, "export", folder, "--sync", "--since", "1d"); !strings.Contains(got, "2 records are in the new folder") {
		t.Error(got)
	}
	for _, name := range []string{rundb.ExportRecords, rundb.ExportManifest} {
		raw, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "zebra") || strings.Contains(string(raw), filepath.Base(home)) {
			t.Errorf("a path is in %s: %s", name, raw)
		}
	}
	if got := ask1(t, home, 1, "export", folder); !strings.Contains(got, "exist") {
		t.Errorf("a second export into the folder says %s", got)
	}
	all := filepath.Join(t.TempDir(), "all")
	if got := ask1(t, home, 0, "export", all); !strings.Contains(got, fmt.Sprint(4, " records")) {
		t.Error(got)
	}
	ask1(t, home, 2, "export")
}
