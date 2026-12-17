// Package evidence ports core/lib/evidence.py: evidence records of the
// verification ladder, their validity against the current tree and policy,
// the lifecycle outcome of a verification and the run records of the
// after-failure protocol.
package evidence

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Allowed values of the record columns.
var (
	Results   = []string{"pass", "fail", "blocked", "not-run", "pending"}
	Issuers   = []string{"legion", "gate", "broker", "ci", "self"}
	Sources   = []string{"command", "verdict", "receipt", "ci", "seam"}
	Purposes  = []string{"compile", "package", "install", "app-behaviour", "cache"}
	NoStatics = []string{"JOB_GAP", "STOP", "CACHE_MISS"}
)

var (
	issueRe  = regexp.MustCompile(`^([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#[0-9]+$`)
	fixRe    = regexp.MustCompile(`^(?:[^@\s]+@)?[0-9a-f]{7,40}$`)
	slugRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+){1,2}$`)
	shaRe    = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	statusRe = regexp.MustCompile(`^(verified@R[0-3]|unverified)(, (R[0-3] ?)+ not run)?$`)
	pyReq    = regexp.MustCompile(`(?m)^\s*requires-python\s*=\s*(.+?)\s*$`)
)

// Record is one evidence row with its four rungs.
type Record struct {
	ID             *int64
	TaskID         string
	Revision       string
	Tree           string
	CriteriaDigest string
	PolicyDigest   string
	EnvDigest      string
	Rungs          ladder.RungSet
	TS             int64
	FreshnessS     int64
	Issuer         string
	IssuerVerified bool
	ArtifactHash   *string
	HighestRung    int
	Status         string
	InvalidatedAt  *int64
}

// Map renders the record as the dict lg-verify prints.
func (r Record) Map() map[string]any {
	return map[string]any{
		"id": r.ID, "task_id": r.TaskID, "revision": r.Revision, "tree": r.Tree,
		"criteria_digest": r.CriteriaDigest, "policy_digest": r.PolicyDigest, "env_digest": r.EnvDigest,
		"rungs": r.Rungs.Map(), "ts": r.TS, "freshness_s": r.FreshnessS, "issuer": r.Issuer,
		"issuer_verified": r.IssuerVerified, "artifact_hash": r.ArtifactHash, "highest_rung": r.HighestRung,
		"status": r.Status, "invalidated_at": r.InvalidatedAt,
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// PolicyDigest hashes the policy keys evidence depends on.
func PolicyDigest(cfg map[string]any) string {
	var receipt any = state.CfgGet(cfg, "receipt", nil)
	if m, ok := receipt.(map[string]any); ok {
		trimmed := make(map[string]any, len(m))
		for k, v := range m {
			if k != "pins" {
				trimmed[k] = v
			}
		}
		receipt = trimmed
	}
	obj := map[string]any{
		"depth.critical_paths": state.CfgGet(cfg, "depth.critical_paths", nil),
		"gate.rules":           state.CfgGet(cfg, "gate.rules", nil),
		"ladder":               state.CfgGet(cfg, "ladder", nil),
		"push":                 state.CfgGet(cfg, "push", nil),
		"receipt":              receipt,
		"verify.commands":      state.CfgGet(cfg, "verify.commands", nil),
	}
	return state.SHA256Hex(state.Canon(obj))
}

func readText(proj, rel string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(proj, rel))
	if err != nil {
		return "", false
	}
	return strings.ToValidUTF8(string(raw), "�"), true
}

// EnvDigest hashes the toolchain files and selected environment variables.
func EnvDigest(proj string, cfg map[string]any) string {
	var parts []string
	for _, rel := range []string{"rust-toolchain.toml", ".nvmrc"} {
		text, ok := readText(proj, rel)
		if !ok {
			text = "-"
		}
		parts = append(parts, rel+"\x00"+text)
	}
	fields := "-"
	if pkg, ok := readText(proj, "package.json"); ok {
		if v, err := state.DecodeJSON(pkg); err == nil {
			if data, isObj := v.(map[string]any); isObj {
				fields = state.Canon(map[string]any{"packageManager": data["packageManager"], "engines": data["engines"]})
			}
		}
	}
	parts = append(parts, "package.json\x00"+fields)
	req := "-"
	if py, ok := readText(proj, "pyproject.toml"); ok {
		if m := pyReq.FindStringSubmatch(py); m != nil {
			req = m[1]
		}
	}
	parts = append(parts, "pyproject.toml\x00"+req)
	names, _ := state.AsStrings(state.CfgGet(cfg, "budget.dedupe_env", nil))
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for _, name := range sorted {
		val, set := os.LookupEnv(name)
		if !set {
			val = "-"
		}
		parts = append(parts, "env:"+name+"\x00"+val)
	}
	return state.SHA256Hex(strings.Join(parts, "\n"))
}

// Current are the values a record must still match to be valid.
type Current struct {
	Revision, Tree, CriteriaDigest, PolicyDigest, EnvDigest string
}

// CurrentValues computes the values evidence is checked against.
func CurrentValues(env ladder.Env, proj string, cfg map[string]any, task *lifecycle.Task, tree string) Current {
	if tree == "" {
		tree = env.WorktreeTree(proj, ladder.IgnoreList(cfg))
	}
	var criteria []lifecycle.Criterion
	if task != nil {
		criteria = task.Criteria
	}
	return Current{
		Revision: env.HeadSHA(proj), Tree: tree, CriteriaDigest: lifecycle.CriteriaDigest(criteria),
		PolicyDigest: PolicyDigest(cfg), EnvDigest: EnvDigest(proj, cfg),
	}
}

// Freshness is how long evidence stays valid, in seconds.
func Freshness(cfg map[string]any) int64 {
	if v := state.CfgGet(cfg, "ladder.freshness_s", nil); v != nil {
		if _, isBool := v.(bool); !isBool {
			if n, ok := state.AsInt(v); ok && n > 0 {
				return n
			}
		}
	}
	return 86400
}

// InvalidReasons lists why a record no longer holds; at 0 means now.
func InvalidReasons(rec Record, cur Current, at int64) []string {
	if at == 0 {
		at = time.Now().Unix()
	}
	var out []string
	if rec.InvalidatedAt != nil {
		out = append(out, "invalidated")
	}
	if at > rec.TS+rec.FreshnessS {
		out = append(out, "expired")
	}
	for _, pair := range []struct{ key, have, want string }{
		{"revision", rec.Revision, cur.Revision}, {"tree", rec.Tree, cur.Tree},
		{"criteria_digest", rec.CriteriaDigest, cur.CriteriaDigest},
		{"policy_digest", rec.PolicyDigest, cur.PolicyDigest}, {"env_digest", rec.EnvDigest, cur.EnvDigest},
	} {
		if pair.have != pair.want {
			out = append(out, pair.key)
		}
	}
	return out
}

// Satisfies reports whether every required rung passed (and, when verified
// is set, was issued by a verified issuer).
func Satisfies(rec Record, required []string, verified bool) bool {
	for _, name := range required {
		r := rec.Rungs[name]
		if r.Result != "pass" {
			return false
		}
		if verified && !r.IssuerVerified {
			return false
		}
	}
	return true
}

// Validate checks the internal consistency of a record.
func Validate(rec Record) []string {
	var errs []string
	for _, name := range ladder.Rungs {
		r, ok := rec.Rungs[name]
		if !ok {
			return []string{"rungs keys"}
		}
		if !contains(Results, r.Result) {
			errs = append(errs, name+".result")
		}
		if !contains(Sources, r.Source) || !contains(Issuers, r.Issuer) {
			errs = append(errs, name+" source or issuer")
		}
		if r.Result == "pass" && (r.Issuer == "self" || !r.IssuerVerified) {
			errs = append(errs, name+" passes without a verified issuer")
		}
		if r.Result == "pending" && (r.Reason == nil || *r.Reason != "no-receipt") {
			errs = append(errs, name+" pending without no-receipt")
		}
	}
	if len(rec.Rungs) != len(ladder.Rungs) {
		return []string{"rungs keys"}
	}
	if !contains(Issuers, rec.Issuer) {
		errs = append(errs, "issuer")
	}
	top := ladder.HighestRung(rec.Rungs)
	if rec.HighestRung != top {
		errs = append(errs, "highest_rung "+itoa(rec.HighestRung)+" but the highest pass is "+itoa(top))
	}
	if top >= 0 {
		t := rec.Rungs[ladder.Rungs[top]]
		if rec.Issuer != t.Issuer || rec.IssuerVerified != t.IssuerVerified {
			errs = append(errs, "record issuer is not the issuer of the highest proven rung")
		}
	}
	if !statusRe.MatchString(rec.Status) {
		errs = append(errs, "status text "+rec.Status)
	}
	return errs
}

func itoa(n int) string { return state.PyJSON(n, state.DefaultStyle) }

func rungFromRow(r state.Row) ladder.Rung {
	return ladder.Rung{
		Result: r.Str("result"), Reason: r.StrPtr("reason"), Source: r.Str("source"), Issuer: r.Str("issuer"),
		IssuerVerified: r.Int("issuer_verified") != 0, ReceiptPath: r.StrPtr("receipt_path"),
		JobID: r.StrPtr("job_id"), StartedAt: r.IntPtr("started_at"), EndedAt: r.IntPtr("ended_at"),
	}
}

func recordFromRow(st *lifecycle.Store, row state.Row) (*Record, error) {
	rungs := ladder.RungSet{}
	rows, err := st.Rows("SELECT * FROM rungs WHERE evidence_id = ? ORDER BY rung", row.Int("id"))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		rungs["R"+itoa(int(r.Int("rung")))] = rungFromRow(r)
	}
	return &Record{
		ID: row.IntPtr("id"), TaskID: row.Str("task_id"), Revision: row.Str("revision"), Tree: row.Str("tree"),
		CriteriaDigest: row.Str("criteria_digest"), PolicyDigest: row.Str("policy_digest"),
		EnvDigest: row.Str("env_digest"), Rungs: rungs, TS: row.Int("ts"), FreshnessS: row.Int("freshness_s"),
		Issuer: row.Str("issuer"), IssuerVerified: row.Int("issuer_verified") != 0,
		ArtifactHash: row.StrPtr("artifact_hash"), HighestRung: int(row.Int("highest_rung")),
		Status: row.Str("status"), InvalidatedAt: row.IntPtr("invalidated_at"),
	}, nil
}

// Latest returns the newest evidence of a task, else of a tree, else overall.
func Latest(st *lifecycle.Store, taskID, tree string) (*Record, error) {
	var row state.Row
	var err error
	switch {
	case taskID != "":
		row, err = st.Row("SELECT * FROM evidence WHERE task_id = ? ORDER BY id DESC LIMIT 1", taskID)
	case tree != "":
		row, err = st.Row("SELECT * FROM evidence WHERE tree = ? ORDER BY id DESC LIMIT 1", tree)
	default:
		row, err = st.Row("SELECT * FROM evidence ORDER BY id DESC LIMIT 1")
	}
	if err != nil || row == nil {
		return nil, err
	}
	return recordFromRow(st, row)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func ptrValue[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// RecordEvidence stores a record and its rungs, invalidating older evidence
// of the task whose tree, revision or digests differ. The store's writer
// must be lg-verify.
func RecordEvidence(st *lifecycle.Store, rec *Record) (int64, error) {
	var eid int64
	err := st.Tx(func() error {
		if _, err := st.Update("evidence", map[string]any{"invalidated_at": time.Now().Unix()},
			"task_id = ? AND invalidated_at IS NULL AND (tree <> ? OR revision <> ? OR criteria_digest <> ? OR policy_digest <> ? OR env_digest <> ?)",
			rec.TaskID, rec.Tree, rec.Revision, rec.CriteriaDigest, rec.PolicyDigest, rec.EnvDigest); err != nil {
			return err
		}
		id, err := st.Insert("evidence", map[string]any{
			"task_id": rec.TaskID, "revision": rec.Revision, "tree": rec.Tree, "criteria_digest": rec.CriteriaDigest,
			"policy_digest": rec.PolicyDigest, "env_digest": rec.EnvDigest, "highest_rung": rec.HighestRung,
			"status": rec.Status, "issuer": rec.Issuer, "issuer_verified": boolInt(rec.IssuerVerified),
			"artifact_hash": ptrValue(rec.ArtifactHash), "ts": rec.TS, "freshness_s": rec.FreshnessS,
			"invalidated_at": nil,
		})
		if err != nil {
			return err
		}
		eid = id
		for i, name := range ladder.Rungs {
			r := rec.Rungs[name]
			if _, err := st.Insert("rungs", map[string]any{
				"evidence_id": eid, "rung": i, "result": r.Result, "reason": ptrValue(r.Reason), "source": r.Source,
				"issuer": r.Issuer, "issuer_verified": boolInt(r.IssuerVerified), "receipt_path": ptrValue(r.ReceiptPath),
				"job_id": ptrValue(r.JobID), "started_at": ptrValue(r.StartedAt), "ended_at": ptrValue(r.EndedAt),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	return eid, err
}

// OracleValidated reports whether a recent oracle_validation event passed this tree.
func OracleValidated(st *lifecycle.Store, tree string) bool {
	rows, err := st.Rows("SELECT data_json FROM events WHERE kind = 'oracle_validation' ORDER BY id DESC LIMIT 50")
	if err != nil {
		return false
	}
	for _, row := range rows {
		v, err := state.DecodeJSON(row.Str("data_json"))
		if err != nil {
			continue
		}
		data, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if t, _ := data["tree"].(string); t == tree {
			if verdict, _ := data["verdict"].(string); verdict == "pass" {
				return true
			}
		}
	}
	return false
}
