package audit

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// validateExternalProjection validates a terminal execution receipt supplied
// by an external project tool before its result is accepted by an audit.
func validateExternalProjection(providerID string, details map[string]any, complete bool) error {
	rawReceipt, exists := details["executionReceipt"]
	if !exists {
		rawReceipt, exists = details["receipt"]
	}
	receipt, ok := rawReceipt.(map[string]any)
	if !ok {
		return fmt.Errorf("typed external project tool result is missing terminal execution receipt")
	}
	for _, field := range []string{"schemaVersion", "receiptId", "requestId", "providerId", "planId", "policyId", "policy", "taskId", "state", "complete", "executable", "command", "cwd", "environmentNames", "sandbox", "processTree", "timing", "exitCode", "signal", "stdout", "stderr", "parser", "gaps"} {
		if _, ok := receipt[field]; !ok {
			return fmt.Errorf("external execution receipt missing %s", field)
		}
	}
	if numberString(receipt["schemaVersion"]) != "1" ||
		anyEmptyString(receipt, "receiptId", "requestId", "providerId", "planId", "policyId", "state") ||
		!isBool(receipt["complete"]) || !isStringArray(receipt["environmentNames"]) ||
		!isStringArray(receipt["gaps"]) || !allObjects(receipt, "sandbox", "processTree", "timing", "parser") {
		return fmt.Errorf("malformed external execution receipt projection")
	}
	if receipt["providerId"] != providerID {
		return fmt.Errorf("external execution receipt provider identity mismatch")
	}
	state, _ := receipt["state"].(string)
	validStates := map[string]bool{"blocked": true, "completed": true, "failed": true, "missing_executable": true, "unsealed_executable": true, "unauthorized_effect": true, "sandbox_missing": true, "spawn_failed": true, "timeout": true, "cancelled": true, "output_limited": true, "kill_failed": true, "artifact_failed": true, "internal": true}
	if !validStates[state] {
		return fmt.Errorf("external execution receipt has unknown terminal state")
	}
	policy, policyObject := receipt["policy"].(map[string]any)
	if policyObject {
		for _, field := range []string{"id", "version", "digest", "allowed", "reason"} {
			if _, ok := policy[field]; !ok {
				return fmt.Errorf("external receipt policy missing %s", field)
			}
		}
		if emptyString(policy["id"]) || !isUint(policy["version"]) || emptyString(policy["digest"]) || !isBool(policy["allowed"]) || (!isNil(policy["reason"]) && !isString(policy["reason"])) {
			return fmt.Errorf("malformed external receipt policy")
		}
	} else if !isNil(receipt["policy"]) {
		return fmt.Errorf("external receipt policy must be object or null")
	}
	if policyObject && policy["id"] != receipt["policyId"] {
		return fmt.Errorf("external execution receipt policy identity mismatch")
	}
	if err := validateExternalNestedProjection(receipt); err != nil {
		return err
	}
	gaps, _ := receipt["gaps"].([]any)
	gapsEmpty := len(gaps) == 0
	stateCompleted := state == "completed"
	if stateCompleted != gapsEmpty {
		return fmt.Errorf("external receipt completed state must match gap emptiness")
	}
	receiptComplete, _ := receipt["complete"].(bool)
	if receiptComplete != (stateCompleted && gapsEmpty) {
		return fmt.Errorf("external receipt complete must match completed state and empty gaps")
	}
	if receiptComplete {
		process := receipt["processTree"].(map[string]any)
		if process["started"] != true || process["terminated"] != true || process["reaped"] != true {
			return fmt.Errorf("completed external receipt lacks process termination evidence")
		}
	}
	if complete && !receiptComplete {
		return fmt.Errorf("external provider cannot complete from an incomplete receipt")
	}
	return nil
}

