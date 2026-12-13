package audit

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/Orthic-Labs/legion/src/config"
)

const maxRuntimeObservationBytes = uint64(1 << 30)

// validateRuntimeObservation checks only receipt identity/accounting and the
// host observation shape. Authentication, persistence and plan checks belong
// to callers.
func validateRuntimeObservation(receipt map[string]any) error {
	if receipt == nil {
		return errors.New("runtime receipt is missing")
	}
	callID, ok := boundedString(receipt["callId"], 512)
	if !ok || !digestString(receipt["requestDigest"]) || !digestString(receipt["snapshotKey"]) {
		return errors.New("runtime call identity or digest invalid")
	}
	if n, ok := receipt["requestBytes"].(json.Number); !ok || !positiveUint(n, maxRuntimeObservationBytes) {
		return errors.New("runtime request bytes invalid")
	}
	if auth, present := receipt["authorization"]; present {
		m, ok := auth.(map[string]any)
		if !ok || m["authorized"] != true {
			return errors.New("runtime authorization invalid")
		}
		if id, ok := boundedString(m["callId"], 512); !ok || id != callID {
			return errors.New("runtime authorization call binding invalid")
		}
	}
	if link, exists := receipt["repairOfCallId"]; exists && (!nonBlank(link, 512) || link == callID) {
		return errors.New("invalid repair call binding")
	}
	if strict, exists := receipt["strictNoRetry"]; exists {
		if _, ok := strict.(bool); !ok {
			return errors.New("invalid retry policy")
		}
	}
	if metadata, exists := receipt["execution"]; exists {
		if !validRuntimeExecution(metadata) {
			return errors.New("invalid execution role or model policy")
		}
	} else if receipt["strictNoRetry"] == true {
		return errors.New("strict runtime call requires execution metadata")
	}
	if v, present := receipt["initialContext"]; present && v != nil {
		if b, err := json.Marshal(v); err != nil || len(b) > 32*1024 {
			return errors.New("runtime initial context exceeds byte cap")
		}
	}
	observation, ok := receipt["observation"].(map[string]any)
	if !ok || observation == nil {
		return errors.New("runtime call observation missing")
	}
	allowed := map[string]bool{"contextId": true, "processId": true, "processCreated": true, "processCreationTicks": true, "processCreationTime": true, "responseDigest": true, "sent": true, "error": true, "usage": true, "rawUsage": true, "reportedApiEquivalentCostUsd": true, "invoiceChargeUsd": true, "physicalRequestDigest": true, "physicalRequestBytes": true, "observedModels": true, "modelPolicyViolation": true, "schemaRejection": true}
	if !onlyKeys(observation, allowed) {
		return errors.New("runtime observation contains unbounded fields")
	}
	if v, present := observation["contextId"]; present && v != nil && !nonBlank(v, 512) {
		return errors.New("runtime context ID invalid")
	}
	if v, present := observation["processId"]; present && v != nil && !uintNumber(v, math.MaxUint32) {
		return errors.New("runtime process ID invalid")
	}
	if v, present := observation["processCreated"]; present && v != nil {
		if _, ok := v.(bool); !ok {
			return errors.New("runtime process-created flag invalid")
		}
	}
	if v, present := observation["processCreationTicks"]; present && v != nil && !uintNumber(v, math.MaxUint64) {
		return errors.New("runtime process creation ticks invalid")
	}
	if err := validateCreationTime(observation["processCreationTime"]); err != nil {
		return err
	}
	for _, key := range []string{"responseDigest", "physicalRequestDigest"} {
		if v, present := observation[key]; present && v != nil && !digestString(v) {
			return errors.New("runtime observation digest invalid")
		}
	}
	if v, present := observation["physicalRequestBytes"]; present && v != nil && !positiveNumber(v, maxRuntimeObservationBytes) {
		return errors.New("runtime physical request bytes invalid")
	}
	if v, present := observation["sent"]; present && v != nil {
		if _, ok := v.(bool); !ok {
			return errors.New("runtime sent flag invalid")
		}
	}
	if v, present := observation["error"]; present && v != nil && !nonBlank(v, 8192) {
		return errors.New("runtime observation error invalid")
	}
	if err := validateUsage(observation["usage"]); err != nil {
		return err
	}
	if v, present := observation["rawUsage"]; present && v != nil {
		if _, ok := v.(map[string]any); !ok {
			return errors.New("runtime raw usage invalid")
		}
	}
	if observation["invoiceChargeUsd"] != nil {
		return errors.New("unexpected invoice charge")
	}
	if v, present := observation["reportedApiEquivalentCostUsd"]; present && v != nil {
		s, ok := v.(string)
		if !ok || s == "" || normalizeRuntimeCost(s) != s {
			return errors.New("runtime cost invalid")
		}
	}
	if models, present := observation["observedModels"]; present && models == nil {
		return errors.New("null model list")
	}
	if err := validateModels(observation["observedModels"]); err != nil {
		return err
	}
	if v, present := observation["modelPolicyViolation"]; present && v != nil {
		if s, ok := v.(string); !ok || (s != "missing-observation" && s != "unauthorized-model") {
			return errors.New("runtime model policy classification invalid")
		}
	}
	if err := validateSchemaRejection(observation["schemaRejection"]); err != nil {
		return err
	}
	return nil
}

