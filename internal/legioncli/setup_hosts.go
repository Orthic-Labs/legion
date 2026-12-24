package legioncli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Orthic-Labs/legion/internal/host"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

// setupHostEnvFactory builds the environment host registration runs in.
// Tests replace it so no real CLI runs and no real home is read.
var setupHostEnvFactory = func(home, current string) plugininstall.HostEnv {
	return plugininstall.NewOSHostEnv(host.Product(), home, current)
}

// setupHostSpecs is the descriptor list registration is driven from.
var setupHostSpecs = host.DefaultHosts

// hostOperationRequested reports whether a setup invocation is the
// descriptor-driven host registration rather than the explicit Claude MCP
// repair. `repair` keeps its Claude form when any of that form's flags is
// present.
func hostOperationRequested(op string, args []string) bool {
	switch op {
	case "install", "refresh", "uninstall", "remove":
		return true
	case "repair":
		for _, a := range args {
			for _, legacy := range []string{"--claude-config", "--plugin-root", "--rollback", "--repair-receipt", "--action"} {
				if a == legacy || strings.HasPrefix(a, legacy+"=") {
					return false
				}
			}
		}
		return true
	}
	return false
}

// canonicalHostID maps a client alias (agy, claude, ...) to its descriptor id.
func canonicalHostID(id string) string {
	if spec, ok := plugininstall.FindHost(setupHostSpecs(), id); ok {
		return spec.ID
	}
	return id
}

func setupHostEnv(home, current, homeFlag string) plugininstall.HostEnv {
	env := setupHostEnvFactory(home, current)
	if homeFlag != "" {
		env.ConfigRoots = nil
	}
	return env
}

// resolveHostRoots returns the user home and installed payload root. Either
// flag overrides detection; ok is false when neither is known, so a dry
// development run never reads the real home by accident.
func resolveHostRoots(homeFlag, currentFlag string) (home, current string, ok bool) {
	home, current = homeFlag, currentFlag
	if current == "" {
		if exe, err := os.Executable(); err == nil {
			current = host.DetectCurrentFromExecutable(exe)
		}
	}
	if home == "" && (current != "" || homeFlag != "") {
		if h, err := os.UserHomeDir(); err == nil {
			home = h
		}
	}
	return home, current, home != ""
}

func runSetupHosts(op string, args []string, out, errOut io.Writer, jsonOut bool) int {
	fs := flag.NewFlagSet("legion setup "+op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	clients := fs.String("client", "", "restrict to one client or alias")
	homeFlag := fs.String("home", "", "user home holding the host configuration")
	currentFlag := fs.String("current", "", "installed payload root")
	confirm := fs.Bool("confirm", false, "apply the plan")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintf(errOut, "Usage: legion setup %s [--client CLIENT] [--home DIR] [--current DIR] [--confirm]\n", op)
		return 2
	}
	var hostOp string
	switch op {
	case "install":
		hostOp = plugininstall.OpInstall
	case "repair":
		hostOp = plugininstall.OpRepair
	case "refresh":
		hostOp = plugininstall.OpRefresh
	default:
		hostOp = plugininstall.OpUninstall
	}
	home, current, ok := resolveHostRoots(*homeFlag, *currentFlag)
	if !ok || current == "" {
		fmt.Fprintln(errOut, "legion setup "+op+": cannot find the installed payload; run the installed legion or pass --current and --home")
		return 2
	}
	opts := plugininstall.HostOperationOptions{Confirm: *confirm}
	if *clients != "" {
		opts.Only = strings.Split(*clients, ",")
	}
	env := setupHostEnv(home, current, *homeFlag)
	specs := setupHostSpecs()
	if *clients == "" && hostOp == plugininstall.OpRefresh && setupProfileRemoved() {
		specs = slices.DeleteFunc(specs, func(s plugininstall.HostSpec) bool { return s.ID == skillListingHost })
	}
	result, err := plugininstall.RunHostOperation(specs, env, hostOp, opts)
	if err != nil {
		fmt.Fprintf(errOut, "legion setup %s: %v\n", op, err)
		if strings.Contains(err.Error(), "unsupported client") {
			return 2
		}
		return 1
	}
	for _, st := range result.Hosts {
		if !st.Detected || result.Status == "failed" {
			continue
		}
		if st.ID == piHost && hostOp != plugininstall.OpUninstall {
			result.Steps = append(result.Steps, piSkillCopiesStep(home, current, result.Confirmed))
		}
		if st.ID != skillListingHost {
			continue
		}
		result.Steps = append(result.Steps, skillListingStep(home, env.ConfigPath(".claude"), hostOp, result.Confirmed))
	}
	if result.Confirmed && result.Status != "failed" && *homeFlag == "" && *currentFlag == "" {
		setupRememberProfile(hostOp, result)
	}
	effects := "read-only"
	if result.Confirmed {
		effects = "applied"
	}
	payload := map[string]any{
		"schemaVersion": 1,
		"kind":          "legion-setup-hosts",
		"operation":     op,
		"status":        result.Status,
		"effects":       effects,
		"current":       current,
		"steps":         result.Steps,
		"hosts":         result.Hosts,
	}
	code := 0
	if result.Status == "failed" {
		code = 1
	}
	if len(result.Problems) > 0 {
		payload["problems"] = result.Problems
		fmt.Fprintf(errOut, "legion setup %s: %s\n", op, strings.Join(result.Problems, "; "))
	}
	if jsonOut {
		if w := writeJSON(out, payload); w != 0 {
			return w
		}
		return code
	}
	if w := writeText(out, payload); w != 0 {
		return w
	}
	return code
}

