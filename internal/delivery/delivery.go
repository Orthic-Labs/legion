// Package delivery decides whether commits may leave this machine and whether
// staged content may be committed. It reads git and the gate's stored results
// and keeps no record of its own.
package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

// runLimit bounds one call to git or the gate, so a hung tool never holds a push.
const runLimit = 20 * time.Second

// Ref is one line git writes to a pre-push hook.
type Ref struct{ LocalRef, LocalSHA, RemoteRef, RemoteSHA string }

// ParseRefs reads the pre-push lines; a malformed line is dropped.
func ParseRefs(text string) []Ref {
	var refs []Ref
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 4 {
			refs = append(refs, Ref{f[0], f[1], f[2], f[3]})
		}
	}
	return refs
}

// Runner is the outside world: git in a checkout and the gate.
type Runner struct {
	Git  func(dir string, args ...string) (out string, ok bool)
	Gate func(dir string, args ...string) (out string, code int, found bool)
}

// DefaultRunner runs the real git and the gate found on PATH, with no deadline
// beyond the per-call limit.
func DefaultRunner() Runner { return RunnerWithin(context.Background()) }

// outputLimit bounds what one call may print; the rest is dropped and the
// answer is then unreadable, never silently partial.
const outputLimit = 8 << 20

// RunnerWithin runs the real git and the gate under ctx: no call outlives the
// caller's deadline, and a call cut off by it says so.
func RunnerWithin(parent context.Context) Runner {
	run := func(dir, name string, args ...string) (string, int, bool) {
		path, err := exec.LookPath(name)
		if err != nil {
			return "", 0, false
		}
		ctx, cancel := context.WithTimeout(parent, runLimit)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = dir
		var stdout, stderr limitedBuffer
		stdout.max, stderr.max = outputLimit, 64<<10
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err = cmd.Run()
		if ctx.Err() != nil {
			return name + " did not answer before the deadline", -1, true
		}
		if stdout.over {
			return name + " printed more than " + fmt.Sprint(outputLimit>>20) + " MiB", -1, true
		}
		if err == nil {
			return stdout.String(), 0, true
		}
		if exit, isExit := err.(*exec.ExitError); isExit {
			out := stdout.String()
			if out == "" {
				out = stderr.String()
			}
			return out, exit.ExitCode(), true
		}
		return "", 0, false
	}
	return Runner{
		Git: func(dir string, args ...string) (string, bool) {
			out, code, found := run(dir, "git", args...)
			return out, found && code == 0
		},
		Gate: func(dir string, args ...string) (string, int, bool) { return run(dir, "gate", args...) },
	}
}

type limitedBuffer struct {
	strings.Builder
	max  int
	over bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		b.over = true
		return len(p), nil
	}
	return b.Builder.Write(p)
}

// Options are the repository's own settings.
type Options struct {
	// Qualification is push.qualification: "ci" asks only for the gate's
	// preflight, because CI builds what is pushed.
	Qualification string
	// Ignored reports a path that needs no build (verify.ignore).
	Ignored func(path string) bool
}

// Verdict is the answer for one push.
type Verdict struct {
	Allow  bool
	Code   string
	Reason string
	Remedy string
	Notes  []string
	Passed []string // Commits whose stored gate result was read and passed.
}

type stored struct {
	ClassA      string `json:"class_a"`
	TestsStatus string `json:"tests_status"`
	Tree        string `json:"tree"`
	Workspaces  map[string]struct {
		NotStored []string `json:"not_stored"`
	} `json:"workspaces"`
}

var zeroSHA = regexp.MustCompile(`^0+$`)

func short(sha string) string {
	if len(sha) > 10 {
		return sha[:10]
	}
	return sha
}

