package hooks

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Composition of loop_family.go and loop_signature.go for one decoded Call,
// following core/hooks/loop_guard.py _masked_go_failure, _command_family,
// _failure_sig (Go part) and _covers_recovery. Pure: no ledger, no state, no
// enforcement. Anything this layer cannot decide is reported as unknown, not
// guessed.

var loopGoRedirect = regexp.MustCompile(`\d*>&\d+`)

// GoCallInput is one decoded Call plus what the caller knows that the Call
// does not carry.
type GoCallInput struct {
	Call Call
	// Passed is the caller's pass verdict for this call (Python `passed`).
	Passed bool
	// Argv is the tokenization of the text after the single `go test` match
	// (operator tokens may follow; they end the flag scan). Nil means shell
	// parsing is unavailable: the family stays unknown unless the text after
	// `go test` is blank.
	Argv    []string
	ArgvErr bool // tokenizing failed (Python ValueError)
}

// GoCallEvidence is the Go test failure/recovery evidence of one call.
type GoCallEvidence struct {
	// GoTest is true for exactly one `go test` in a non-read-only shell call.
	GoTest  bool
	Command string
	// Masked is true when exit status hides a FAIL package result behind a
	// pipe (`go test ... | tail`).
	Masked bool
	// ExplicitPass is is_error==false or exit_code==0 with no contrary signal.
	ExplicitPass bool
	// Failure is true when the call counts as a failure: explicit failure,
	// a masked failure or concrete Go evidence without an explicit pass.
	Failure bool
	// Signatures are the ordered Go evidence strings; only set when Failure.
	Signatures []string
	// GenericSignatureNeeded: Failure without Go evidence; the generic
	// error_signature/exit fallback determines its identity.
	GenericSignatureNeeded bool
	// GenericSignature is the canonical non-Go error signature, when this
	// call has no Go evidence. Exit failures use the exit|N fallback.
	GenericSignature string
	// FamilyKnown is false when argv was needed but not supplied.
	FamilyKnown bool
	Family      FamilyResult
}

func goCallCommand(raw json.RawMessage) string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return ""
	}
	for _, k := range []string{"command", "CommandLine", "cmd"} {
		var s string
		if v, ok := obj[k]; ok && json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// goPipeTail ports GO_PIPE_TAIL ^[^;&|\n]*\|(?!\|) on the text after `go test`
// with fd redirects removed: the first of ; & | newline must be a single |.
func goPipeTail(rest string) bool {
	rest = loopGoRedirect.ReplaceAllString(rest, " ")
	i := strings.IndexAny(rest, ";&|\n")
	return i >= 0 && rest[i] == '|' && !strings.HasPrefix(rest[i+1:], "|")
}

// AnalyzeGoCall derives the evidence for one call.
func AnalyzeGoCall(in GoCallInput) GoCallEvidence {
	c := in.Call
	kind := c.Kind
	if kind == "" {
		kind = ToolKind(c.Name)
	}
	var ev GoCallEvidence
	if kind != "shell" {
		return ev
	}
	cmd := goCallCommand(c.Input)
	if cmd == "" || loopFamReadOnly.MatchString(loopFamLead.ReplaceAllString(cmd, "")) {
		return ev
	}
	ev.Command = cmd
	prefix, rest, runs := SplitGoTest(cmd)
	_ = prefix
	ev.GoTest = runs == 1
	clean := loopFamANSI.ReplaceAllString(c.Output, "")

	if ev.GoTest && goPipeTail(rest) {
		for _, m := range loopFamResult.FindAllStringSubmatch(clean, -1) {
			if m[1] == "FAIL" {
				ev.Masked = true
				break
			}
		}
	}
	ev.ExplicitPass = (c.IsError != nil && !*c.IsError || c.ExitCode != nil && *c.ExitCode == 0) &&
		!(c.IsError != nil && *c.IsError) && (c.ExitCode == nil || *c.ExitCode == 0)
	if !ev.ExplicitPass || ev.Masked {
		ev.Signatures = GoFailureSignatures(c.Output)
		ev.Failure = ev.Masked || len(ev.Signatures) != 0 || (c.IsError != nil && *c.IsError) || (c.ExitCode != nil && *c.ExitCode != 0)
		ev.GenericSignatureNeeded = len(ev.Signatures) == 0
		if ev.GenericSignatureNeeded && ev.Failure {
			ev.GenericSignature = GenericErrorSignature(c.Output, c.ExitCode)
		}
	}

	// A masked failure is a failure for family purposes.
	passed := in.Passed && ev.ExplicitPass && !ev.Failure
	if ev.GoTest && in.Argv == nil && !in.ArgvErr && strings.TrimSpace(rest) != "" {
		return ev // shell parsing unavailable and argv not supplied: unknown
	}
	ev.FamilyKnown = true
	ev.Family = ComputeFamily(FamilyCall{
		Command:  cmd,
		Words:    in.Argv,
		WordsErr: in.ArgvErr,
		Output:   c.Output,
		Passed:   passed,
		IsError:  c.IsError,
		ExitCode: c.ExitCode,
	})
	return ev
}

// GoRecovers reports whether a passing call clears a failed call's family:
// both families known and non-empty, and either CoversRecovery or the failed
// scope is one of the passing alternation's recovered scopes. Unknown or empty
// evidence never recovers.
func GoRecovers(pass, fail GoCallEvidence) bool {
	if !pass.FamilyKnown || !fail.FamilyKnown || !pass.ExplicitPass || pass.Failure || !fail.Failure ||
		pass.Family.Scope == "" || fail.Family.Scope == "" {
		return false
	}
	if CoversRecovery(pass.Family.Scope, fail.Family.Scope) {
		return true
	}
	for _, r := range pass.Family.Recovered {
		if r == fail.Family.Scope {
			return true
		}
	}
	return false
}
