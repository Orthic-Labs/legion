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

func ordersPromptRows(t *testing.T, st *state.Store) int {
	t.Helper()
	var n int
	if err := st.DB.QueryRow("SELECT COUNT(*) FROM prompts").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A prompt is kept only when it became an order or a drop, cut to what an
// order may hold.
func TestOnlyOrdersAndDropsRetainThePrompt(t *testing.T) {
	ctx := context.Background()
	st := openOrdersUserStore(t)
	project := t.TempDir()
	step := func(prompt string, want int) {
		t.Helper()
		if _, err := livePromptOrders(ctx, st, ordersEnv("sess-a", project, prompt), 0); err != nil {
			t.Fatalf("%q: %v", prompt, err)
		}
		if got := ordersPromptRows(t, st); got != want {
			t.Fatalf("after %.40q: %d prompt rows, want %d", prompt, got, want)
		}
	}
	step("Please fix the failing test", 0)
	step("Always run the gate?", 0)
	step("/order never push on friday "+strings.Repeat("x", 5000), 1)
	var kept string
	if err := st.DB.QueryRow("SELECT prompt FROM prompts").Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(kept)); n > state.OrderMax {
		t.Fatalf("a retained prompt holds %d characters, want at most %d", n, state.OrderMax)
	}
	step("drop order 99", 1)
	step("drop order 1", 2)
}

// Two sessions in two repositories: orders and drops reach only their own scope.
func TestOrdersAcrossTwoSessionsAndTwoRepositories(t *testing.T) {
	ctx := context.Background()
	st := openOrdersUserStore(t)
	p1, p2 := t.TempDir(), t.TempDir()
	say := func(session, project, prompt string) {
		t.Helper()
		if _, err := livePromptOrders(ctx, st, ordersEnv(session, project, prompt), 0); err != nil {
			t.Fatalf("%s %q: %v", session, prompt, err)
		}
	}
	view := func(session, project string) string {
		return livePromptDeliver(ctx, st, ordersEnv(session, project, ""), true, 0).Context
	}
	say("a", p1, "/order rule one for a in p1")
	say("a", p2, "/order rule two for a in p2")
	say("b", p1, "/order rule three for b in p1")
	for _, tc := range []struct {
		session, project string
		has, hasNot      []string
	}{
		{"a", p1, []string{"rule one"}, []string{"rule two", "rule three"}},
		{"a", p2, []string{"rule two"}, []string{"rule one", "rule three"}},
		{"b", p1, []string{"rule three"}, []string{"rule one", "rule two"}},
		{"b", p2, nil, []string{"rule one", "rule two", "rule three"}},
	} {
		got := view(tc.session, tc.project)
		for _, w := range tc.has {
			if !strings.Contains(got, w) {
				t.Fatalf("%s in %s: %q does not hold %q", tc.session, tc.project, got, w)
			}
		}
		for _, w := range tc.hasNot {
			if strings.Contains(got, w) {
				t.Fatalf("%s in %s: %q leaked %q", tc.session, tc.project, got, w)
			}
		}
	}
	say("b", p1, "drop order 1")
	say("a", p1, "drop order 2")
	if got := view("a", p1); !strings.Contains(got, "rule one") {
		t.Fatalf("another session's drop removed a's order: %q", got)
	}
	if got := view("a", p2); !strings.Contains(got, "rule two") {
		t.Fatalf("a drop in another repository removed the order: %q", got)
	}
	say("a", p2, "drop order 2")
	if got := view("a", p2); got != "" {
		t.Fatalf("a's own drop did not remove it: %q", got)
	}
	if got := view("a", p1); !strings.Contains(got, "rule one") {
		t.Fatalf("a's drop in p2 removed its order in p1: %q", got)
	}
	if got := view("b", p1); !strings.Contains(got, "rule three") {
		t.Fatalf("b lost its order: %q", got)
	}
}
