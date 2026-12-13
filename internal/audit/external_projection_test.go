package audit

import (
	"encoding/json"
	"testing"
)

func TestExternalProjectionRequiresWholeReceipt(t *testing.T) {
	for _, key := range []string{"", "sandbox", "processTree", "parser", "timing", "providerId", "complete", "state", "reaped"} {
		process := map[string]any{"started": true, "terminated": true, "hardKilled": false, "reaped": true, "detail": nil}
		receipt := map[string]any{"schemaVersion": json.Number("1"), "receiptId": "r", "requestId": "q", "providerId": "p", "planId": "plan", "policyId": "policy", "policy": nil, "taskId": nil, "state": "completed", "complete": true, "executable": nil, "command": nil, "cwd": nil, "environmentNames": []any{}, "sandbox": map[string]any{"required": true, "networkEnabled": false, "receiptId": nil}, "processTree": process, "timing": map[string]any{"startedAtMs": json.Number("4"), "completedAtMs": json.Number("7"), "durationMs": json.Number("3")}, "exitCode": json.Number("0"), "signal": nil, "stdout": nil, "stderr": nil, "parser": map[string]any{"attempted": true, "succeeded": true, "error": nil}, "gaps": []any{}}
		switch key {
		case "sandbox", "processTree", "parser":
			delete(receipt[key].(map[string]any), map[string]string{"sandbox": "receiptId", "processTree": "detail", "parser": "error"}[key])
		case "reaped":
			process["reaped"] = false
		case "timing":
			receipt["timing"].(map[string]any)["durationMs"] = json.Number("4")
		case "providerId":
			receipt[key] = "other"
		case "complete":
			receipt[key] = false
		case "state":
			receipt[key] = "blocked"
		}
		err := validateExternalProjection("p", map[string]any{"executionReceipt": receipt}, true)
		if (key == "") != (err == nil) {
			t.Fatal(key, err)
		}
	}
}
