package regression

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

const cliUsage = `Usage: legion regression <subcommand> --register FILE [flags]
  check                                 validate the register and say whether it is frozen
  freeze                                fix the cases under the register's version
  replay --current REV [--case ID]...   run each case's check on the broken, fixed and current revisions
  record --current REV --case ID --run broken|fixed|current --exit N --log FILE
                                        keep unverified history. Manual imports never prove a case
  mark   --case ID --state rollback|partial|blocked|none --note TEXT
  report --current REV [--target 90] [--baseline REPORT.json] [--out FILE.md] [--json]
                                        exit 0 target met, 1 below the target or nothing to measure
Flags of every subcommand but check and freeze:
  --repo DIR      the repository of the revisions (default: this folder)
  --results DIR   the local evidence (default: <repo>/.legion/regression)
Exit 2 means a bad request or an invalid register.
`

type options struct {
	register, repo, results, current string
	cases                            []string
	run, log, state, note            string
	exit, target                     int
	baseline, outFile                string
	json                             bool
}

// RunCLI is `legion regression`. lock takes an exclusive lock on a file.
func RunCLI(args []string, out, errOut io.Writer, lock func(path string) (release func(), err error)) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, cliUsage)
		return 0
	}
	code, err := dispatch(args[0], args[1:], out, errOut, lock)
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintf(errOut, "legion regression %s: %v\n", args[0], err)
		}
		return 2
	}
	return code
}

func dispatch(sub string, args []string, out, errOut io.Writer, lock func(string) (func(), error)) (int, error) {
	var o options
	fs := flag.NewFlagSet("regression "+sub, flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprint(errOut, cliUsage) }
	fs.StringVar(&o.register, "register", "", "")
	addCase := func(id string) error { o.cases = append(o.cases, id); return nil }
	switch sub {
	case "check", "freeze":
	case "replay":
		fs.Func("case", "", addCase)
	case "record":
		fs.Func("case", "", addCase)
		fs.StringVar(&o.run, "run", "", "")
		fs.StringVar(&o.log, "log", "", "")
		fs.IntVar(&o.exit, "exit", -1, "")
	case "mark":
		fs.Func("case", "", addCase)
		fs.StringVar(&o.state, "state", "", "")
		fs.StringVar(&o.note, "note", "", "")
	case "report":
		fs.IntVar(&o.target, "target", 90, "")
		fs.StringVar(&o.baseline, "baseline", "", "")
		fs.StringVar(&o.outFile, "out", "", "")
		fs.BoolVar(&o.json, "json", false, "")
	default:
		fmt.Fprint(errOut, cliUsage)
		return 2, errors.New("unknown subcommand")
	}
	evidence := sub != "check" && sub != "freeze"
	if evidence {
		fs.StringVar(&o.repo, "repo", ".", "")
		fs.StringVar(&o.results, "results", "", "")
	}
	if evidence && sub != "mark" {
		fs.StringVar(&o.current, "current", "", "")
	}
	if err := fs.Parse(args); err != nil {
		return 2, flag.ErrHelp // the flag package has already said what is wrong
	}
	if fs.NArg() > 0 || o.register == "" {
		return 2, errors.New("--register FILE is required, and nothing may follow the flags")
	}
	switch sub {
	case "check":
		return runCheck(o, out)
	case "freeze":
		return runFreeze(o, out)
	}
	register, err := loadFrozen(o.register)
	if err != nil {
		return 2, err
	}
	for _, id := range o.cases {
		if _, ok := register.find(id); !ok {
			return 2, fmt.Errorf("the register has no case %s", id)
		}
	}
	if o.repo, err = filepath.Abs(o.repo); err != nil {
		return 2, err
	}
	if sub != "mark" {
		if o.current, err = resolveRevision(o.repo, o.current); err != nil {
			return 2, err
		}
	}
	if o.results == "" {
		o.results = filepath.Join(o.repo, ".legion", "regression")
	}
	if o.results, err = filepath.Abs(o.results); err != nil {
		return 2, err
	}
	if sub == "report" {
		return runReport(o, register, out)
	}
	if err := os.MkdirAll(filepath.Join(o.results, "evidence"), 0o700); err != nil {
		return 2, err
	}
	release, err := lock(filepath.Join(o.results, "lock"))
	if err != nil {
		return 2, fmt.Errorf("another run is using %s: %w", o.results, err)
	}
	defer release()
	// The evidence can show local paths and output: it never belongs in a commit.
	if err := os.WriteFile(filepath.Join(o.results, ".gitignore"), []byte("*\n"), 0o600); err != nil {
		return 2, err
	}
	results, err := loadResults(o.results)
	if err != nil {
		return 2, err
	}
	switch sub {
	case "replay":
		return runReplay(o, register, results, out)
	case "record":
		return runRecord(o, register, results, out)
	}
	return runMark(o, results, out)
}

func resolveRevision(repo, name string) (string, error) {
	if name == "" || strings.HasPrefix(name, "-") {
		return "", errors.New("--current REV is required")
	}
	raw, code, err := state.GitRun(repo, gitTimeout, nil, nil, "rev-parse", "--verify", "--quiet", name+"^{commit}")
	if err != nil || code != 0 {
		return "", fmt.Errorf("git has no commit %q in %s", name, repo)
	}
	return strings.TrimSpace(string(raw)), nil
}

func runCheck(o options, out io.Writer) (int, error) {
	r, err := loadRegister(o.register)
	if err != nil {
		return 2, err
	}
	withCheck := 0
	for _, c := range r.Cases {
		if c.Check != nil {
			withCheck++
		}
	}
	fmt.Fprintf(out, "%d cases, %d with a check; %d excluded, %d unknown\n", len(r.Cases), withCheck, len(r.Excluded), len(r.Unknown))
	if r.Frozen != r.denominator() {
		fmt.Fprintln(out, "not frozen")
		return 1, nil
	}
	fmt.Fprintf(out, "frozen as version %s\n", r.Version)
	return 0, nil
}

