package hooks

import (
	"context"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Standing orders in the prompt hook (core/hooks/orders.py _start and
// _prompt), scoped per issue #181: an order captured in one session is never
// injected into another. The classification, scope and delivery rules live in
// internal/state (Classify, InsertOrder, DeliverOrders); this file only binds
// them to one hook event.

// livePromptLooksLikeOrder is the coarse opener check kept for callers that
// only need a cheap pre-filter; state.Classify is the authority.
func livePromptLooksLikeOrder(prompt string) bool {
	low := strings.ToLower(strings.TrimSpace(prompt))
	for _, opener := range []string{"from now on", "always", "never", "no more", "every time", "standing rule", "pass this to all", "all chats"} {
		if strings.HasPrefix(low, opener) && !strings.HasSuffix(low, "?") {
			return true
		}
	}
	return false
}

// liveOrderScope names the asking session and repository.
func liveOrderScope(env Envelope) (session, repo string) {
	session = sanitizeSession(env.Session)
	proj := env.ProjectRoot
	if proj == "" {
		proj = env.Cwd
	}
	return session, state.RepoScopeKey(proj, state.GitCommonDir(proj))
}

// livePromptOrders records the prompt, captures an order or a drop, and
// returns the orders to inject. st is the caller-owned user store.
func livePromptOrders(ctx context.Context, st *state.Store, env Envelope, budget int) (HookResult, error) {
	if st == nil || st.DB == nil || st.Newer || env.Prompt == nil || !livePromptTyped(*env.Prompt) {
		return HookResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	session, repo := liveOrderScope(env)
	prompt := *env.Prompt
	verdict := state.Classify(prompt)
	if !verdict.Typed {
		return HookResult{}, nil
	}
	if err := state.EnsureOrderScope(ctx, st); err != nil {
		return HookResult{}, err
	}
	stamp := time.Now().Unix()
	// A prompt is kept only when it became an order or a drop, and then only
	// as far as an order is stored: the rest of what was typed is not retained.
	retain := func() error {
		_, err := st.Exec(ctx, state.OrdersWriter,
			"INSERT INTO prompts (t, session, cwd, prompt) VALUES (?, ?, ?, ?)", stamp, session, env.Cwd, state.TruncateRunes(prompt, state.OrderMax))
		return err
	}
	switch {
	case len(verdict.Drop) > 0:
		// A chat drops only orders it owns; ids that are not its live orders
		// are ignored so another session's order is never removed from here.
		all, err := state.ListOrders(ctx, st)
		if err != nil {
			return HookResult{}, err
		}
		missing := map[int64]bool{}
		for _, id := range state.DropMissing(all, verdict.Drop, session, repo, false) {
			missing[id] = true
		}
		var ids []int64
		for _, id := range verdict.Drop {
			if !missing[id] {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			if err := retain(); err != nil {
				return HookResult{}, err
			}
			if _, err := state.InsertOrder(ctx, st, state.OrdersWriter, state.Order{
				T: stamp, Session: session, Repo: repo, Text: strings.TrimSpace(prompt), Drops: ids,
			}); err != nil {
				return HookResult{}, err
			}
		}
	case verdict.Order != "":
		if err := retain(); err != nil {
			return HookResult{}, err
		}
		if _, err := state.InsertOrder(ctx, st, state.OrdersWriter, state.Order{
			T: stamp, Session: session, Repo: repo, Text: verdict.Order,
		}); err != nil {
			return HookResult{}, err
		}
	}
	return livePromptDeliver(ctx, st, env, false, budget), nil
}

// livePromptDeliver returns the orders to inject for this session and
// repository. A store problem injects nothing, as Python's deliver did.
func livePromptDeliver(ctx context.Context, st *state.Store, env Envelope, startup bool, budget int) HookResult {
	if st == nil || st.DB == nil || st.Newer {
		return HookResult{}
	}
	session, repo := liveOrderScope(env)
	if err := state.EnsureOrderScope(ctx, st); err != nil {
		return HookResult{}
	}
	text, err := state.DeliverOrders(ctx, st, session, repo, startup, budget, time.Now().Unix())
	if err != nil || text == "" {
		return HookResult{}
	}
	return HookResult{Context: text}
}
