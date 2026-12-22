package host

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// HostStep is one planned or executed action.
type HostStep struct {
	Host     string   `json:"host"`
	Kind     string   `json:"kind"` // command | edit | write | remove | skip
	Argv     []string `json:"argv,omitempty"`
	File     string   `json:"file,omitempty"`
	Status   string   `json:"status"` // planned | ok | tolerated | failed | skipped
	ExitCode int      `json:"exitCode,omitempty"`
	Output   string   `json:"output,omitempty"`
	Detail   string   `json:"detail,omitempty"`
	tolerate bool
}

// HostOperation is the result of RunHostOperation.
type HostOperation struct {
	Operation string       `json:"operation"`
	Confirmed bool         `json:"confirmed"`
	Status    string       `json:"status"` // planned | complete | failed
	Steps     []HostStep   `json:"steps"`
	Hosts     []HostStatus `json:"hosts"`
	Problems  []string     `json:"problems,omitempty"`
}

// HostOperationOptions selects hosts and whether to apply.
type HostOperationOptions struct {
	// Only restricts the run to these ids or aliases. Empty selects every host.
	Only []string
	// Confirm applies the plan. Without it nothing is run or written.
	Confirm bool
}

// RunHostOperation plans and, when confirmed, applies install, refresh or
// uninstall across the descriptor list. A host that is not installed, has no
// CLI on PATH, or has no verified command is skipped with a reason, never
// counted as a failure. Hosts are visited in list order, so a host that
// shares another's store sees the earlier result.
func RunHostOperation(specs []HostSpec, env HostEnv, op string, opts HostOperationOptions) (HostOperation, error) {
	if op != OpInstall && op != OpRefresh && op != OpUninstall && op != OpRepair {
		return HostOperation{}, fmt.Errorf("unsupported host operation %q", op)
	}
	if env.Home == "" || env.Run == nil || env.LookPath == nil {
		return HostOperation{}, fmt.Errorf("host operation needs a home directory, a command runner and a PATH lookup")
	}
	if env.Current == "" {
		return HostOperation{}, fmt.Errorf("host operation needs the installed payload root (--current)")
	}
	if op != OpUninstall {
		if info, err := os.Stat(env.pluginDir()); err != nil || !info.IsDir() {
			return HostOperation{}, fmt.Errorf("installed plugin directory not found: %s", env.pluginDir())
		}
	}
	selected, err := selectHosts(specs, opts.Only)
	if err != nil {
		return HostOperation{}, err
	}
	result := HostOperation{Operation: op, Confirmed: opts.Confirm, Steps: []HostStep{}}
	failed := false
	covered := map[string]bool{} // hosts whose registration is in place after this run
	for _, spec := range selected {
		before := ProbeHost(spec, env)
		steps := planHost(spec, env, op, before, covered)
		bad := false
		if opts.Confirm {
			var codexBefore []string
			if spec.Probe.Kind == ProbeCodexConfig {
				codexBefore = subdirectoryNames(env.ConfigPath(spec.Probe.Directory))
			}
			steps, bad = applyHostSteps(spec, env, steps)
			if len(codexBefore) > 0 && !bad && op != OpUninstall {
				if err := forwardOpenCodexSessions(spec, env, codexBefore); err != nil {
					result.Problems = append(result.Problems, "codex: open sessions of an earlier release lose their hooks: "+err.Error())
				}
			}
			failed = failed || bad
		}
		result.Steps = append(result.Steps, steps...)
		if !bad && hostCovered(op, before, steps) {
			covered[spec.ID] = true
		}
	}
	result.Status = "planned"
	if opts.Confirm {
		result.Status = "complete"
		if failed {
			result.Status = "failed"
		}
	}
	result.Hosts = HostStatuses(selected, env)
	if opts.Confirm && op != OpUninstall {
		unconfirmed := unconfirmedHosts(result.Steps, result.Hosts)
		result.Problems = append(result.Problems, unconfirmed...)
		if len(unconfirmed) > 0 {
			result.Status = "failed"
		}
	}
	return result, nil
}

// recordedVersionStale reports a host's own version record disagreeing with
// the release. A host that keeps a record is stale when the record is missing
// too: a confirmed registration must write it, not merely load the new files.
func recordedVersionStale(h HostStatus) bool {
	if h.SourceVersion == "" {
		return false
	}
	return h.RecordedVersion != h.SourceVersion && (h.RecordedVersion != "" || h.RecordsVersion)
}