func validateExternalNestedProjection(receipt map[string]any) error {
	command, nonNull := receipt["command"].(map[string]any)
	if receipt["command"] != nil && !nonNull {
		return fmt.Errorf("external receipt command must be object or null")
	}
	if nonNull {
		for _, field := range []string{"executable", "args", "environmentNames", "redactedArgumentIndexes", "redactedEnvironmentNames"} {
			if _, ok := command[field]; !ok {
				return fmt.Errorf("external receipt command missing %s", field)
			}
		}
		if emptyString(command["executable"]) || !isStringArray(command["args"]) || !isStringArray(command["environmentNames"]) || !isStringArray(command["redactedEnvironmentNames"]) || !isUintArray(command["redactedArgumentIndexes"]) {
			return fmt.Errorf("malformed external receipt command")
		}
	}
	sandbox := receipt["sandbox"].(map[string]any)
	if _, present := sandbox["receiptId"]; !present || !isBool(sandbox["required"]) || !isBool(sandbox["networkEnabled"]) || (!isNil(sandbox["receiptId"]) && !isString(sandbox["receiptId"])) {
		return fmt.Errorf("malformed external receipt sandbox")
	}
	process := receipt["processTree"].(map[string]any)
	for _, field := range []string{"started", "terminated", "hardKilled", "reaped"} {
		if !isBool(process[field]) {
			return fmt.Errorf("malformed external receipt processTree")
		}
	}
	if _, present := process["detail"]; !present || (!isNil(process["detail"]) && !isString(process["detail"])) {
		return fmt.Errorf("malformed external receipt processTree")
	}
	timing := receipt["timing"].(map[string]any)
	started, sok := uintValue(timing["startedAtMs"])
	ended, eok := uintValue(timing["completedAtMs"])
	duration, dok := uintValue(timing["durationMs"])
	if !sok || !eok || !dok || ended < started || ended-started != duration {
		return fmt.Errorf("malformed or inconsistent external receipt timing")
	}
	parser := receipt["parser"].(map[string]any)
	attempted, aok := parser["attempted"].(bool)
	succeeded, sok := parser["succeeded"].(bool)
	if _, present := parser["error"]; !present || !aok || !sok || (!isNil(parser["error"]) && !isString(parser["error"])) || (succeeded && (!attempted || !isNil(parser["error"]))) {
		return fmt.Errorf("malformed external receipt parser")
	}
	for _, field := range []string{"stdout", "stderr"} {
		if receipt[field] == nil {
			continue
		}
		artifact, ok := receipt[field].(map[string]any)
		if !ok || emptyString(artifact["path"]) || emptyString(artifact["digest"]) || !isUint(artifact["bytes"]) || !isBool(artifact["immutable"]) {
			return fmt.Errorf("malformed external receipt %s artifact", field)
		}
		for _, key := range []string{"path", "digest", "bytes", "immutable"} {
			if _, ok := artifact[key]; !ok {
				return fmt.Errorf("malformed external receipt %s artifact", field)
			}
		}
	}
	if err := validateExternalExecutable(receipt["executable"]); err != nil {
		return err
	}
	for _, field := range []string{"taskId", "cwd"} {
		if !isNil(receipt[field]) && !isString(receipt[field]) {
			return fmt.Errorf("external receipt %s must be string or null", field)
		}
	}
	for _, field := range []string{"exitCode", "signal"} {
		if !isNil(receipt[field]) && !isInt(receipt[field]) {
			return fmt.Errorf("external receipt %s must be integer or null", field)
		}
	}
	return nil
}

func validateExternalExecutable(raw any) error {
	if raw == nil {
		return nil
	}
	executable, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("external receipt executable must be object or null")
	}
	for _, field := range []string{"requestedPath", "canonicalPath", "digest", "digestState", "signature", "version"} {
		if _, ok := executable[field]; !ok {
			return fmt.Errorf("external receipt executable missing %s", field)
		}
	}
	version, ok := executable["version"].(map[string]any)
	if !ok || emptyString(executable["requestedPath"]) || (!isNil(executable["canonicalPath"]) && !isString(executable["canonicalPath"])) || (!isNil(executable["digest"]) && !isString(executable["digest"])) || !isString(executable["digestState"]) || !isString(executable["signature"]) {
		return fmt.Errorf("malformed external receipt executable identity")
	}
	for _, field := range []string{"args", "output", "exitCode", "qualified"} {
		if _, ok := version[field]; !ok {
			return fmt.Errorf("malformed external receipt executable identity")
		}
	}
	if !isStringArray(version["args"]) || (!isNil(version["output"]) && !isString(version["output"])) || (!isNil(version["exitCode"]) && !isInt(version["exitCode"])) || !isBool(version["qualified"]) {
		return fmt.Errorf("malformed external receipt executable identity")
	}
	return nil
}

func numberString(v any) string { n, _ := v.(json.Number); return n.String() }
func uintValue(v any) (uint64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	x, err := strconv.ParseUint(n.String(), 10, 64)
	return x, err == nil
}
func isUint(v any) bool { _, ok := uintValue(v); return ok }
func isInt(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	_, err := strconv.ParseInt(n.String(), 10, 64)
	return err == nil
}
func isBool(v any) bool      { _, ok := v.(bool); return ok }
func isString(v any) bool    { _, ok := v.(string); return ok }
func isNil(v any) bool       { return v == nil }
func emptyString(v any) bool { s, ok := v.(string); return !ok || s == "" }
func anyEmptyString(m map[string]any, fields ...string) bool {
	for _, field := range fields {
		if emptyString(m[field]) {
			return true
		}
	}
	return false
}
func isStringArray(v any) bool {
	a, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range a {
		if !isString(x) {
			return false
		}
	}
	return true
}
func isUintArray(v any) bool {
	a, ok := v.([]any)
	if !ok {
		return false
	}
	for _, x := range a {
		if !isUint(x) {
			return false
		}
	}
	return true
}
func allObjects(m map[string]any, fields ...string) bool {
	for _, field := range fields {
		if _, ok := m[field].(map[string]any); !ok {
			return false
		}
	}
	return true
}
