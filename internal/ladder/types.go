// Package ladder ports core/lib/ladder.py and the parts of core/lib/repo.py it
// uses: the R0-R3 verification ladder, depth classification, receipt
// verification and command running. Everything that touches the working tree
// goes through Env, so the ladder is testable and the git-backed GitEnv is the
// production implementation.
package ladder

import (
	"strings"

	"github.com/Orthic-Labs/legion/internal/state"
)

// Rungs are the ladder rungs in order.
var Rungs = []string{"R0", "R1", "R2", "R3"}

// VerdictSchema is the schema id of a Class A verdict file.
const VerdictSchema = "rightkit.class-a-verdict/1"

// PreflightSchema is the schema id of the gate preflight result file.
const PreflightSchema = "rustright.preflight/1"

// StateDir is the per-repository Legion directory.
const StateDir = ".legion"

// Rung is the result of one rung of the ladder.
type Rung struct {
	Result         string
	Reason         *string
	Source         string
	Issuer         string
	IssuerVerified bool
	ReceiptPath    *string
	JobID          *string
	StartedAt      *int64
	EndedAt        *int64
}

// Map renders the rung as the dict Python prints (insertion order).
func (r Rung) Map() state.OMap {
	return state.OMap{
		{Key: "result", Value: r.Result}, {Key: "reason", Value: r.Reason}, {Key: "source", Value: r.Source},
		{Key: "issuer", Value: r.Issuer}, {Key: "issuer_verified", Value: r.IssuerVerified},
		{Key: "receipt_path", Value: r.ReceiptPath}, {Key: "job_id", Value: r.JobID},
		{Key: "started_at", Value: r.StartedAt}, {Key: "ended_at", Value: r.EndedAt},
	}
}

// ReasonText is the reason as Python would format it with %s (None when unset).
func (r Rung) ReasonText() string {
	if r.Reason == nil {
		return "None"
	}
	return *r.Reason
}

// RungSet maps R0..R3 to their results.
type RungSet map[string]Rung

// Map renders the set keyed by rung name.
func (rs RungSet) Map() map[string]any {
	out := make(map[string]any, len(rs))
	for k, v := range rs {
		out[k] = v.Map()
	}
	return out
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func intp(n int64) *int64 { return &n }

// rungObj builds a rung like ladder.rung_obj. An empty reason is None.
func rungObj(result, reason, source, issuer string, verified bool) Rung {
	return Rung{Result: result, Reason: strp(reason), Source: source, Issuer: issuer, IssuerVerified: verified}
}

// Entry is one command of a rung.
type Entry struct {
	Name      string
	Cmd       string
	Rung      int
	Compiles  bool
	Criterion bool
}

// Facts are the diff facts depth classification works from.
type Facts struct {
	Paths         []string
	ChangedLines  int
	Packages      []string
	NewDependency bool
	PublicAPI     bool
	Affected      map[string]any
}

// CmdResult is one finished command of a rung.
type CmdResult struct {
	Name string
	Cmd  string
	Code int
	Secs float64
	Log  string
}

// Detail carries what a rung evaluation found beyond its Rung.
type Detail struct {
	Commands      []CmdResult
	Blocked       [][2]string
	FailedOutput  [][2]string
	FailedScans   []string
	Dirty         []string
	Why           string
	VerdictCommit string
	Items         []map[string]any
	Reason        string
}

// Env is everything the ladder needs from the repository and the host.
type Env interface {
	// Home is the user's home directory (for ~/.legion/config.json).
	Home() string
	HeadSHA(proj string) string
	HeadTree(proj string) string
	CurrentBranch(proj string) string
	MergeBase(proj string) string
	ChangedPaths(proj, base string) []string
	ChangedLines(proj, base string) int
	DirtyPaths(proj string) []string
	// Git runs git in proj and returns stdout, or "" on failure.
	Git(proj string, args ...string) string
	// WorktreeTree is the tree object id of the working tree minus ignore.
	WorktreeTree(proj string, ignore []string) string
	// Diagnostics and Affected are the seam: package impact of a change.
	Diagnostics(paths []string, tree, proj string) map[string]any
	Affected(paths []string, tree, proj string) map[string]any
	// DepthFromDiff is the router's classifier; ok false means "not available".
	DepthFromDiff(paths []string, changedLines int, packages []string, newDep, publicAPI bool, cfg map[string]any) (depth int, ok bool)
	SaveFullLog(text, proj, prefix string) string
	Squeeze(text string, maxChars, head, tail int) string
	// NormPath returns path relative to proj with forward slashes, or an
	// error when it lies outside proj.
	NormPath(path, proj string) (string, error)
}

// Slash turns backslashes into forward slashes.
func Slash(path string) string { return strings.ReplaceAll(path, "\\", "/") }

// G reads a dotted config path (ladder._g).
func G(cfg map[string]any, dotted string, def any) any { return state.CfgGet(cfg, dotted, def) }

// GString reads a string config value; non-strings give def.
func GString(cfg map[string]any, dotted, def string) string {
	if s, ok := G(cfg, dotted, nil).(string); ok {
		return s
	}
	return def
}

// GInt reads an integer config value; anything else gives def.
func GInt(cfg map[string]any, dotted string, def int64) int64 {
	if n, ok := state.AsInt(G(cfg, dotted, nil)); ok {
		return n
	}
	return def
}

// truthy mirrors Python truthiness for decoded config values.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case []any:
		return len(t) > 0
	case []string:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	}
	if f, ok := state.AsFloat(v); ok {
		return f != 0
	}
	return true
}