func runFreeze(o options, out io.Writer) (int, error) {
	r, err := loadRegister(o.register)
	if err != nil {
		return 2, err
	}
	next := r.denominator()
	if r.Frozen != next && strings.HasPrefix(r.Frozen, r.Version+" ") {
		return 2, fmt.Errorf("the cases changed since version %s was frozen: give the register a new version", r.Version)
	}
	r.Frozen = next
	if err := writeJSON(o.register, r); err != nil {
		return 2, err
	}
	fmt.Fprintf(out, "frozen: %d cases, version %s\n", len(r.Cases), next)
	return 0, nil
}

// A commit supplied as --current is not by itself evidence of the checkout
// being evaluated. The results folder has its own ignore rule.
func (o options) currentSource() string {
	head, err := resolveRevision(o.repo, "HEAD")
	if err != nil || head != o.current {
		return "the working copy is at another revision"
	}
	raw, code, err := state.GitRun(o.repo, gitTimeout, nil, nil, "status", "--porcelain=v1", "-z", "--untracked-files=normal")
	if err != nil || code != 0 || len(raw) > 0 {
		return "the current checkout is not clean"
	}
	return ""
}

func runReplay(o options, register Register, results Results, out io.Writer) (int, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r := replayer{ctx: ctx, repo: o.repo, dir: o.results, current: o.current, out: out}
	code := 0
	sourceProblem := o.currentSource()
	for _, c := range register.Cases {
		if len(o.cases) > 0 && !slices.Contains(o.cases, c.ID) {
			continue
		}
		why := r.blocked(c)
		if why == "" {
			why = sourceProblem
		}
		if why != "" {
			result := results.Cases[c.ID]
			result.Runs = nil
			result.State, result.Note = "blocked", why
			results.Cases[c.ID] = result
			if err := results.save(r.dir); err != nil {
				return 2, err
			}
			fmt.Fprintf(out, "%s not run: %s\n", c.ID, why)
			code = 1
			continue
		}
		if err := r.replay(c, results); err != nil {
			return 2, err
		}
		if state, _ := classify(o.results, c, results.Cases[c.ID], o.current); state != "direct" {
			code = 1
		}
	}
	return code, nil
}

func runRecord(o options, register Register, results Results, out io.Writer) (int, error) {
	if len(o.cases) != 1 || !slices.Contains(runNames, o.run) || o.log == "" || o.exit < 0 {
		return 2, errors.New("one --case, --run broken|fixed|current, --exit N and --log FILE are required")
	}
	c, _ := register.find(o.cases[0])
	if c.Check == nil {
		return 2, fmt.Errorf("%s has no check in the register", c.ID)
	}
	log, err := os.Open(o.log)
	if err != nil {
		return 2, err
	}
	defer log.Close()
	now := time.Now().UTC()
	evidence, sum, err := keepLog(o.results, c.ID, fmt.Sprintf("history-%s-%d", o.run, now.UnixNano()), log)
	if err != nil {
		return 2, err
	}
	result := results.Cases[c.ID]
	result.History = append(result.History, Import{Member: o.run, Exit: o.exit, Evidence: evidence, SHA256: sum, At: now.Format(time.RFC3339Nano)})
	results.Cases[c.ID] = result
	if err := results.save(o.results); err != nil {
		return 2, err
	}
	fmt.Fprintf(out, "%s %s retained as unverified history\n", c.ID, o.run)
	return 0, nil
}

func runMark(o options, results Results, out io.Writer) (int, error) {
	none := o.state == "none"
	if len(o.cases) != 1 || (!none && (!slices.Contains(markStates, o.state) || strings.TrimSpace(o.note) == "")) {
		return 2, errors.New("one --case, --state rollback|partial|blocked|none and a --note are required")
	}
	result := results.Cases[o.cases[0]]
	result.State, result.Note = o.state, o.note
	if none {
		result.State, result.Note = "", ""
	}
	results.Cases[o.cases[0]] = result
	if err := results.save(o.results); err != nil {
		return 2, err
	}
	fmt.Fprintf(out, "%s marked %s\n", o.cases[0], o.state)
	return 0, nil
}

func runReport(o options, register Register, out io.Writer) (int, error) {
	if o.target < 1 || o.target > 100 {
		return 2, errors.New("--target is 1 to 100")
	}
	results, err := loadResults(o.results)
	if err != nil {
		return 2, err
	}
	if why := o.currentSource(); why != "" {
		for id, result := range results.Cases {
			if len(result.Runs) > 0 {
				result.Runs = nil
				result.State, result.Note = "blocked", why
				results.Cases[id] = result
			}
		}
	}
	report := measure(o.results, register, results, o.current, o.target)
	if o.baseline != "" {
		var base Report
		if err := decodeStrict(o.baseline, &base); err != nil {
			return 2, err
		}
		if base.Denominator != report.Denominator {
			return 2, errors.New("the baseline counts other cases: make it again with this register")
		}
		report.Baseline = &base.Direct
	}
	if o.outFile != "" {
		if err := os.WriteFile(o.outFile, []byte(report.markdown()), 0o644); err != nil {
			return 2, err
		}
	}
	if o.json {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		err = enc.Encode(report)
	} else if o.outFile == "" {
		_, err = io.WriteString(out, report.markdown())
	} else {
		fmt.Fprintf(out, "%d of %d direct, %d required\n", report.Direct, report.Total, report.Required)
	}
	if err != nil {
		return 2, err
	}
	if !report.Met {
		return 1, nil
	}
	return 0, nil
}
