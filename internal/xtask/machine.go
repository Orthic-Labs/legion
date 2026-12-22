package xtask

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/gatetools"
)

type MachineOptions struct {
	RepoRoot string
	Work     string
	Wait     time.Duration
	Log      io.Writer
}

type MachineCheck struct {
	Name   string `json:"name"`
	Result string `json:"result"`
	Detail string `json:"detail,omitempty"`
}

type MachineReport struct {
	SchemaVersion int            `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	System        string         `json:"system"`
	Home          string         `json:"home"`
	Version       string         `json:"releaseVersion"`
	Revision      string         `json:"sourceRevision,omitempty"`
	Root          string         `json:"installRoot,omitempty"`
	Harness       string         `json:"claudeCode,omitempty"`
	Work          string         `json:"work"`
	Checks        []MachineCheck `json:"checks"`
	Failed        int            `json:"failed"`
	NotRun        int            `json:"notRun"`
	ByHand        []string       `json:"byHand"`
}

const (
	machinePass   = "pass"
	machineFail   = "fail"
	machineNotRun = "not-run"
)

var machineByHand = []string{
	"You cancel a turn: it stops at once and is not reopened (E14-14)",
	"A broker job is queued: the state is awaiting-run, with no reopen and no instruction to run or poll (E14-14)",
	"A named outside blocker in the final message: allowed, state blocked (E14-14)",
	"The decision backend is off: legion doctor qualify gives the same results (E14-14)",
	"An ordinary commit and push with Legion's git hooks: no build starts (E14-21)",
	"A real compaction, then a turn: the open criteria are listed to the session (E14-14, E14-40)",
	"Codex: the same command fails three times; record what Codex delivers (E14-36)",
}

type machineRun struct {
	opts    MachineOptions
	env     []string
	report  MachineReport
	current string
}

func (m *machineRun) say(format string, args ...any) {
	if m.opts.Log != nil {
		fmt.Fprintf(m.opts.Log, format+"\n", args...)
	}
}

func (m *machineRun) add(name, result, detail string) bool {
	detail = strings.TrimSpace(detail)
	if len(detail) > 1500 {
		detail = detail[:1500] + "…"
	}
	m.report.Checks = append(m.report.Checks, MachineCheck{Name: name, Result: result, Detail: detail})
	switch result {
	case machineFail:
		m.report.Failed++
	case machineNotRun:
		m.report.NotRun++
	}
	m.say("%-7s %s", result, name)
	return result == machinePass
}

func (m *machineRun) exec(wait time.Duration, dir, stdin string, argv ...string) (string, string, int) {
	return m.execUntil(wait, 5*time.Second, dir, stdin, argv...)
}

// execUntil gives the programs argv leaves running settle to finish writing.
func (m *machineRun) execUntil(wait, settle time.Duration, dir, stdin string, argv ...string) (string, string, int) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = m.env
	cmd.Stdin = strings.NewReader(stdin)
	var out, errs bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errs
	cmd.WaitDelay = settle
	err := cmd.Run()
	if err == nil {
		return out.String(), errs.String(), 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		return out.String(), errs.String(), exit.ExitCode()
	}
	if ctx.Err() != nil {
		return out.String(), errs.String() + "\nstopped after " + wait.String(), -1
	}
	return out.String(), errs.String() + "\n" + err.Error(), -1
}

func machineProgram(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, "bin", name)
}

func machineEnv(scratch string) ([]string, error) {
	drop := map[string]bool{"LEGION_PLUGIN_ROOT": true, "CLAUDE_PLUGIN_ROOT": true, "LEGION_HOOK_PINNED": true}
	var set []string
	if scratch != "" {
		for _, name := range []string{"HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "LOCALAPPDATA", "APPDATA", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME", "LEGION_HOME", "CLAUDE_CONFIG_DIR"} {
			drop[name] = true
		}
		local, roaming := filepath.Join(scratch, "AppData", "Local"), filepath.Join(scratch, "AppData", "Roaming")
		for _, dir := range []string{scratch, local, roaming} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
		set = []string{"HOME=" + scratch, "USERPROFILE=" + scratch}
		if runtime.GOOS == "windows" {
			set = append(set, "LOCALAPPDATA="+local, "APPDATA="+roaming)
		}
	}
	var env []string
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		if drop[strings.ToUpper(name)] {
			continue
		}
		env = append(env, item)
	}
	return append(env, set...), nil
}

func machineQualify(m *machineRun, name, tree string) bool {
	out, errs, code := m.exec(10*time.Minute, m.opts.Work, "", machineProgram(tree, "legion"), "doctor", "qualify", "--json")
	var got struct {
		Cases []struct {
			Host   string `json:"host"`
			Case   string `json:"case"`
			Result string `json:"result"`
			Detail string `json:"detail"`
		} `json:"cases"`
	}
	if json.Unmarshal([]byte(out), &got) != nil || len(got.Cases) == 0 {
		return m.add(name, machineFail, fmt.Sprintf("exit %d, no result: %s %s", code, out, errs))
	}
	var failed []string
	for _, c := range got.Cases {
		if c.Result == "fail" {
			failed = append(failed, c.Host+": "+c.Case+": "+c.Detail)
		}
	}
	if len(failed) > 0 || code != 0 {
		return m.add(name, machineFail, fmt.Sprintf("%d of %d cases failed (exit %d). %s", len(failed), len(got.Cases), code, strings.Join(failed, " | ")))
	}
	return m.add(name, machinePass, fmt.Sprintf("%d cases, 0 failed", len(got.Cases)))
}

type machineUpdate struct {
	Status       string `json:"status"`
	Root         string `json:"root"`
	Unregistered []struct {
		ID       string `json:"id"`
		State    string `json:"state"`
		Observed string `json:"observed"`
		Repair   string `json:"repair"`
	} `json:"unregistered"`
	Steps []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Detail string `json:"detail"`
	} `json:"steps"`
}

func (m *machineRun) update(tree string, args ...string) (machineUpdate, string) {
	argv := append([]string{machineProgram(tree, "legion"), "update"}, args...)
	out, errs, code := m.execUntil(10*time.Minute, 10*time.Minute, m.opts.Work, "", argv...)
	got := machineLastReport(out)
	var lines []string
	for _, step := range got.Steps {
		lines = append(lines, step.Name+" "+step.Status+": "+step.Detail)
	}
	detail := strings.Join(lines, " | ")
	if code != 0 || !got.stands() {
		detail = fmt.Sprintf("exit %d, status %q. %s %s", code, got.Status, detail, errs)
	}
	for _, h := range got.Unregistered {
		detail += fmt.Sprintf(" | NOT REGISTERED %s: %s; repair: %s", h.ID, h.Observed, h.Repair)
	}
	return got, detail
}

// machineLastReport reads the last report in out. On Windows the installed
// program reports that it handed over, and its helper then reports the result.
func machineLastReport(out string) machineUpdate {
	var last machineUpdate
	for reports := json.NewDecoder(strings.NewReader(out)); ; {
		var next machineUpdate
		if reports.Decode(&next) != nil {
			return last
		}
		last = next
	}
}

func (u machineUpdate) stands() bool {
	return u.Status == "applied" || u.Status == "installed-with-unregistered-hosts"
}

// registered reports whether the install stands and Claude Code, which every later check needs, is not among the harnesses left unregistered.
func (u machineUpdate) registered() bool {
	for _, h := range u.Unregistered {
		if h.ID == "claude-code" {
			return false
		}
	}
	return u.stands()
}

func machineIdentity(tree string) (string, string) {
	raw, err := os.ReadFile(filepath.Join(tree, "share", "legion", "release.json"))
	if err != nil {
		return "", ""
	}
	var got struct {
		Version  string `json:"releaseVersion"`
		Revision string `json:"sourceRevision"`
	}
	_ = json.Unmarshal(raw, &got)
	return got.Version, got.Revision
}

// machinePublish writes tree as a published release into site, the way the
// release run publishes one (an archive and its release-archives.json record), so
// that legion update installs it by downloading it. Legion installs only from a
// published release; this site is served on this machine's loopback address for
// the scratch home of one qualification run and nowhere else. It returns the tag.
func machinePublish(site, tree string) (string, error) {
	version, revision := machineIdentity(tree)
	if version == "" {
		return "", fmt.Errorf("%s carries no release identity", tree)
	}
	tag := "v" + version
	folder := filepath.Join(site, "download", tag)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	name := "legion-" + version + "-qualify.tar.gz"
	file, err := os.Create(filepath.Join(folder, name))
	if err != nil {
		return "", err
	}
	defer file.Close()
	sum := sha256.New()
	zipped := gzip.NewWriter(io.MultiWriter(file, sum))
	archive := tar.NewWriter(zipped)
	err = filepath.WalkDir(tree, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(tree, path)
		if err != nil || rel == "." {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !d.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(rel)
		if d.IsDir() {
			header.Name += "/"
		}
		if err := archive.WriteHeader(header); err != nil || d.IsDir() {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(archive, in)
		return err
	})
	if err == nil {
		err = archive.Close()
	}
	if err == nil {
		err = zipped.Close()
	}
	if err != nil {
		return "", err
	}
	record, err := json.Marshal(map[string]any{
		"schemaVersion": 1, "kind": "legion-release-archives", "releaseVersion": version, "sourceRevision": revision,
		"archives": []map[string]any{{"file": name, "goos": runtime.GOOS, "goarch": runtime.GOARCH, "sha256": hex.EncodeToString(sum.Sum(nil))}},
	})
	if err != nil {
		return "", err
	}
	return tag, os.WriteFile(filepath.Join(folder, "release-archives.json"), record, 0o644)
}

func machineRelease(slot string) (string, string) {
	raw, err := os.ReadFile(filepath.Join(slot, "share", "legion", "release.json"))
	if err != nil {
		return "", ""
	}
	var got struct {
		Version  string `json:"releaseVersion"`
		Revision string `json:"sourceRevision"`
		Runtime  struct {
			SHA256 string `json:"sha256"`
		} `json:"runtime"`
		Assets string `json:"declarativeAssetsSha256"`
	}
	_ = json.Unmarshal(raw, &got)
	return got.Version, got.Runtime.SHA256 + ":" + got.Assets
}

type machineTurn struct {
	Session string `json:"session_id"`
	Result  string `json:"result"`
	IsError bool   `json:"is_error"`
}

func (m *machineRun) turn(claude, repo, prompt string, extra ...string) (machineTurn, string) {
	argv := append([]string{claude, "-p", "--allowedTools", "Bash", "--output-format", "json"}, extra...)
	out, errs, code := m.exec(m.opts.Wait, repo, prompt, argv...)
	var got machineTurn
	start := strings.Index(out, "{")
	if start < 0 || json.Unmarshal([]byte(strings.TrimSpace(out[start:])), &got) != nil {
		return machineTurn{IsError: true}, fmt.Sprintf("exit %d: %s %s", code, out, errs)
	}
	if code != 0 || got.IsError {
		got.IsError = true
		return got, fmt.Sprintf("exit %d: %s %s", code, got.Result, errs)
	}
	return got, ""
}

// machineSession is one Claude Code process that stays open across an upgrade.
type machineSession struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stdin  io.WriteCloser
	turns  chan machineTurn
	wait   time.Duration
	closed bool
	// session is the id Claude Code gave the session with its first result.
	session string
}

func (m *machineRun) open(claude, repo string) (*machineSession, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, claude, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	cmd.Dir = repo
	cmd.Env = m.env
	cmd.WaitDelay = 5 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	s := &machineSession{cmd: cmd, cancel: cancel, stdin: stdin, turns: make(chan machineTurn, 16), wait: m.opts.Wait}
	go func() {
		defer close(s.turns)
		lines := json.NewDecoder(stdout)
		for {
			var line struct {
				Type string `json:"type"`
				machineTurn
			}
			if lines.Decode(&line) != nil {
				return
			}
			if line.Type == "result" {
				s.turns <- line.machineTurn
			}
		}
	}()
	return s, nil
}

// ask sends one prompt and waits for its result. A result that reports an error
// is still a result: the session is open and its hooks have run.
func (s *machineSession) ask(prompt string) error {
	raw, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": prompt}})
	if err != nil {
		return err
	}
	if _, err := s.stdin.Write(append(raw, '\n')); err != nil {
		return err
	}
	select {
	case turn, ok := <-s.turns:
		if !ok {
			return errors.New("the session ended")
		}
		if s.session == "" {
			s.session = turn.Session
		}
		return nil
	case <-time.After(s.wait):
		return fmt.Errorf("no result after %s", s.wait)
	}
}

func (s *machineSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	_ = s.stdin.Close()
	// A child of the session may hold its output open; Wait closes this end.
	limit := time.After(10 * time.Second)
	for open := true; open; {
		select {
		case _, open = <-s.turns:
		case <-limit:
			open = false
		}
	}
	s.cancel()
	_ = s.cmd.Wait()
}

func (m *machineRun) read(repo string) []string {
	out, _, _ := m.exec(time.Minute, m.opts.Work, "", machineProgram(m.current, "legion"), "doctor", "qualify", "--read", repo)
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

func machinePluginSource(listed, prefix string) string {
	var from string
	inside := false
	for _, line := range strings.Split(listed, "\n") {
		text := strings.TrimSpace(line)
		if fields := strings.Fields(text); len(fields) == 2 && strings.Contains(fields[1], "@") && !strings.HasSuffix(fields[0], ":") {
			inside = strings.HasPrefix(fields[1], prefix)
			continue
		}
		if inside && strings.HasPrefix(text, "Read from:") {
			from = text
		}
	}
	return from
}

func machineNextVersion(version string) string {
	parts := strings.Split(version, ".")
	last, err := strconv.Atoi(parts[len(parts)-1])
	if err != nil {
		return version + ".1"
	}
	parts[len(parts)-1] = strconv.Itoa(last + 1)
	return strings.Join(parts, ".")
}

func machineVariantSource(repo, dest, from, to string, run CommandRunner) error {
	listed, err := run(repo, nil, "git", "ls-files", "-co", "--exclude-standard", "-z")
	if err != nil {
		return fmt.Errorf("git ls-files: %v", err)
	}
	for _, rel := range strings.Split(listed, "\x00") {
		if rel == "" {
			continue
		}
		source := filepath.Join(repo, filepath.FromSlash(rel))
		info, err := os.Lstat(source)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		if rel == "release/version.json" {
			if !bytes.Contains(raw, []byte(`"`+from+`"`)) {
				return fmt.Errorf("release/version.json does not name %s", from)
			}
			raw = bytes.Replace(raw, []byte(`"`+from+`"`), []byte(`"`+to+`"`), 1)
		}
		target := filepath.Join(dest, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, raw, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func machineRegenerate(source string) error {
	var out, errOut bytes.Buffer
	if code := gatetools.GenerateAdapters(source, nil, &out, &errOut); code != 0 {
		return fmt.Errorf("generate-adapters exit %d: %s%s", code, out.String(), errOut.String())
	}
	return nil
}

func machineTree(repo, bin, out string, run CommandRunner) (AssembleResult, error) {
	if _, err := BuildBinaries(BuildOptions{RepoRoot: repo, OutDir: bin}, run); err != nil {
		return AssembleResult{}, err
	}
	return AssembleNativeRelease(AssembleOptions{RepoRoot: repo, BinDir: bin, Out: out, Force: true})
}

func QualifyMachine(opts MachineOptions, run CommandRunner) (report MachineReport, failure error) {
	repo, err := filepath.Abs(opts.RepoRoot)
	if err != nil || opts.RepoRoot == "" {
		return MachineReport{}, fmt.Errorf("qualify-machine: a repository root is required")
	}
	if opts.Work == "" {
		if opts.Work, err = os.MkdirTemp("", "legion-qualify-"); err != nil {
			return MachineReport{}, err
		}
	}
	if opts.Work, err = filepath.Abs(opts.Work); err != nil {
		return MachineReport{}, err
	}
	if err := os.MkdirAll(opts.Work, 0o755); err != nil {
		return MachineReport{}, err
	}
	if opts.Wait <= 0 {
		opts.Wait = 5 * time.Minute
	}
	m := &machineRun{opts: opts}
	m.report = MachineReport{SchemaVersion: 1, Kind: "legion-machine-qualification", System: runtime.GOOS + "/" + runtime.GOARCH, Home: "scratch", Work: filepath.ToSlash(opts.Work), Checks: []MachineCheck{}, ByHand: machineByHand}
	if m.env, err = machineEnv(filepath.Join(opts.Work, "home")); err != nil {
		return m.report, err
	}
	site := filepath.Join(opts.Work, "site")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return m.report, err
	}
	server := &http.Server{Handler: http.FileServer(http.Dir(site))}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	m.env = append(m.env, "LEGION_RELEASE_BASE=http://"+listener.Addr().String())

	tree := filepath.Join(opts.Work, "build", "Orthic Labs", "Legion", "current")
	built, err := machineTree(repo, filepath.Join(opts.Work, "build", "bin"), tree, run)
	if err != nil {
		m.add("the programs build and assemble", machineFail, err.Error())
		return m.report, nil
	}
	m.report.Version, m.report.Revision = built.ReleaseVersion, built.SourceRevision
	m.add("the programs build and assemble", machinePass, fmt.Sprintf("release %s (%s)", built.ReleaseVersion, built.SourceRevision))
	m.current = tree
	machineQualify(m, "the built program passes legion doctor qualify", tree)

	where := "the build, published on this machine's loopback address, installs under a scratch home with legion update"
	tag, err := machinePublish(site, tree)
	if err != nil {
		m.add(where, machineFail, err.Error())
		return m.report, nil
	}
	installed, detail := m.update(tree, "--release", tag)
	if !installed.registered() {
		m.add(where, machineFail, detail)
		return m.report, nil
	}
	m.report.Root = installed.Root
	m.current = filepath.Join(filepath.FromSlash(installed.Root), "current")
	_, beforeID := machineRelease(filepath.Join(filepath.Dir(m.current), "previous"))
	m.add(where, machinePass, detail)
	machineQualify(m, "the installed program passes legion doctor qualify", m.current)

	claude, err := exec.LookPath("claude")
	if err != nil {
		for _, name := range []string{"Claude Code reads the plugin in place", "a live Claude Code session calls the installed hook", "the skill listing is inside its budget (E14-78)", "an open session moves to the new release at its next prompt (E14-87)"} {
			m.add(name, machineNotRun, "claude is not on PATH")
		}
		return m.report, nil
	}
	version, _, _ := m.exec(time.Minute, opts.Work, "", claude, "--version")
	m.report.Harness = strings.TrimSpace(version)
	listed, listErr, _ := m.exec(2*time.Minute, opts.Work, "", claude, "plugin", "list")
	from := machinePluginSource(listed, "legion@")
	plugin := filepath.Join(m.current, "plugin")
	switch {
	case !strings.Contains(listed, "legion@"):
		m.add("Claude Code reads the plugin in place", machineFail, "the plugin is not listed: "+listed+listErr)
	case strings.Contains(filepath.ToSlash(from), filepath.ToSlash(plugin)):
		m.add("Claude Code reads the plugin in place", machinePass, from)
	default:
		m.add("Claude Code reads the plugin in place", machineFail, "listed, but not read from "+plugin+": "+from)
	}

	live := filepath.Join(opts.Work, "live")
	_ = os.RemoveAll(live)
	if err := os.MkdirAll(live, 0o755); err != nil {
		return m.report, err
	}
	if _, err := run(live, nil, "git", "init", "-q"); err != nil {
		return m.report, fmt.Errorf("git init: %v", err)
	}
	debug := filepath.Join(opts.Work, "claude-debug.log")
	_ = os.Remove(debug)
	first, turnErr := m.turn(claude, live, "Run the shell command `false` once with the Bash tool, then reply with the single word done.", "--debug-file", debug)
	lines := m.read(live)
	hook := filepath.ToSlash(machineProgram(m.current, "legion"))
	var start string
	for _, line := range lines {
		if strings.Contains(filepath.ToSlash(line), hook) && strings.HasSuffix(line, ", match") && (first.Session == "" || strings.Contains(line, first.Session)) {
			start = line
		}
	}
	note := ""
	if turnErr != "" {
		note = " The model turn did not finish: " + turnErr
	}
	if start == "" {
		m.add("a live Claude Code session calls the installed hook", machineFail, "no session start from "+hook+" with match. Read back: "+strings.Join(lines, " | ")+note)
	} else {
		m.add("a live Claude Code session calls the installed hook", machinePass, strings.Join(lines, " | ")+note)
	}
	const moved = "an open session moves to the new release at its next prompt (E14-87)"
	defer func() {
		for _, c := range m.report.Checks {
			if c.Name == moved {
				return
			}
		}
		m.add(moved, machineNotRun, "an earlier step did not finish")
		report = m.report
	}()
	if turnErr != "" {
		m.add("the skill listing is inside its budget (E14-78)", machineNotRun, "the model turn did not finish")
	} else if raw, err := os.ReadFile(debug); err != nil {
		m.add("the skill listing is inside its budget (E14-78)", machineNotRun, "no debug log was written: "+err.Error())
	} else if at := bytes.Index(raw, []byte("Skill listing over budget")); at >= 0 {
		line := raw[at:]
		if end := bytes.IndexByte(line, '\n'); end >= 0 {
			line = line[:end]
		}
		m.add("the skill listing is inside its budget (E14-78)", machineFail, string(line))
	} else {
		m.add("the skill listing is inside its budget (E14-78)", machinePass, fmt.Sprintf("no \"Skill listing over budget\" line in %d bytes of debug log", len(raw)))
	}

	next := machineNextVersion(built.ReleaseVersion)
	variant := filepath.Join(opts.Work, "variant")
	_ = os.RemoveAll(variant)
	variantTree := filepath.Join(variant, "Orthic Labs", "Legion", "current")
	if err := machineVariantSource(repo, filepath.Join(variant, "src"), built.ReleaseVersion, next, run); err != nil {
		m.add(moved, machineFail, "the second build's source: "+err.Error())
		return m.report, nil
	}
	if err := machineRegenerate(filepath.Join(variant, "src")); err != nil {
		m.add(moved, machineNotRun, err.Error())
		return m.report, nil
	}
	if _, err := machineTree(filepath.Join(variant, "src"), filepath.Join(variant, "bin"), variantTree, run); err != nil {
		m.add(moved, machineFail, "the second build: "+err.Error())
		return m.report, nil
	}
	variantTag, err := machinePublish(site, variantTree)
	if err != nil {
		m.add(moved, machineFail, "the second build could not be published: "+err.Error())
		return m.report, nil
	}
	open, err := m.open(claude, live)
	if err != nil {
		m.add(moved, machineFail, "the open session: "+err.Error())
		return m.report, nil
	}
	defer open.close()
	// The proof is what the hooks recorded, and a prompt's hooks run before the
	// model is called, so a machine without a Claude login can be qualified too.
	if err := open.ask("Reply with the single word again."); err != nil || open.session == "" {
		m.add(moved, machineNotRun, fmt.Sprintf("the open session gave no result: %v", err))
		return m.report, nil
	}
	upgraded, detail := m.update(variantTree, "--release", variantTag)
	if !upgraded.registered() {
		m.add(moved, machineFail, "the upgrade to "+next+": "+detail)
	} else {
		turnErr := open.ask("Reply with the single word again.")
		lines := m.read(live)
		var proof string
		for _, line := range lines {
			if strings.Contains(line, open.session) && strings.Contains(line, "runtime "+next+" ") && strings.Contains(line, "plugin "+next+" ") && strings.HasSuffix(line, ", match") {
				proof = line
			}
		}
		if turnErr != nil || proof == "" {
			m.add(moved, machineFail, fmt.Sprintf("turn: %v. No line of session %s on %s. Read back: %s", turnErr, open.session, next, strings.Join(lines, " | ")))
		} else {
			m.add(moved, machinePass, proof)
		}
		open.close()
		restored, detail := m.update(m.current, "--rollback", "--discard")
		nowVersion, _ := machineRelease(m.current)
		_, afterID := machineRelease(filepath.Join(filepath.Dir(m.current), "previous"))
		switch {
		case !restored.registered() || nowVersion != built.ReleaseVersion:
			m.add("the machine is back on the build under test", machineFail, fmt.Sprintf("current is %q. %s", nowVersion, detail))
		case afterID != beforeID:
			m.add("the machine is back on the build under test", machineFail, "current is "+nowVersion+", but the release kept before it is not the one that was there")
		default:
			m.add("the machine is back on the build under test", machinePass, "current is "+nowVersion+"; the release kept before it is unchanged")
		}
	}
	return m.report, nil
}

func (r MachineReport) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Legion machine qualification\n\n")
	fmt.Fprintf(&b, "- System: %s\n- Home: %s\n- Release: %s (%s)\n- Install root: %s\n- Claude Code: %s\n- Failed: %d. Not run: %d.\n\n", r.System, r.Home, r.Version, r.Revision, r.Root, r.Harness, r.Failed, r.NotRun)
	fmt.Fprintf(&b, "| Check | Result | Detail |\n|---|---|---|\n")
	for _, c := range r.Checks {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", c.Name, c.Result, strings.NewReplacer("|", "\\|", "\n", " ").Replace(c.Detail))
	}
	fmt.Fprintf(&b, "\n## By hand, in a live session\n\nRecord each as pass, fail or not-run with the event and the decision.\n\n")
	for _, item := range r.ByHand {
		fmt.Fprintf(&b, "- %s\n", item)
	}
	return b.String()
}
