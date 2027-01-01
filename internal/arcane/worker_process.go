// Package arcane contains bounded Delivery execution primitives.
//
// These primitives are deliberately independent of the coordinator. They
// execute one already-admitted attempt and return evidence. They do not open
// work, accept a milestone, or publish an effect.
package arcane

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const outputLimit = 8 << 20

// WorkerSpec is a complete, immutable attempt packet. Command is argv, never
// a shell string. The caller owns admission and must bind all values to the
// order revision and lease generation before calling RunWorker.
type WorkerSpec struct {
	AttemptID     string
	OrderID       string
	OrderRevision int
	Lease         string
	Base          string
	Dir           string
	Command       []string
	AllowedWrites []string
	Timeout       time.Duration
	Env           []string `json:"-"`
}

type WorkerResult struct {
	AttemptID     string    `json:"attempt_id"`
	OrderID       string    `json:"order_id"`
	OrderRevision int       `json:"order_revision"`
	Lease         string    `json:"lease"`
	State         string    `json:"state"` // candidate, failed, cancelled, interrupted, unknown
	ExitCode      int       `json:"exit_code"`
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at"`
	Candidate     Candidate `json:"candidate"`
	Stdout        string    `json:"stdout,omitempty"`
	Stderr        string    `json:"stderr,omitempty"`
	Reason        string    `json:"reason,omitempty"`
}

type Candidate struct {
	Base   string   `json:"base"`
	Commit string   `json:"commit,omitempty"`
	Tree   string   `json:"tree,omitempty"`
	Files  []string `json:"files,omitempty"`
}

type boundedBuffer struct {
	b     strings.Builder
	limit int
	over  bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if b.limit-b.b.Len() < len(p) {
		b.over = true
		return len(p), nil
	}
	return b.b.Write(p)
}
func (b *boundedBuffer) String() string { return b.b.String() }

func RunWorker(parent context.Context, s WorkerSpec) WorkerResult {
	r := WorkerResult{AttemptID: s.AttemptID, OrderID: s.OrderID, OrderRevision: s.OrderRevision, Lease: s.Lease, State: "unknown", StartedAt: time.Now().UTC()}
	finish := func() WorkerResult { r.FinishedAt = time.Now().UTC(); return r }
	if strings.TrimSpace(s.AttemptID) == "" || strings.TrimSpace(s.OrderID) == "" || s.OrderRevision < 1 || strings.TrimSpace(s.Lease) == "" || s.Dir == "" || len(s.Command) == 0 || strings.TrimSpace(s.Command[0]) == "" {
		r.State = "failed"
		r.Reason = "incomplete attempt packet"
		return finish()
	}
	if s.Timeout <= 0 {
		s.Timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, s.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.Command[0], s.Command[1:]...)
	cmd.Dir = s.Dir
	if len(s.Env) != 0 {
		cmd.Env = append(os.Environ(), s.Env...)
	}
	var out, errOut boundedBuffer
	out.limit, errOut.limit = outputLimit, outputLimit
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	startProcess(cmd)
	processDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			stopProcess(cmd)
		case <-processDone:
		}
	}()
	err := cmd.Run()
	close(processDone)
	r.Stdout = out.String()
	r.Stderr = errOut.String()
	if out.over || errOut.over {
		r.State = "failed"
		r.Reason = "worker output exceeded limit"
		return finish()
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		r.State = "interrupted"
		r.Reason = "worker deadline expired"
		return finish()
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		r.State = "cancelled"
		r.Reason = "attempt cancelled"
		return finish()
	}
	if err != nil {
		r.State = "failed"
		r.ExitCode = exitCode(err)
		r.Reason = err.Error()
		return finish()
	}
	r.ExitCode = 0
	cand, err := captureCandidate(s.Dir, s.Base, s.AllowedWrites)
	if err != nil {
		r.State = "failed"
		r.Reason = err.Error()
		return finish()
	}
	r.Candidate = cand
	r.State = "candidate"
	return finish()
}