// setupHostReport is the read-only registration section of `setup status`.
func setupHostReport(clientID, homeFlag, currentFlag string) map[string]any {
	home, current, ok := resolveHostRoots(homeFlag, currentFlag)
	if !ok {
		return map[string]any{
			"registrationStatus": "unavailable",
			"registrationReason": "not an installed release; pass --home and --current to inspect host registrations",
		}
	}
	specs := setupHostSpecs()
	if clientID != "" {
		spec, found := plugininstall.FindHost(specs, clientID)
		if !found {
			return map[string]any{"registrationStatus": "unavailable", "registrationReason": "unsupported client " + clientID}
		}
		specs = []plugininstall.HostSpec{spec}
	}
	statuses := plugininstall.HostStatuses(specs, setupHostEnv(home, current, homeFlag))
	overall := "none-detected"
	for _, st := range statuses {
		if st.State == plugininstall.StateUnmanaged || st.State == plugininstall.StateNotDetected {
			continue
		}
		if st.State == plugininstall.StateCurrent && len(st.Stray) == 0 {
			if overall == "none-detected" {
				overall = "current"
			}
			continue
		}
		overall = "incomplete"
	}
	return map[string]any{"hosts": statuses, "registrationStatus": overall}
}

func setupRememberProfile(hostOp string, result plugininstall.HostOperation) {
	root, err := updateInstallRoot("")
	if err != nil {
		return
	}
	if !setupRunsFromInstall(root) {
		return
	}
	for _, st := range result.Hosts {
		if st.ID != skillListingHost || !st.Detected {
			continue
		}
		dir := updateProfileKey(os.Getenv("CLAUDE_CONFIG_DIR"))
		if hostOp == plugininstall.OpUninstall {
			_ = updateProfileRemove(root, dir)
		} else {
			_ = updateProfileRemember(root, dir)
		}
	}
}

// setupProfileRemoved reports whether the user uninstalled Legion from the Claude
// Code profile this command runs in. Every update refreshes, and a refresh
// installs what is absent, so without this an update would undo the uninstall.
func setupProfileRemoved() bool {
	root, err := updateInstallRoot("")
	return err == nil && setupRunsFromInstall(root) && updateProfileRemoved(root)
}

func setupRunsFromInstall(root string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(resolved, exe)
	return err == nil && rel != "." && !strings.HasPrefix(rel, "..")
}
