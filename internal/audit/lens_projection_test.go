package audit

import (
	"testing"
)

func TestValidateLensProjectionAcceptsExactProjection(t *testing.T) {
	r := ReasoningInvocation{SchemaVersion: 1, Kind: ReasoningInvocationKind, RequestID: "r", ProviderID: "reasoning.naming", Contract: "audit-lens-naming-v1", PlanDigest: "p", PlanSignature: "s", RepositoryID: "repo", InventoryGeneration: "g", InventoryDigest: "i", DenominatorDigest: "d", Packet: []byte(`{"schemaVersion":1,"kind":"legion-reasoning-packet","provider":"reasoning.naming","contract":"audit-lens-naming-v1","excerpts":[{"path":"a.go","chunk":1,"chunks":1,"startLine":1,"endLine":1}]}`)}
	logical, err := decodeDeliveryPacket(r.Packet)
	if err != nil {
		t.Fatal(err)
	}
	packet, omitted := projectLensPacket(logical, r)
	projectedBytes, err := canonicalResultJSON(marshalRuntimeJSON(packet))
	if err != nil {
		t.Fatal(err)
	}
	logicalBytes, err := canonicalResultJSON(r.Packet)
	if err != nil {
		t.Fatal(err)
	}
	invocationDigest, err := canonicalResultDigest(marshalRuntimeJSON(lensInvocationValue(r)))
	if err != nil {
		t.Fatal(err)
	}
	packetDigest, err := canonicalResultDigest(r.Packet)
	if err != nil {
		t.Fatal(err)
	}
	projection := map[string]any{"encoding": lensProjectionEncoding, "manifest": map[string]any{"reference": map[string]any{"encoding": lensProjectionEncoding, "artifact": lensPacketArtifact(r), "pointer": "/request", "invocationDigest": invocationDigest, "packetDigest": packetDigest}, "omittedPointers": omitted, "referencedMaterialDelivered": false}, "packet": packet, "projectedPacketBytes": len(projectedBytes), "logicalReconstructedPacketBytes": len(logicalBytes)}
	if got, err := validateLensProjection(r, projection); err != nil || !sameDeliveryJSON(got, packet) {
		t.Fatalf("projection rejected: %v", err)
	}
}

func TestValidateLensProjectionRejectsByteTamper(t *testing.T) {
	r := ReasoningInvocation{SchemaVersion: 1, Kind: ReasoningInvocationKind, RequestID: "r", ProviderID: "reasoning.naming", Contract: "audit-lens-naming-v1", PlanDigest: "p", PlanSignature: "s", RepositoryID: "repo", InventoryGeneration: "g", InventoryDigest: "i", DenominatorDigest: "d", Packet: []byte(`{"excerpts":[{"path":"a.go","chunk":1,"chunks":1,"startLine":1,"endLine":1}]}`)}
	if _, err := validateLensProjection(r, map[string]any{"encoding": lensProjectionEncoding}); err == nil {
		t.Fatal("expected malformed projection rejection")
	}
}

func TestProjectLensPacketRetainsMismatchedProtocolTags(t *testing.T) {
	r := ReasoningInvocation{SchemaVersion: 1, Kind: ReasoningInvocationKind}
	in := map[string]any{"schemaVersion": 2, "kind": "other-packet"}
	out, omitted := projectLensPacket(in, r)
	if !sameDeliveryJSON(out, in) || len(omitted) != 0 {
		t.Fatalf("mismatched tags were projected away: out=%v omitted=%v", out, omitted)
	}
}

func TestProjectLensPacketRequiresCanonicalCardRules(t *testing.T) {
	r := ReasoningInvocation{}
	in := map[string]any{"lensPlan": map[string]any{"lens": "correctness", "patternCards": []any{
		map[string]any{"id": "react-state-effect-ownership", "version": "2", "applicability": "wrong", "languageApplicability": map[string]any{"languages": []any{"javascript", "typescript"}}},
		map[string]any{"id": "react-state-effect-ownership", "version": "1", "applicability": "React function components with useEffect/useLayoutEffect that set state, subscribe, or fetch.", "languageApplicability": map[string]any{"languages": []any{"javascript", "typescript"}}},
	}}}
	out, _ := projectLensPacket(in, r)
	cards := out["lensPlan"].(map[string]any)["patternCards"].([]any)
	if _, ok := cards[0].(map[string]any)["version"]; !ok {
		t.Fatal("non-canonical card version was removed")
	}
	if _, ok := cards[0].(map[string]any)["languageApplicability"]; !ok {
		t.Fatal("language applicability was removed for non-canonical card")
	}
	if _, ok := cards[1].(map[string]any)["version"]; ok {
		t.Fatal("canonical card version was retained")
	}
	if _, ok := cards[1].(map[string]any)["languageApplicability"]; ok {
		t.Fatal("canonical duplicate language applicability was retained")
	}
}
