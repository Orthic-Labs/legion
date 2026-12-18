package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// metaChurnRig is a scratch repository with one open task "t1" that declares a
// scope, in an in-memory repository store.
type metaChurnRig struct {
	t    *testing.T
	repo string
	db   *sql.DB
	task *lifecycle.Task
	lenv ladder.Env
	cfg  map[string]any
}

func newMetaChurnRig(t *testing.T, scope ...string) *metaChurnRig {
	t.Helper()
	repo := hgTestRepo(t)
	db := hgGuardDB(t)
	if scope == nil {
		scope = []string{}
	}
	scopeJSON, _ := json.Marshal(scope)
	if _, err := db.Exec(`INSERT INTO tasks (id,title,status,active,implicit,criteria_json,criteria_digest,scope_json,depth,created_at) VALUES ('t1','work','open',1,0,'[]','d',?,1,1)`, string(scopeJSON)); err != nil {
		t.Fatal(err)
	}
	return &metaChurnRig{t: t, repo: repo, db: db, task: &lifecycle.Task{ID: "t1", Title: "work", Scope: scope}, lenv: ladder.GitEnv{}, cfg: DefaultHookConfig()}
}

func (r *metaChurnRig) head() string {
	return strings.TrimSpace(hgGitIn(r.t, r.repo, "rev-parse", "HEAD"))
}

func (r *metaChurnRig) tree() string {
	r.t.Helper()
	tree := r.lenv.WorktreeTree(r.repo, ladder.IgnoreList(r.cfg))
	if tree == "" {
		r.t.Fatal("no working tree object")
	}
	return tree
}

// baseline records what `lg-task new` records: the tree and HEAD the task starts from.
func (r *metaChurnRig) baseline() {
	r.t.Helper()
	data, _ := json.Marshal(map[string]string{"tree": r.tree(), "head": r.head()})
	if _, err := r.db.Exec(`INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (1, ?, 's1', 'claude', 't1', ?)`, metaChurnBaselineEvent, string(data)); err != nil {
		r.t.Fatal(err)
	}
}

// evidence records a passing check on the tree and HEAD as they are now.
func (r *metaChurnRig) evidence() {
	r.t.Helper()
	if _, err := r.db.Exec(`INSERT INTO evidence (task_id, revision, tree, criteria_digest, policy_digest, env_digest, highest_rung, status, issuer, issuer_verified, ts, freshness_s) VALUES ('t1', ?, ?, 'd', 'p', 'e', 0, 'verified@R0', 'legion', 1, 2, 3600)`, r.head(), r.tree()); err != nil {
		r.t.Fatal(err)
	}
}