func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

func captureCandidate(dir, base string, allowed []string) (Candidate, error) {
	return captureCandidateContext(context.Background(), dir, base, allowed)
}

func captureCandidateContext(ctx context.Context, dir, base string, allowed []string) (Candidate, error) {
	if strings.TrimSpace(base) == "" {
		return Candidate{}, fmt.Errorf("missing candidate base")
	}
	if _, err := gitContext(ctx, dir, "rev-parse", "--verify", base+"^{commit}"); err != nil {
		return Candidate{}, fmt.Errorf("candidate base: %w", err)
	}
	if _, err := gitContext(ctx, dir, "merge-base", "--is-ancestor", base, "HEAD"); err != nil {
		if errors.Is(err, errScratchCleanupUnconfirmed) {
			return Candidate{}, err
		}
		return Candidate{}, fmt.Errorf("candidate is not based on %s", base)
	}
	commit, err := gitContext(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return Candidate{}, fmt.Errorf("candidate commit: %w", err)
	}
	rawStatus, err := gitBytesContext(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	files := string(rawStatus)
	if err != nil {
		return Candidate{}, fmt.Errorf("candidate scope: %w", err)
	}
	changed, err := statusPaths(files)
	if err != nil {
		return Candidate{}, err
	}
	committed, err := gitBytesContext(ctx, dir, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", base, commit, "--")
	if err != nil {
		return Candidate{}, fmt.Errorf("candidate committed scope: %w", err)
	}
	seen := make(map[string]bool)
	for _, path := range append(changed, strings.Split(string(committed), "\x00")...) {
		if path != "" {
			seen[filepath.ToSlash(path)] = true
		}
	}
	changed = changed[:0]
	for path := range seen {
		changed = append(changed, path)
	}
	sort.Strings(changed)
	if err := checkScope(changed, allowed); err != nil {
		return Candidate{}, err
	}
	if err := checkSymlinks(dir, changed); err != nil {
		return Candidate{}, err
	}
	// HEAD is retained for ancestry, while the digest represents the actual
	// uncommitted candidate that the worker handed to the judge.
	snapshot, err := candidateSnapshotContext(ctx, dir, base, files)
	if err != nil {
		return Candidate{}, err
	}
	return Candidate{Base: base, Commit: commit, Tree: "worktree:" + snapshot, Files: changed}, nil
}

// CaptureCandidate exposes the same source-first identity check used at the
// worker boundary. Callers must not substitute a caller-supplied diff.
func CaptureCandidate(dir, base string, allowed []string) (Candidate, error) {
	return captureCandidate(dir, base, allowed)
}

func git(dir string, args ...string) (string, error) {
	return gitContext(context.Background(), dir, args...)
}

func gitContext(ctx context.Context, dir string, args ...string) (string, error) {
	c := isolatedGitCommand(ctx, dir, args...)
	b, e := scratchOutput(ctx, c, false)
	if e != nil {
		if errors.Is(e, errScratchCleanupUnconfirmed) {
			return "", e
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", e
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.TrimSpace(string(b)), nil
}
func lines(s string) []string {
	var out []string
	for _, v := range strings.Split(s, "\n") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, filepath.ToSlash(v))
		}
	}
	return out
}

func statusPaths(raw string) ([]string, error) {
	parts := strings.Split(raw, "\x00")
	var out []string
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if len(part) < 4 {
			continue
		}
		path := part[3:]
		if path == "" {
			continue
		}
		// Porcelain rename entries carry the old path in the following NUL
		// field. Include both ends so scope cannot be evaded by a rename.
		out = append(out, filepath.ToSlash(path))
		if strings.ContainsAny(part[:2], "RC") {
			if i+1 < len(parts) && parts[i+1] != "" {
				out = append(out, filepath.ToSlash(parts[i+1]))
				i++
			}
		}
	}
	return out, nil
}

