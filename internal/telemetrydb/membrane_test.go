package telemetrydb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

func TestMembraneRecoveryAcrossHomes(t *testing.T) {
	homes := Homes{t.TempDir(), t.TempDir()}
	ids := []string{strings.Repeat("a", 32), strings.Repeat("b", 32)}
	for i, home := range homes {
		dir := telemetry.Folder(home)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "origin"), []byte(ids[i]), 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Add(-time.Hour)
	var stream bytes.Buffer
	enc := json.NewEncoder(&stream)
	write := func(v any) {
		if err := enc.Encode(v); err != nil {
			t.Fatal(err)
		}
	}
	write(map[string]any{"schema": streamSchema, "count": 2, "origins": ids, "pending_bytes": 9, "records": legacyRecords, "legacy_runs": 2})
	for i, r := range []rundb.Record{
		recordOf(ids[0], "one", telemetry.Finished, now, rundb.Fail),
		recordOf(ids[1], "two", telemetry.Finished, now.Add(time.Minute), rundb.Pass),
	} {
		r.Repo = homes[i]
		write(map[string]any{"legacy_id": i + 1, "repo_label": "at-the-time", "record": r})
	}
	head := stream.String()
	write(map[string]any{"schema": streamSchema, "count": 2, "end": true})
	good := stream.String()
	for _, bad := range []string{head, good + "{}\n", strings.Replace(good, ids[1], ids[0], 1),
		strings.Replace(good, `"legacy_id":2`, `"legacy_id":1`, 1),
		strings.Replace(good, `"producer":"legion"`, `"producer":"gate"`, 1)} {
		if _, err := readHistory(t.Context(), homes, strings.NewReader(bad), false); err == nil {
			t.Fatal("accepted an incomplete or inconsistent Membrane stream")
		}
	}
	h, err := readHistory(t.Context(), homes, strings.NewReader(good), false)
	if err != nil {
		t.Fatal(err)
	}
	defer h.db.Close()
	plain := strings.NewReader(`{"schema":"` + streamSchema + `","records":"stored","origins":["` + ids[0] + `","` + ids[1] + `"],"count":0,"pending_bytes":0}
{"schema":"` + streamSchema + `","end":true,"count":0}
`)
	fresh, err := readStream(t.Context(), homes, plain, false, false)
	if err != nil {
		t.Fatal(err)
	}
	fresh.db.Close()
	got, err := problems(t.Context(), h.db, Scope{Repo: "at-the-time"}, true)
	if err != nil || len(got) != 1 || got[0].RecoveredAt != rundb.Stamp(now.Add(time.Minute)) || h.waiting != 9 {
		t.Fatalf("recovery across enrolled homes: %v %v", got, err)
	}
	for _, home := range homes {
		if _, err := os.Stat(filepath.Join(home, ".legion", "telemetry.db")); !os.IsNotExist(err) {
			t.Fatal("reader created a legacy database")
		}
	}
}
