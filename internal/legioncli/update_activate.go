package legioncli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func updateCurrentPrevious(root string) string { return filepath.Join(root, "current.previous") }

func updateHasPrevious(root string) bool {
	for _, slot := range []string{updateCurrentPrevious(root), filepath.Join(root, "previous")} {
		if _, err := updateReadIdentity(slot); err == nil {
			return true
		}
	}
	return false
}

func updateActivate(u *updateRun, result map[string]any, finish func(int) int, confirm bool, errOut io.Writer) int {
	target, err := updateReadIdentity(u.current)
	if err != nil {
		fmt.Fprintf(errOut, "legion update --activate: %v\n", err)
		return 1
	}
	result["target"] = target
	if err := updateHookStarts(u.current); err != nil {
		fmt.Fprintf(errOut, "legion update --activate: %v\n", err)
		return 1
	}
	u.step("verify", "ok", fmt.Sprintf("release %s (%s) is in %s: programs and plugin agree, and the hook program starts here", target.Version, target.Revision, filepath.ToSlash(u.current)))
	if !confirm {
		return finish(0)
	}
	result["effects"] = "applied"
	hadPrevious := updateHasPrevious(u.root)
	hostOp := "install"
	if hadPrevious {
		hostOp = "refresh"
	}
	if err := u.activate(hostOp); err != nil {
		result["status"] = "failed"
		if !hadPrevious && !u.noHosts && len(u.touched) > 0 {
			names := strings.Join(u.touched, ",")
			if out, undoErr := u.run(u.current, "legion", "--json", "setup", "uninstall", "--client", names, "--confirm"); undoErr != nil {
				u.step("unregister", "failed", lastLine(out))
				fmt.Fprintf(errOut, "legion update --activate: %v; nothing was installed before, and the registration this run began in %s could not be removed (%v); remove Legion in that harness\n", err, names, undoErr)
				return finish(1)
			}
			u.step("unregister", "ok", "the registration this run began in "+names+" is removed")
		}
		fmt.Fprintf(errOut, "legion update --activate: %v; folders were not touched, the caller that swapped them puts the previous release back\n", err)
		return finish(1)
	}
	result["status"] = "applied"
	return finish(0)
}

func updateStatus(root string, out io.Writer) int {
	current := filepath.Join(root, "current")
	report := map[string]any{"schemaVersion": 1, "kind": "legion-update-status", "root": filepath.ToSlash(root), "effects": "read-only", "status": "complete"}
	problems := []string{}
	programs := map[string]string{}
	for _, name := range []string{"legion", "lg-hook", "lg-install"} {
		if info, err := os.Stat(updateExe(current, name)); err == nil && info.Mode().IsRegular() {
			programs[name] = "ok"
		} else {
			programs[name] = "missing"
			problems = append(problems, updateExe(current, name)+" is missing")
		}
	}
	report["programs"] = programs
	if id, err := updateReadIdentity(current); err == nil {
		report["release"] = id
		if hookErr := updateHookStarts(current); hookErr != nil {
			report["hook"] = "failed"
			problems = append(problems, hookErr.Error())
		} else {
			report["hook"] = "ok"
		}
	} else {
		report["hook"] = "unchecked"
		problems = append(problems, err.Error())
	}
	for _, slot := range []string{"current.previous", "previous"} {
		if id, err := updateReadIdentity(filepath.Join(root, slot)); err == nil {
			report["previous"] = map[string]any{"slot": slot, "release": id}
			break
		}
	}
	code := 0
	if len(problems) > 0 {
		report["status"] = "incomplete"
		report["problems"] = problems
		code = 1
	}
	if w := writeJSON(out, report); w != 0 {
		return w
	}
	return code
}
