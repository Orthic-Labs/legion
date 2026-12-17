package frozentests

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const usageText = `usage: legion-dev frozen-tests record --task ID --out MANIFEST [--owner NAME] [--may-change PATH]... [--watch DIR]... PATH...
       legion-dev frozen-tests check --manifest MANIFEST [--disputed PATH]...
exit: 0 PASS, 1 FAIL, 2 usage or error, 3 NEEDS_RULING
note: ` + Notice

// Run is `legion-dev frozen-tests`. repo is the repository root; every PATH is
// relative to it. record writes the manifest before a wave and refuses to
// overwrite one; check compares after the wave and exits 0 (PASS), 1 (FAIL) or
// 3 (NEEDS_RULING). Keep the manifest outside the frozen paths.
func Run(repo string, args []string, out, errOut io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errOut, usageText)
		return 2
	}
	switch args[0] {
	case "record":
		return runRecord(repo, args[1:], out, errOut)
	case "check":
		return runCheck(repo, args[1:], out, errOut)
	}
	fmt.Fprintln(errOut, usageText)
	return 2
}

func runRecord(repo string, args []string, out, errOut io.Writer) int {
	var task, owner, dest string
	var mayChange, watch, paths []string
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if !strings.HasPrefix(flag, "--") {
			paths = append(paths, flag)
			continue
		}
		if i+1 >= len(args) {
			fmt.Fprintf(errOut, "frozen-tests: %s needs a value\n", flag)
			return 2
		}
		i++
		switch flag {
		case "--task":
			task = args[i]
		case "--owner":
			owner = args[i]
		case "--out":
			dest = args[i]
		case "--may-change":
			mayChange = append(mayChange, args[i])
		case "--watch":
			watch = append(watch, args[i])
		default:
			fmt.Fprintf(errOut, "frozen-tests: unknown flag %s\n", flag)
			return 2
		}
	}
	if dest == "" {
		fmt.Fprintln(errOut, "frozen-tests: --out MANIFEST is required")
		return 2
	}
	m, err := Record(repo, task, owner, paths, mayChange, watch)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-tests: %v\n", err)
		return 2
	}
	abs, err := filepath.Abs(dest)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-tests: %v\n", err)
		return 2
	}
	if rel, err := filepath.Rel(repo, abs); err == nil {
		slash := filepath.ToSlash(rel)
		if slash != ".." && !strings.HasPrefix(slash, "../") && (covers(m.Watch, slash) || hasEntry(m, slash)) {
			fmt.Fprintf(errOut, "frozen-tests: the manifest %s must not sit inside the frozen paths\n", slash)
			return 2
		}
	}
	if err := Save(abs, m); err != nil {
		fmt.Fprintf(errOut, "frozen-tests: %v\n", err)
		return 2
	}
	fmt.Fprintf(out, "frozen-tests: task %s: recorded %d file(s) in %s\n", m.Task, len(m.Entries), abs)
	fmt.Fprintf(out, "note: %s\n", Notice)
	return 0
}

func hasEntry(m Manifest, rel string) bool {
	for _, e := range m.Entries {
		if e.Path == rel {
			return true
		}
	}
	return false
}

func runCheck(repo string, args []string, out, errOut io.Writer) int {
	var manifest string
	var disputed []string
	for i := 0; i < len(args); i++ {
		flag := args[i]
		if !strings.HasPrefix(flag, "--") {
			fmt.Fprintf(errOut, "frozen-tests: unexpected argument %s\n", flag)
			return 2
		}
		if i+1 >= len(args) {
			fmt.Fprintf(errOut, "frozen-tests: %s needs a value\n", flag)
			return 2
		}
		i++
		switch flag {
		case "--manifest":
			manifest = args[i]
		case "--disputed":
			disputed = append(disputed, args[i])
		default:
			fmt.Fprintf(errOut, "frozen-tests: unknown flag %s\n", flag)
			return 2
		}
	}
	if manifest == "" {
		fmt.Fprintln(errOut, "frozen-tests: --manifest MANIFEST is required")
		return 2
	}
	m, err := Load(manifest)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-tests: %v\n", err)
		return 2
	}
	rep, err := Check(repo, m, disputed)
	if err != nil {
		fmt.Fprintf(errOut, "frozen-tests: %v\n", err)
		return 2
	}
	rep.Write(out)
	return rep.ExitCode()
}
