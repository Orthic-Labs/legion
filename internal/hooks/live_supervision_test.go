package hooks

import (
	"context"
	"strings"
	"testing"
)

// On 29 December a task one chat left failed put "Supervision is failed, so
// this work is not complete" under every reply of every other chat in the folder.
func TestSupervisionNoteStaysInTheChatThatStartedTheTask(t *testing.T) {
	ctx, db := context.Background(), installDB(t)
	seedInstallTurn(t, db, "other", 1)
	if _, err := db.Exec(`INSERT INTO tasks (id,title,status,active,implicit,criteria_json,criteria_digest,scope_json,depth,created_at) VALUES ('t9','S26','open',1,0,'[{"id":"ac1"}]','d','[]',1,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO lifecycle (task_id, from_state, to_state, reason, writer, ts) VALUES ('t9', NULL, 'active', ?, 'lg-task', 1)", supervisionMarker("s1", 1)); err != nil {
		t.Fatal(err)
	}
	note := func(session string) string {
		return supervisionNote(ctx, db, Envelope{Host: HostClaude, Event: "stop", Session: session, ProjectRoot: t.TempDir()})
	}
	if got := note("other"); got != "" {
		t.Errorf("a chat that did not start the task was told: %q", got)
	}
	if got := note("s1"); !strings.Contains(got, "task t9") || !strings.Contains(got, "not complete") {
		t.Errorf("the chat that started the task was not told, or the task is not named: %q", got)
	}
}
