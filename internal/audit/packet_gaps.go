package audit

// AdjudicatorProviderID is the security adjudication provider id
// (engine/crates/legion-audit/src/native_providers/reasoning/security_adjudication.rs:39).
const AdjudicatorProviderID = "legacy.security.adjudication"

// RequiredPacketGaps ports required_packet_gaps (reasoning/mod.rs:709-812).
// packet is a decoded JSON object (map[string]any from encoding/json); other
// shapes behave as an empty packet. Gaps are returned in Rust emission order.
// The result is never nil.
func RequiredPacketGaps(providerID string, packet map[string]any) []string {
	gaps := []string{}
	root := any(packet)

	if providerID == AdjudicatorProviderID {
		if v, ok := packetField(root, "scannerCandidates"); !ok || v == nil {
			gaps = append(gaps, "scanner-candidates-unavailable")
		}
	}
	if trigger, ok := packetField(root, "triggerEvidence"); ok && trigger != nil {
		if s, _ := packetField(trigger, "binding"); s == "unfrozen" {
			gaps = append(gaps, "trigger-evidence-unfrozen")
		}
		for _, path := range packetStrings(trigger, "unavailablePaths") {
			gaps = append(gaps, "trigger-check-unavailable:"+path)
		}
	}
	for _, omission := range packetArray(root, "excerptCoverage", "omittedPaths") {
		gaps = append(gaps, "reasoning-materialization-omitted:"+
			packetStringOr(omission, "path", "unknown")+":"+
			packetStringOr(omission, "reason", "unknown"))
	}
	for _, path := range packetStrings(root, "excerptCoverage", "truncatedPaths") {
		gaps = append(gaps, "reasoning-materialization-truncated:"+path)
	}
	if v, ok := packetField(root, "part", "overCeiling"); ok && v != nil {
		gaps = append(gaps, "reasoning-materialization-part-ceiling")
	}
	for _, partition := range packetArray(root, "candidateRouting", "partitions") {
		if s, _ := packetField(partition, "status"); s == "domain-review-unavailable" {
			gaps = append(gaps, "candidate-domain-review-unavailable:"+
				packetStringOr(partition, "domain", "unknown"))
		}
	}
	for _, route := range packetArray(root, "candidateRouting", "routes") {
		if s, _ := packetField(route, "status"); s == "domain-review-unavailable" {
			gaps = append(gaps, "candidate-route-unavailable:"+
				packetStringOr(route, "provider", "unknown")+":"+
				packetStringOr(route, "candidateId", "unknown"))
		}
	}
	return gaps
}

// packetField walks object keys; ok is false when any step is absent or not an
// object. A JSON null leaf returns (nil, true).
func packetField(v any, keys ...string) (any, bool) {
	for _, key := range keys {
		obj, isObj := v.(map[string]any)
		if !isObj {
			return nil, false
		}
		next, present := obj[key]
		if !present {
			return nil, false
		}
		v = next
	}
	return v, true
}

func packetArray(v any, keys ...string) []any {
	field, _ := packetField(v, keys...)
	arr, _ := field.([]any)
	return arr
}

// packetStrings returns only the string elements, skipping other types.
func packetStrings(v any, keys ...string) []string {
	var out []string
	for _, item := range packetArray(v, keys...) {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func packetStringOr(v any, key, fallback string) string {
	if field, _ := packetField(v, key); field != nil {
		if s, ok := field.(string); ok {
			return s
		}
	}
	return fallback
}
