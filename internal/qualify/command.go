package qualify

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type listFlag struct {
	values []string
	set    bool
	split  bool
}

func (l *listFlag) String() string { return strings.Join(l.values, ",") }

func (l *listFlag) Set(v string) error {
	l.set = true
	if !l.split {
		l.values = append(l.values, v)
		return nil
	}
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			l.values = append(l.values, part)
		}
	}
	return nil
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("xtask "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func usage(stderr io.Writer, text string) int {
	fmt.Fprintln(stderr, "usage: xtask "+text)
	return 2
}

func emit(stdout io.Writer, out string, document any) error {
	text, err := encodeJSON(document)
	if err != nil {
		return err
	}
	if out != "" {
		if err := os.WriteFile(out, []byte(text+"\n"), 0o644); err != nil {
			return err
		}
	}
	_, err = io.WriteString(stdout, text+"\n")
	return err
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, err)
	return 1
}

func dispatcherFor(hook string) (Dispatcher, func(), error) {
	abs, err := filepath.Abs(hook)
	if err != nil {
		return Dispatcher{}, nil, err
	}
	home, err := os.MkdirTemp("", "qualify-home-")
	if err != nil {
		return Dispatcher{}, nil, err
	}
	return Dispatcher{Hook: abs, Home: home}, func() { os.RemoveAll(home) }, nil
}

func RunScenarios(args []string, stdout, stderr io.Writer) int {
	const synopsis = "qualify-scenarios --hook PATH [--root DIR] [--scenarios FILE] [--runs N] [--seed N] [--only ID]... [--out FILE]"
	fs := newFlagSet("qualify-scenarios")
	hook := fs.String("hook", "", "path to the legion program (or an earlier release's lg-hook)")
	root := fs.String("root", ".", "repository root holding the fixtures")
	scenarios := fs.String("scenarios", "", "scenario file (default: the embedded set)")
	runs := fs.Int("runs", DefaultRuns, "runs per scenario")
	seed := fs.Int64("seed", 1, "session seed")
	var only listFlag
	fs.Var(&only, "only", "run only this scenario id (repeatable)")
	out := fs.String("out", "", "also write the JSON to this file")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *hook == "" || *runs < 1 {
		return usage(stderr, synopsis)
	}
	rows, err := LoadScenarios(*scenarios)
	if err != nil {
		return fail(stderr, err)
	}
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return fail(stderr, err)
	}
	if problems := ValidateRows(rows, absRoot); len(problems) > 0 {
		for _, line := range problems {
			fmt.Fprintf(stderr, "invalid scenario: %s\n", line)
		}
		return 2
	}
	disp, cleanup, err := dispatcherFor(*hook)
	if err != nil {
		return fail(stderr, err)
	}
	defer cleanup()
	document, err := Runner{Root: absRoot, Disp: disp}.Run(rows, only.values, *runs, *seed)
	if err != nil {
		return fail(stderr, err)
	}
	if err := emit(stdout, *out, document); err != nil {
		return fail(stderr, err)
	}
	if document.Summary.Fail > 0 {
		return 1
	}
	return 0
}

func RunHookLatency(args []string, stdout, stderr io.Writer) int {
	const synopsis = "hook-latency --hook PATH --host LABEL [--root DIR] [--runs N] [--out FILE]"
	fs := newFlagSet("hook-latency")
	hook := fs.String("hook", "", "path to the lg-hook binary")
	root := fs.String("root", ".", "working directory for the hook")
	host := fs.String("host", "", "host label written to the output, e.g. mac or dell")
	runs := fs.Int("runs", DefaultLatencyRun, "invocations per event")
	out := fs.String("out", "", "also write the JSON to this file")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || *hook == "" || *host == "" || *runs < 1 {
		return usage(stderr, synopsis)
	}
	absRoot, err := filepath.Abs(*root)
	if err != nil {
		return fail(stderr, err)
	}
	disp, cleanup, err := dispatcherFor(*hook)
	if err != nil {
		return fail(stderr, err)
	}
	defer cleanup()
	document, code := RunLatency(disp, absRoot, *host, *runs)
	if err := emit(stdout, *out, document); err != nil {
		return fail(stderr, err)
	}
	return code
}

func RunLiveClaude(args []string, stdout, stderr io.Writer) int {
	const synopsis = "qualify-live-claude [--execute] [--ids ID[,ID...]] [--runs N] [--claude-bin NAME] [--scenarios FILE] [--scratch DIR] [--out FILE]"
	fs := newFlagSet("qualify-live-claude")
	execute := fs.Bool("execute", false, "spawn live Claude Code sessions; off by default")
	ids := listFlag{split: true}
	fs.Var(&ids, "ids", "scenario ids, comma separated (repeatable)")
	runs := fs.Int("runs", DefaultLiveRuns, "runs per scenario")
	claudeBin := fs.String("claude-bin", "claude", "claude executable")
	scenarios := fs.String("scenarios", "", "scenario file (default: the embedded set)")
	scratch := fs.String("scratch", DefaultLiveScratch, "scratch folder for the session sandboxes")
	out := fs.String("out", "", "also write the JSON to this file")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usage(stderr, synopsis)
	}
	if !ids.set {
		ids.values = LiveIDs()
	}
	rows, err := LoadScenarios(*scenarios)
	if err != nil {
		return fail(stderr, err)
	}
	document, err := RunLive(rows, LiveOptions{Execute: *execute, IDs: ids.values, Runs: *runs,
		ClaudeBin: *claudeBin, Scratch: *scratch})
	if err != nil {
		return fail(stderr, err)
	}
	if err := emit(stdout, *out, document); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func RunReport(args []string, stdout, stderr io.Writer) int {
	const synopsis = "qualify-report [--results LABEL=PATH]... [--latency PATH]... [--out FILE]"
	fs := newFlagSet("qualify-report")
	var results, latency listFlag
	fs.Var(&results, "results", "LABEL=PATH to a qualify-scenarios output (repeatable)")
	fs.Var(&latency, "latency", "PATH to a hook-latency output (repeatable)")
	out := fs.String("out", "", "also write the Markdown to this file")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return usage(stderr, synopsis)
	}
	var systems []System
	for _, item := range results.values {
		label, file, found := strings.Cut(item, "=")
		if !found {
			fmt.Fprintln(stderr, "expected LABEL=PATH: "+item)
			return 2
		}
		doc, err := LoadDocument(file)
		if err != nil {
			return fail(stderr, err)
		}
		systems = append(systems, System{Label: label, Document: doc})
	}
	var latencies []map[string]any
	for _, file := range latency.values {
		doc, err := LoadDocument(file)
		if err != nil {
			return fail(stderr, err)
		}
		latencies = append(latencies, doc)
	}
	text, verdict := Render(systems, latencies)
	if *out != "" {
		if err := WriteText(*out, text); err != nil {
			return fail(stderr, err)
		}
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return fail(stderr, err)
	}
	if verdict == Fail {
		return 1
	}
	return 0
}