// DecidePush answers for the commits a push sends. A deleted ref, a ref under
// refs/heads/backup/, commits already on a remote and commits that change only
// ignored paths need nothing. For the rest the gate's stored preflight is
// required, and with push.qualification "local" also the stored build and
// tests of every workspace the pushed commits touch: the gate's own dry-run
// plan says which files each workspace reads. When the gate cannot answer,
// the push goes unchecked and the verdict's notes say so.
func DecidePush(r Runner, repo string, refs []Ref, opt Options) Verdict {
	v := Verdict{Allow: true}
	seen := map[string]bool{}
	for _, ref := range refs {
		tip := ref.LocalSHA
		if tip == "" || zeroSHA.MatchString(tip) || strings.HasPrefix(ref.RemoteRef, "refs/heads/backup/") || seen[tip] {
			continue
		}
		seen[tip] = true
		// A commit counts as already delivered only when a remote branch other
		// than a backup holds it: a backup push must not clear the way.
		fresh, ok := r.Git(repo, "rev-list", "--max-count=1", tip, "--not", notBackup, "--remotes")
		if ok && strings.TrimSpace(fresh) == "" {
			continue
		}
		// -z: paths unquoted; --no-renames: a move lists the path it left too.
		listed, listedOK := r.Git(repo, "log", "-m", "-z", "--no-renames", "--format=", "--name-only", tip, "--not", notBackup, "--remotes")
		changed := changedPaths(listed)
		if listedOK && opt.Ignored != nil && len(changed) > 0 && onlyIgnored(changed, opt.Ignored) {
			continue
		}
		to := "build"
		if opt.Qualification == "ci" {
			to = "preflight"
		}
		out, code, found := r.Gate(repo, "stored", repo, "--commit", tip, "--to", to)
		if !found {
			v.Notes = append(v.Notes, "the gate is not installed here, so "+short(tip)+" was not checked")
			continue
		}
		var s stored
		if json.Unmarshal([]byte(out), &s) != nil || s.ClassA == "" {
			if strings.Contains(out, "no step list in the commit") {
				v.Notes = append(v.Notes, short(tip)+" has no gate step list, so it was not checked")
				continue
			}
			v.Notes = append(v.Notes, fmt.Sprintf("the gate gave no stored result for %s (exit %d: %s), so it was not checked", short(tip), code, firstLine(out)))
			continue
		}
		var affected []string
		if to == "build" {
			var note string
			affected, note = affectedWorkspaces(r, repo, tip, changed, listedOK, listed)
			if note != "" {
				v.Notes = append(v.Notes, note+", so "+short(tip)+" was not checked")
				continue
			}
		}
		problem, remedy, failed := judge(s, to, affected)
		if problem == "" {
			v.Passed = append(v.Passed, short(tip))
			continue
		}
		v.Allow, v.Code = false, "not-built"
		if failed {
			v.Code = "gate-failed"
		}
		name := ref.LocalRef
		if name == "" {
			name = "HEAD"
		}
		v.Reason = fmt.Sprintf("%s at %s: %s", name, short(tip), problem)
		v.Remedy = remedy
		return v
	}
	return v
}

func firstLine(out string) string {
	return strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
}

// notBackup keeps remote backup branches out of the next --remotes. With
// --remotes git matches the pattern below refs/remotes/, so it names no prefix.
const notBackup = "--exclude=*/backup/*"

