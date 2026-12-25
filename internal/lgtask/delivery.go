package lgtask

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/delivery"
	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/state"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

func cfgFlag(cfg map[string]any, key string, def bool) bool {
	if b, ok := state.CfgGet(cfg, key, def).(bool); ok {
		return b
	}
	return def
}

// deliveryRunner is replaced in tests.
var deliveryRunner = delivery.RunnerWithin

// gitHookLimit bounds one git hook's whole delivery check: git sets no limit,
// so a gate that never answers ends as "not checked", never as a hung push.
const gitHookLimit = 2 * time.Minute

// hookRepo is the checkout a git hook runs in: git's own top level of the
// start directory, never the session's project.
func (e *Env) hookRepo(r delivery.Runner) string {
	dir := e.Cwd
	if dir == "" {
		dir = "."
	}
	if top, ok := r.Git(dir, "rev-parse", "--show-toplevel"); ok && strings.TrimSpace(top) != "" {
		return state.Slash(strings.TrimSpace(top))
	}
	return e.Project()
}

func (e *Env) deliveryEvent(proj, hook string, v delivery.Verdict) {
	st := e.existingRepo(proj)
	if st == nil {
		return
	}
	defer st.Close()
	decision := "allow"
	if !v.Allow {
		decision = "deny"
	}
	data := map[string]any{"decision": decision, "code": v.Code, "hook": hook, "reason": v.Reason, "notes": v.Notes}
	payload, _ := json.Marshal(data)
	_, _ = st.DB.ExecContext(e.ctx(), "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (?, 'delivery', NULL, 'git', NULL, ?)", e.now().Unix(), string(payload))
	telemetry.From(e.ctx()).Act("delivery", data)
}

// runPushCheck is the pre-push decision: the pushed refs come on stdin as git
// writes them; with none, HEAD is judged.
func runPushCheck(env *Env) int {
	ctx, cancel := context.WithTimeout(context.Background(), gitHookLimit)
	defer cancel()
	r := deliveryRunner(ctx)
	proj := env.hookRepo(r)
	cfg, _ := env.LoadConfig(proj)
	if !cfgFlag(cfg, "gate.require_verified_delivery", true) {
		fmt.Fprintf(env.Stderr, "legion pre-push: gate.require_verified_delivery is off, so this push was not checked.\n")
		return 0
	}
	var text []byte
	if env.Stdin != nil && !env.stdinTerminal() {
		text, _ = io.ReadAll(env.Stdin)
	}
	refs := delivery.ParseRefs(string(text))
	if len(refs) == 0 {
		head, ok := r.Git(proj, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
		if !ok {
			return 0
		}
		refs = []delivery.Ref{{LocalRef: "HEAD", LocalSHA: strings.TrimSpace(head)}}
	}
	ignore := ladder.IgnoreList(cfg)
	v := delivery.DecidePush(r, proj, refs, delivery.Options{
		Qualification: ladder.GString(cfg, "push.qualification", "local"),
		Ignored:       func(p string) bool { return ladder.Ignored(p, ignore) },
	})
	for _, note := range v.Notes {
		fmt.Fprintf(env.Stderr, "legion pre-push: %s.\n", note)
	}
	if v.Allow {
		if len(v.Notes) > 0 {
			env.deliveryEvent(proj, "pre-push", v)
		}
		for _, sha := range v.Passed {
			fmt.Fprintf(env.Stderr, "legion pre-push: %s has a stored passing gate result.\n", sha)
		}
		return 0
	}
	env.deliveryEvent(proj, "pre-push", v)
	fmt.Fprintf(env.Stderr, "legion pre-push: refused: %s.\n", v.Reason)
	fmt.Fprintf(env.Stderr, "  rule: a commit leaves this machine with a stored passing gate result for it.\n")
	fmt.Fprintf(env.Stderr, "  remedy: %s, then push again.\n", v.Remedy)
	fmt.Fprintf(env.Stderr, "  the owner can push without this check from a terminal: git push --no-verify\n")
	return 1
}

// runCommitCheck is the pre-commit decision: the index is scanned for secrets.
func runCommitCheck(env *Env) int {
	ctx, cancel := context.WithTimeout(context.Background(), gitHookLimit)
	defer cancel()
	r := deliveryRunner(ctx)
	proj := env.hookRepo(r)
	cfg, _ := env.LoadConfig(proj)
	if !cfgFlag(cfg, "gate.secret_scan_on_commit", true) {
		return 0
	}
	name, sample, found := delivery.StagedSecret(r, proj)
	if !found {
		return 0
	}
	v := delivery.Verdict{Code: "secret_scan", Reason: "the staged changes contain a likely " + name + " (" + sample + ")"}
	env.deliveryEvent(proj, "pre-commit", v)
	fmt.Fprintf(env.Stderr, "legion pre-commit: refused: %s.\n", v.Reason)
	fmt.Fprintf(env.Stderr, "  remedy: remove it, load it from the environment or a secret manager, and add a gitignored example file.\n")
	fmt.Fprintf(env.Stderr, "  if it is a test fixture, the owner can commit from a terminal: git commit --no-verify\n")
	return 1
}
