package legioncli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

type reasoningArgs struct {
	run, claude, model, effort string
	maxCalls                   uint64
	strictNoRetry              bool
}

func parseReasoningArgs(args []string) (reasoningArgs, error) {
	out := reasoningArgs{maxCalls: 12}
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		if seen[name] {
			return reasoningArgs{}, fmt.Errorf("duplicate argument %s", name)
		}
		seen[name] = true
		if arg == "--strict-no-retry" {
			out.strictNoRetry = true
			continue
		}
		if !hasValue {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return reasoningArgs{}, fmt.Errorf("%s requires a value", arg)
			}
			value, i = args[i+1], i+1
		}
		if value == "" {
			return reasoningArgs{}, fmt.Errorf("%s requires a non-empty value", name)
		}
		switch name {
		case "--run":
			out.run = value
		case "--claude":
			out.claude = value
		case "--model":
			out.model = value
		case "--reasoning-effort":
			if value != "low" && value != "medium" && value != "high" {
				return reasoningArgs{}, fmt.Errorf("--reasoning-effort must be low, medium or high")
			}
			out.effort = value
		case "--max-calls-per-packet":
			n, err := strconv.ParseUint(value, 10, 32)
			if err != nil || n < 1 || n > 12 {
				return reasoningArgs{}, fmt.Errorf("--max-calls-per-packet must be between 1 and 12")
			}
			out.maxCalls = n
		default:
			return reasoningArgs{}, fmt.Errorf("unknown argument %q", arg)
		}
	}
	if out.run == "" {
		return reasoningArgs{}, fmt.Errorf("Usage: legion audit run-reasoning --run RUN")
	}
	return out, nil
}

// runAuditReasoning validates host authorization and existing evidence before
// any native provider call. Go has no trusted native-host executor yet, so it
// fails closed after validation rather than manufacturing a successful result.
func runAuditReasoning(args []string, out, errOut io.Writer, jsonOut bool) int {
	parsed, err := parseReasoningArgs(args)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	run, err := filepath.Abs(parsed.run)
	if err != nil {
		return reasoningFailure(out, errOut, jsonOut, "invalid run path", 1)
	}
	info, err := os.Lstat(run)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return reasoningFailure(out, errOut, jsonOut, "run must be a regular nonsymlink directory", 1)
	}
	lockRoot, err := audit.LockRoot(run)
	if err != nil {
		return reasoningFailure(out, errOut, jsonOut, err.Error(), 2)
	}
	if _, err = audit.ValidateContinuationLineage(run); err != nil {
		return reasoningFailure(out, errOut, jsonOut, err.Error(), 2)
	}
	planRaw, err := verifyRead(filepath.Join(run, "plan.json"))
	if err != nil {
		return reasoningFailure(out, errOut, jsonOut, "signed plan unavailable", 2)
	}
	key, err := audit.ResolvePlanKey(lockRoot, planRaw)
	if err != nil {
		return reasoningFailure(out, errOut, jsonOut, "reasoning authorization unavailable", 2)
	}
	defer clear(key)
	if err := audit.VerifySealedPlan(planRaw, key); err != nil {
		return reasoningFailure(out, errOut, jsonOut, "signed plan authorization failed", 2)
	}
	// Runtime calls are accepted only when authenticated receipts already exist.
	verified, verifyErr := audit.VerifyRuntimeCalls(run)
	if verifyErr != nil || (verified["status"] != "verified" && verified["status"] != "not-run") {
		return reasoningFailure(out, errOut, jsonOut, "runtime verification failed", 2)
	}
	result := map[string]any{"schemaVersion": 1, "kind": "legion-audit-runtime", "run": run, "complete": false, "status": "incomplete:reasoning-host-unavailable", "dispatchStatus": "not-run", "reasoningEffort": parsed.effort, "maxCallsPerPacket": parsed.maxCalls, "strictNoRetry": parsed.strictNoRetry, "runtime": verified, "gaps": []string{"reasoning-native-host-unavailable"}}
	if jsonOut {
		return writeJSONExit(out, result, 2)
	}
	fmt.Fprintln(errOut, "legion audit run-reasoning: native reasoning host unavailable")
	return 2
}

func reasoningFailure(out, errOut io.Writer, jsonOut bool, reason string, code int) int {
	if jsonOut {
		return writeJSONExit(out, map[string]any{"schemaVersion": 1, "kind": "legion-audit-runtime", "complete": false, "status": "incomplete", "gaps": []string{reason}}, code)
	}
	fmt.Fprintln(errOut, "legion audit run-reasoning:", reason)
	return code
}

func writeJSONExit(out io.Writer, value any, code int) int {
	b, err := json.Marshal(value)
	if err != nil {
		fmt.Fprintln(out, `{"complete":false,"status":"incomplete"}`)
		return 2
	}
	fmt.Fprintln(out, string(b))
	return code
}
