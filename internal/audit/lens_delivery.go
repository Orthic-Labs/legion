package audit

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// verifyLensDelivery mirrors reasoning::validate_delivery_evidence. It checks
// transport binding only; delivery is not evidence that a lens reviewed data.
func verifyLensDelivery(request ReasoningInvocation, result map[string]any) error {
	if result == nil {
		return fmt.Errorf("delivery: result is missing")
	}
	details, _ := result["details"].(map[string]any)
	evidence, present := details["deliveryEvidence"]
	complete, _ := result["complete"].(bool)
	if !present {
		if !complete {
			return nil // Legacy partial results may omit transport evidence.
		}
		return fmt.Errorf("complete reasoning result lacks authenticated host delivery evidence")
	}
	e, ok := evidence.(map[string]any)
	if !ok {
		return fmt.Errorf("delivery: evidence must be an object")
	}
	return validateLensDeliveryEvidence(request, e)
}

func validateLensDeliveryEvidence(request ReasoningInvocation, evidence map[string]any) error {
	if !sameDeliveryNumber(evidence["schemaVersion"], 1) ||
		evidence["kind"] != "legion-evidence-delivery" || evidence["source"] != "host-transport" ||
		strings.TrimSpace(stringValue(evidence["receiptId"])) == "" || evidence["requestId"] != request.RequestID ||
		evidence["complete"] != true || evidence["truncated"] != false {
		return fmt.Errorf("delivery: missing or incomplete host delivery evidence")
	}
	digest, err := canonicalResultDigest(request.Packet)
	if err != nil {
		return fmt.Errorf("delivery: packet digest: %w", err)
	}
	packetBytes, err := canonicalResultJSON(request.Packet)
	if err != nil {
		return fmt.Errorf("delivery: packet bytes: %w", err)
	}
	if evidence["packetDigest"] != digest {
		return fmt.Errorf("delivery: evidence does not bind exact packet digest")
	}
	encoding := stringValue(evidence["transportEncoding"])
	if encoding == "" {
		encoding = "literal-packet-v1"
	}
	packet, err := decodeDeliveryPacket(request.Packet)
	if err != nil {
		return fmt.Errorf("delivery: packet: %w", err)
	}
	expected := packet
	if encoding == "audit-packet-reference-v1" || encoding == "shared-audit-packet-reference-v1" {
		expected, err = validateLensProjection(request, evidence["projection"])
		if err != nil {
			return err
		}
		if hasKey(evidence, "deliveredPacketBytes") || !positiveDeliveryBytes(evidence["physicalRequestBytes"]) || !validDeliveryDigest(evidence["physicalRequestDigest"]) ||
			evidence["physicalRequestDigest"] != nestedDelivery(evidence, "host", "physicalRequestDigest") || evidence["physicalRequestBytes"] != nestedDelivery(evidence, "host", "physicalRequestBytes") {
			return fmt.Errorf("delivery: projected delivery must bind physical transport separately")
		}
	} else if encoding != "literal-packet-v1" && encoding != "shared-context-v1" {
		return fmt.Errorf("delivery: unsupported delivery transport encoding")
	}
	if encoding == "literal-packet-v1" && !sameDeliveryNumber(evidence["deliveredPacketBytes"], uint64(len(packetBytes))) {
		return fmt.Errorf("delivery: literal evidence does not bind exact packet bytes")
	}
	if encoding == "shared-context-v1" || encoding == "shared-audit-packet-reference-v1" {
		reconstruction, _ := evidence["reconstruction"].(map[string]any)
		shared, _ := reconstruction["sharedContext"].(map[string]any)
		compact, _ := reconstruction["compactPacket"].(map[string]any)
		if shared == nil || compact == nil {
			return fmt.Errorf("delivery: shared reconstruction is incomplete")
		}
		allowed := map[string]bool{"excerpts": true, "binding": true, "reviewContext": true, "sourceSides": true, "inventoryRef": true, "triggerEvidence": true, "part": true, "excerptCoverage": true, "reportSchemaBody": true, "semanticReviewContract": true, "changeRiskContract": true}
		if _, ok := shared["excerpts"]; !ok {
			return fmt.Errorf("delivery: shared context missing excerpts")
		}
		for field, value := range shared {
			if !allowed[field] || !hasKey(expected, field) || !sameDeliveryJSON(expected[field], value) {
				return fmt.Errorf("delivery: shared context changes packet field %s", field)
			}
		}
		sharedDigest, err := canonicalDeliveryValueDigest(shared)
		if err != nil || evidence["sharedContextDigest"] != sharedDigest || !sameDeliveryNumber(evidence["reconstructedPacketBytes"], uint64(len(mustCanonicalDeliveryJSON(expected)))) || hasKey(evidence, "deliveredPacketBytes") || !positiveDeliveryBytes(evidence["physicalRequestBytes"]) || !validDeliveryDigest(evidence["physicalRequestDigest"]) {
			return fmt.Errorf("delivery: shared physical/logical byte binding invalid")
		}
		restored := cloneDeliveryMap(compact)
		for field, value := range compact {
			reference, isObject := value.(map[string]any)
			ref, ok := reference["$sharedContext"]
			if !ok {
				continue
			}
			if !isObject || !allowed[field] || len(reference) != 1 || ref != field || shared[field] == nil {
				return fmt.Errorf("delivery: shared reference is invalid")
			}
			restored[field] = shared[field]
		}
		if !sameDeliveryJSON(restored, expected) {
			return fmt.Errorf("delivery: shared delivery cannot reconstruct exact original packet")
		}
	}
	return verifyLensDeliveryChunks(request, evidence)
}

