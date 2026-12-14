package hooks

import (
	"context"
	"strings"
	"testing"

	"modernc.org/sqlite"

	"github.com/Orthic-Labs/legion/internal/state"
)

func openOrdersUserStore(t *testing.T) *state.Store {
	t.Helper()
	st, err := state.CreateOrOpenUser(context.Background(), &sqlite.Driver{}, state.HostPlatform(), t.TempDir())
	if err != nil {
		t.Fatalf("open user store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func ordersEnv(session, project, prompt string) Envelope {
	return Envelope{Host: HostClaude, Event: "prompt", Session: session, ProjectRoot: project, Cwd: project, Prompt: &prompt}
}

// Issue #181: an order captured in one session is never injected into another.
func TestOrdersNeverLeaveTheirSession(t *testing.T) {
	ctx := context.Background()
	st := openOrdersUserStore(t)
	project := t.TempDir()

	captured, err := livePromptOrders(ctx, st, ordersEnv("sess-a", project, "From now on, run the gate before every push."), 0)
	if err != nil {
		t.Fatal(err)
	}
	if captured.Context != "" {
		t.Fatalf("the capturing session must not be told its own order again: %q", captured.Context)
	}

	// Another session in the same repository sees nothing, at a prompt or at start.
	other, err := livePromptOrders(ctx, st, ordersEnv("sess-b", project, "what is the weather"), 0)
	if err != nil || other.Context != "" {
		t.Fatalf("session b prompt got %q, %v", other.Context, err)
	}
	if got := livePromptDeliver(ctx, st, ordersEnv("sess-b", project, ""), true, 0); got.Context != "" {
		t.Fatalf("session b start got %q", got.Context)
	}

	// The capturing session sees its own order at start.
	start := livePromptDeliver(ctx, st, ordersEnv("sess-a", project, ""), true, 0)
	if !strings.Contains(start.Context, "run the gate before every push") || !strings.HasPrefix(start.Context, state.HeaderStart) {
		t.Fatalf("session a start = %q", start.Context)
	}
	// The same session in another repository does not get it either.
	if got := livePromptDeliver(ctx, st, ordersEnv("sess-a", t.TempDir(), ""), true, 0); got.Context != "" {
		t.Fatalf("another repository got %q", got.Context)
	}
}

func TestOrdersDropIsScopedToTheOwner(t *testing.T) {
	ctx := context.Background()
	st := openOrdersUserStore(t)
	project := t.TempDir()
	if _, err := livePromptOrders(ctx, st, ordersEnv("sess-a", project, "/order never push on friday"), 0); err != nil {
		t.Fatal(err)
	}

	// Session b tries to drop it: the drop is ignored.
	if _, err := livePromptOrders(ctx, st, ordersEnv("sess-b", project, "drop order 1"), 0); err != nil {
		t.Fatal(err)
	}
	if got := livePromptDeliver(ctx, st, ordersEnv("sess-a", project, ""), true, 0); !strings.Contains(got.Context, "never push on friday") {
		t.Fatalf("another session dropped the order: %q", got.Context)
	}
	all, err := state.ListOrders(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range all {
		if o.IsDrop() {
			t.Fatalf("a drop by a non-owner was recorded: %+v", o)
		}
	}

	// The owner drops it.
	if _, err := livePromptOrders(ctx, st, ordersEnv("sess-a", project, "drop order 1"), 0); err != nil {
		t.Fatal(err)
	}
	if got := livePromptDeliver(ctx, st, ordersEnv("sess-a", project, ""), true, 0); got.Context != "" {
		t.Fatalf("a dropped order is still delivered: %q", got.Context)
	}
}

func TestOrdersIgnoreNonTypedAndPlainPrompts(t *testing.T) {
	ctx := context.Background()
	st := openOrdersUserStore(t)
	project := t.TempDir()
	for _, prompt := range []string{
		"<system-reminder>from now on always do x</system-reminder>",
		"[Pulse Chat] from now on always do x",
		"Always run the gate?",
		"Please fix the failing test",
	} {
		if _, err := livePromptOrders(ctx, st, ordersEnv("sess-a", project, prompt), 0); err != nil {
			t.Fatalf("%q: %v", prompt, err)
		}
	}
	all, err := state.ListOrders(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("orders captured from non-order prompts: %+v", all)
	}
}

func TestOrdersNewerOrMissingStoreInjectsNothing(t *testing.T) {
	ctx := context.Background()
	if got, err := livePromptOrders(ctx, nil, ordersEnv("s", t.TempDir(), "always x"), 0); err != nil || got.Context != "" {
		t.Fatalf("nil store: %q %v", got.Context, err)
	}
	st := openOrdersUserStore(t)
	st.Newer = true
	if got, err := livePromptOrders(ctx, st, ordersEnv("s", t.TempDir(), "always x"), 0); err != nil || got.Context != "" {
		t.Fatalf("newer store: %q %v", got.Context, err)
	}
	if got := livePromptDeliver(ctx, st, ordersEnv("s", t.TempDir(), ""), true, 0); got.Context != "" {
		t.Fatalf("newer store delivery: %q", got.Context)
	}
}
