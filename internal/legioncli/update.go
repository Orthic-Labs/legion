package legioncli

import (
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

type updateRun struct {
	root, current, previous string
	steps                   []updateStep
	noHosts, noPath         bool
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
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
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
	out, err := u.run(u.current, "legion", "--json", "setup", hostOp, "--confirm")
	if err != nil {
		u.step("harness registration", "failed", out)
		return fmt.Errorf("legion setup %s: %v", hostOp, err)
	}
	u.step("harness registration", "ok", updateHostSummary(out))
	return nil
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

func (u *updateRun) restore(hadPrevious bool) {
	failed := filepath.Join(u.root, "failed")
	_ = os.RemoveAll(failed)
	if err := os.Rename(u.current, failed); err != nil {
		u.step("rollback", "failed", err.Error())
		return
	}
	if !hadPrevious {
		_ = os.RemoveAll(failed)
		u.step("rollback", "ok", "nothing was installed before; the failed tree is removed")
		return
	}
	if err := os.Rename(u.previous, u.current); err != nil {
		u.step("rollback", "failed", err.Error())
		return
	}
	_ = os.RemoveAll(failed)
	_ = os.Rename(u.older(), u.previous)
	detail := "the previous release is current again"
	if !u.noHosts {
		out, err := u.run(u.current, "legion", "--json", "setup", "refresh", "--confirm")
		if err != nil {
			u.step("rollback", "failed", "the previous tree is restored, and its harness registration failed: "+out)
			return
		}
		detail += "; " + updateHostSummary(out)
	}
	u.step("rollback", "ok", detail)
}

func runUpdate(args []string, out, errOut io.Writer) int {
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
	waitPid := fl.Int("wait-pid", 0, "with --from: wait for this process to end before the swap")
	checkOnly := fl.Bool("check", false, "read the published release, record it and install nothing")
	parseErr := fl.Parse(args)
	download := *from == "" && !*rollback
	if parseErr != nil || fl.NArg() != 0 || (*from != "" && *rollback) || (*discard && !*rollback) || (*release != "" && !download) || (*waitPid != 0 && *from == "") || (*checkOnly && (!download || *confirm)) {
		fmt.Fprintln(errOut, "Usage: legion update [--release TAG] [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --check [--release TAG] [--root DIR]\n       legion update --from DIR [--root DIR] [--no-hosts] [--no-path] [--confirm]\n       legion update --rollback [--discard] [--root DIR] [--no-hosts] [--confirm]")
		return 2
	}
	root, err := updateInstallRoot(*rootFlag)
	if err != nil {
		fmt.Fprintf(errOut, "legion update: %v\n", err)
		return 2
	}
	u := &updateRun{root: root, current: filepath.Join(root, "current"), previous: filepath.Join(root, "previous"), noHosts: *noHosts, noPath: *noPath}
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
		aside := filepath.Join(root, "rolled-back")
		_ = os.RemoveAll(aside)
		if err := os.Rename(u.current, aside); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(errOut, "legion update --rollback: %v\n", err)
			return 1
		}
		if err := os.Rename(u.previous, u.current); err != nil {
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
			return finish(1)
		}
		result["status"] = "applied"
		return finish(0)
	}
	if download {
		tag := *release
		if tag == "" {
			tag = os.Getenv("LEGION_RELEASE")
		}
		base, err := updateReleaseURL(tag)
		if err != nil {
			fmt.Fprintf(errOut, "legion update: %v\n", err)
			return 2
		}
		record, err := updateFetchRecord(base)
		if err != nil {
			fmt.Fprintf(errOut, "legion update: no Legion release could be read at %s: %v\n", base, err)
			return 1
		}
		result["source"] = base
		result["target"] = updateIdentity{Version: record.Version, Revision: record.Revision}
		if *checkOnly {
			check, err := updateWriteCheck(root, base, record, time.Now())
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
			return finish(0)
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
		file, err := updateDownload(base, archive, work)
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
			cmd := exec.Command(updateExe(tree, "legion"), handoff...)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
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
		u.restore(hadPrevious)
		result["status"] = "rolled-back"
		fmt.Fprintf(errOut, "legion update: %v; the change was rolled back\n", err)
		return finish(1)
	}
	result["status"] = "applied"
	return finish(0)
}