func unconfirmedHosts(steps []HostStep, after []HostStatus) []string {
	ran := map[string]bool{}
	for _, s := range steps {
		if (s.Kind == "command" || s.Kind == "write") && s.Status == "ok" {
			ran[s.Host] = true
		}
	}
	var out []string
	for _, h := range after {
		if !ran[h.ID] {
			continue
		}
		switch {
		case h.State != StateCurrent:
			out = append(out, fmt.Sprintf("%s: its command exited 0 and it reads back %s, not current", h.ID, h.State))
		case recordedVersionStale(h):
			record := h.RecordedVersion
			if record == "" {
				record = "no version"
			}
			out = append(out, fmt.Sprintf("%s: its command exited 0, but its own record names %s, not %s", h.ID, record, h.SourceVersion))
		}
	}
	return out
}

// hostCovered reports whether the host's store holds the wanted state once
// its steps are done, so a host sharing that store has nothing left to do.
func hostCovered(op string, before HostStatus, steps []HostStep) bool {
	for _, s := range steps {
		if s.Kind == "command" {
			return true
		}
	}
	if op == OpUninstall {
		return before.State == StateAbsent
	}
	return before.State == StateCurrent
}

func selectHosts(specs []HostSpec, only []string) ([]HostSpec, error) {
	if len(only) == 0 {
		return specs, nil
	}
	seen := map[string]bool{}
	for _, name := range only {
		spec, ok := FindHost(specs, name)
		if !ok {
			return nil, fmt.Errorf("unsupported client %q", name)
		}
		seen[spec.ID] = true
	}
	// keep descriptor order so a shared-store host follows the host it shares
	ordered := make([]HostSpec, 0, len(seen))
	for _, s := range specs {
		if seen[s.ID] {
			ordered = append(ordered, s)
		}
	}
	return ordered, nil
}

// planHost turns one host's observed state into steps. It always returns at
// least one step so every selected host is accounted for in the output.
func planHost(spec HostSpec, env HostEnv, op string, before HostStatus, covered map[string]bool) []HostStep {
	skip := func(why string) []HostStep {
		return []HostStep{{Host: spec.ID, Kind: "skip", Status: "skipped", Detail: why}}
	}
	if spec.ManualReason != "" {
		return skip(spec.ManualReason)
	}
	if before.State == StateNotDetected {
		return skip(before.Reason)
	}
	if spec.SharesStoreWith != "" {
		if covered[spec.SharesStoreWith] {
			return skip("registration is shared with " + spec.SharesStoreWith + ", which this run already handled")
		}
		return skip("reads the plugin store of " + spec.SharesStoreWith + " and has no registration command of its own; register " + spec.SharesStoreWith)
	}
	if spec.OwnedFile != nil {
		switch {
		case op == OpUninstall && before.State == StateAbsent, op != OpUninstall && before.State == StateCurrent:
			return skip("nothing to do in state " + before.State)
		case op == OpUninstall:
			return []HostStep{{Host: spec.ID, Kind: "remove", File: spec.OwnedFile.Rel, Status: "planned"}}
		}
		return []HostStep{{Host: spec.ID, Kind: "write", File: spec.OwnedFile.Rel, Status: "planned", Detail: "start Legion's hooks from the stable current"}}
	}
	var wanted []HostCommand
	switch op {
	case OpInstall:
		switch before.State {
		case StateAbsent, StateUnreadable:
			wanted = spec.Install
		case StateStale:
			wanted = spec.Refresh
		case StateCurrent:
			if recordedVersionStale(before) {
				wanted = spec.Refresh
			}
		}
	case OpRefresh:
		if before.State == StateAbsent || before.State == StateUnreadable {
			wanted = spec.Install
		} else {
			wanted = spec.Refresh
		}
	case OpRepair:
		switch {
		case before.State == StateAbsent || before.State == StateUnreadable:
			wanted = spec.Install
		case len(spec.Repair) > 0:
			wanted = spec.Repair
		default:
			wanted = spec.Refresh
		}
	case OpUninstall:
		if before.State != StateAbsent {
			wanted = spec.Uninstall
		}
	}
	var steps []HostStep
	missingBinary := len(wanted) > 0 && before.Binary == ""
	if !missingBinary {
		for _, c := range wanted {
			argv, err := expandHostArgv(c.Argv, env)
			if err != nil {
				steps = append(steps, HostStep{Host: spec.ID, Kind: "command", Argv: c.Argv, Status: "failed", Detail: err.Error()})
				continue
			}
			argv[0] = before.Binary
			steps = append(steps, HostStep{Host: spec.ID, Kind: "command", Argv: argv, Status: "planned", Detail: c.Note, tolerate: c.Tolerate})
		}
	}
	for _, f := range before.Stray {
		steps = append(steps, HostStep{Host: spec.ID, Kind: "edit", File: f.File, Status: "planned", Detail: "remove stray state: " + f.Detail})
	}
	if missingBinary && before.binaryError != nil {
		steps = append(steps, HostStep{Host: spec.ID, Kind: "command", Status: "failed", Detail: before.binaryError.Error()})
	} else if missingBinary {
		steps = append(steps, HostStep{Host: spec.ID, Kind: "skip", Status: "skipped",
			Detail: fmt.Sprintf("%s is not on PATH; its registration commands cannot run", spec.Binary)})
	}
	if len(steps) == 0 {
		switch {
		case op == OpUninstall:
			return skip("not registered")
		case before.State == StateCurrent:
			return skip("already current")
		default:
			return skip("nothing to do in state " + before.State)
		}
	}
	return steps
}

