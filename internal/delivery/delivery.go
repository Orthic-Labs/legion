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

// DefaultRunner runs the real git and the gate found on PATH.
func DefaultRunner() Runner {
	run := func(dir, name string, args ...string) (string, int, bool) {
		path, err := exec.LookPath(name)
		if err != nil {
			return "", 0, false
		}
		ctx, cancel := context.WithTimeout(context.Background(), runLimit)
		defer cancel()
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err == nil {
			return string(out), 0, true
		}
		if ctx.Err() != nil {
			return name + " did not answer in " + runLimit.String(), -1, true
		}
		if exit, isExit := err.(*exec.ExitError); isExit {
			if len(out) == 0 {
				out = exit.Stderr
			}
			return string(out), exit.ExitCode(), true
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
// ignored paths need nothing. When the gate cannot answer, the push goes and
// the verdict says why it was not checked.
func DecidePush(r Runner, repo string, refs []Ref, opt Options) Verdict {
	v := Verdict{Allow: true}
	seen := map[string]bool{}
	for _, ref := range refs {
		tip := ref.LocalSHA
		if tip == "" || zeroSHA.MatchString(tip) || strings.HasPrefix(ref.RemoteRef, "refs/heads/backup/") || seen[tip] {
			continue
		}
		seen[tip] = true
		fresh, ok := r.Git(repo, "rev-list", "--max-count=1", tip, "--not", "--remotes")
		if ok && strings.TrimSpace(fresh) == "" {
			continue
		}
		if paths, ok := r.Git(repo, "log", "-m", "--format=", "--name-only", tip, "--not", "--remotes"); ok && opt.Ignored != nil && onlyIgnored(paths, opt.Ignored) {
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
				continue
			}
			first := strings.TrimSpace(strings.SplitN(strings.TrimSpace(out), "\n", 2)[0])
			v.Notes = append(v.Notes, fmt.Sprintf("the gate gave no stored result for %s (exit %d: %s), so it was not checked", short(tip), code, first))
			continue
		}
		problem, remedy, failed := judge(s, to)
		if problem == "" {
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

func judge(s stored, to string) (problem, remedy string, failed bool) {
	if s.ClassA == "fail" || s.TestsStatus == "fail" {
		return fmt.Sprintf("the gate's stored result is a failure (preflight %s, tests %s)", s.ClassA, s.TestsStatus),
			"fix what failed and run the gate again", true
	}
	if to == "preflight" {
		if s.ClassA == "pass" {
			return "", "", false
		}
		return "no stored passing gate preflight (preflight " + s.ClassA + ")", "run: gate preflight .", false
	}
	var missing, ids []string
	for id, w := range s.Workspaces {
		ids = append(ids, id)
		for _, step := range w.NotStored {
			missing = append(missing, id+" "+step)
		}
	}
	sort.Strings(missing)
	sort.Strings(ids)
	if s.ClassA == "pass" && (s.TestsStatus == "pass" || s.TestsStatus == "not-required") && len(missing) == 0 {
		return "", "", false
	}
	problem = fmt.Sprintf("no stored passing gate build (preflight %s, tests %s", s.ClassA, s.TestsStatus)
	if len(missing) > 0 {
		problem += "; not stored: " + strings.Join(missing, ", ")
	}
	remedy = "run: gate build ."
	for _, id := range ids {
		remedy += " --workspace " + id
	}
	return problem + ")", remedy, false
}

func onlyIgnored(paths string, ignored func(string) bool) bool {
	any := false
	for _, p := range strings.Split(paths, "\n") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		any = true
		if !ignored(p) {
			return false
		}
	}
	return any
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
