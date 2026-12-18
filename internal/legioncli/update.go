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
	for _, slot := range []string{"current", "current.previous", "previous", "older"} {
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

func updateInstallRoot(flagRoot string) (string, error) {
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
	for _, name := range []string{"legion", "lg-hook", "lg-install"} {
		if info, err := os.Stat(updateExe(tree, name)); err != nil || !info.Mode().IsRegular() {
			return updateIdentity{}, fmt.Errorf("not a Legion release tree: %s is missing", updateExe(tree, name))
		}
	}
	return runtimeID, nil
}

func updateHookStarts(tree string) error {
	cmd := exec.Command(updateExe(tree, "lg-hook"), "identity")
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
	u.step("hook program", "ok", updateExe(u.current, "lg-hook"))
	if u.noPath {
		u.step("commands on PATH", "skipped", "--no-path")
	} else if out, err := u.run(u.current, "lg-install", "path"); err != nil {
		u.step("commands on PATH", "failed", out)
		return fmt.Errorf("lg-install path: %v", err)
	} else {
		u.step("commands on PATH", "ok", lastLine(out))
	}
	if u.noHosts {
		u.step("harness registration", "skipped", "--no-hosts")
		return nil
	}
	return u.registerHosts(hostOp, "harness registration")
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
	if err != nil {
		u.step(name, "failed", strings.TrimSpace(out+"\n"+shown))
		return fmt.Errorf("legion setup %s: %v", hostOp, err)
	}
	release, err := updateReadIdentity(u.current)
	if err != nil {
		u.step(name, "failed", err.Error())
		return err
	}
	problems := updateHostProblems(out, release.Version)
	if len(problems) > 0 {
		u.step(name, "failed", strings.Join(problems, "; "))
		return fmt.Errorf("legion setup %s exited 0 but %s", hostOp, strings.Join(problems, "; "))
	}
	u.step(name, "ok", updateHostSummary(out))
	for _, left := range updateHostsLeft(out) {
		u.step("harness not registered", "skipped", left)
	}
	if updateClaudeDetected(out) {
		_ = updateProfileRemember(u.root, updateProfileKey(os.Getenv("CLAUDE_CONFIG_DIR")))
	}
	u.registerProfiles(hostOp, name, release.Version)
	return nil
}

type updateHostReport struct {
	Hosts []struct {
		ID, State string
		Detected  bool
	} `json:"hosts"`
	Steps []struct {
		Host, Kind, Status, Detail string
	} `json:"steps"`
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
	var got struct {
		Status string `json:"status"`
		Hosts  []struct {
			ID, State, InstalledVersion string
			Detected                    bool
		} `json:"hosts"`
		Steps []struct {
			Host, Kind string
		} `json:"steps"`
	}
	if json.Unmarshal([]byte(raw), &got) != nil {
		return []string{"it printed no readable host list: " + lastLine(raw)}
	}
	var problems []string
	if got.Status == "failed" {
		problems = append(problems, "the host operation reports status failed")
	}
	skipped, ran := map[string]bool{}, map[string]bool{}
	for _, st := range got.Steps {
		switch st.Kind {
		case "skip":
			skipped[st.Host] = true
		case "command":
			ran[st.Host] = true
		}
	}
	for _, h := range got.Hosts {
		if !h.Detected || h.State == "unmanaged" || h.State == "not-detected" {
			continue
		}
		switch {
		case h.State != "current":
			if skipped[h.ID] && !ran[h.ID] {
				continue
			}
			problems = append(problems, fmt.Sprintf("the detected harness %s is %s after registration", h.ID, h.State))
		case h.InstalledVersion != "" && release != "" && h.InstalledVersion != release:
			problems = append(problems, fmt.Sprintf("the detected harness %s is registered at %s, not at release %s", h.ID, h.InstalledVersion, release))
		}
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
			ID, State, InstalledVersion string
			Detected                    bool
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
			parts = append(parts, strings.TrimSpace(h.ID+" "+h.State+" "+h.InstalledVersion))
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
	activate := fl.Bool("activate", false, "register the release that is already in current/ with the commands on PATH and each harness; it downloads and swaps nothing")
	status := fl.Bool("status", false, "report the release in current/ as JSON and change nothing")
	parseErr := fl.Parse(args)
	modes := 0
	for _, on := range []bool{*from != "", *rollback, *activate, *status} {
		if on {
			modes++
		}
	}
	download := modes == 0
	channelOK := *channelFlag == "" || (download && (*channelFlag == updatecheck.ChannelStable || *channelFlag == updatecheck.ChannelDevelop))
	if parseErr != nil || fl.NArg() != 0 || modes > 1 || (*status && (*confirm || *noHosts || *noPath || *checkOnly || *background || *release != "" || *channelFlag != "" || *waitPid != 0 || *discard)) || (*discard && !*rollback) || (*release != "" && !download) || (*waitPid != 0 && *from == "" && !*rollback) || (*checkOnly && (!download || *confirm)) || !channelOK || (*background && !*checkOnly) {
		fmt.Fprintln(errOut, "Usage: legion update [--release TAG | --channel stable|development] [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --check [--release TAG | --channel stable|development] [--root DIR]\n       legion update --from DIR [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --rollback [--discard] [--root DIR] [--no-hosts] [--confirm]\n       legion update --activate [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --status [--root DIR]")
		return 2
	}
	root, err := updateInstallRoot(*rootFlag)
	if err != nil {
		fmt.Fprintf(errOut, "legion update: %v\n", err)
		return 2
	}
	if *status {
		return updateStatus(root, out)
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
	if *activate {
		return updateActivate(u, result, finish, *confirm, errOut)
	}
	if *rollback {
		if _, err := updateReadIdentity(u.previous); err != nil {
			if _, alt := updateReadIdentity(updateCurrentPrevious(root)); alt == nil {
				u.previous = updateCurrentPrevious(root)
			}
		}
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
		u.noPath = true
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
			return finish(1)
		}
		result["status"] = "applied"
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
		return finish(1)
	}
	result["status"] = "applied"
	return finish(0)
}
