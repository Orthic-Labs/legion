package telemetrydb

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

func TestWhatARunDidIsKeptWithoutItsWords(t *testing.T) {
	home, exit, cost := t.TempDir(), 1, 0.002
	hookRun(home, "one", "post_tool", func(r *telemetry.Run) {
		r.Act("gate", map[string]string{"decision": "deny", "code": "force-push", "cmd": "git push --force zebra", "path": "/home/zebra/x"})
		r.Act("loop", map[string]any{"reason": "the command zebra failed again", "nudge": 2, "halt": false})
		r.Act(telemetry.SkillCalled, map[string]string{"skill": "legion:debug"})
		r.Act(telemetry.SkillSuppressed, map[string]string{"skill": "legion:commit", "reason": "called-before"})
		r.Shortened(telemetry.Output{Program: "go test", Exit: &exit, Bytes: 9000, SHA256: "abc", Ref: ".legion/logs/bash-1.log"})
		r.Asked(telemetry.Call{Model: "small", MS: 40, Cost: &cost, Outcome: rundb.Pass})
		r.End(telemetry.None, "", 0, nil)
	})
	got := ask1(t, home, 0, "--sync")
	for _, want := range []string{"They did: 1 gate, 1 loop, 1 skill.called, 1 skill.suppressed.", "Outputs shortened: 1. Questions to a model: 1, for $0.0020."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	files, err := telemetry.Journal(home).Files()
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	raw, err := os.ReadFile(filepath.Join(telemetry.Journal(home).Dir, files[0].Path))
	if err != nil || strings.Contains(string(raw), "zebra") {
		t.Errorf("a command, a path or a text is in the journal: %v\n%s", err, raw)
	}
	for text, want := range map[string]string{"bash-1.log": "output  go test 1 .legion/logs/bash-1.log", "force-push": "action  gate", "called-before": "skill.suppressed", "100%": "Nothing found."} {
		if got := strings.Join(strings.Fields(ask1(t, home, 0, "find", text)), " "); !strings.Contains(got, strings.Join(strings.Fields(want), " ")) {
			t.Errorf("find %s: %s", text, got)
		}
	}
	if got := ask1(t, home, 0, "session", "one"); !strings.Contains(got, "force-push") || !strings.Contains(got, "legion:commit called-before") {
		t.Error(got)
	}
	got = ask1(t, home, 0, "skills")
	if !strings.Contains(got, "not observed") || !strings.Contains(got, noReads) || !strings.Contains(got, "legion:debug") {
		t.Error(got)
	}
	ask1(t, home, 2, "find")
}

func TestARecordThatIsTooLongKeepsItsEnd(t *testing.T) {
	home := t.TempDir()
	hookRun(home, "one", "stop", func(r *telemetry.Run) {
		for range 400 {
			r.Act("gate", map[string]string{"code": "a-code-that-is-not-short", "decision": "allow"})
		}
		for range 100 {
			r.Shortened(telemetry.Output{Program: "go test", Ref: strings.Repeat("a long name ", 40)})
		}
		r.End(telemetry.None, "", 0, nil)
	})
	if got := ask1(t, home, 0, "--sync"); !strings.Contains(got, "1 runs since") || !strings.Contains(got, "1 pass") || !strings.Contains(got, " gate") {
		t.Error(got)
	}
}

func TestADatabaseOfTheFirstVersionIsFilledAgain(t *testing.T) {
	home := t.TempDir()
	hookRun(home, "one", "stop", func(r *telemetry.Run) { r.End(telemetry.None, "", 0, nil) })
	old := Open(Homes{home}, &Took{})
	old.Version, old.Upgrade = 1, nil
	old.Schema = "create table runs (run_id text primary key) without rowid; create index runs_day on runs (run_id); create view problems as select * from runs; insert into runs values ('x')"
	old.Fill = func(context.Context, *sql.DB) error { return nil }
	s, _, err := old.Sync(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := ask1(t, home, 1); !strings.Contains(got, "sync") {
		t.Errorf("a query of tables that it does not know says: %s", got)
	}
	if got := ask1(t, home, 0, "--sync"); !strings.Contains(got, "Read 2 new records") || !strings.Contains(got, "1 runs since") {
		t.Error(got)
	}
}

// What is called observed has to be in the harness's own list of hooks.
func TestCoverageAgreesWithTheHooks(t *testing.T) {
	for harness, path := range map[string]string{hooks.HostClaude: "../../hooks/hooks.json", hooks.HostCodex: "../../core/hooks/codex.json"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var list struct {
			Hooks map[string][]struct{ Matcher string }
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatal(err)
		}
		skill, read := false, false
		for _, group := range list.Hooks["PostToolUse"] {
			skill, read = skill || strings.Contains(group.Matcher, "Skill"), read || strings.Contains(group.Matcher, "Read")
		}
		if got := unseen(harness, telemetry.SkillCalled) == ""; got != skill {
			t.Errorf("%s: skill calls observed: %v, hooked: %v", harness, got, skill)
		}
		if read {
			t.Errorf("%s hooks file reads, and coverage says that it does not", harness)
		}
	}
}

// The old records of a day and the new ones have to give the same counts.
func TestActionsAreCountedByKind(t *testing.T) {
	home := t.TempDir()
	for range 3 {
		hookRun(home, "one", "stop", func(r *telemetry.Run) {
			r.Act("stop_nudge", map[string]any{"why": "question", "turn": 1})
			r.End(telemetry.Nudge, "", 0, nil)
		})
		time.Sleep(time.Millisecond)
	}
	hookRun(home, "one", "stop", func(r *telemetry.Run) {
		r.Act(telemetry.StopQuiet, map[string]string{"code": "needs-yes"})
		r.End(telemetry.Allow, "", 0, nil)
	})
	ask1(t, home, 0, "sync")
	ask1(t, home, 0, "sync")
	if got := ask1(t, home, 0); !strings.Contains(got, "They did: 3 stop_nudge.") {
		t.Error(got)
	}
	if got := ask1(t, home, 0, "find", "stop_quiet"); !strings.Contains(got, "needs-yes") {
		t.Errorf("the reason of a quiet stop is not found: %s", got)
	}
}