// applyHostSteps runs the planned steps of one host in order. The first
// non-tolerated command failure stops that host's remaining commands.
func applyHostSteps(spec HostSpec, env HostEnv, steps []HostStep) ([]HostStep, bool) {
	out := make([]HostStep, 0, len(steps))
	failed := false
	strayDone := false
	for _, s := range steps {
		switch s.Kind {
		case "command":
			switch {
			case s.Status == "failed":
				failed = true
			case failed:
				s.Status, s.Detail = "skipped", "an earlier step failed"
			default:
				if env.Progress != nil {
					fmt.Fprintf(env.Progress, "legion: %s: running %s\n", spec.DisplayName, strings.Join(s.Argv, " "))
				}
				res := env.Run.Run(s.Argv)
				s.Output = truncateOutput(res.Output)
				s.ExitCode = res.ExitCode
				switch {
				case res.Err == nil && res.ExitCode == 0:
					s.Status = "ok"
				case s.tolerate:
					s.Status = "tolerated"
				default:
					s.Status = "failed"
					failed = true
					if res.Err != nil {
						s.Detail = strings.TrimSpace(s.Detail + " " + res.Err.Error())
					}
				}
			}
		case "write", "remove":
			apply := removeOwnedFile
			if s.Kind == "write" {
				apply = writeOwnedFile
			}
			err := apply(spec, env)
			s.Status = "ok"
			if err != nil {
				s.Status, s.Detail, failed = "failed", err.Error(), true
			}
		case "edit":
			if strayDone {
				continue // RemoveStray handles every finding of the host at once
			}
			strayDone = true
			changed, err := RemoveStray(spec, env)
			switch {
			case err != nil:
				s.Status, s.Detail = "failed", err.Error()
				failed = true
			case len(changed) == 0:
				s.Status, s.Detail = "skipped", "no stray state remained"
			default:
				s.Status, s.File = "ok", strings.Join(changed, ", ")
			}
		}
		out = append(out, s)
	}
	return out, failed
}

func truncateOutput(s string) string {
	s = strings.TrimSpace(s)
	const limit = 2000
	if len(s) > limit {
		return s[:limit] + "..."
	}
	return s
}

// DetectCurrentFromExecutable returns the installed payload root when exe sits
// in <root>/bin and <root> carries a plugin directory; otherwise "".
func DetectCurrentFromExecutable(exe string) string {
	if exe == "" {
		return ""
	}
	bin := filepath.Dir(exe)
	if filepath.Base(bin) != "bin" {
		return ""
	}
	root := filepath.Dir(bin)
	if info, err := os.Stat(filepath.Join(root, "plugin")); err != nil || !info.IsDir() {
		return ""
	}
	return root
}
