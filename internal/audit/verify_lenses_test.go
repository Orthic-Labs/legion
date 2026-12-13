package audit

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestLensReceiptPartBounds(t *testing.T) {
	for _, tc := range []struct {
		number, total string
		ok            bool
	}{
		{"1", "1", true}, {"2", "3", true}, {"0", "2", false}, {"3", "2", false},
		{"1", "4294967296", false}, {"1.5", "2", false}, {"-1", "1", false},
	} {
		_, _, err := lensPartNumbers(map[string]any{"number": json.Number(tc.number), "total": json.Number(tc.total)})
		if (err == nil) != tc.ok {
			t.Errorf("part %s of %s: %v", tc.number, tc.total, err)
		}
	}
	if n, total, err := lensPartNumbers(nil); n != 0 || total != 0 || err != nil {
		t.Fatal("whole-lens packet treated as partitioned")
	}
}

func TestVerifyLensVerdictRequiresRunAndKey(t *testing.T) {
	if _, err := VerifyLensVerdict(filepath.Join(t.TempDir(), "run"), nil, nil); err == nil {
		t.Fatal("accepted missing epoch key")
	}
}

func TestVerifyLensVerdictRequiresExecutionAndReport(t *testing.T) {
	run := t.TempDir()
	key := []byte("test-key")
	plan := marshalRuntimeJSON(map[string]any{"epoch": map[string]any{"digest": domainDigest("legion-audit-epoch:v1", key)}})
	if _, err := VerifyLensVerdict(run, key, plan); err == nil {
		t.Fatal("accepted absent execution/report")
	}
}

func TestLogicalReceiptGroupIdentity(t *testing.T) {
	for _, group := range [][]lensPart{
		{{number: 1, total: 2}, {number: 1, total: 2}},
		{{number: 1, total: 2}, {number: 2, total: 3}},
		{{number: 0, total: 0}, {number: 1, total: 1}},
		{{number: 2, total: 4097}},
	} {
		if bindLensGroup(t.TempDir(), "reasoning.naming", group, nil, nil, nil) == nil {
			t.Fatal("invalid logical receipt set accepted")
		}
	}
}

func TestCandidateContinuationNeverCreditsSourceCoverage(t *testing.T) {
	r := ReasoningInvocation{ProviderID: "reasoning.naming", DenominatorDigest: "d", DenominatorCount: 1, PlanDigest: "p", InventoryDigest: "i"}
	packet := candidatePacket("naming")
	packet["binding"] = map[string]any{"denominatorDigest": "d", "denominatorCount": 1, "planDigest": "p", "inventoryDigest": "i"}
	packet["part"] = map[string]any{"number": 1, "total": 2, "kind": "candidate-context", "paths": []any{}, "continuedPaths": []any{}}
	packet["excerpts"] = []any{}
	excerpt := map[string]any{"basis": "candidate-context"}
	for _, k := range []string{"selectedPaths", "materializedPaths", "examinedPaths", "chunkedPaths", "omittedPaths", "truncatedPaths", "aliasedPaths"} {
		excerpt[k] = []any{}
	}
	packet["excerptCoverage"] = excerpt
	coverage := map[string]any{"examined": 0}
	result := map[string]any{"coverage": coverage, "details": map[string]any{"packetCoverage": excerpt}}
	if !validContinuation(r, packet, result) {
		t.Fatal("valid candidate continuation rejected")
	}
	coverage["examined"] = 1
	if validContinuation(r, packet, result) {
		t.Fatal("credited source evidence for candidate part")
	}
	coverage["examined"] = 0
	excerpt["selectedPaths"] = []any{"other.go"}
	if validContinuation(r, packet, result) {
		t.Fatal("candidate packet also owns source")
	}
}
