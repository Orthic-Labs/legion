package audit

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompareShellCandidatesUsesRecordOrdinalAndRustFields(t *testing.T) {
	raw := json.RawMessage(`{"file":"a.sh","line":3,"code":2086,"message":"m","level":"info"}`)
	digest, _ := ShellRawDigest(raw)
	id, _ := ShellCandidateID("", 7, digest)
	candidate := []byte(`[{"id":"` + id + `","path":"a.sh","line":3,"ruleId":"SC2086","claim":"m","title":"m","domain":"reliability","severityHint":"info","adjudication":"required","anchorKind":"line","anchorStatus":"scanner-reported","evidence":[{"path":"a.sh","line":3,"rawFindingDigest":"` + digest + `"}],"source":{"tool":"shellcheck","ruleId":"SC2086","rawFindingDigest":"` + digest + `","recordOrdinal":7,"raw":` + string(raw) + `}}]`)
	got, err := CompareShellCandidates(candidate, []string{"a.sh"})
	if err != nil || got != (ShellCandidateComparison{Total: 1}) {
		t.Fatalf("got %+v, err %v", got, err)
	}
}

func TestCompareShellCandidatesRejectsMissingRequiredCandidateEvidence(t *testing.T) {
	raw := json.RawMessage(`{"file":"a.sh","line":3,"code":2086,"message":"m","level":"info"}`)
	digest, _ := ShellRawDigest(raw)
	id, _ := ShellCandidateID("", 7, digest)
	base := `[{"id":"` + id + `","path":"a.sh","line":3,"ruleId":"SC2086","claim":"m","title":"m","domain":"reliability","severityHint":"info","adjudication":"required","anchorKind":"line","anchorStatus":"scanner-reported","evidence":[{"path":"a.sh","line":3,"rawFindingDigest":"` + digest + `"}],"source":{"tool":"shellcheck","ruleId":"SC2086","rawFindingDigest":"` + digest + `","recordOrdinal":7,"raw":` + string(raw) + `}}]`
	mutations := []string{
		strings.Replace(base, `"title":"m"`, `"title":null`, 1),
		strings.Replace(base, `"adjudication":"required"`, `"adjudication":null`, 1),
		strings.Replace(base, `"anchorKind":"line"`, `"anchorKind":null`, 1),
		strings.Replace(base, `"evidence":[{"path":"a.sh"`, `"evidence":[{"path":null`, 1),
		strings.Replace(base, `"evidence":[{"path":"a.sh","line":3`, `"evidence":[{"path":"a.sh","line":null`, 1),
	}
	for _, candidate := range mutations {
		got, err := CompareShellCandidates([]byte(candidate), []string{"a.sh"})
		if err != nil || got != (ShellCandidateComparison{Total: 1, Unresolved: 1}) {
			t.Fatalf("got %+v, err %v for %s", got, err, candidate)
		}
	}
}

func TestCompareShellCandidatesDoesNotInventOrderingAcrossResetOrdinals(t *testing.T) {
	raw := json.RawMessage(`{"file":"a.sh","line":3,"code":2086,"message":"m","level":"info"}`)
	digest, _ := ShellRawDigest(raw)
	id, _ := ShellCandidateID("", 0, digest)
	candidate := `{"id":"` + id + `","path":"a.sh","line":3,"ruleId":"SC2086","claim":"m","title":"m","domain":"reliability","severityHint":"info","adjudication":"required","anchorKind":"line","anchorStatus":"scanner-reported","evidence":[{"path":"a.sh","line":3,"rawFindingDigest":"` + digest + `"}],"source":{"tool":"shellcheck","ruleId":"SC2086","rawFindingDigest":"` + digest + `","recordOrdinal":0,"raw":` + string(raw) + `}}`
	for _, sibling := range []string{candidate, `{"source":{"recordOrdinal":0}}`} {
		got, err := CompareShellCandidates([]byte("["+candidate+","+sibling+"]"), []string{"a.sh"})
		if err != nil || got != (ShellCandidateComparison{Total: 2, Unresolved: 2}) {
			t.Fatalf("got %+v, err %v", got, err)
		}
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