func verifyLensDeliveryChunks(request ReasoningInvocation, evidence map[string]any) error {
	items, ok := evidence["chunks"].([]any)
	if !ok {
		return fmt.Errorf("delivery: chunk manifest missing")
	}
	excerpts, _ := decodeDeliveryPacket(request.Packet)
	raw, _ := excerpts["excerpts"].([]any)
	want := make(map[string]bool, len(raw))
	for _, excerpt := range raw {
		m, ok := excerpt.(map[string]any)
		if !ok {
			return fmt.Errorf("delivery: invalid excerpt")
		}
		row := map[string]any{"path": m["path"], "sourceSide": stringOr(m["sourceSide"], "selected"), "chunk": m["chunk"], "chunks": m["chunks"], "startLine": m["startLine"], "endLine": m["endLine"]}
		row["excerptDigest"], _ = canonicalDeliveryValueDigest(m)
		d, err := canonicalDeliveryValueDigest(row)
		if err != nil {
			return err
		}
		if want[d] {
			return fmt.Errorf("delivery: duplicate expected chunk")
		}
		want[d] = true
	}
	seen := map[string]bool{}
	for _, item := range items {
		d, err := canonicalDeliveryValueDigest(item)
		if err != nil {
			return err
		}
		if seen[d] {
			return fmt.Errorf("delivery: duplicate chunk")
		}
		seen[d] = true
	}
	if len(seen) != len(want) {
		return fmt.Errorf("delivery: chunk manifest differs from request")
	}
	for d := range want {
		if !seen[d] {
			return fmt.Errorf("delivery: chunk manifest differs from request")
		}
	}
	return nil
}

func decodeDeliveryPacket(raw []byte) (map[string]any, error) {
	var out map[string]any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if err := d.Decode(&out); err != nil || out == nil {
		return nil, fmt.Errorf("not an object")
	}
	return out, nil
}
func canonicalDeliveryValueDigest(v any) (string, error) {
	return canonicalResultDigest(marshalRuntimeJSON(v))
}
func mustCanonicalDeliveryJSON(v any) []byte {
	b, _ := canonicalResultJSON(marshalRuntimeJSON(v))
	return b
}
func nestedDelivery(m map[string]any, keys ...string) any {
	var v any = m
	for _, key := range keys {
		x, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = x[key]
	}
	return v
}
func positiveDeliveryBytes(v any) bool           { n, ok := deliveryUint(v); return ok && n > 0 }
func sameDeliveryNumber(v any, want uint64) bool { n, ok := deliveryUint(v); return ok && n == want }
func deliveryUint(v any) (uint64, bool) {
	switch n := v.(type) {
	case json.Number:
		x, e := n.Int64()
		return uint64(x), e == nil && x >= 0
	case float64:
		return uint64(n), n >= 0 && n == float64(uint64(n))
	case uint64:
		return n, true
	case int:
		return uint64(n), n >= 0
	default:
		return 0, false
	}
}
func validDeliveryDigest(v any) bool {
	s, ok := v.(string)
	return ok && len(s) == 71 && strings.HasPrefix(s, "sha256:") && lowerHex(s[7:])
}
func stringOr(v any, fallback string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return fallback
}
func sameDeliveryJSON(a, b any) bool {
	return string(mustCanonicalDeliveryJSON(a)) == string(mustCanonicalDeliveryJSON(b))
}
func cloneDeliveryMap(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// Called only after verifying the result MAC, request, packet & epoch binding.
// Host transport evidence takes precedence over the subagent ingest marker.
func verifyIngestDelivery(run string, request ReasoningInvocation, result map[string]any, epoch string) error {
	details, _ := nestedMap(result, "details")
	coverage, _ := nestedMap(details, "packetCoverage")
	if coverage["deliveryMode"] != "subagent-ingest" {
		return verifyLensDelivery(request, result)
	}
	ingest, _ := nestedMap(details, "ingest")
	packet, err := CanonicalEvidenceDigest(request.Packet)
	_, anchors := numberAny(ingest["anchorsVerified"])
	if err != nil || epoch == "" || ingest["host"] != "legion-cli-ingest" || ingest["epochDigest"] != epoch || ingest["packetDigest"] != packet || !anchors {
		return fmt.Errorf("unbound subagent ingest")
	}
	for _, field := range []string{"deliveryEvidence", "adjudicationDeliveryEvidence"} {
		if _, present := details[field]; present {
			return fmt.Errorf("conflicting delivery routes")
		}
	}
	dir := filepath.Join(run, "runtime-delivery")
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil
	}
	dir, err = regularDir(dir)
	if err != nil {
		return fmt.Errorf("invalid runtime delivery directory")
	}
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(request.RequestID)))
	if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
		return fmt.Errorf("runtime delivery cannot use subagent ingest")
	}
	return nil
}
