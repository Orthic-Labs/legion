package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func sealedPlanFixture(t *testing.T) ([]byte, []byte) {
	t.Helper()
	key := []byte("test-plan-signing-key")
	plan := map[string]any{
		"schemaVersion": 1, "repositoryId": "repo", "inventoryGeneration": "gen",
		"inventoryDigest": "sha256:" + string(makeHex('a', 64)), "providers": []any{map[string]any{"id": "alpha"}},
	}
	planRaw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	canon, err := canonicalResultJSON(planRaw)
	if err != nil {
		t.Fatal(err)
	}
	d := sha256.Sum256(canon)
	digest := "sha256:" + hex.EncodeToString(d[:])
	m := hmac.New(sha256.New, key)
	_, _ = m.Write(canon)
	signature := "hmac-sha256:" + hex.EncodeToString(m.Sum(nil))
	artifact := map[string]any{
		"schemaVersion": 1, "kind": "audit-provider-plan", "repository": "repo",
		"planDigest": digest, "planSignature": signature, "providers": []string{"alpha"},
		"binding":    map[string]any{"repositoryRevision": "gen", "inventoryDigest": plan["inventoryDigest"]},
		"seal":       map[string]any{"digest": digest, "authenticity": "hmac-sha256", "signature": signature},
		"nativePlan": map[string]any{"schemaVersion": 1, "plan": json.RawMessage(planRaw), "digest": digest, "signature": signature},
	}
	raw, err := json.Marshal(artifact)
	if err != nil {
		t.Fatal(err)
	}
	return raw, key
}

func makeHex(c byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = c
	}
	return out
}

func TestVerifySealedPlanAcceptsBoundHMAC(t *testing.T) {
	raw, key := sealedPlanFixture(t)
	if err := VerifySealedPlan(raw, key); err != nil {
		t.Fatalf("VerifySealedPlan() error = %v", err)
	}
}

func TestVerifySealedPlanFullRunWithoutDuplicateFields(t *testing.T) {
	raw, key := sealedPlanFixture(t)
	var plan map[string]any
	if err := json.Unmarshal(raw, &plan); err != nil {
		t.Fatal(err)
	}
	delete(plan, "planSignature")
	delete(plan, "planDigest")
	if err := VerifySealedPlan(marshalRuntimeJSON(plan), key); err != nil {
		t.Fatal(err)
	}
	plan["planSignature"] = nil
	if err := VerifySealedPlan(marshalRuntimeJSON(plan), key); err == nil {
		t.Fatal("conflicting signature accepted")
	}
}

func TestVerifySealedPlanRejectsDigestAndSignatureTampering(t *testing.T) {
	raw, key := sealedPlanFixture(t)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["planDigest"] = "sha256:" + string(makeHex('b', 64))
	tampered, _ := json.Marshal(doc)
	if err := VerifySealedPlan(tampered, key); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	if err := VerifySealedPlan(raw, []byte("wrong-key")); err == nil {
		t.Fatal("wrong key accepted")
	}
}

func TestVerifySealedPlanRejectsUnboundInventory(t *testing.T) {
	raw, key := sealedPlanFixture(t)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["binding"].(map[string]any)["repositoryRevision"] = "other"
	tampered, _ := json.Marshal(doc)
	if err := VerifySealedPlan(tampered, key); err == nil {
		t.Fatal("unbound inventory accepted")
	}
}
