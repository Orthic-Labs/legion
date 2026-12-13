package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func validReasoningInvocationJSON() string {
	return `{"schemaVersion":1,"kind":"legion-reasoning-invocation","requestId":"req-1","providerId":"reasoning.naming","contract":"audit-lens-naming-v1","planDigest":"sha256:plan","planSignature":"sig","repositoryId":"repo","inventoryGeneration":"gen-1","inventoryDigest":"sha256:inventory","denominatorDigest":"sha256:denominator","denominatorCount":2,"denominatorPaths":["a.go","b.go"],"packet":{"reviewContext":{"mode":"whole-repo"}}}`
}

func TestReasoningProviderContractsMatchFrozenRegistry(t *testing.T) {
	contracts := ReasoningProviderContracts()
	if len(contracts) != 17 {
		t.Fatalf("provider contract count = %d, want 17", len(contracts))
	}
	for _, c := range contracts {
		if c.ProviderID == "" || c.Contract == "" {
			t.Fatalf("blank frozen contract: %#v", c)
		}
		if got, ok := reasoningContractFor(c.ProviderID); !ok || got != c {
			t.Fatalf("registry lookup mismatch for %q", c.ProviderID)
		}
	}
	_, file, _, _ := runtime.Caller(0)
	registryRaw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "src", "registry", "providers.json"))
	if err != nil {
		t.Fatalf("read real provider registry: %v", err)
	}
	var registry struct {
		Providers []struct {
			ID     string `json:"id"`
			Runner struct {
				Contract string `json:"contract"`
			} `json:"runner"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(registryRaw, &registry); err != nil {
		t.Fatalf("decode real provider registry: %v", err)
	}
	for _, want := range contracts {
		found := false
		for _, got := range registry.Providers {
			if got.ID == want.ProviderID {
				found = true
				if got.Runner.Contract != want.Contract {
					t.Errorf("%s contract = %q, want %q", want.ProviderID, got.Runner.Contract, want.Contract)
				}
				break
			}
		}
		if !found {
			t.Errorf("%s missing from real provider registry", want.ProviderID)
		}
	}
}

func TestDecodeReasoningInvocationValid(t *testing.T) {
	inv, err := DecodeReasoningInvocation([]byte(validReasoningInvocationJSON()))
	if err != nil {
		t.Fatalf("valid invocation rejected: %v", err)
	}
	if inv.ProviderID != "reasoning.naming" || len(inv.DenominatorPaths) != 2 || len(inv.Packet) == 0 {
		t.Fatalf("decoded invocation lost bound fields: %#v", inv)
	}
}

func TestDecodeReasoningInvocationRejectsUnknownOmittedAndContradictory(t *testing.T) {
	cases := map[string]string{
		"unknown provider":       strings.Replace(validReasoningInvocationJSON(), `"reasoning.naming"`, `"reasoning.nope"`, 1),
		"omitted packet":         strings.Replace(validReasoningInvocationJSON(), `,"packet":{"reviewContext":{"mode":"whole-repo"}}`, "", 1),
		"contradictory contract": strings.Replace(validReasoningInvocationJSON(), `"audit-lens-naming-v1"`, `"audit-lens-security-v1"`, 1),
		"duplicate packet key":   strings.Replace(validReasoningInvocationJSON(), `"reviewContext":{"mode":"whole-repo"}`, `"reviewContext":{"mode":"whole-repo","mode":"changed"}`, 1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeReasoningInvocation([]byte(raw)); err == nil {
				t.Fatal("invalid invocation accepted")
			}
		})
	}
}

func TestReasoningReceiptChallengeChecksResultState(t *testing.T) {
	result := []byte(`{"schema_version":1,"provider":"reasoning.naming","applicable":true,"required":true,"status":"failed","complete":false,"findings":[],"coverage_gaps":[],"degradation":[],"details":{}}`)
	wire, err := DecodeProviderResultWire(result)
	if err != nil {
		t.Fatalf("result fixture: %v", err)
	}
	digest, err := canonicalResultDigest(wire.StrippedRaw)
	if err != nil {
		t.Fatalf("result digest: %v", err)
	}
	receipt := fmt.Sprintf(`{"schemaVersion":1,"kind":"legion-reasoning-receipt","receiptId":"receipt-1","requestId":"request-1","providerId":"reasoning.naming","contract":"contract-1","planDigest":"plan-1","planSignature":"signature-1","repositoryId":"repo-1","inventoryGeneration":"generation-1","inventoryDigest":"inventory-1","denominatorDigest":"denominator-1","denominatorCount":0,"resultDigest":%q,"status":"failed","complete":false,"gaps":[],"authentication":null}`, digest)
	expected := ReceiptExpectation{RequestID: "request-1", ProviderID: "reasoning.naming", RepositoryID: "repo-1", Contract: "contract-1", PlanDigest: "plan-1", PlanSignature: "signature-1", InventoryGeneration: "generation-1", InventoryDigest: "inventory-1", DenominatorDigest: "denominator-1"}
	if err := ChallengeReasoningResult(result, []byte(receipt), expected); err != nil {
		t.Fatalf("matching challenge rejected: %v", err)
	}
	if err := ChallengeReasoningResult(result, []byte(strings.Replace(receipt, `"status":"failed"`, `"status":"complete"`, 1)), expected); err == nil {
		t.Fatal("contradictory receipt accepted")
	}
}