func changedPaths(listed string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range strings.FieldsFunc(listed, func(r rune) bool { return r == 0 || r == '\n' }) {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

type plan struct {
	Workspaces *[]struct {
		ID    string   `json:"id"`
		Reads []string `json:"reads"`
	} `json:"workspaces"`
}

// affectedWorkspaces names the workspaces whose declared inputs hold a changed
// path, from the gate's dry-run plan of the commit. A path read by every
// workspace (a shared lockfile) selects every workspace: Legion never guesses
// which of them a change really reaches. An answer that cannot be proved is a
// note, never an empty set.
func affectedWorkspaces(r Runner, repo, tip string, changed []string, listedOK bool, listed string) ([]string, string) {
	if !listedOK {
		return nil, "git could not list the files the push changes (" + firstLine(listed) + ")"
	}
	out, code, found := r.Gate(repo, "preflight", repo, "--commit", tip, "--dry-run", "--json")
	if !found {
		return nil, "the gate is not installed here"
	}
	var p plan
	if code != 0 || json.Unmarshal([]byte(out), &p) != nil {
		return nil, fmt.Sprintf("the gate gave no plan for %s (exit %d: %s)", short(tip), code, firstLine(out))
	}
	if p.Workspaces == nil || len(*p.Workspaces) == 0 {
		return nil, "the gate's plan for " + short(tip) + " names no workspace"
	}
	var ids []string
	for _, w := range *p.Workspaces {
		if w.ID == "" {
			continue
		}
		if len(w.Reads) == 0 {
			ids = append(ids, w.ID)
			continue
		}
		if touches(w.Reads, changed) {
			ids = append(ids, w.ID)
		}
	}
	sort.Strings(ids)
	return ids, ""
}

func touches(reads, changed []string) bool {
	for _, r := range reads {
		r = strings.TrimSuffix(strings.TrimPrefix(r, "./"), "/")
		for _, c := range changed {
			// A changed path inside a read, or a read inside a changed path
			// (a submodule pointer, a moved folder).
			if r == "" || r == "." || c == r || strings.HasPrefix(c, r+"/") || strings.HasPrefix(r, c+"/") {
				return true
			}
		}
	}
	return false
}

// listLimit bounds how many workspace names a refusal prints.
const listLimit = 8

func judge(s stored, to string, affected []string) (problem, remedy string, failed bool) {
	if s.ClassA == "fail" || s.TestsStatus == "fail" {
		return fmt.Sprintf("the gate's stored result is a failure (preflight %s, tests %s)", s.ClassA, s.TestsStatus),
			"fix what failed and run the gate again", true
	}
	var problems, build []string
	if s.ClassA != "pass" {
		problems = append(problems, "no stored passing gate preflight (preflight "+s.ClassA+")")
		if to == "build" {
			build = affected
		}
	}
	if to == "build" {
		var missing, ids []string
		for _, id := range affected {
			w, ok := s.Workspaces[id]
			switch {
			case !ok:
				missing = append(missing, id+" (no stored result)")
			case len(w.NotStored) > 0:
				missing = append(missing, id+" "+strings.Join(w.NotStored, " "))
			default:
				continue
			}
			ids = append(ids, id)
		}
		if len(ids) > 0 {
			problems = append(problems, fmt.Sprintf("%d of the %d workspaces this push touches have no stored passing build or tests: %s", len(ids), len(affected), capList(missing)))
			if len(build) == 0 {
				build = ids
			}
		}
	}
	if len(problems) == 0 {
		return "", "", false
	}
	if len(build) == 0 {
		return strings.Join(problems, "; "), "run: gate preflight . (if the repository has several workspaces, with --workspace for each one changed)", false
	}
	// gate build runs the preflight itself, for the workspaces it is given.
	remedy = "run: gate build ."
	for _, id := range build[:min(len(build), listLimit)] {
		remedy += " --workspace " + id
	}
	if len(build) > listLimit {
		remedy += fmt.Sprintf(" (plus --workspace for the other %d; gate preflight . --dry-run --json lists them)", len(build)-listLimit)
	}
	return strings.Join(problems, "; "), remedy, false
}

func capList(items []string) string {
	if len(items) <= listLimit {
		return strings.Join(items, "; ")
	}
	return strings.Join(items[:listLimit], "; ") + fmt.Sprintf("; and %d more", len(items)-listLimit)
}

func onlyIgnored(paths []string, ignored func(string) bool) bool {
	for _, p := range paths {
		if !ignored(p) {
			return false
		}
	}
	return len(paths) > 0
}

type secretRule struct {
	rx  *regexp.Regexp
	why string
}

var secrets = []secretRule{
	{regexp.MustCompile(`AKIA[0-9A-Z]{16}`), "AWS access key"},
	{regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH |DSA |PGP )?PRIVATE KEY-----`), "private key"},
	{regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{36,}\b`), "GitHub token"},
	{regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}`), "Slack token"},
	{regexp.MustCompile(`\bsk-(live|proj|ant)-[A-Za-z0-9_\-]{20,}|\bsk_live_[A-Za-z0-9]{20,}`), "API secret key"},
	{regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{35}\b`), "Google API key"},
	{regexp.MustCompile(`(?i)\b(password|passwd|secret|api_?key|token)\s*[:=]\s*['"][^'"\s]{12,}['"]`), "hard-coded credential"},
}

// RedactSecrets replaces every likely secret in text with the kind it looked like.
func RedactSecrets(text string) string {
	for _, s := range secrets {
		text = s.rx.ReplaceAllString(text, "<redacted: "+s.why+">")
	}
	return text
}

// SecretInDiff finds the first likely secret on an added line of a unified diff.
func SecretInDiff(diff string) (name, sample string, found bool) {
	var added []string
	for _, l := range strings.Split(diff, "\n") {
		if strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++") {
			added = append(added, l)
		}
	}
	body := strings.Join(added, "\n")
	for _, s := range secrets {
		if m := s.rx.FindString(body); m != "" {
			if len(m) > 12 {
				m = m[:12]
			}
			return s.why, m + "...", true
		}
	}
	return "", "", false
}

// StagedSecret scans what the index holds against HEAD: the content a commit
// made now would record.
func StagedSecret(r Runner, repo string) (name, sample string, found bool) {
	diff, ok := r.Git(repo, "diff", "--cached", "-U0", "--no-color", "--no-ext-diff")
	if !ok {
		return "", "", false
	}
	return SecretInDiff(diff)
}
