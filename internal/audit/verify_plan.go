package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

var ErrSealedPlan = errors.New("sealed plan verification failed")

// VerifySealedPlan authenticates an audit-provider-plan envelope using only
// caller-supplied bytes. Its digest is over nativePlan.plan, matching
// legion-audit::integrity::plan_digest; its HMAC covers those same canonical
// bytes. All duplicated seal fields must bind to one digest and signature.
func VerifySealedPlan(raw, key []byte) error {
	if len(key) == 0 {
		return fmt.Errorf("%w: signing key is required", ErrSealedPlan)
	}
	if err := rejectUnpairedEscapes(raw); err != nil {
		return fmt.Errorf("%w: malformed JSON", ErrSealedPlan)
	}
	canon, err := canonicalResultJSON(raw)
	if err != nil {
		return fmt.Errorf("%w: malformed JSON: %v", ErrSealedPlan, err)
	}
	_ = canon // canonicalResultJSON also rejects duplicate keys and trailing data.
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope == nil {
		return fmt.Errorf("%w: envelope must be an object", ErrSealedPlan)
	}
	if verifyPlanString(envelope["kind"]) != "audit-provider-plan" || verifyPlanNumber(envelope["schemaVersion"]) != "1" {
		return fmt.Errorf("%w: unsupported envelope schema", ErrSealedPlan)
	}
	native, err := objectValue(envelope["nativePlan"])
	if err != nil || verifyPlanNumber(native["schemaVersion"]) != "1" {
		return fmt.Errorf("%w: nativePlan is malformed", ErrSealedPlan)
	}
	plan := native["plan"]
	if len(plan) == 0 {
		return fmt.Errorf("%w: nativePlan.plan is missing", ErrSealedPlan)
	}
	seal, err := objectValue(envelope["seal"])
	if err != nil || verifyPlanString(seal["authenticity"]) != "hmac-sha256" {
		return fmt.Errorf("%w: seal authenticity is malformed", ErrSealedPlan)
	}
	// Full runs persist the seal. Plan-only artifacts also duplicate its
	// fields at top level. Every supplied copy must agree.
	digest := verifyPlanString(seal["digest"])
	if !verifyPlanSHA256(digest) || (envelope["planDigest"] != nil && verifyPlanString(envelope["planDigest"]) != digest) || verifyPlanString(native["digest"]) != digest {
		return fmt.Errorf("%w: digest binding is invalid", ErrSealedPlan)
	}
	signature := verifyPlanString(seal["signature"])
	if !verifyPlanHMAC(signature) || (envelope["planSignature"] != nil && verifyPlanString(envelope["planSignature"]) != signature) || verifyPlanString(native["signature"]) != signature {
		return fmt.Errorf("%w: signature binding is invalid", ErrSealedPlan)
	}
	planCanon, err := canonicalResultJSON(plan)
	if err != nil {
		return fmt.Errorf("%w: nativePlan.plan is malformed: %v", ErrSealedPlan, err)
	}
	sum := sha256.Sum256(planCanon)
	if digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return fmt.Errorf("%w: digest does not match nativePlan.plan", ErrSealedPlan)
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(planCanon)
	want := "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(signature)) {
		return fmt.Errorf("%w: HMAC verification failed", ErrSealedPlan)
	}
	return verifyPlanBinding(envelope, plan)
}

func verifyPlanBinding(envelope map[string]json.RawMessage, plan json.RawMessage) error {
	body, err := objectValue(plan)
	if err != nil {
		return fmt.Errorf("%w: native plan is not an object", ErrSealedPlan)
	}
	repository, generation, inventory := verifyPlanString(body["repositoryId"]), verifyPlanString(body["inventoryGeneration"]), verifyPlanString(body["inventoryDigest"])
	binding, err := objectValue(envelope["binding"])
	if err != nil || repository == "" || generation == "" || !verifyPlanSHA256(inventory) || verifyPlanString(binding["repositoryRevision"]) != generation || verifyPlanString(binding["inventoryDigest"]) != inventory {
		return fmt.Errorf("%w: plan binding is invalid", ErrSealedPlan)
	}
	if verifyPlanString(envelope["repository"]) != repository {
		return fmt.Errorf("%w: repository binding is invalid", ErrSealedPlan)
	}
	var providers []struct {
		ID string `json:"id"`
	}
	var outer []string
	if json.Unmarshal(body["providers"], &providers) != nil || json.Unmarshal(envelope["providers"], &outer) != nil || len(outer) == 0 || len(outer) != len(providers) {
		return fmt.Errorf("%w: missing or unbound provider selection", ErrSealedPlan)
	}
	seen := map[string]bool{}
	for i, id := range outer {
		if id == "" || seen[id] || providers[i].ID != id {
			return fmt.Errorf("%w: provider selection differs from signed plan", ErrSealedPlan)
		}
		seen[id] = true
	}
	return nil
}

func objectValue(raw json.RawMessage) (map[string]json.RawMessage, error) {
	var out map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &out) != nil || out == nil {
		return nil, errors.New("object required")
	}
	return out, nil
}
func verifyPlanString(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return s
}
func verifyPlanNumber(raw json.RawMessage) string { return string(raw) }
func verifyPlanSHA256(s string) bool {
	return len(s) == 71 && s[:7] == "sha256:" && verifyPlanLowerHex(s[7:])
}
func verifyPlanHMAC(s string) bool {
	return len(s) == 76 && s[:12] == "hmac-sha256:" && verifyPlanLowerHex(s[12:])
}
func verifyPlanLowerHex(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
