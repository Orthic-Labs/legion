package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	registryRaw, err := os.ReadFile(filepath.Join("..", "..", "src", "registry", "providers.json"))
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
