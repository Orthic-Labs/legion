package gatetools

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

const (
	pyLintRuffVersion = "0.17.6"
	pyLintManifest    = "scripts/lint/python-files.txt"
	pyLintRules       = "F821,F822,F823"
)

var pyLintShebang = regexp.MustCompile(`^#!.*\bpython[0-9.]*\b`)

func pyLintGap(n int) string {
	return fmt.Sprintf("GAP javascript: %d tracked JavaScript files are not linted. ESLint no-undef waits for a pinned ESLint "+
		"in the B02 bootstrap (orthic V5 A01). This is not a pass.", n)
}

func pyLintToolsHome() string {
	if h := os.Getenv("LEGION_TOOLS_HOME"); h != "" {
		return h
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, ".legion", "tools")
}

func pyLintVenvDir() string {
	return filepath.Join(pyLintToolsHome(), "ruff-"+pyLintRuffVersion)
}

func pyLintRuffPath() string {
	v := pyLintVenvDir()
	if runtime.GOOS == "windows" {
		return filepath.Join(v, "Scripts", "ruff.exe")
	}
	return filepath.Join(v, "bin", "ruff")
}

func pyLintGitFiles(root string) ([]string, error) {
	out, err := Git(root, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	return SplitNUL(out), nil
}

func pyLintIsPython(root, rel string) bool {
	if strings.HasSuffix(rel, ".py") {
		return true
	}
	path := filepath.Join(root, filepath.FromSlash(rel))
	st, err := os.Lstat(path)
	if err != nil || st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	line, _ := bufio.NewReaderSize(f, 256).ReadSlice('\n')
	if len(line) > 256 {
		line = line[:256]
	}
	return pyLintShebang.Match(line)
}

func pyLintReadManifest(root string) (lint []string, exclude map[string]string, errs []string) {
	exclude = map[string]string{}
	path := filepath.Join(root, filepath.FromSlash(pyLintManifest))
	if !isFile(path) {
		return nil, exclude, []string{pyLintManifest + ": missing"}
	}
	text, err := ReadText(path)
	if err != nil {
		return nil, exclude, []string{fmt.Sprintf("%s: %v", pyLintManifest, err)}
	}
	for n, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "exclude ") {
			rest := line[len("exclude "):]
			rel, reason, found := strings.Cut(rest, " -- ")
			if !found || strings.TrimSpace(reason) == "" {
				errs = append(errs, fmt.Sprintf("%s:%d: an exclusion needs ` -- <reason>`: %s", pyLintManifest, n+1, line))
				continue
			}
			exclude[strings.TrimSpace(rel)] = strings.TrimSpace(reason)
		} else {
			lint = append(lint, line)
		}
	}
	seen := map[string]bool{}
	all := append([]string{}, lint...)
	all = append(all, sortedKeys(exclude)...)
	for _, rel := range all {
		if seen[rel] {
			errs = append(errs, fmt.Sprintf("%s: listed twice: %s", pyLintManifest, rel))
		}
		seen[rel] = true
	}
	return lint, exclude, errs
}

func pyLintManifestErrors(root string) (lint []string, exclude map[string]string, errs []string, err error) {
	lint, exclude, errs = pyLintReadManifest(root)
	files, err := pyLintGitFiles(root)
	if err != nil {
		return nil, nil, nil, err
	}
	tracked := map[string]bool{}
	python := map[string]bool{}
	for _, rel := range files {
		tracked[rel] = true
		if pyLintIsPython(root, rel) {
			python[rel] = true
		}
	}
	listed := map[string]bool{}
	for _, rel := range lint {
		listed[rel] = true
	}
	for rel := range exclude {
		listed[rel] = true
	}
	for _, rel := range sortedKeys(python) {
		if !listed[rel] {
			errs = append(errs, fmt.Sprintf("not in %s: %s (a tracked Python file; add it, or exclude it with a reason)", pyLintManifest, rel))
		}
	}
	var names []string
	for rel := range listed {
		names = append(names, rel)
	}
	sort.Strings(names)
	for _, rel := range names {
		if !tracked[rel] {
			errs = append(errs, fmt.Sprintf("%s names an untracked file: %s", pyLintManifest, rel))
		}
	}
	for _, rel := range names {
		if tracked[rel] && !python[rel] {
			errs = append(errs, fmt.Sprintf("%s names a file that is not Python (no .py name, no python shebang): %s", pyLintManifest, rel))
		}
	}
	return lint, exclude, errs, nil
}

func pyLintRuffVersionOf(ruff string) string {
	out, err := exec.Command(ruff, "--version").Output()
	if err != nil {
		if _, isExit := err.(*exec.ExitError); isExit {
			return ""
		}
		return fmt.Sprintf("an error when run (%v)", err)
	}
	return strings.TrimSpace(string(out))
}

