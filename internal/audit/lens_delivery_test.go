package audit

import (
	"encoding/json"
	"testing"
)

func deliveryRequestForTest() ReasoningInvocation {
	return ReasoningInvocation{RequestID: "request-1", Packet: json.RawMessage(`{"excerpts":[{"path":"a.go","chunk":1,"chunks":1,"startLine":1,"endLine":1}]}`)}
}

func deliveryEvidenceForTest(t *testing.T, request ReasoningInvocation) map[string]any {
	t.Helper()
	digest, err := canonicalResultDigest(request.Packet)
	if err != nil {
		t.Fatal(err)
	}
	b, err := canonicalResultJSON(request.Packet)
	if err != nil {
		t.Fatal(err)
	}
	packet, e := decodeDeliveryPacket(request.Packet)
	if e != nil {
		t.Fatal(e)
	}
	excerptHash, e := canonicalDeliveryValueDigest(anySlice(packet["excerpts"])[0])
	if e != nil {
		t.Fatal(e)
	}
	return map[string]any{
		"schemaVersion": 1, "kind": "legion-evidence-delivery", "source": "host-transport",
		"receiptId": "receipt-1", "requestId": request.RequestID, "packetDigest": digest,
		"transportEncoding": "literal-packet-v1", "deliveredPacketBytes": len(b),
		"complete": true, "truncated": false,
		"chunks": []any{map[string]any{"path": "a.go", "sourceSide": "selected", "chunk": 1, "chunks": 1, "startLine": 1, "endLine": 1, "excerptDigest": excerptHash}},
	}
}

func TestVerifyLensDeliveryRequiresEvidenceForCompleteResult(t *testing.T) {
	r := deliveryRequestForTest()
	if err := verifyLensDelivery(r, map[string]any{"complete": true, "details": map[string]any{}}); err == nil {
		t.Fatal("expected missing delivery evidence")
	}
	if err := verifyLensDelivery(r, map[string]any{"complete": false}); err != nil {
		t.Fatalf("legacy partial result rejected: %v", err)
	}
}

func TestVerifyLensDeliveryRejectsUnboundEvidence(t *testing.T) {
	r := deliveryRequestForTest()
	e := deliveryEvidenceForTest(t, r)
	e["requestId"] = "other-request"
	if err := verifyLensDelivery(r, map[string]any{"complete": true, "details": map[string]any{"deliveryEvidence": e}}); err == nil {
		t.Fatal("expected request binding failure")
	}
}

func TestLiteralDeliveryExactEvidence(t *testing.T) {
	r := deliveryRequestForTest()
	e := deliveryEvidenceForTest(t, r)
	result := map[string]any{"complete": true, "details": map[string]any{"deliveryEvidence": e}}
	if err := verifyLensDelivery(r, result); err != nil {
		t.Fatal(err)
	}
	e["chunks"] = []any{}
	if verifyLensDelivery(r, result) == nil {
		t.Fatal("accepted lost chunk")
	}
	result["details"] = map[string]any{"adjudicationDeliveryEvidence": map[string]any{}}
	if verifyLensDelivery(r, result) == nil {
		t.Fatal("unverified adjudication accepted")
	}
}

func TestSubagentDeliveryLabelIsNotAuthorization(t *testing.T) {
	request := deliveryRequestForTest()
	details := map[string]any{"packetCoverage": map[string]any{"deliveryMode": "subagent-ingest"}}
	result := map[string]any{"complete": true, "details": details}
	if verifyLensDelivery(request, result) == nil || verifyIngestDelivery(t.TempDir(), request, result, "epoch") == nil {
		t.Fatal("accepted self-declared delivery")
	}
	digest, err := CanonicalEvidenceDigest(request.Packet)
	if err != nil {
		t.Fatal(err)
	}
	details["ingest"] = map[string]any{"host": "legion-cli-ingest", "epochDigest": "epoch", "packetDigest": digest, "anchorsVerified": 0}
	if err := verifyIngestDelivery(t.TempDir(), request, result, "epoch"); err != nil {
		t.Fatal(err)
	}
	details["deliveryEvidence"] = map[string]any{}
	if verifyIngestDelivery(t.TempDir(), request, result, "epoch") == nil {
		t.Fatal("accepted conflicting routes")
	}
}
