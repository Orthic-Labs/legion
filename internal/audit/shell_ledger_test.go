package audit

import (
	"encoding/json"
	"testing"
)

func TestCompareShellLossLedgerReconcilesMultisetAndNullPath(t *testing.T) {
	candidates := json.RawMessage(`[{
  "id":"c1","path":null,"anchorStatus":"unresolved",
  "source":{"recordOrdinal":0,"rawFindingDigest":"d1"}
},{
  "id":"c2","path":"a.sh","anchorStatus":"scanner-reported",
  "source":{"recordOrdinal":0,"rawFindingDigest":"d2"}
}]`)
	ledger := []json.RawMessage{
		json.RawMessage(`{"ordinal":0,"rawFindingDigest":"d1","path":null,"candidateId":"c1","disposition":"retained-unresolved"}`),
		json.RawMessage(`{"ordinal":0,"rawFindingDigest":"d2","path":"a.sh","candidateId":"c2","disposition":"candidate"}`),
	}
	missing, unexpected, err := CompareShellLossLedger(candidates, ledger)
	if err != nil || missing != 0 || unexpected != 0 {
		t.Fatalf("got missing=%d unexpected=%d err=%v", missing, unexpected, err)
	}
}

func TestCompareShellLossLedgerCountsDuplicateAndOrdinalResetKeys(t *testing.T) {
	candidates := json.RawMessage(`[
{"id":"a","path":"a.sh","anchorStatus":"scanner-reported","source":{"recordOrdinal":0,"rawFindingDigest":"same"}},
{"id":"b","path":"b.sh","anchorStatus":"scanner-reported","source":{"recordOrdinal":0,"rawFindingDigest":"same"}}
]`)
	ledger := []json.RawMessage{json.RawMessage(`{"ordinal":0,"rawFindingDigest":"same","path":"a.sh","candidateId":"a","disposition":"candidate"}`)}
	missing, unexpected, err := CompareShellLossLedger(candidates, ledger)
	if err != nil || missing != 1 || unexpected != 0 {
		t.Fatalf("got missing=%d unexpected=%d err=%v", missing, unexpected, err)
	}
}

func TestCompareShellLossLedgerRejectsMalformedRows(t *testing.T) {
	_, _, err := CompareShellLossLedger(json.RawMessage(`[{"id":"c","path":null,"anchorStatus":"unresolved","source":{"recordOrdinal":0,"rawFindingDigest":"d"}}]`), []json.RawMessage{json.RawMessage(`{"ordinal":0,"rawFindingDigest":"d","path":null,"candidateId":"c","disposition":"bad"}`)})
	if err == nil {
		t.Fatal("expected invalid disposition")
	}
}

func TestShellLedgerPreservesSchemaFailureWithoutInventingOrdinal(t *testing.T) {
	candidates := json.RawMessage(`[{"id":"c","ruleId":"shellcheck.output-unresolved","path":null,"line":null,"anchorStatus":"unresolved","source":{"tool":"shellcheck","rawFindingDigest":"d","raw":{}}}]`)
	ledger := []json.RawMessage{json.RawMessage(`{"rawFindingDigest":"d","candidateId":"c","disposition":"retained-unresolved-output"}`)}
	missing, extra, err := CompareShellLossLedger(candidates, ledger)
	if err != nil || missing != 0 || extra != 0 {
		t.Fatalf("%d/%d %v", missing, extra, err)
	}
	missing, extra, err = CompareShellLossLedger(candidates, append(ledger, ledger[0]))
	if err != nil || missing != 0 || extra != 1 {
		t.Fatalf("%d/%d %v", missing, extra, err)
	}
}