func checkSymlinks(dir string, files []string) error {
	for _, file := range files {
		if err := safeRelativePath(file); err != nil {
			return err
		}
		path := filepath.Join(dir, filepath.FromSlash(file))
		for current := path; ; current = filepath.Dir(current) {
			info, err := os.Lstat(current)
			if err != nil {
				// Deleted files are valid candidate changes. Existing parents
				// still must not be symlinks.
				if os.IsNotExist(err) {
					break
				}
				return fmt.Errorf("candidate path %s: %w", file, err)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("candidate changed symlink path: %s", file)
			}
			if filepath.Clean(current) == filepath.Clean(dir) {
				break
			}
			next := filepath.Dir(current)
			if next == current {
				break
			}
		}
	}
	return nil
}

func safeRelativePath(file string) error {
	if file == "" || filepath.IsAbs(filepath.FromSlash(file)) {
		return fmt.Errorf("candidate path is not relative: %q", file)
	}
	clean := filepath.Clean(filepath.FromSlash(file))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("candidate path escapes workspace: %q", file)
	}
	return nil
}

func candidateSnapshot(dir, base, status string) (string, error) {
	return candidateSnapshotContext(context.Background(), dir, base, status)
}

func candidateSnapshotContext(ctx context.Context, dir, base, status string) (string, error) {
	diff, err := gitBytesContext(ctx, dir, "diff", "--binary", "--no-ext-diff", base)
	if err != nil {
		return "", err
	}
	// Include untracked bytes, status and the base. This is a deterministic
	// identity for a dirty candidate even before an integration commit exists.
	var b strings.Builder
	b.WriteString(base)
	b.WriteByte(0)
	b.WriteString(status)
	b.WriteByte(0)
	b.Write(diff)
	for _, p := range strings.Split(status, "\x00") {
		if len(p) < 4 {
			continue
		}
		name := strings.TrimSpace(p[3:])
		if name == "" {
			continue
		}
		data, e := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if e == nil {
			b.WriteString(name)
			b.WriteByte(0)
			b.Write(data)
			b.WriteByte(0)
		}
	}
	return Digest([]byte(b.String()))[7:], nil
}

func gitBytes(dir string, args ...string) ([]byte, error) {
	return gitBytesContext(context.Background(), dir, args...)
}

func gitBytesContext(ctx context.Context, dir string, args ...string) ([]byte, error) {
	c := isolatedGitCommand(ctx, dir, args...)
	b, err := scratchOutput(ctx, c, false)
	if errors.Is(err, errScratchCleanupUnconfirmed) {
		return nil, err
	}
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return b, err
}

// isolatedGitCommand prevents inherited Git environment/config from escaping
// the scratch checkout. In particular, GIT_DIR/GIT_WORK_TREE/GIT_INDEX_FILE
// cannot redirect a verification or update-ref call into the owner's repo.
func isolatedGitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	void := os.DevNull
	args = append([]string{"-c", "core.hooksPath=" + void, "-c", "init.templateDir=" + void}, args...)
	c := exec.CommandContext(ctx, "git", args...)
	c.Dir = dir
	c.Env = isolatedGitEnv()
	return c
}

func isolatedGitEnv() []string {
	source := os.Environ()
	env := make([]string, 0, len(source)+5)
	for _, value := range source {
		if !strings.HasPrefix(value, "GIT_") {
			env = append(env, value)
		}
	}
	return append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_TEMPLATE_DIR="+os.DevNull, "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
}

func checkScope(files, allowed []string) error {
	for _, f := range files {
		ok := false
		for _, a := range allowed {
			a = filepath.ToSlash(filepath.Clean(a))
			if f == a || strings.HasPrefix(f, a+"/") {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("candidate changed file outside declared scope: %s", f)
		}
	}
	return nil
}

func Digest(v []byte) string { h := sha256.Sum256(v); return "sha256:" + hex.EncodeToString(h[:]) }

var _ io.Writer = (*boundedBuffer)(nil)
