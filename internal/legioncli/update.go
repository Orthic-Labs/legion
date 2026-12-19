package legioncli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/install"
	"github.com/Orthic-Labs/legion/internal/updatecheck"
)

type updateIdentity struct {
	Version  string `json:"releaseVersion"`
	Revision string `json:"sourceRevision"`
}

type updateStep struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

var updateHandsOff = runtime.GOOS == "windows"

var updateExecutable = func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return exe
}

var updateMustHandOff = func(root string) bool {
	return updateHandsOff && updateInsideInstall(updateExecutable(), root)
}

func updateInsideInstall(exe, root string) bool {
	if exe == "" || root == "" {
		return false
	}
	root, exe = updateResolved(root), updateResolved(exe)
	for _, slot := range []string{"current", "previous", "older"} {
		rel, err := filepath.Rel(filepath.Join(root, slot), exe)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return true
		}
	}
	return false
}

func updateResolved(path string) string {
	rest := ""
	for at := filepath.Clean(path); ; {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(at)
		if parent == at {
			return filepath.Clean(path)
		}
		rest = filepath.Join(filepath.Base(at), rest)
		at = parent
	}
}

func updateHelperDir(root string) string { return filepath.Join(root, "helper") }

func updateCleanHelpers(root string) {
	own := updateExecutable()
	entries, err := os.ReadDir(updateHelperDir(root))
	if err != nil {
		return
	}
	for _, e := range entries {
		path := filepath.Join(updateHelperDir(root), e.Name())
		if own != "" && strings.EqualFold(path, own) {
			continue
		}
		_ = os.RemoveAll(path)
	}
	_ = os.Remove(updateHelperDir(root))
}

func updateStageHelper(root string) (string, error) {
	src := updateExecutable()
	if src == "" {
		return "", errors.New("the running program cannot be found")
	}
	info, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(updateHelperDir(root), 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(updateHelperDir(root), "legion-"+strconv.Itoa(os.Getpid())+filepath.Ext(src))
	if err := updateCopyFile(src, dst, info.Mode().Perm()|0o100); err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return dst, nil
}

func updateStartHandOff(program string, args []string) error {
	cmd := exec.Command(program, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Start()
}

type updateRun struct {
	root, current, previous string
	steps                   []updateStep
	noHosts, noPath         bool
	touched                 []string
	unregistered            []updateUnregistered
	gitHooks                []updateGitHook
	unlock                  func()
}

func (u *updateRun) lock(patient bool) bool {
	if u.unlock != nil {
		return true
	}
	for attempt := 0; ; attempt++ {
		if release, held := updatecheck.Lock(u.root, updatecheck.InstallLock); held {
			u.unlock = release
			return true
		}
		if !patient || attempt >= 280 {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (u *updateRun) step(name, status, detail string) {
	detail = strings.TrimSpace(detail)
	if len(detail) > 600 {
		detail = detail[:600] + "…"
	}
	u.steps = append(u.steps, updateStep{Name: name, Status: status, Detail: detail})
}

// updateInstallRoot resolves links in the root, so the paths written to the hosts
// match the ones the host check reads back.
func updateInstallRoot(flagRoot string) (string, error) {
	root, err := updateRootPath(flagRoot)
	if err != nil {
		return "", err
	}
	return updateResolved(root), nil
}

func updateRootPath(flagRoot string) (string, error) {
	if flagRoot != "" {
		return filepath.Abs(flagRoot)
	}
	if home := os.Getenv("LEGION_HOME"); home != "" {
		return filepath.Abs(home)
	}
	var data string
	switch runtime.GOOS {
	case "windows":
		data = os.Getenv("LOCALAPPDATA")
	case "darwin":
		if home, err := os.UserHomeDir(); err == nil {
			data = filepath.Join(home, "Library", "Application Support")
		}
	default:
		data = os.Getenv("XDG_DATA_HOME")
		if data == "" {
			if home, err := os.UserHomeDir(); err == nil {
				data = filepath.Join(home, ".local", "share")
			}
		}
	}
	if data == "" {
		return "", errors.New("cannot find the install root: no home directory; pass --root")
	}
	return filepath.Join(data, "Orthic Labs", "Legion"), nil
}

func updateExe(tree, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(tree, "bin", name)
}

func updateReadIdentity(tree string) (updateIdentity, error) {
	var runtimeID, pluginID updateIdentity
	for path, into := range map[string]*updateIdentity{
		filepath.Join(tree, "share", "legion", "release.json"): &runtimeID,
		filepath.Join(tree, "plugin", "legion-release.json"):   &pluginID,
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			return updateIdentity{}, fmt.Errorf("not a Legion release tree: %s is missing", path)
		}
		if json.Unmarshal(raw, into) != nil || into.Version == "" {
			return updateIdentity{}, fmt.Errorf("%s carries no release version", path)
		}
	}
	if runtimeID != pluginID {
		return updateIdentity{}, fmt.Errorf("the tree is mixed: its programs are %s (%s) and its plugin is %s (%s)", runtimeID.Version, runtimeID.Revision, pluginID.Version, pluginID.Revision)
	}
	programs := []string{"legion"}
	if updateLegacyTree(tree) {
		programs = append(programs, "lg-hook", "lg-install")
	}
	for _, name := range programs {
		if info, err := os.Stat(updateExe(tree, name)); err != nil || !info.Mode().IsRegular() {
			return updateIdentity{}, fmt.Errorf("not a Legion release tree: %s is missing", updateExe(tree, name))
		}
	}
	return runtimeID, nil
}

// updateLegacyTree reports whether tree is a release of 1.0.9 or earlier, which
// shipped a program for each tool (lg-hook, lg-install, ...) beside legion.
// From 1.0.10 there is one program, and every tool is a legion subcommand. The
// release identity decides: an lg-hook left in a newer tree does not make it an
// earlier one, and a tree whose identity cannot be read is told apart by the file.
func updateLegacyTree(tree string) bool {
	return install.ProgramsOfEarlierLayout(tree, "lg-hook")
}

// updateHookProgram is the command that answers for the hook of tree: the hook
// subcommand of legion, or, in a release that predates it, the lg-hook program.
func updateHookProgram(tree string) (string, []string) {
	if updateLegacyTree(tree) {
		return updateExe(tree, "lg-hook"), nil
	}
	return updateExe(tree, "legion"), []string{"hook"}
}

// updateStaleBin removes the lg-* files a release tree of this layout still holds
// in bin, and returns their names. A tree that has one program has none: a file
// there came from an overlay or an older tree, and it names a program that is
// gone. A release of the earlier layout is left as it is.
func updateStaleBin(tree string) []string {
	if updateLegacyTree(tree) {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(tree, "bin"))
	if err != nil {
		return nil
	}
	var removed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "lg-") {
			continue
		}
		if os.Remove(filepath.Join(tree, "bin", e.Name())) == nil {
			removed = append(removed, e.Name())
		}
	}
	return removed
}

func updateHookStarts(tree string) error {
	program, lead := updateHookProgram(tree)
	cmd := exec.Command(program, append(lead, "identity")...)
	cmd.Env = append(os.Environ(), "LEGION_PLUGIN_ROOT="+filepath.Join(tree, "plugin"))
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("the hook program of this release does not start on this machine (%v); is the archive for another system?", err)
	}
	var got struct {
		Match string `json:"match"`
	}
	if json.Unmarshal(out, &got) != nil || got.Match != "match" {
		return fmt.Errorf("the hook program and the plugin of this release do not agree: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func updateCopyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case !info.Mode().IsRegular():
			return fmt.Errorf("the release tree holds %s, which is not a regular file", rel)
		}
		return updateCopyFile(path, target, info.Mode().Perm())
	})
}

func updateCopyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (u *updateRun) run(tree, name string, args ...string) (string, error) {
	cmd := exec.Command(updateExe(tree, name), args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (u *updateRun) activate(hostOp string) error {
	if err := updateHookStarts(u.current); err != nil {
		u.step("hook program", "failed", err.Error())
		return err
	}
	hook, lead := updateHookProgram(u.current)
	u.step("hook program", "ok", strings.Join(append([]string{hook}, lead...), " "))
	if left := updateStaleBin(u.current); len(left) > 0 {
		u.step("earlier programs", "ok", "removed from bin: "+strings.Join(left, ", "))
	}
	// The path step is the release's own: the earlier layout writes one launcher
	// per program, this one a launcher for legion and removes the others.
	pathProgram, pathArgs := "legion", []string{"install", "path"}
	if updateLegacyTree(u.current) {
		pathProgram, pathArgs = "lg-install", []string{"path"}
	}
	if u.noPath {
		u.step("commands on PATH", "skipped", "--no-path")
	} else if out, err := u.run(u.current, pathProgram, pathArgs...); err != nil {
		u.step("commands on PATH", "failed", out)
		return fmt.Errorf("%s %s: %v", pathProgram, strings.Join(pathArgs, " "), err)
	} else {
		u.step("commands on PATH", "ok", lastLine(out))
	}
	if err := u.refreshGitHooks(); err != nil {
		return err
	}
	if u.noHosts {
		u.step("harness registration", "skipped", "--no-hosts")
		return nil
	}
	return u.registerHosts(hostOp, "harness registration")
}

// refreshGitHooks points the git hooks of every repository Legion installed them
// in at the release that is now current. A hook an earlier release wrote names a
// program of that release; once the programs are one, such a hook finds nothing
// to run and lets a commit or a push go unchecked. The release that is current
// writes its own form: `legion install refresh-git` for this layout, which
// leaves a hook it did not write or that was edited alone. For the earlier
// layout nothing is rewritten: the hooks already follow the active release, and
// the earlier release's own `lg-install git --repair` overwrites every file in
// the hook folder, a hook a person wrote included. A repository that cannot be rewritten,
// or whose hook is not Legion's to rewrite, does not stop the update and is not
// passed over: it is kept in u.gitHooks, and the update ends degraded
// (installed-with-unrefreshed-git-hooks), naming each repository and its repair.
func (u *updateRun) refreshGitHooks() error {
	u.gitHooks = nil
	if !updateLegacyTree(u.current) {
		out, errText, err := u.runSplit(u.current, "legion", "install", "refresh-git", "--json")
		var report struct {
			Repos []install.GitHookResult `json:"repos"`
		}
		if json.Unmarshal([]byte(out), &report) == nil && report.Repos != nil {
			refreshed := 0
			for _, r := range report.Repos {
				switch {
				case r.Degraded():
					u.gitHooks = append(u.gitHooks, updateGitHook{Repo: r.Repo, Status: r.Status, Detail: r.Detail, Repair: r.Repair})
				case r.Status == install.GitRefreshed:
					refreshed++
				}
			}
			summary := fmt.Sprintf("refreshed in %d of %d recorded repositories", refreshed, len(report.Repos))
			if len(u.gitHooks) > 0 {
				u.step("git hooks", "degraded", fmt.Sprintf("%s; not refreshed in %d: %s", summary, len(u.gitHooks), u.gitHooksRepos()))
			} else {
				u.step("git hooks", "ok", summary)
			}
			return nil
		}
		if err == nil {
			u.step("git hooks", "ok", lastLine(out))
			return nil
		}
		detail := strings.TrimSpace(errText + "\n" + out)
		u.gitHooks = []updateGitHook{{Repo: "(the recorded repositories)", Status: install.GitFailed, Detail: fmt.Sprintf("legion install refresh-git failed (%v): %s", err, updateShortLine(detail)), Repair: "legion install refresh-git"}}
		u.step("git hooks", "failed", detail)
		return nil
	}
	// The earlier layout is current (a roll back, or an install of an earlier
	// release). Its own `lg-install git --repair` rewrites every file in Legion's
	// hook folder, a hook someone wrote or edited there included, so it is not
	// run. The hooks need no rewrite: they pick the earlier programs or legion by
	// the identity of the release that is active when they run.
	u.step("git hooks", "ok", "left as they are; they follow the active release, and the earlier release's lg-install git --repair is not run because it overwrites every file in the hook folder")
	return nil
}

// updateGitHook is a recorded repository whose git hooks the update could not
// bring to the release that is now current, with what was seen and the command
// that repairs it.
type updateGitHook struct {
	Repo   string `json:"repo"`
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
	Repair string `json:"repair"`
}

func (h updateGitHook) line() string {
	return h.Repo + ": " + h.Status + ": " + h.Detail + "; repair: " + h.Repair
}

func (u *updateRun) gitHooksRepos() string {
	var repos []string
	for _, h := range u.gitHooks {
		repos = append(repos, h.Repo)
	}
	return strings.Join(repos, ", ")
}

func (u *updateRun) runSplit(tree, name string, args ...string) (string, string, error) {
	cmd := exec.Command(updateExe(tree, name), args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

// restoreLegacyCommands gives a release of the earlier layout that is current
// again its launchers. The release that failed removed the launchers of the
// lg-* programs. The git hooks are not rewritten: they pick the program by the
// release identity, so once the earlier release is current they run
// lg-verify --status, and the earlier release's own repair would overwrite
// hooks a person wrote.
func (u *updateRun) restoreLegacyCommands() {
	if !updateLegacyTree(u.current) {
		return
	}
	if !u.noPath {
		if out, err := u.run(u.current, "lg-install", "path"); err != nil {
			u.step("commands on PATH", "failed", out)
		} else {
			u.step("commands on PATH", "ok", lastLine(out))
		}
	}
	_ = u.refreshGitHooks()
}

func (u *updateRun) runShown(tree, name string, args ...string) (string, string, error) {
	cmd := exec.Command(updateExe(tree, name), args...)
	cmd.Env = append(os.Environ(), "LEGION_PROGRESS=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = io.MultiWriter(&stderr, os.Stderr)
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func (u *updateRun) registerHosts(hostOp, name string) error {
	fmt.Fprintln(os.Stderr, "legion update: registering this release with each harness; a harness command can take up to 3 minutes")
	out, shown, err := u.runShown(u.current, "legion", "--json", "setup", hostOp, "--confirm")
	u.touched = updateHostsTouched(out)
	u.unregistered = nil
	var report updateHostReport
	if json.Unmarshal([]byte(out), &report) != nil {
		if err != nil {
			u.step(name, "failed", strings.TrimSpace(out+"\n"+shown))
			return fmt.Errorf("legion setup %s: %v", hostOp, err)
		}
		problem := "it printed no readable host list: " + lastLine(out)
		u.step(name, "failed", problem)
		return fmt.Errorf("legion setup %s exited 0 but %s", hostOp, problem)
	}
	release, idErr := updateReadIdentity(u.current)
	if idErr != nil {
		u.step(name, "failed", idErr.Error())
		return idErr
	}
	read := updateHostReadbackOf(report, release.Version)
	if len(read.Failures) == 0 && (err != nil || read.StatusFailed) {
		problem := "the host operation reports status failed"
		if !read.StatusFailed {
			problem = "it ended with an error and named no harness at fault"
		}
		u.step(name, "failed", problem)
		if err != nil {
			return fmt.Errorf("legion setup %s: %v: %s", hostOp, err, problem)
		}
		return fmt.Errorf("legion setup %s exited 0 but %s", hostOp, problem)
	}
	var ids []string
	claudeFailed := false
	for _, f := range read.Failures {
		ids = append(ids, f.ID)
		claudeFailed = claudeFailed || f.ID == skillListingHost
		u.unregistered = append(u.unregistered, updateUnregistered{ID: f.ID, State: f.State, Observed: f.Observed, Repair: "legion setup repair --client " + f.ID + " --confirm"})
	}
	if len(ids) > 0 && hostOp == "refresh" && read.Registered == 0 {
		for _, h := range u.unregistered {
			u.step("harness not registered", "failed", h.line())
		}
		u.step(name, "failed", "no detected harness registered: "+strings.Join(ids, ", "))
		return fmt.Errorf("legion setup %s: no detected harness registered with this release (%s)", hostOp, strings.Join(ids, ", "))
	}
	u.step(name, "ok", updateHostSummary(out))
	for _, left := range updateHostsLeft(out) {
		u.step("harness not registered", "skipped", left)
	}
	for _, h := range u.unregistered {
		u.step("harness not registered", "failed", h.line())
	}
	if updateClaudeDetected(out) && !claudeFailed {
		_ = updateProfileRemember(u.root, updateProfileKey(os.Getenv("CLAUDE_CONFIG_DIR")))
	}
	u.registerProfiles(hostOp, name, release.Version)
	return nil
}

const updateStatusUnregistered = "installed-with-unregistered-hosts"

type updateUnregistered struct {
	ID       string `json:"id"`
	State    string `json:"state"`
	Observed string `json:"observed"`
	Repair   string `json:"repair"`
}

func (h updateUnregistered) line() string {
	return h.ID + ": " + h.Observed + "; repair: " + h.Repair
}

func (u *updateRun) unregisteredIDs() string {
	var ids []string
	for _, h := range u.unregistered {
		ids = append(ids, h.ID)
	}
	return strings.Join(ids, ", ")
}

// The statuses of an install that stands but is not whole. Each is reported
// with exit code 0, as the release is installed and current; the report names
// what is left and the command that repairs it.
const (
	updateStatusGitHooks = "installed-with-unrefreshed-git-hooks"
	updateStatusDegraded = "installed-degraded" // harnesses unregistered and git hooks unrefreshed
)

// updateIsDegraded reports whether status is one of the installed-but-not-whole statuses.
func updateIsDegraded(status string) bool {
	return status == updateStatusUnregistered || status == updateStatusGitHooks || status == updateStatusDegraded
}

// noteGitHooks records the git hooks the update left unrefreshed in result and says so on errOut.
func (u *updateRun) noteGitHooks(result map[string]any, errOut io.Writer) {
	if len(u.gitHooks) == 0 {
		return
	}
	result["gitHooks"] = u.gitHooks
	fmt.Fprintf(errOut, "legion update: the git hooks of %d recorded repositor(ies) were not brought to this release; until they are, the commit and push checks there may not run (legion install doctor lists them):\n", len(u.gitHooks))
	for _, h := range u.gitHooks {
		fmt.Fprintf(errOut, "  %s\n", h.line())
	}
}

// reportUnregistered marks an install that stands with harnesses left unregistered or git hooks
// left unrefreshed (status installed-with-unregistered-hosts, installed-with-unrefreshed-git-hooks,
// or installed-degraded for both), and says so on errOut. A whole install keeps its status.
func (u *updateRun) reportUnregistered(result map[string]any, errOut io.Writer) {
	switch {
	case len(u.unregistered) > 0 && len(u.gitHooks) > 0:
		result["status"] = updateStatusDegraded
	case len(u.unregistered) > 0:
		result["status"] = updateStatusUnregistered
	case len(u.gitHooks) > 0:
		result["status"] = updateStatusGitHooks
	default:
		return
	}
	if len(u.unregistered) > 0 {
		result["unregistered"] = u.unregistered
		fmt.Fprintf(errOut, "legion update: the release is installed and the harnesses that registered are current, but %d detected harness(es) are not registered with it:\n", len(u.unregistered))
		for _, h := range u.unregistered {
			fmt.Fprintf(errOut, "  %s\n", h.line())
		}
	}
	u.noteGitHooks(result, errOut)
}

// degradedDetail is what the background record keeps of a degraded install.
func (u *updateRun) degradedDetail() string {
	var parts []string
	if len(u.unregistered) > 0 {
		parts = append(parts, "not registered in: "+u.unregisteredIDs())
	}
	if len(u.gitHooks) > 0 {
		parts = append(parts, "git hooks not refreshed in: "+u.gitHooksRepos())
	}
	return strings.Join(parts, "; ")
}

type updateHostStep struct {
	Host, Kind, Status, Detail string
	Argv                       []string
	ExitCode                   int
	Output                     string
}

type updateHostReport struct {
	Status string `json:"status"`
	Hosts  []struct {
		ID, State, InstalledVersion, RecordedVersion string
		RecordsVersion                               bool
		Detected                                     bool
	} `json:"hosts"`
	Steps []updateHostStep `json:"steps"`
}

type updateHostFailure struct{ ID, State, Problem, Observed string }

type updateHostReadback struct {
	Failures     []updateHostFailure
	Registered   int
	StatusFailed bool
}

func updateShortLine(text string) string {
	line := []rune(strings.Join(strings.Fields(lastLine(text)), " "))
	if len(line) > 160 {
		return string(line[:160]) + "…"
	}
	return string(line)
}

func updateStepEvidence(st updateHostStep) string {
	if st.Kind == "edit" {
		return "its stray-state cleanup failed: " + updateShortLine(st.Detail)
	}
	argv := append([]string{}, st.Argv...)
	if len(argv) > 0 {
		argv[0] = filepath.Base(argv[0])
	}
	if len(argv) > 3 {
		argv = argv[:3]
	}
	command := strings.Join(argv, " ")
	switch {
	case st.ExitCode == 0:
		return "its command did not run: " + updateShortLine(st.Detail)
	case st.ExitCode < 0:
		return fmt.Sprintf("its launcher `%s` could not run: %s", command, updateShortLine(st.Detail+" "+st.Output))
	}
	return fmt.Sprintf("its command `%s` exited %d: %s", command, st.ExitCode, updateShortLine(st.Output))
}

func updateHostReadbackOf(got updateHostReport, release string) updateHostReadback {
	read := updateHostReadback{StatusFailed: got.Status == "failed"}
	skipped, ran, broke := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, st := range got.Steps {
		switch st.Kind {
		case "skip":
			skipped[st.Host] = true
		case "command":
			ran[st.Host] = true
		}
		if _, seen := broke[st.Host]; !seen && st.Status == "failed" && (st.Kind == "command" || st.Kind == "edit") {
			broke[st.Host] = updateStepEvidence(st)
		}
	}
	for _, h := range got.Hosts {
		if !h.Detected || h.State == "unmanaged" || h.State == "not-detected" {
			continue
		}
		evidence, failedStep := broke[h.ID]
		fail := updateHostFailure{ID: h.ID, State: h.State}
		switch {
		case h.State != "current":
			if skipped[h.ID] && !ran[h.ID] {
				continue
			}
			if !failedStep {
				evidence = "its command ran and exited 0"
			}
			fail.Problem = "is " + h.State + " after registration"
			fail.Observed = "reads back " + h.State + "; " + evidence
		case h.InstalledVersion != "" && release != "" && h.InstalledVersion != release:
			fail.Problem = fmt.Sprintf("is registered at %s, not at release %s", h.InstalledVersion, release)
			fail.Observed = fail.Problem
		case (h.RecordedVersion != "" || h.RecordsVersion) && release != "" && h.RecordedVersion != release:
			if !failedStep {
				evidence = "its command ran and exited 0"
			}
			if h.RecordedVersion == "" {
				fail.Problem = fmt.Sprintf("its own record names no version, not release %s", release)
			} else {
				fail.Problem = fmt.Sprintf("its own record still names %s, not release %s", h.RecordedVersion, release)
			}
			fail.Observed = fail.Problem + "; " + evidence
		case failedStep:
			fail.Problem = "reads back current, but a registration step failed"
			fail.Observed = "reads back current, but " + evidence
		default:
			read.Registered++
			continue
		}
		read.Failures = append(read.Failures, fail)
	}
	return read
}

func updateHostsTouched(raw string) []string {
	var got updateHostReport
	if json.Unmarshal([]byte(raw), &got) != nil {
		return nil
	}
	var hosts []string
	seen := map[string]bool{}
	for _, st := range got.Steps {
		if st.Kind == "command" && st.Status != "planned" && st.Status != "skipped" && st.Host != "" && !seen[st.Host] {
			seen[st.Host] = true
			hosts = append(hosts, st.Host)
		}
	}
	return hosts
}

func updateHostsLeft(raw string) []string {
	var got updateHostReport
	if json.Unmarshal([]byte(raw), &got) != nil {
		return nil
	}
	why, ran := map[string]string{}, map[string]bool{}
	for _, st := range got.Steps {
		switch st.Kind {
		case "skip":
			why[st.Host] = st.Detail
		case "command":
			ran[st.Host] = true
		}
	}
	var left []string
	for _, h := range got.Hosts {
		reason, skipped := why[h.ID]
		if !h.Detected || h.State == "current" || h.State == "unmanaged" || h.State == "not-detected" || !skipped || ran[h.ID] {
			continue
		}
		if reason == "" {
			reason = "no reason was given"
		}
		left = append(left, fmt.Sprintf("the detected harness %s reads back %s and no command was run for it: %s", h.ID, h.State, reason))
	}
	return left
}

func updateHostProblems(raw, release string) []string {
	var got updateHostReport
	if json.Unmarshal([]byte(raw), &got) != nil {
		return []string{"it printed no readable host list: " + lastLine(raw)}
	}
	read := updateHostReadbackOf(got, release)
	var problems []string
	if read.StatusFailed {
		problems = append(problems, "the host operation reports status failed")
	}
	for _, f := range read.Failures {
		problems = append(problems, "the detected harness "+f.ID+" "+f.Problem)
	}
	return problems
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return lines[len(lines)-1]
}

func updateHostSummary(raw string) string {
	var got struct {
		Hosts []struct {
			ID, State, InstalledVersion, RecordedVersion string
			RecordsVersion                               bool
			Detected                                     bool
		} `json:"hosts"`
		Steps []struct {
			Kind, File, Status, Detail string
		} `json:"steps"`
	}
	if json.Unmarshal([]byte(raw), &got) != nil {
		return lastLine(raw)
	}
	var parts []string
	for _, h := range got.Hosts {
		if h.Detected {
			entry := strings.TrimSpace(h.ID + " " + h.State + " " + h.InstalledVersion)
			if h.RecordsVersion && h.RecordedVersion != h.InstalledVersion {
				record := h.RecordedVersion
				if record == "" {
					record = "none"
				}
				entry += " (record " + record + ")"
			}
			parts = append(parts, entry)
		}
	}
	if len(parts) == 0 {
		return "no harness detected on this machine"
	}
	for _, st := range got.Steps {
		if st.Kind == "edit" && st.Status != "skipped" && st.Status != "planned" && st.File != "" {
			parts = append(parts, st.File+": "+st.Detail)
		}
	}
	return strings.Join(parts, "; ")
}

func (u *updateRun) older() string { return filepath.Join(u.root, "older") }

func (u *updateRun) restore(hadPrevious bool) error {
	failed := filepath.Join(u.root, "failed")
	_ = os.RemoveAll(failed)
	var unregistered error
	removed := ""
	if !hadPrevious && !u.noHosts && len(u.touched) > 0 {
		names := strings.Join(u.touched, ",")
		if out, err := u.run(u.current, "legion", "--json", "setup", "uninstall", "--client", names, "--confirm"); err != nil {
			unregistered = fmt.Errorf("legion setup uninstall --client %s: %v: %s", names, err, lastLine(out))
		} else {
			removed = "; the registration this install began in " + names + " is removed"
		}
	}
	if err := os.Rename(u.current, failed); err != nil {
		u.step("rollback", "failed", err.Error())
		next := "run legion update --rollback --confirm to return to the release that was installed before"
		if !hadPrevious {
			next = "nothing was installed before; remove " + filepath.ToSlash(u.root) + " to start again"
		}
		return fmt.Errorf("the failed release could not be moved aside (%v), so it is still current; %s", err, next)
	}
	if !hadPrevious {
		_ = os.RemoveAll(failed)
		if unregistered != nil {
			u.step("rollback", "failed", "nothing was installed before and the failed tree is removed, but a harness may still name it: "+unregistered.Error())
			return fmt.Errorf("the failed tree is removed, but the registration this install began in %s could not be removed (%v); remove Legion in that harness, or install again", strings.Join(u.touched, ","), unregistered)
		}
		u.step("rollback", "ok", "nothing was installed before; the failed tree is removed"+removed)
		return nil
	}
	if err := os.Rename(u.previous, u.current); err != nil {
		u.step("rollback", "failed", err.Error())
		if back := os.Rename(failed, u.current); back == nil {
			return fmt.Errorf("the previous release could not be made current again (%v), so the failed release is still current and the earlier one is in %s; run legion update --rollback --confirm", err, filepath.ToSlash(u.previous))
		}
		return fmt.Errorf("the previous release could not be made current again (%v) and there is no current release: the earlier release is in %s and the failed one in %s; rename %s to %s", err, filepath.ToSlash(u.previous), filepath.ToSlash(failed), filepath.ToSlash(u.previous), filepath.ToSlash(u.current))
	}
	_ = os.RemoveAll(failed)
	_ = os.Rename(u.older(), u.previous)
	u.restoreLegacyCommands()
	detail := "the previous release is current again"
	if !u.noHosts {
		if err := u.registerHosts("refresh", "rollback registration"); err != nil {
			u.step("rollback", "failed", "the previous tree is restored, and its harness registration failed: "+err.Error())
			return fmt.Errorf("the previous release is current again, but its harness registration failed (%v); run legion setup refresh --confirm", err)
		}
		detail += "; harnesses registered again"
	}
	u.step("rollback", "ok", detail)
	return nil
}

func runUpdate(args []string, out, errOut io.Writer) (code int) {
	fl := flag.NewFlagSet("legion update", flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	from := fl.String("from", "", "an unpacked release tree (bin, share, plugin)")
	rootFlag := fl.String("root", "", "install root that holds current/")
	confirm := fl.Bool("confirm", false, "apply")
	rollback := fl.Bool("rollback", false, "make the previous release current again")
	noHosts := fl.Bool("no-hosts", false, "do not register any harness")
	noPath := fl.Bool("no-path", false, "do not write the command launchers")
	discard := fl.Bool("discard", false, "with --rollback: delete the release that is rolled back from")
	release := fl.String("release", "", "the published release to download (default: the newest)")
	waitPid := fl.Int("wait-pid", 0, "with --from or --rollback: wait for this process to end before the swap")
	checkOnly := fl.Bool("check", false, "read the published release, record it and install nothing")
	channelFlag := fl.String("channel", "", "stable (the newest full release) or development (the newest release, pre-releases included)")
	background := fl.Bool("background", false, "with --check: the daily check a session start begins; it follows the update settings of ~/.legion/config.json")
	parseErr := fl.Parse(args)
	download := *from == "" && !*rollback
	channelOK := *channelFlag == "" || (download && (*channelFlag == updatecheck.ChannelStable || *channelFlag == updatecheck.ChannelDevelop))
	if parseErr != nil || fl.NArg() != 0 || (*from != "" && *rollback) || (*discard && !*rollback) || (*release != "" && !download) || (*waitPid != 0 && *from == "" && !*rollback) || (*checkOnly && (!download || *confirm)) || !channelOK || (*background && !*checkOnly) {
		fmt.Fprintln(errOut, "Usage: legion update [--release TAG | --channel stable|development] [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --check [--release TAG | --channel stable|development] [--root DIR]\n       legion update --from DIR [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --rollback [--discard] [--root DIR] [--no-hosts] [--confirm]")
		return 2
	}
	root, err := updateInstallRoot(*rootFlag)
	if err != nil {
		fmt.Fprintf(errOut, "legion update: %v\n", err)
		return 2
	}
	u := &updateRun{root: root, current: filepath.Join(root, "current"), previous: filepath.Join(root, "previous"), noHosts: *noHosts, noPath: *noPath}
	defer func() {
		if u.unlock != nil {
			u.unlock()
		}
	}()
	if *confirm {
		if !u.lock(*waitPid != 0) {
			fmt.Fprintln(errOut, "legion update: another legion update is at work on this installation; nothing was changed")
			return 1
		}
		updateCleanHelpers(root)
	}
	result := map[string]any{"schemaVersion": 1, "kind": "legion-update", "root": filepath.ToSlash(root), "effects": "read-only", "status": "planned"}
	finish := func(code int) int {
		result["steps"] = u.steps
		if w := writeJSON(out, result); w != 0 {
			return w
		}
		return code
	}
	installed, installedErr := updateReadIdentity(u.current)
	if installedErr == nil {
		result["installed"] = installed
	}
	if *rollback {
		before, err := updateReadIdentity(u.previous)
		if err != nil {
			fmt.Fprintf(errOut, "legion update --rollback: there is no previous release under %s\n", root)
			return 1
		}
		result["target"] = before
		if !*confirm {
			return finish(0)
		}
		result["effects"] = "applied"
		// Rolling back from a release of one program to one of the earlier layout:
		// that release's own `legion update` cannot install this layout again.
		fromOneProgram := installedErr == nil && !updateLegacyTree(u.current)
		keptTree := u.previous
		if *discard {
			keptTree = ""
		}
		if *waitPid == 0 && updateMustHandOff(root) {
			helper, err := updateStageHelper(root)
			if err != nil {
				fmt.Fprintf(errOut, "legion update --rollback: no program outside the installation could be prepared, nothing was changed: %v\n", err)
				return 1
			}
			handoff := []string{"update", "--rollback", "--root", root, "--wait-pid", strconv.Itoa(os.Getpid()), "--confirm"}
			if *discard {
				handoff = append(handoff, "--discard")
			}
			if *noHosts {
				handoff = append(handoff, "--no-hosts")
			}
			if err := updateStartHandOff(helper, handoff); err != nil {
				_ = os.Remove(helper)
				fmt.Fprintf(errOut, "legion update --rollback: the helper did not start, nothing was changed: %v\n", err)
				return 1
			}
			u.step("handoff", "ok", "a copy of this program outside the installation rolls back once this program has ended; its report follows")
			result["status"] = "handed-off"
			return finish(0)
		}
		if *waitPid != 0 {
			updateWaitFor(*waitPid, time.Minute)
		}
		aside := filepath.Join(root, "rolled-back")
		_ = os.RemoveAll(aside)
		if err := updateRename(u.current, aside, *waitPid != 0); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(errOut, "legion update --rollback: %v\n", err)
			return 1
		}
		if err := updateRename(u.previous, u.current, *waitPid != 0); err != nil {
			_ = os.Rename(aside, u.current)
			fmt.Fprintf(errOut, "legion update --rollback: %v\n", err)
			return 1
		}
		if *discard {
			_ = os.RemoveAll(aside)
			_ = os.Rename(u.older(), u.previous)
			u.step("swap", "ok", "the previous release is current; the one it replaced is deleted")
		} else {
			if _, err := os.Stat(aside); err == nil {
				_ = os.Rename(aside, u.previous)
			}
			u.step("swap", "ok", "the previous release is current; the one it replaced is kept as previous")
		}
		// A release of the earlier layout wrote one launcher per program and the
		// install since removed them, so the path step runs for it. For this
		// layout the launcher of legion is already there.
		u.noPath = *noPath || !updateLegacyTree(u.current)
		if err := u.activate("refresh"); err != nil {
			result["status"] = "failed"
			now := "unreadable"
			if id, idErr := updateReadIdentity(u.current); idErr == nil {
				now = id.Version
			}
			kept := "the release rolled back from is kept as previous"
			if *discard {
				kept = "the release rolled back from was deleted"
			}
			fmt.Fprintf(errOut, "legion update --rollback: %v; the swap was done and is not undone: release %s is current, %s; fix the cause and run legion setup refresh --confirm, or run legion update --rollback --confirm again to swap back\n", err, now, kept)
			u.noteGitHooks(result, errOut)
			if fromOneProgram && updateLegacyTree(u.current) {
				u.reupgradeAdvice(result, errOut, installed.Version, keptTree)
			}
			return finish(1)
		}
		updateReportApplied(result, u.current)
		u.reportUnregistered(result, errOut)
		if fromOneProgram && updateLegacyTree(u.current) {
			u.reupgradeAdvice(result, errOut, installed.Version, keptTree)
		}
		return finish(0)
	}
	var automatic *updatecheck.Automatic
	if download {
		home, _ := os.UserHomeDir()
		settings := updatecheck.ReadSettings(home)
		if *background {
			if !settings.Check {
				result["status"] = "off"
				return finish(0)
			}
			var said strings.Builder
			errOut = io.MultiWriter(errOut, &said)
			defer func() {
				if automatic == nil {
					if code != 0 {
						updatecheck.NoteFailure(root, said.String())
					}
					return
				}
				automatic.Status = updatecheck.AutoFailed
				switch status, _ := result["status"].(string); {
				case code == 0 && status == "applied":
					automatic.Status = updatecheck.AutoApplied
				case code == 0 && updateIsDegraded(status):
					automatic.Status = updatecheck.AutoApplied
					automatic.Detail = u.degradedDetail()
				case code == 0 && status == "handed-off":
					automatic.Status = updatecheck.AutoHandedOff
				default:
					automatic.Detail = strings.Join(strings.Fields(lastLine(said.String())), " ")
					if len(automatic.Detail) > 300 {
						automatic.Detail = automatic.Detail[:300]
					}
				}
				if check, ok := updatecheck.Read(root); ok {
					check.Automatic = automatic
					_ = updatecheck.Write(root, check)
				}
			}()
		}
		origin, err := updateOriginFor(*background, settings)
		if err != nil {
			fmt.Fprintf(errOut, "legion update: %v\n", err)
			return 2
		}
		tag, pin := updateTag(*release, *background), ""
		channel := *channelFlag
		if channel == "" {
			channel = settings.Channel
		}
		switch {
		case tag != "":
			channel = ""
		case *channelFlag == "" && settings.Pin != "":
			tag, pin, channel = "v"+settings.Pin, settings.Pin, ""
		case channel == updatecheck.ChannelDevelop:
			newest, err := updateNewestTag(origin)
			if err != nil {
				fmt.Fprintf(errOut, "legion update: %v\n", err)
				return 1
			}
			tag = newest
		}
		src, err := updateOpenSource(origin, tag)
		if err != nil {
			fmt.Fprintf(errOut, "legion update: %v\n", err)
			return 2
		}
		base := src.base
		if src.note != "" {
			u.step("sign-in", "skipped", src.note)
		} else if src.assets != nil {
			u.step("sign-in", "ok", "the release was read with GITHUB_TOKEN")
		}
		record, err := updateFetchRecord(src)
		if err != nil {
			fmt.Fprintf(errOut, "legion update: no Legion release could be read at %s: %v\n", base, err)
			return 1
		}
		result["source"] = base
		result["target"] = updateIdentity{Version: record.Version, Revision: record.Revision}
		if *checkOnly {
			check, err := updateWriteCheck(root, base, record, time.Now(), channel, pin)
			if err != nil {
				fmt.Fprintf(errOut, "legion update --check: %v\n", err)
				return 1
			}
			result["effects"] = "check-recorded"
			result["checkedAt"] = check.CheckedAt
			result["status"] = "update-available"
			if installedErr == nil && updateSameRelease(installed, record) {
				result["status"] = "current"
			}
			worth := installedErr == nil && updatecheck.Worth(updatecheck.Identity{Version: installed.Version, Revision: installed.Revision}, check.Available, pin != "")
			if !*background || !settings.Auto || !worth || installed.Version == record.Version {
				return finish(0)
			}
			if !u.lock(false) {
				result["status"] = "busy"
				return finish(0)
			}
			automatic = &updatecheck.Automatic{At: time.Now().UTC().Format(time.RFC3339), Release: record.Version}
			*confirm = true
		}
		if installedErr == nil && updateSameRelease(installed, record) {
			u.step("check", "ok", fmt.Sprintf("the installed release %s is the published one", installed.Version))
			result["status"] = "current"
			return finish(0)
		}
		archive, err := updateRecordPick(record)
		if err != nil {
			fmt.Fprintf(errOut, "legion update: %v\n", err)
			return 1
		}
		u.step("check", "ok", fmt.Sprintf("release %s is published as %s", record.Version, archive.File))
		if !*confirm {
			return finish(0)
		}
		work := filepath.Join(root, "download")
		_ = os.RemoveAll(work)
		if err := os.MkdirAll(work, 0o755); err != nil {
			fmt.Fprintf(errOut, "legion update: %v\n", err)
			return 1
		}
		if !updateHandsOff {
			defer os.RemoveAll(work)
		}
		var progress *updateProgress
		if shown := updateProgressOut(errOut); shown != nil {
			progress = newUpdateProgress(shown, "Legion "+record.Version, archive.Bytes, time.Now, updatePlainProgress())
		}
		file, err := updateDownload(src, archive, work, progress)
		if err != nil {
			_ = os.RemoveAll(work)
			fmt.Fprintf(errOut, "legion update: the download failed, nothing was changed: %v\n", err)
			return 1
		}
		u.step("download", "ok", archive.File+": the SHA-256 is the one the release records")
		tree, err := updateUnpack(file, filepath.Join(work, "tree"))
		if err != nil {
			_ = os.RemoveAll(work)
			fmt.Fprintf(errOut, "legion update: the archive was not unpacked, nothing was changed: %v\n", err)
			return 1
		}
		_ = os.Remove(file)
		if got, err := updateReadIdentity(tree); err != nil || !updateSameRelease(got, record) {
			_ = os.RemoveAll(work)
			fmt.Fprintf(errOut, "legion update: the archive does not hold release %s (%s), nothing was changed\n", record.Version, record.Revision)
			return 1
		}
		if updateHandsOff {
			handoff := []string{"update", "--from", tree, "--root", root, "--wait-pid", strconv.Itoa(os.Getpid()), "--confirm"}
			if *noHosts {
				handoff = append(handoff, "--no-hosts")
			}
			if *noPath {
				handoff = append(handoff, "--no-path")
			}
			if err := updateStartHandOff(updateExe(tree, "legion"), handoff); err != nil {
				_ = os.RemoveAll(work)
				fmt.Fprintf(errOut, "legion update: the downloaded release did not start, nothing was changed: %v\n", err)
				return 1
			}
			u.step("handoff", "ok", "the downloaded release installs itself once this program has ended; its report follows")
			result["effects"] = "applied"
			result["status"] = "handed-off"
			return finish(0)
		}
		*from = tree
	}
	source, err := filepath.Abs(*from)
	if err != nil {
		fmt.Fprintf(errOut, "legion update: %v\n", err)
		return 2
	}
	target, err := updateReadIdentity(source)
	if err != nil {
		fmt.Fprintf(errOut, "legion update: %v\n", err)
		return 1
	}
	result["target"] = target
	if err := updateHookStarts(source); err != nil {
		fmt.Fprintf(errOut, "legion update: %v\n", err)
		return 1
	}
	u.step("verify", "ok", fmt.Sprintf("release %s (%s): programs and plugin agree, and the hook program starts here", target.Version, target.Revision))
	if !*confirm {
		return finish(0)
	}
	result["effects"] = "applied"
	if *waitPid == 0 && updateMustHandOff(root) {
		handoff := []string{"update", "--from", source, "--root", root, "--wait-pid", strconv.Itoa(os.Getpid()), "--confirm"}
		if *noHosts {
			handoff = append(handoff, "--no-hosts")
		}
		if *noPath {
			handoff = append(handoff, "--no-path")
		}
		if err := updateStartHandOff(updateExe(source, "legion"), handoff); err != nil {
			fmt.Fprintf(errOut, "legion update: the program of the new release did not start, nothing was changed: %v\n", err)
			return 1
		}
		u.step("handoff", "ok", "the program of the new release installs it once this program has ended; its report follows")
		result["status"] = "handed-off"
		return finish(0)
	}
	staged := filepath.Join(root, "staged")
	_ = os.RemoveAll(staged)
	if err := updateCopyTree(source, staged); err != nil {
		_ = os.RemoveAll(staged)
		fmt.Fprintf(errOut, "legion update: staging failed, nothing was changed: %v\n", err)
		return 1
	}
	u.step("stage", "ok", filepath.ToSlash(staged))
	if *waitPid != 0 {
		updateWaitFor(*waitPid, time.Minute)
	}
	hadPrevious := false
	if _, err := os.Stat(u.current); err == nil {
		_ = os.RemoveAll(u.older())
		_ = os.Rename(u.previous, u.older())
		if err := updateRename(u.current, u.previous, *waitPid != 0); err != nil {
			_ = os.Rename(u.older(), u.previous)
			_ = os.RemoveAll(staged)
			fmt.Fprintf(errOut, "legion update: the installed release could not be moved aside, nothing was changed: %v\n", err)
			return 1
		}
		hadPrevious = true
	}
	if err := os.Rename(staged, u.current); err != nil {
		if hadPrevious {
			_ = os.Rename(u.previous, u.current)
			_ = os.Rename(u.older(), u.previous)
		}
		_ = os.RemoveAll(staged)
		fmt.Fprintf(errOut, "legion update: the new release could not be made current, nothing was changed: %v\n", err)
		return 1
	}
	u.step("swap", "ok", filepath.ToSlash(u.current))
	hostOp := "install"
	if hadPrevious {
		hostOp = "refresh"
	}
	if err := u.activate(hostOp); err != nil {
		if restoreErr := u.restore(hadPrevious); restoreErr != nil {
			result["status"] = "recovery-failed"
			fmt.Fprintf(errOut, "legion update: %v; the recovery failed as well: %v\n", err, restoreErr)
			return finish(1)
		}
		result["status"] = "rolled-back"
		fmt.Fprintf(errOut, "legion update: %v; the change was rolled back\n", err)
		u.noteGitHooks(result, errOut)
		if hadPrevious && updateLegacyTree(u.current) && !updateLegacyTree(source) {
			kept := source
			if download {
				kept = "" // the unpacked download is deleted when this ends
			}
			u.reupgradeAdvice(result, errOut, target.Version, kept)
		}
		return finish(1)
	}
	updateReportApplied(result, u.current)
	u.reportUnregistered(result, errOut)
	return finish(0)
}

// reupgradeAdvice says, on errOut and in result, how to install release version
// again after a roll back to a release of the earlier layout. That release's own
// `legion update` reads a tree by its lg-* programs and refuses one program, so
// it cannot roll forward. The way forward is the program of the new release
// itself, from tree when the tree is still on disk, or the installer of that
// release, pinned to its tag.
func (u *updateRun) reupgradeAdvice(result map[string]any, errOut io.Writer, version, tree string) {
	base := "https://github.com/Orthic-Labs/legion/releases/download/v" + version
	shell := "curl -fsSL " + base + "/install.sh | sh"
	powershell := `iwr -useb ` + base + `/install.ps1 -OutFile "$env:TEMP\legion-install.ps1"; powershell -ExecutionPolicy Bypass -File "$env:TEMP\legion-install.ps1"`
	var commands []string
	if tree != "" {
		commands = append(commands, updateReupgradeCommand(runtime.GOOS, updateExe(tree, "legion"), tree, u.root))
	}
	commands = append(commands, shell, powershell)
	result["reupgrade"] = map[string]any{"version": version, "commands": commands}
	fmt.Fprintf(errOut, "legion update: the earlier release that is current again cannot install release %s: its own `legion update` refuses a release of one program. To upgrade again:\n", version)
	if tree != "" {
		fmt.Fprintf(errOut, "  with the new release's own program (its tree is kept at %s):\n    %s\n", filepath.ToSlash(tree), commands[0])
	}
	fmt.Fprintf(errOut, "  or with the installer pinned to release %s:\n    macOS and Linux: %s\n    Windows PowerShell: %s\n", version, shell, powershell)
}

// updateReupgradeCommand is the command that runs the new release's own program
// to install its tree again, in the form of the shell the person is in. A
// quoted program path is a string in PowerShell, not a command: it needs the
// call operator, and a path with a quote in it doubles that quote. A POSIX
// shell takes the same words in single quotes, which expand nothing.
func updateReupgradeCommand(goos, program, tree, root string) string {
	if goos == "windows" {
		quote := func(path string) string {
			// PowerShell reads the typographic single quotes as quotes too.
			for _, q := range []string{"'", "\u2018", "\u2019", "\u201a", "\u201b"} {
				path = strings.ReplaceAll(path, q, q+q)
			}
			return "'" + path + "'"
		}
		return "& " + quote(program) + " update --from " + quote(tree) + " --root " + quote(root) + " --confirm"
	}
	quote := func(path string) string { return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'" }
	return quote(program) + " update --from " + quote(tree) + " --root " + quote(root) + " --confirm"
}

// updateReportApplied marks the run applied and reports the release now in
// current as installed, and the one it replaced as previous.
func updateReportApplied(result map[string]any, current string) {
	result["status"] = "applied"
	if before, ok := result["installed"]; ok {
		result["previous"] = before
	}
	if now, err := updateReadIdentity(current); err == nil {
		result["installed"] = now
	}
}