func validRuntimeExecution(raw any) bool {
	m, ok := raw.(map[string]any)
	if !ok || len(m) != 6 || !mapEnum(m["reasoningEffort"], "low", "medium", "high") || !mapEnum(m["host"], "codex", "claude-code") {
		return false
	}
	stage, role, tier, host := stringValue(m["stage"]), stringValue(m["role"]), stringValue(m["modelTier"]), stringValue(m["host"])
	allowed := ((stage == "evidence-gathering" || stage == "source-review") && role == "alchemist" && tier == "mechanical-cheap") ||
		(stage == "source-review" && role == "alchemist-specialist" && tier == "balanced-executor") ||
		(stage == "finding-verification" && role == "oracle" && tier == "balanced-executor")
	model, ok := config.TierModel(tier, host)
	return allowed && ok && m["model"] == model
}
func nonBlank(v any, max int) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != "" && len(s) <= max
}
func uintNumber(v any, max uint64) bool {
	n, ok := v.(json.Number)
	return ok && positiveOrZeroUint(n, max)
}
func positiveNumber(v any, max uint64) bool {
	n, ok := v.(json.Number)
	return ok && positiveUint(n, max)
}
func positiveOrZeroUint(n json.Number, max uint64) bool {
	x, err := parseObservationUint(n)
	return err == nil && x <= max
}
func positiveUint(n json.Number, max uint64) bool {
	x, err := parseObservationUint(n)
	return err == nil && x > 0 && x <= max
}
func parseObservationUint(n json.Number) (uint64, error) {
	s := n.String()
	if s == "" || strings.ContainsAny(s, ".eE") {
		return 0, errors.New("not an integer")
	}
	return strconv.ParseUint(s, 10, 64)
}

func validateCreationTime(v any) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok || !onlyKeys(m, map[string]bool{"source": true, "unixSeconds": true, "nanoseconds": true}) {
		return errors.New("runtime process creation time invalid")
	}
	if !nonBlank(m["source"], 64) || !uintNumber(m["unixSeconds"], math.MaxUint64) || !uintNumber(m["nanoseconds"], 999999999) {
		return errors.New("runtime process creation time invalid")
	}
	return nil
}

func validateModels(v any) error {
	if v == nil {
		return nil
	}
	a, ok := v.([]any)
	if !ok || len(a) > 16 {
		return errors.New("runtime observed models invalid")
	}
	for _, x := range a {
		if !nonBlank(x, 256) {
			return errors.New("runtime observed models invalid")
		}
	}
	return nil
}
func validateUsage(v any) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok || !onlyKeys(m, map[string]bool{"reservationId": true, "receiptId": true, "inputTokens": true, "outputTokens": true, "cachedInputTokens": true, "retryTokens": true, "thinkingTokens": true, "failed": true}) {
		return errors.New("runtime usage malformed")
	}
	for _, k := range []string{"reservationId", "receiptId"} {
		if !nonBlank(m[k], 512) {
			return errors.New("runtime usage identity invalid")
		}
	}
	for _, k := range []string{"inputTokens", "outputTokens", "cachedInputTokens", "retryTokens", "thinkingTokens"} {
		if x, present := m[k]; present && x != nil && !uintNumber(x, math.MaxUint64) {
			return errors.New("runtime usage number invalid")
		}
	}
	if x, present := m["failed"]; present {
		if _, ok := x.(bool); !ok {
			return errors.New("runtime usage failed flag invalid")
		}
	}
	return nil
}
func validateSchemaRejection(v any) error {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok || len(m) != 2 || !onlyKeys(m, map[string]bool{"keyword": true, "path": true}) || !mapEnum(m["keyword"], "type", "enum", "oneOf", "required", "additionalProperties") || !pathValue(m["path"]) {
		return errors.New("runtime schema rejection diagnostic invalid")
	}
	return nil
}
func mapEnum(v any, values ...string) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	for _, x := range values {
		if s == x {
			return true
		}
	}
	return false
}
func pathValue(v any) bool {
	s, ok := v.(string)
	return ok && len(s) <= 256 && (s == "" || strings.HasPrefix(s, "/")) && strings.IndexFunc(s, unicode.IsControl) < 0
}
func normalizeRuntimeCost(s string) string {
	if s == "" || len(s) > 128 || strings.HasPrefix(s, "-") {
		return ""
	}
	if strings.ContainsAny(s, "eE") {
		return ""
	}
	whole, frac, ok := strings.Cut(s, ".")
	if !ok {
		frac = ""
	}
	if whole == "" || strings.Trim(whole, "0123456789") != "" || strings.Trim(frac, "0123456789") != "" || (strings.Contains(s, ".") && frac == "") || (len(whole) > 1 && whole[0] == '0') {
		return ""
	}
	frac = strings.TrimRight(frac, "0")
	if frac == "" {
		return whole
	}
	return whole + "." + frac
}
