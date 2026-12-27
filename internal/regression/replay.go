package regression

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
	"github.com/Orthic-Labs/legion/internal/state"
)

const (
	defaultTimeout = 5 * time.Minute
	gitTimeout     = 2 * time.Minute
)

// gateOwned are the tools a repository with a .gate.toml runs through Gate only.
var gateOwned = []string{"cargo", "go", "rustc", "rustup"}

// replayer runs checks in throwaway copies of a repository's revisions. The
// checkout itself, its index and its refs are never touched.
type replayer struct {
	ctx     context.Context
	repo    string
	dir     string
	current string
	out     io.Writer
}

func (r replayer) blocked(c Case) string {
	if want := platforms[c.Platform]; want != "" && want != runtime.GOOS {
		return "needs a " + c.Platform + " machine"
	}
	if c.Check == nil || len(c.Check.Command) == 0 {
		return "the register has no command for it"
	}
	if _, err := os.Stat(filepath.Join(r.repo, ".gate.toml")); err == nil {
		for _, argv := range [][]string{c.Check.Setup, c.Check.Command, c.Check.Cleanup} {
			if len(argv) == 0 {
				continue
			}
			tool := strings.TrimSuffix(strings.ToLower(filepath.Base(argv[0])), ".exe")
			if slices.Contains(gateOwned, tool) {
				return tool + " runs through Gate in this repository: run Gate at each revision and use `legion regression record`"
			}
		}
	}
	return ""
}

// replay runs a case's check at the three revisions, in order.
func (r replayer) replay(c Case, results Results) error {
	// An interrupted replay must not leave the previous proof standing.
	previous := results.Cases[c.ID]
	previous.Runs = nil
	results.Cases[c.ID] = previous
	if err := results.save(r.dir); err != nil {
		return err
	}
	for _, name := range runNames {
		run, err := r.run(c, name)
		if err != nil {
			return fmt.Errorf("%s %s: %w", c.ID, name, err)
		}
		if err := results.setRun(r.dir, c.ID, name, run); err != nil {
			return err
		}
		if r.ctx.Err() != nil {
			return errors.New("interrupted")
		}
		why := judge(r.dir, c, name, run, run.Revision)
		if why != "" {
			fmt.Fprintf(r.out, "%s rejected: %s\n", c.ID, why)
			return nil
		}
		fmt.Fprintf(r.out, "%s %s as expected (%.1f s)\n", c.ID, name, run.Seconds)
	}
	return nil
}

func (r replayer) run(c Case, name string) (run Run, err error) {
	revision := revisionOf(c, name, r.current)
	work, err := os.MkdirTemp("", "legion-regression-")
	if err != nil {
		return run, err
	}
	defer func() {
		if e := os.RemoveAll(work); e != nil && err == nil {
			err = fmt.Errorf("the copy was not removed: %w", e)
		}
	}()
	tree := filepath.Join(work, "tree")
	if err := os.Mkdir(tree, 0o700); err != nil {
		return run, err
	}
	if err := r.copyRevision(work, tree, revision); err != nil {
		return run, err
	}
	// The check is usually younger than the failure, so every run uses the
	// current version of its files.
	if len(c.Check.Files) > 0 {
		if err := r.copyRevision(work, tree, r.current, c.Check.Files...); err != nil {
			return run, err
		}
	}
	log, err := os.OpenFile(filepath.Join(work, "log"), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return run, err
	}
	defer log.Close()
	limit := defaultTimeout
	if c.Check.Timeout > 0 {
		limit = time.Duration(c.Check.Timeout) * time.Second
	}
	started := time.Now()
	run = Run{Revision: revision, Check: digest(c.Check), At: started.UTC().Format(time.RFC3339)}
	deadline := started.Add(limit)
	if len(c.Check.Setup) > 0 {
		if code, e := r.command(c.Check.Setup, tree, log, deadline); e != nil || code != 0 {
			run.Stopped = stopped("the setup", code, e)
		}
	}
	if run.Stopped == "" {
		code, e := r.command(c.Check.Command, tree, log, deadline)
		if run.Exit = code; e != nil {
			run.Stopped = stopped("the check", code, e)
		}
	}
	if len(c.Check.Cleanup) > 0 {
		// The cleanup runs on every exit, also after an interruption.
		clean := r
		clean.ctx = context.Background()
		if code, e := clean.command(c.Check.Cleanup, tree, log, time.Now().Add(limit)); e != nil || code != 0 {
			run.Stopped = stopped("the cleanup", code, e)
			fmt.Fprintf(r.out, "%s %s: the cleanup failed; restore what the check changed by hand\n", c.ID, name)
		}
	}
	run.Seconds = time.Since(started).Seconds()
	run.Evidence, run.SHA256, err = keepLog(r.dir, c.ID, name, log)
	return run, err
}

func stopped(what string, code int, err error) string {
	switch {
	case errors.Is(err, lifecycle.ErrWorkerTimeout):
		return what + " ran out of time"
	case errors.Is(err, lifecycle.ErrWorkerCancelled):
		return what + " was interrupted"
	case err != nil:
		return what + " did not run: " + err.Error()
	}
	return fmt.Sprintf("%s failed (exit %d)", what, code)
}

func (r replayer) command(argv []string, tree string, log *os.File, deadline time.Time) (int, error) {
	program := argv[0]
	if strings.ContainsAny(program, `/\`) && !filepath.IsAbs(program) {
		program = filepath.Join(tree, filepath.FromSlash(program))
	}
	program, err := exec.LookPath(program)
	if err != nil {
		return 0, err
	}
	return lifecycle.RunOwnedLogged(append([]string{program}, argv[1:]...), tree, log, deadline, func() bool { return r.ctx.Err() != nil })
}

// copyRevision writes a revision's files, or only the named ones, into tree
// through an index of its own.
func (r replayer) copyRevision(work, tree, revision string, files ...string) error {
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(work, "index")}
	if _, code, err := state.GitRun(r.repo, gitTimeout, env, nil, "read-tree", revision); err != nil || code != 0 {
		return fmt.Errorf("git has no revision %s here", revision)
	}
	args := []string{"checkout-index", "-f", "-q", "--prefix=" + filepath.ToSlash(tree) + "/"}
	if len(files) == 0 {
		args = append(args, "-a")
	} else {
		args = append(append(args, "--"), files...)
	}
	if _, code, err := state.GitRun(r.repo, gitTimeout, env, nil, args...); err != nil || code != 0 {
		return fmt.Errorf("git could not copy %s (exit %d)", strings.TrimSpace(revision+" "+strings.Join(files, " ")), code)
	}
	return nil
}