func pyLintCheck(root string, out, errOut io.Writer) int {
	lint, exclude, errs, err := pyLintManifestErrors(root)
	if err != nil {
		fmt.Fprintf(errOut, "python-lint: %v\n", err)
		return 1
	}
	for _, e := range errs {
		fmt.Fprintf(errOut, "python-lint: %s\n", e)
	}
	ruff := pyLintRuffPath()
	if !isFile(ruff) {
		fmt.Fprintf(errOut, "python-lint: the pinned ruff %s is not installed at %s. Run: legion-dev python-lint install\n", pyLintRuffVersion, ruff)
		return 1
	}
	got := pyLintRuffVersionOf(ruff)
	if got != "ruff "+pyLintRuffVersion {
		shown := got
		if shown == "" {
			shown = "nothing"
		}
		fmt.Fprintf(errOut, "python-lint: %s reports %s, not ruff %s. Reinstall it.\n", ruff, shown, pyLintRuffVersion)
		return 1
	}
	failed := len(errs) > 0
	if len(lint) > 0 {
		args := []string{"check", "--isolated", "--no-cache", "--select", pyLintRules, "--output-format", "concise", "--"}
		args = append(args, lint...)
		cmd := exec.Command(ruff, args...)
		cmd.Dir = root
		cmd.Stdout = out
		cmd.Stderr = errOut
		if err := cmd.Run(); err != nil {
			failed = true
		}
	}
	files, _ := pyLintGitFiles(root)
	js := 0
	for _, rel := range files {
		if strings.HasSuffix(rel, ".js") || strings.HasSuffix(rel, ".mjs") || strings.HasSuffix(rel, ".cjs") {
			js++
		}
	}
	state := "complete"
	if len(errs) > 0 {
		state = "FAILED"
	}
	fmt.Fprintf(out, "python-lint: %d files linted with ruff %s (%s and parse errors); %d excluded with a reason; manifest %s\n",
		len(lint), pyLintRuffVersion, pyLintRules, len(exclude), state)
	for _, rel := range sortedKeys(exclude) {
		fmt.Fprintf(out, "python-lint: excluded %s: %s\n", rel, exclude[rel])
	}
	fmt.Fprintf(out, "python-lint: %s\n", pyLintGap(js))
	if failed {
		fmt.Fprintln(errOut, "python-lint: FAILED")
		return 1
	}
	fmt.Fprintln(out, "python-lint: python pass")
	return 0
}

func pyLintInstall(out, errOut io.Writer) int {
	venv := pyLintVenvDir()
	ruff := pyLintRuffPath()
	if isFile(ruff) && pyLintRuffVersionOf(ruff) == "ruff "+pyLintRuffVersion {
		fmt.Fprintf(out, "python-lint: ruff %s already installed at %s\n", pyLintRuffVersion, ruff)
		return 0
	}
	interpreter := ""
	for _, name := range []string{"python3", "python", "py"} {
		if p, err := exec.LookPath(name); err == nil {
			interpreter = p
			break
		}
	}
	if interpreter == "" {
		fmt.Fprintln(errOut, "python-lint: install needs a Python interpreter to create the pinned ruff environment")
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(venv), 0o755); err != nil {
		fmt.Fprintf(errOut, "python-lint: %v\n", err)
		return 1
	}
	run := func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Stdout = out
		cmd.Stderr = errOut
		return cmd.Run()
	}
	if err := run(interpreter, "-m", "venv", "--clear", venv); err != nil {
		fmt.Fprintf(errOut, "python-lint: %v\n", err)
		return 1
	}
	py := filepath.Join(venv, "bin", "python")
	if runtime.GOOS == "windows" {
		py = filepath.Join(venv, "Scripts", "python.exe")
	}
	requirements := filepath.Join(FindRepoRoot("."), "scripts", "lint", "ruff.requirements.txt")
	if err := run(py, "-m", "pip", "install", "--quiet", "--disable-pip-version-check", "--require-hashes",
		"--only-binary", ":all:", "--no-deps", "-r", requirements); err != nil {
		fmt.Fprintf(errOut, "python-lint: %v\n", err)
		return 1
	}
	got := pyLintRuffVersionOf(ruff)
	if got != "ruff "+pyLintRuffVersion {
		shown := got
		if shown == "" {
			shown = "nothing"
		}
		fmt.Fprintf(errOut, "python-lint: installed ruff reports %s, not ruff %s\n", shown, pyLintRuffVersion)
		return 1
	}
	data, err := os.ReadFile(ruff)
	if err != nil {
		fmt.Fprintf(errOut, "python-lint: %v\n", err)
		return 1
	}
	fmt.Fprintf(out, "python-lint: installed ruff %s at %s (wheel hash checked by pip; binary sha256 %s)\n", pyLintRuffVersion, ruff, SHA256Hex(data))
	return 0
}

// PythonLint is `legion-dev python-lint <check|install> [--root DIR]`, the port of
// scripts/lint/python_lint.py. It still runs the pinned ruff binary.
func PythonLint(repo string, args []string, out, errOut io.Writer) int {
	if len(args) >= 1 && args[0] == "install" {
		return pyLintInstall(out, errOut)
	}
	if len(args) >= 1 && args[0] == "check" {
		root := repo
		if len(args) >= 3 && args[1] == "--root" {
			abs, err := filepath.Abs(args[2])
			if err != nil {
				abs = args[2]
			}
			root = abs
		}
		return pyLintCheck(root, out, errOut)
	}
	fmt.Fprintln(errOut, "usage: legion-dev python-lint <check|install> [--root DIR]")
	return 2
}
