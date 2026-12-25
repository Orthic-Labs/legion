package hooks

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"
	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// recordingChild is a pinned program that records its run as a release does.
func recordingChild(mode string) {
	home := ""
	for i, a := range os.Args {
		if a == "--home" {
			home = os.Args[i+1]
		}
	}
	run := telemetry.New(home, time.Now())
	run.Start(telemetry.Who{Source: "hook", Name: "pre_tool", Session: "s-pin"})
	if os.Getenv(telemetry.ParentEnv) != "" {
		os.Exit(3) // what the program starts would take itself for the handed run
	}
	if mode == "records-and-hangs" {
		time.Sleep(time.Minute)
	}
	run.End(telemetry.None, "", 0, nil)
	if mode == "ends-and-hangs" {
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

// handedOver runs a hook whose session is pinned and gives what was recorded.
func handedOver(t *testing.T, pin SessionPin, limit time.Duration) (outer string, kinds []string, all []rundb.Record) {
	t.Helper()
	home, run := t.TempDir(), (*telemetry.Run)(nil)
	run = telemetry.New(home, time.Now())
	deps := DispatchDependencies{Telemetry: run, SessionPin: func(context.Context, *sql.DB, Envelope) (SessionPin, bool) { return pin, true }}
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	var out, diag bytes.Buffer
	RunHost(ctx, []string{HostClaude, "pre_tool"}, strings.NewReader(`{"session_id":"s-pin","tool_name":"Bash","tool_input":{"command":"pwd"}}`), &out, &diag, deps, &sqlite.Driver{}, home, t.TempDir(), "")
	files, err := telemetry.Journal(home).Files()
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	raw, err := os.ReadFile(filepath.Join(telemetry.Journal(home).Dir, filepath.FromSlash(files[0].Path)))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(raw, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		r, err := rundb.Decode(line)
		if err != nil {
			t.Fatal(err)
		}
		who := "older"
		if r.RunID == run.ID() {
			who = "this"
		} else if r.ParentRunID != run.ID() {
			t.Errorf("the run of the older release does not name the one that handed it over: %s", line)
		}
		all, kinds = append(all, r), append(kinds, who+strings.TrimPrefix(r.Kind, "legion.hook"))
	}
	return run.ID(), kinds, all
}

func TestAHandOverIsRecordedAndIsNoRun(t *testing.T) {
	missing := func(t *testing.T) SessionPin {
		return SessionPin{Program: filepath.Join(t.TempDir(), "absent"), Version: "1.0.1"}
	}
	child := func(mode string) func(*testing.T) SessionPin {
		return func(t *testing.T) SessionPin { return pinnedChild(t, mode) }
	}
	for name, c := range map[string]struct {
		pin      func(*testing.T) SessionPin
		limit    time.Duration
		answered bool
		want     string
	}{
		"the older release records and answers":     {child("records"), 30 * time.Second, true, "this.handed older.started older.finished this.handed-back"},
		"the older release keeps no record":         {child("answer"), 30 * time.Second, true, "this.handed this.handed-back"},
		"the older release cannot start":            {missing, 30 * time.Second, false, "this.handed this.handed-back this.started this.finished"},
		"the older release begins and hangs":        {child("records-and-hangs"), 4 * time.Second, false, "this.handed older.started this.handed-back this.started this.finished"},
		"the older release ends, but does not stop": {child("ends-and-hangs"), 4 * time.Second, false, "this.handed older.started older.finished this.handed-back this.started this.finished"},
	} {
		t.Run(name, func(t *testing.T) {
			_, kinds, all := handedOver(t, c.pin(t), c.limit)
			if got := strings.Join(kinds, " "); got != c.want {
				t.Fatalf("%s\nnot %s", got, c.want)
			}
			for _, r := range all {
				if !strings.HasSuffix(r.Kind, telemetry.HandedBack) {
					continue
				}
				var h telemetry.Handover
				if err := json.Unmarshal(r.Data, &h); err != nil || h.Name != "pre_tool" || h.To != "1.0.1" || h.Answered == nil || *h.Answered != c.answered {
					t.Errorf("%s %v", r.Data, err)
				}
				if r.Outcome != "" {
					t.Errorf("a hand-over has the outcome %q", r.Outcome)
				}
			}
		})
	}
}
