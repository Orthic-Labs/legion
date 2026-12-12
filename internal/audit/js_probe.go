package audit

// Pure composition of the JS native pin check and the `--version` probe.
//
// Composes JSValidatePin, ParseJSToolVersionOutput and JSVersionGaps with
// explicit process evidence. No process is run here; the caller supplies what
// it observed. Rust (javascript_native.rs) parses and classifies output but
// leaves the process outcome to its caller; the Go-only rule here is that a
// version is proven only from a process that was available, exited 0, and
// printed a parseable x.y.z. Anything else is "<tool>-version-unproven".

import "fmt"

// JSProbeEvidence is the observed outcome of running the linter with --version.
type JSProbeEvidence struct {
	// Available is false when the executable could not be started or found.
	Available bool
	// HasExit is false for a signal, timeout or no recorded exit.
	HasExit bool
	// ExitCode is meaningful only when HasExit is true.
	ExitCode int
	// Output is the captured standard output.
	Output []byte
}

// JSProbeResult is the pure verdict. Gaps empty means the pin is admissible,
// the digest matched, and the probed version equals the pin. It makes no
// coverage claim.
type JSProbeResult struct {
	Version       string
	VersionProven bool
	Gaps          []string
}

// JSProbeVersion returns the proven version, or ("", false) with a Go-only
// detail gap naming why the probe is not proof.
func JSProbeVersion(linter JSLinter, ev JSProbeEvidence) (string, bool, string) {
	tool := string(linter)
	switch {
	case !ev.Available:
		return "", false, jsGap(tool + "-probe-unavailable")
	case !ev.HasExit:
		return "", false, jsGap(tool + "-probe-no-exit")
	case ev.ExitCode != 0:
		return "", false, jsGap(fmt.Sprintf("%s-probe-exit:%d", tool, ev.ExitCode))
	}
	version, ok := ParseJSToolVersionOutput(ev.Output)
	if !ok {
		return "", false, ""
	}
	return version, true, ""
}

// JSProbePin validates the pin (version and digest) and compares the probe.
// Order: pin gaps, probe detail gap, version gap. A failed or missing probe
// never supplies a version, so JSVersionGaps reports it as unproven. An
// unknown linter yields exactly one "linter-unknown".
func JSProbePin(linter JSLinter, pinVersion, pinDigest, observedDigest string, ev JSProbeEvidence) JSProbeResult {
	if !linter.Known() {
		return JSProbeResult{Gaps: []string{jsGap("linter-unknown")}}
	}
	gaps := append([]string(nil), JSValidatePin(linter, pinVersion, pinDigest, observedDigest)...)
	version, ok, detail := JSProbeVersion(linter, ev)
	if detail != "" {
		gaps = append(gaps, detail)
	}
	gaps = append(gaps, JSVersionGaps(version, ok, linter, pinVersion)...)
	return JSProbeResult{Version: version, VersionProven: ok, Gaps: gaps}
}