func (r *metaChurnRig) lines(rel string, n int) {
	r.t.Helper()
	full := filepath.Join(r.repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(strings.Repeat("line\n", n)), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *metaChurnRig) commit(rel string) {
	r.t.Helper()
	r.lines(rel, 3)
	hgGitIn(r.t, r.repo, "add", "-A")
	hgGitIn(r.t, r.repo, "commit", "-q", "-m", "commit "+rel)
}

func (r *metaChurnRig) facts() metaChurnFacts {
	r.t.Helper()
	ref, ok := metaChurnReference(context.Background(), r.db, "t1")
	if !ok {
		r.t.Fatal("the task has neither evidence nor a baseline")
	}
	return metaChurnMeasure(context.Background(), r.repo, r.cfg, r.lenv, r.task, ref)
}

func (r *metaChurnRig) check() []StopResult {
	r.t.Helper()
	return metaChurnItems(context.Background(), r.db, Envelope{Host: HostClaude, Session: "s1"}, r.repo, r.cfg, r.lenv, r.task)
}

func (r *metaChurnRig) recorded() int {
	r.t.Helper()
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM events WHERE kind = 'META_CHURN' AND task_id = 't1'`).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// warned fails unless the check produced exactly one warning that cannot block.
func (r *metaChurnRig) warned(want string) StopResult {
	r.t.Helper()
	items := r.check()
	if len(items) != 1 {
		r.t.Fatalf("items = %+v, want one META_CHURN warning", items)
	}
	it := items[0]
	if it.Kind != metaChurnStopKind || it.Reopen {
		r.t.Fatalf("the warning must be kind %q and never reopen: %+v", metaChurnStopKind, it)
	}
	if !strings.HasPrefix(it.Reason, "META_CHURN: ") || !strings.Contains(it.Reason, want) {
		r.t.Fatalf("reason %q lacks %q", it.Reason, want)
	}
	return it
}

func (r *metaChurnRig) quiet() {
	r.t.Helper()
	if items := r.check(); len(items) != 0 {
		r.t.Fatalf("items = %+v, want none", items)
	}
}

func TestMetaChurnWarnsOnlyAbove300LinesOutsideTheScope(t *testing.T) {
	r := newMetaChurnRig(t, "src/")
	r.baseline()

	r.lines("other/big.txt", 299)
	r.lines("src/inside.go", 900) // inside the scope: never counted
	if f := r.facts(); f.Lines != 299 {
		t.Fatalf("lines = %d, want 299 (the 900 in scope are not churn)", f.Lines)
	}
	r.quiet()
	if n := r.recorded(); n != 0 {
		t.Fatalf("no warning, but %d META_CHURN events", n)
	}

	r.lines("other/big.txt", 301)
	if f := r.facts(); f.Lines != 301 || strings.Join(f.Files, ",") != "other/big.txt" {
		t.Fatalf("facts = %+v, want 301 lines in other/big.txt", f)
	}
	r.warned("301 changed lines outside the task scope (limit 300)")
	if n := r.recorded(); n != 1 {
		t.Fatalf("META_CHURN events = %d, want 1", n)
	}
	var raw string
	if err := r.db.QueryRow(`SELECT data_json FROM events WHERE kind = 'META_CHURN'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var data struct {
		Lines, Commits int
		Since          string
		Files          []string
	}
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	if data.Lines != 301 || data.Commits != 0 || data.Since != "task start" || len(data.Files) != 1 {
		t.Fatalf("recorded counts = %s", raw)
	}

	// Exactly 300 is the limit and does not warn.
	r.lines("other/big.txt", 300)
	r.quiet()
}

func TestMetaChurnLeavesOutGeneratedFiles(t *testing.T) {
	r := newMetaChurnRig(t, "src/")
	// The repository's generated-file list is frozen-paths.json.
	list := `{"v":1,"frozen":[` +
		`{"path":"adapters/catalog/manifest.json","kind":"generated","why":"generated"},` +
		`{"path":"adapters/codex/agents/oracle.toml","kind":"generated","why":"generated"}]}`
	if err := os.WriteFile(filepath.Join(r.repo, "frozen-paths.json"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	r.baseline()

	r.lines("adapters/catalog/manifest.json", 400)
	r.lines("adapters/codex/agents/oracle.toml", 400)
	r.lines("go.sum", 400)
	r.lines("Cargo.lock", 400)
	r.lines("other/small.txt", 10)
	f := r.facts()
	if f.Lines != 10 || strings.Join(f.Files, ",") != "other/small.txt" {
		t.Fatalf("facts = %+v, want only the 10 hand-written lines", f)
	}
	r.quiet()

	// A file beside the generated ones that the list does not name still counts.
	r.lines("adapters/codex/agents/hand-written.toml", 291)
	r.warned("301 changed lines outside the task scope")
}

func TestMetaChurnLeavesOutEditsThatPredateTheTask(t *testing.T) {
	r := newMetaChurnRig(t, "src/")
	r.lines("other/pre.txt", 500) // already in the working tree when the task starts
	r.baseline()

	r.quiet()
	if f := r.facts(); f.Lines != 0 {
		t.Fatalf("lines = %d, want 0 (the baseline edit is not the task's)", f.Lines)
	}
	r.lines("other/new.txt", 10)
	if f := r.facts(); f.Lines != 10 {
		t.Fatalf("lines = %d, want 10", f.Lines)
	}
	// Editing the baseline file further counts only the new lines.
	r.lines("other/pre.txt", 505)
	if f := r.facts(); f.Lines != 15 {
		t.Fatalf("lines = %d, want 15 (10 new plus 5 added to the baseline file)", f.Lines)
	}
	r.quiet()
}

func TestMetaChurnCountsCommitsSinceFreshEvidence(t *testing.T) {
	t.Run("two commits with no evidence between them warn", func(t *testing.T) {
		r := newMetaChurnRig(t, "src/")
		r.baseline()
		r.commit("src/one.go")
		r.quiet() // one commit is not churn
		r.commit("src/two.go")
		if f := r.facts(); f.Commits != 2 || f.Lines != 0 {
			t.Fatalf("facts = %+v, want 2 commits and no lines (both files are in scope)", f)
		}
		r.warned("2 commits without fresh evidence between them")
		if n := r.recorded(); n != 1 {
			t.Fatalf("META_CHURN events = %d, want 1", n)
		}
	})
	t.Run("fresh evidence between the commits does not warn", func(t *testing.T) {
		r := newMetaChurnRig(t, "src/")
		r.baseline()
		r.commit("src/one.go")
		r.evidence()
		r.commit("src/two.go")
		if f := r.facts(); f.Commits != 1 {
			t.Fatalf("commits = %d, want 1 since the evidence", f.Commits)
		}
		r.quiet()
		// A second commit after that evidence warns again.
		r.commit("src/three.go")
		r.warned("2 commits")
	})
	t.Run("a task with no declared scope still counts commits", func(t *testing.T) {
		r := newMetaChurnRig(t)
		r.baseline()
		r.lines("other/big.txt", 500) // nothing is outside an empty scope
		r.commit("src/one.go")
		r.commit("src/two.go")
		it := r.warned("2 commits")
		if strings.Contains(it.Reason, "changed lines") {
			t.Fatalf("an empty scope has no outside lines: %q", it.Reason)
		}
	})
}

func TestMetaChurnFreshEvidenceResetsTheLineCount(t *testing.T) {
	r := newMetaChurnRig(t, "src/")
	r.baseline()
	r.lines("other/a.txt", 400)
	r.warned("400 changed lines")

	r.evidence()
	if f := r.facts(); f.Lines != 0 || f.Since != "evidence 1" {
		t.Fatalf("facts = %+v, want 0 lines since evidence 1", f)
	}
	r.quiet()

	r.lines("other/b.txt", 301)
	r.warned("301 changed lines outside the task scope (limit 300) since evidence 1")
	if n := r.recorded(); n != 2 {
		t.Fatalf("META_CHURN events = %d, want 2 (one per warning)", n)
	}
}

func TestMetaChurnIsSilentWhenTheTaskCannotBeMeasured(t *testing.T) {
	r := newMetaChurnRig(t, "src/")
	r.lines("other/big.txt", 900)
	r.commit("src/one.go")
	r.commit("src/two.go")
	// No baseline and no evidence: there is no point to count from.
	r.quiet()
	if got := metaChurnItems(context.Background(), nil, Envelope{}, r.repo, r.cfg, r.lenv, r.task); got != nil {
		t.Fatalf("no store: %+v", got)
	}
	if got := metaChurnItems(context.Background(), r.db, Envelope{}, r.repo, r.cfg, r.lenv, nil); got != nil {
		t.Fatalf("no task: %+v", got)
	}
}

func TestStopChecksCarryMetaChurnAsAWarningThatNeverBlocks(t *testing.T) {
	r := newMetaChurnRig(t, "src/")
	ctx := context.Background()
	r.baseline()
	filesJSON, _ := json.Marshal(livePromptFiles(ctx, r.repo))
	if _, err := r.db.Exec("INSERT INTO turns (session, turn, fp, head, files_json, prompt, reopened, nudges, last_nudge_seq, turn_calls, halted, task_nudged_json, ts) VALUES (?, 1, ?, ?, ?, 'p', 0, 0, -99, 0, 0, '[]', 1)",
		"s1", livePromptTree(ctx, r.repo), r.head(), string(filesJSON)); err != nil {
		t.Fatal(err)
	}
	env := Envelope{Host: HostClaude, Session: "s1", ProjectRoot: r.repo}

	r.lines("other/big.txt", 301)
	items, err := liveStopChecksCfg(ctx, r.db, nil, env, r.cfg)
	if err != nil {
		t.Fatal(err)
	}
	var churn *StopResult
	for i := range items {
		if items[i].Kind == metaChurnStopKind {
			churn = &items[i]
		}
	}
	if churn == nil || churn.Reopen || !strings.Contains(churn.Reason, "META_CHURN: 301 changed lines") {
		t.Fatalf("the stop check lacks the non-reopening META_CHURN warning: %+v", items)
	}
	if n := r.recorded(); n != 1 {
		t.Fatalf("META_CHURN events = %d, want 1", n)
	}

	// Alone, the warning is shown to the user and the stop is allowed.
	res, err := arbitrateConfiguredStop(ctx, nil, env, []StopResult{*churn}, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Decision != "allow" || !strings.Contains(res.UserMessage, "META_CHURN: 301 changed lines") {
		t.Fatalf("arbitration = %+v, want allow with the warning as the user message", res)
	}
}
