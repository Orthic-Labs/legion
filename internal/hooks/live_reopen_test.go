package hooks

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

func reopenTask(t *testing.T) (*lifecycle.Store, string) {
	t.Helper()
	db := hgGuardDB(t)
	st := lifecycle.Wrap(context.Background(), &state.Store{DB: db, Kind: "repo"}, "lg-task")
	task, err := st.CreateTask(lifecycle.CreateParams{ID: "t1", Title: "reopen", Implicit: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Transition(task.ID, "implemented", "done", lifecycle.TransitionOpts{}); err != nil {
		t.Fatal(err)
	}
	return st, task.ID
}

func lifecycleNow(t *testing.T, st *lifecycle.Store, id string) string {
	t.Helper()
	got, err := st.StateOf(id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestEditReopensAnImplementedTask(t *testing.T) {
	st, id := reopenTask(t)
	proj := t.TempDir()
	env := hgEditEnv(proj, "write", "Write", map[string]any{"file_path": filepath.Join(proj, "src", "a.go"), "content": "x"})
	if err := liveReopenOnEdit(context.Background(), st.S.DB, env, DefaultHookConfig()); err != nil {
		t.Fatal(err)
	}
	if got := lifecycleNow(t, st, id); got != "active" {
		t.Fatalf("lifecycle after a relevant edit = %q, want active", got)
	}
}

func TestEditLeavesTheTaskAloneWhenNothingRelevantChanged(t *testing.T) {
	proj := t.TempDir()
	for name, env := range map[string]Envelope{
		"inside .legion":   hgEditEnv(proj, "write", "Write", map[string]any{"file_path": filepath.Join(proj, ".legion", "notes.md"), "content": "x"}),
		"outside project":  hgEditEnv(proj, "write", "Write", map[string]any{"file_path": filepath.Join(t.TempDir(), "other.go"), "content": "x"}),
		"not an edit tool": {Host: HostClaude, ProjectRoot: proj, Tool: &Tool{Name: "Bash", Kind: "shell"}},
	} {
		st, id := reopenTask(t)
		if err := liveReopenOnEdit(context.Background(), st.S.DB, env, DefaultHookConfig()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := lifecycleNow(t, st, id); got != "implemented" {
			t.Errorf("%s: lifecycle = %q, want implemented", name, got)
		}
	}
	if err := liveReopenOnEdit(context.Background(), nil, hgEditEnv(proj, "write", "Write", map[string]any{"file_path": filepath.Join(proj, "a.go"), "content": "x"}), DefaultHookConfig()); err != nil {
		t.Fatalf("no store must be silent: %v", err)
	}
}
