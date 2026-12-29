package regression

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
				return tool + " runs through Gate in this repository. Imported logs stay unverified."
			}
		}
	}
	if strings.TrimSpace(c.Check.Test) == "" {
		return "the register has no named test"
	}
	if c.Check.Passed == c.Check.Failure {
		return "failure and pass reasons must differ"
	}
	for _, key := range []string{"{case}", "{test}", "{result}"} {
		n := 0
		for _, v := range c.Check.Command[1:] {
			if v == key {
				n++
			}
		}
		if n != 1 {
			return "the check needs one " + key + " argument"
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
		why := judge(r.dir, c, name, run, r.current)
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
	original, e := measureFiles(tree)
	if e != nil {
		return run, errors.New("could not measure the source checkout")
	}
	// The check is usually younger than the failure, so every run uses the
	// current version of its files.
	if len(c.Check.Files) > 0 {
		if err := r.copyRevision(work, tree, r.current, c.Check.Files...); err != nil {
			return run, err
		}
	}
	inputs, e := measureFiles(tree)
	if e != nil {
		return run, errors.New("could not measure the checked files")
	}
	limit := defaultTimeout
	if c.Check.Timeout > 0 {
		limit = time.Duration(c.Check.Timeout) * time.Second
	}
	started := time.Now()
	m := &Measurement{Case: c.ID, Test: c.Check.Test, Member: name, Definition: digest(c), Current: r.current, Host: hostID(), Source: digest(original), Checked: digest(inputs)}
	run = Run{Revision: revision, Check: digest(c.Check), At: started.UTC().Format(time.RFC3339Nano), Measured: m}
	deadline := started.Add(limit)
	if len(c.Check.Setup) > 0 {
		phase, e := r.phase(c, name, "setup", tree, "", c.Check.Setup, deadline)
		m.Phases = append(m.Phases, phase)
		if e != nil || phase.Exit != 0 {
			run.Stopped = stopped("the setup", phase.Exit, e)
		}
	}
	if run.Stopped == "" {
		r.observeCheck(c, name, work, tree, inputs, deadline, &run)
	}
	if len(c.Check.Cleanup) > 0 {
		clean := r
		clean.ctx = context.Background()
		phase, e := clean.phase(c, name, "cleanup", tree, "", c.Check.Cleanup, time.Now().Add(limit))
		m.Phases = append(m.Phases, phase)
		if e != nil || phase.Exit != 0 {
			run.Stopped = stopped("the cleanup", phase.Exit, e)
			fmt.Fprintf(r.out, "%s %s cleanup failed\n", c.ID, name)
		}
	}
	run.Seconds = time.Since(started).Seconds()
	run.Receipt = run.fingerprint()
	return run, nil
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
