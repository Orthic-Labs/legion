package audit

import (
	"encoding/json"
	"testing"
)

func TestCompareShellCandidatesUsesRecordOrdinalAndRustFields(t *testing.T) {
	raw := json.RawMessage(`{"file":"a.sh","line":3,"code":2086,"message":"m","level":"info"}`)
	digest, _ := ShellRawDigest(raw)
	id, _ := ShellCandidateID("", 7, digest)
	candidate := []byte(`[{"id":"` + id + `","path":"a.sh","line":3,"ruleId":"SC2086","claim":"m","domain":"reliability","severityHint":"info","anchorStatus":"scanner-reported","evidence":[{"path":"a.sh","line":3,"rawFindingDigest":"` + digest + `"}],"source":{"tool":"shellcheck","ruleId":"SC2086","rawFindingDigest":"` + digest + `","recordOrdinal":7,"raw":` + string(raw) + `}}]`)
	got, err := CompareShellCandidates(candidate, []string{"a.sh"})
	if err != nil || got != (ShellCandidateComparison{Total: 1}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestCompareShellCandidatesKeepsIndistinguishableBatchesUnresolved(t *testing.T) {
	got, err := CompareShellCandidates([]byte(`[{},{}]`), []string{"a.sh"})
	if err != nil || got != (ShellCandidateComparison{Total: 2, Unresolved: 2}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestCompareShellCandidatesRejectsNonArray(t *testing.T) {
	if _, err := CompareShellCandidates([]byte(`null`), nil); err == nil {
		t.Fatal("expected invalid candidate array")
	}
}
