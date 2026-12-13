package audit

import "testing"

func candidatePacket(domain string) map[string]any {
	return map[string]any{"candidateContext": []any{map[string]any{
		"findingId": "c1", "provider": "scanner", "rule": "scanner.rule", "severity": "warning", "message": "candidate", "evidenceDigest": "sha256:e", "domain": domain, "path": "a.go",
	}}}
}

func TestVerifyLensCandidatesAcceptsPendingAndSharesIdentity(t *testing.T) {
	seen := map[string]bool{}
	result := map[string]any{"coverage_gaps": []any{"candidate-review-pending:scanner:c1"}, "details": map[string]any{}}
	if err := verifyLensCandidates("reasoning.naming", candidatePacket("naming"), result, seen); err != nil {
		t.Fatal(err)
	}
	if err := verifyLensCandidates("reasoning.naming", candidatePacket("naming"), result, seen); err == nil {
		t.Fatal("duplicate candidate ownership accepted")
	}
}

func TestVerifyLensCandidatesRejectsMisrouteAndUnverifiableGap(t *testing.T) {
	if err := verifyLensCandidates("reasoning.naming", candidatePacket("schema"), map[string]any{"details": map[string]any{}}, map[string]bool{}); err == nil {
		t.Fatal("misrouted candidate accepted")
	}
	if err := verifyLensCandidates("reasoning.naming", candidatePacket("naming"), map[string]any{"details": map[string]any{}}, map[string]bool{}); err == nil {
		t.Fatal("missing pending gap accepted")
	}
}

func TestVerifyLensCandidatesRejectsMalformedDisposition(t *testing.T) {
	packet := candidatePacket("naming")
	result := map[string]any{"details": map[string]any{"candidateDispositions": []any{map[string]any{
		"candidateId": "c1", "provider": "scanner", "evidenceDigest": "sha256:e", "status": "resolved", "reason": "x",
	}}}}
	if err := verifyLensCandidates("reasoning.naming", packet, result, map[string]bool{}); err == nil {
		t.Fatal("unsupported disposition accepted")
	}
}

func TestCandidateOwnershipWithoutReceipt(t *testing.T) {
	seen := map[string]bool{}
	packet := candidatePacket("naming")
	if err := verifyLensCandidates("reasoning.naming", packet, nil, seen); err != nil {
		t.Fatal(err)
	}
	if err := verifyLensCandidates("reasoning.naming", packet, nil, seen); err == nil {
		t.Fatal("duplicate pending ownership")
	}
	row := map[string]any{"candidateId": "c1", "provider": "scanner", "evidenceDigest": "sha256:e", "status": "unresolved", "reason": "missing evidence"}
	result := map[string]any{"details": map[string]any{"candidateDispositions": []any{row, row}}, "coverage_gaps": []any{"candidate-review-pending:scanner:c1"}}
	if verifyLensCandidates("reasoning.naming", packet, result, map[string]bool{}) == nil {
		t.Fatal("duplicate unresolved disposition")
	}
	if verifyLensCandidates("reasoning.naming", map[string]any{}, result, map[string]bool{}) == nil {
		t.Fatal("orphan disposition")
	}
}

func TestCandidateRoutingPreservesExactDomainAndNestedFamilies(t *testing.T) {
	for _, id := range []string{"scanner.security.foo", "scanner.credentials.rule", "legacy.secrets.match"} {
		got, ok := candidateTargetProvider(map[string]any{"provider": id})
		if !ok || got != AdjudicatorProviderID {
			t.Fatal(id, got)
		}
	}
	if _, ok := candidateTargetProvider(map[string]any{"domain": " Naming "}); ok {
		t.Fatal("accepted noncanonical domain")
	}
	packet := candidatePacket("naming")
	delete(packet["candidateContext"].([]any)[0].(map[string]any), "rule")
	if verifyLensCandidates("reasoning.naming", packet, nil, map[string]bool{}) == nil {
		t.Fatal("accepted malformed scanner context")
	}
}
