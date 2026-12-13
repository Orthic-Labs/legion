package audit

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const lensProjectionEncoding = "audit-packet-reference-v1"

// validateLensProjection validates Rust review_runtime::projection::evidence
// and returns its exact projected packet. raw is the nested projection value.
func validateLensProjection(request ReasoningInvocation, raw any) (map[string]any, error) {
	evidence, ok := raw.(map[string]any)
	if !ok || evidence == nil {
		return nil, fmt.Errorf("projection: evidence must be an object")
	}
	if evidence["encoding"] != lensProjectionEncoding {
		return nil, fmt.Errorf("projection: unsupported encoding")
	}
	if !lensExactKeys(evidence, "encoding", "manifest", "packet", "projectedPacketBytes", "logicalReconstructedPacketBytes") {
		return nil, fmt.Errorf("projection: unexpected evidence fields")
	}
	packet, ok := evidence["packet"].(map[string]any)
	if !ok || packet == nil {
		return nil, fmt.Errorf("projection: packet must be an object")
	}
	manifest, ok := evidence["manifest"].(map[string]any)
	if !ok || manifest == nil {
		return nil, fmt.Errorf("projection: manifest must be an object")
	}
	if !lensExactKeys(manifest, "reference", "omittedPointers", "referencedMaterialDelivered") {
		return nil, fmt.Errorf("projection: unexpected manifest fields")
	}
	logical, err := decodeDeliveryPacket(request.Packet)
	if err != nil {
		return nil, fmt.Errorf("projection: logical packet: %w", err)
	}
	want, omitted := projectLensPacket(logical, request)
	if !sameDeliveryJSON(packet, want) {
		return nil, fmt.Errorf("projection: packet differs from allowlisted projection")
	}
	if !sameDeliveryJSON(manifest["omittedPointers"], omitted) || manifest["referencedMaterialDelivered"] != false {
		return nil, fmt.Errorf("projection: manifest differs from allowlisted omissions")
	}
	ref, ok := manifest["reference"].(map[string]any)
	if !ok || ref == nil || ref["encoding"] != lensProjectionEncoding || ref["pointer"] != "/request" {
		return nil, fmt.Errorf("projection: malformed reference")
	}
	if !lensExactKeys(ref, "encoding", "artifact", "pointer", "invocationDigest", "packetDigest") {
		return nil, fmt.Errorf("projection: unexpected reference fields")
	}
	wantRef := map[string]any{"encoding": lensProjectionEncoding, "artifact": lensPacketArtifact(request), "pointer": "/request"}
	invocationDigest, err := canonicalResultDigest(marshalRuntimeJSON(lensInvocationValue(request)))
	if err != nil {
		return nil, fmt.Errorf("projection: invocation digest: %w", err)
	}
	packetDigest, err := canonicalResultDigest(request.Packet)
	if err != nil {
		return nil, fmt.Errorf("projection: packet digest: %w", err)
	}
	wantRef["invocationDigest"], wantRef["packetDigest"] = invocationDigest, packetDigest
	if !sameDeliveryJSON(ref, wantRef) {
		return nil, fmt.Errorf("projection: reference does not bind invocation")
	}
	projectedBytes, err := canonicalResultJSON(marshalRuntimeJSON(packet))
	if err != nil {
		return nil, fmt.Errorf("projection: projected bytes: %w", err)
	}
	logicalBytes, err := canonicalResultJSON(request.Packet)
	if err != nil {
		return nil, fmt.Errorf("projection: logical bytes: %w", err)
	}
	if !sameDeliveryNumber(evidence["projectedPacketBytes"], uint64(len(projectedBytes))) || !sameDeliveryNumber(evidence["logicalReconstructedPacketBytes"], uint64(len(logicalBytes))) {
		return nil, fmt.Errorf("projection: byte accounting mismatch")
	}
	return packet, nil
}

func projectLensPacket(in map[string]any, request ReasoningInvocation) (map[string]any, []any) {
	out := cloneLensMap(in)
	omitted := []string{}
	if request.SchemaVersion == 1 && request.Kind == ReasoningInvocationKind {
		for key, expected := range map[string]any{"schemaVersion": 1, "kind": ReasoningInvocationKind} {
			if sameDeliveryJSON(in[key], expected) {
				delete(out, key)
				omitted = append(omitted, "/"+key)
			}
		}
	}
	for _, pair := range []struct{ key, value string }{{"provider", request.ProviderID}, {"contract", request.Contract}} {
		if out[pair.key] == pair.value {
			delete(out, pair.key)
			omitted = append(omitted, "/"+pair.key)
		}
	}
	removeLensFields(out, "", []string{"binding", "inventoryRef", "candidateRouting"}, nil, &omitted)
	if review, ok := out["reviewContext"].(map[string]any); ok {
		removeLensFields(review, "/reviewContext", []string{"snapshotManifest", "sourceRepository"}, nil, &omitted)
		if snapshot, ok := review["snapshot"].(map[string]any); ok {
			removeLensFields(snapshot, "/reviewContext/snapshot", []string{"sourceRepository", "executionRoot", "baselineRoot"}, nil, &omitted)
			if h, ok := review["head"].(string); ok && h != "" && snapshot["head"] == h {
				delete(snapshot, "head")
				omitted = append(omitted, "/reviewContext/snapshot/head")
			}
		}
		if baseline, ok := review["baseline"].(map[string]any); ok {
			removeLensFields(baseline, "/reviewContext/baseline", []string{"root"}, nil, &omitted)
		}
		if graph, ok := review["graphContext"].(map[string]any); ok {
			removeLensFields(graph, "/reviewContext/graphContext", []string{"scopedBytesDigest", "coveredFilesDigest", "resolverConfigDigest", "artifact"}, nil, &omitted)
			if p, ok := graph["projection"].(map[string]any); ok {
				removeLensFields(p, "/reviewContext/graphContext/projection", []string{"selectedPathsDigest", "recordCounts", "fullContextRef"}, nil, &omitted)
			}
			if b, ok := graph["blastRadius"].(map[string]any); ok {
				removeLensFields(b, "/reviewContext/graphContext/blastRadius", []string{"scopedBytesDigest", "coveredFilesDigest", "resolverConfigDigest"}, nil, &omitted)
			}
		}
	}
	removeLensFieldsAt(out, "/excerptCoverage", []string{"denominatorCount", "bundle", "reviewSetDigest", "reviewSetCount", "promotedCount", "displacedCount", "unpromotedCount", "promotionRef", "effectiveReviewSetDigest", "promotionDigest", "declaredUnsampledCount", "excludedCount", "aliasedPaths"}, &omitted)
	removeLensFieldsAt(out, "/part", []string{"total", "requiredParts", "pathsDigest", "overCeiling", "indexFile"}, &omitted)
	removeLensFieldsAt(out, "/reviewContext/graphContext", []string{"scopedBytesDigest", "coveredFilesDigest", "resolverConfigDigest", "artifact"}, &omitted)
	selected := map[string]bool{}
	if rows, ok := in["excerpts"].([]any); ok {
		for _, row := range rows {
			if m, ok := row.(map[string]any); ok {
				if p, ok := m["path"].(string); ok {
					selected[p] = true
				}
			}
		}
	}
	for _, path := range []string{"sourceSides", "triggerEvidence/sourceSides"} {
		if m, ok := lensPointer(out, "/"+path).(map[string]any); ok {
			changed := false
			for k := range m {
				if !selected[k] {
					delete(m, k)
					changed = true
				}
			}
			if changed {
				omitted = append(omitted, "/"+path)
			}
		}
	}
	if trigger, ok := out["triggerEvidence"].(map[string]any); ok {
		for _, field := range []string{"evidencePaths", "unavailablePaths", "mandatoryWitnessPaths"} {
			if rows, ok := trigger[field].([]any); ok {
				n := len(rows)
				kept := rows[:0]
				for _, row := range rows {
					if p, ok := row.(string); ok && selected[p] {
						kept = append(kept, row)
					}
				}
				if n != len(kept) {
					trigger[field] = kept
					omitted = append(omitted, "/triggerEvidence/"+field)
					if field == "unavailablePaths" {
						trigger["unavailableOutsidePacket"] = true
					}
				}
			}
		}
	}
	removeLensFieldsAt(out, "/triggerEvidence", []string{"checkedPathsDigest", "inventoryDigest", "digest"}, &omitted)
	removeLensFieldsAt(out, "/lensPlan", []string{"patternCardApplicability"}, &omitted)
	if plan, ok := out["lensPlan"].(map[string]any); ok {
		if cards, ok := plan["patternCards"].([]any); ok {
			lens, _ := plan["lens"].(string)
			for i, row := range cards {
				if card, ok := row.(map[string]any); ok {
					p := fmt.Sprintf("/lensPlan/patternCards/%d", i)
					if card["ownerLens"] == lens {
						delete(card, "ownerLens")
						omitted = append(omitted, p+"/ownerLens")
					}
					if _, exists := card["pairedCases"]; exists {
						delete(card, "pairedCases")
						omitted = append(omitted, p+"/pairedCases")
					}
					if lensCanonicalCardVersion(card["id"], card["version"]) {
						delete(card, "version")
						omitted = append(omitted, p+"/version")
					}
					if la, ok := card["languageApplicability"].(map[string]any); ok && lensCanonicalJSTSCard(card["id"], card["applicability"]) && sameDeliveryJSON(la, map[string]any{"languages": []any{"javascript", "typescript"}}) {
						delete(card, "languageApplicability")
						omitted = append(omitted, p+"/languageApplicability")
					}
				}
			}
		}
	}
	if rows, ok := out["excerpts"].([]any); ok {
		for i, row := range rows {
			if m, ok := row.(map[string]any); ok && m["redacted"] == false {
				if rr, ok := m["redactedRanges"].([]any); ok && len(rr) == 0 {
					if c, ok := m["redaction"].(map[string]any); ok && len(c) == 4 {
						zero := true
						for _, k := range []string{"lines", "pemBlocks", "multilineSecrets", "continuationLines"} {
							zero = zero && sameDeliveryNumber(c[k], 0)
						}
						if zero {
							delete(m, "redaction")
							omitted = append(omitted, fmt.Sprintf("/excerpts/%d/redaction", i))
						}
					}
				}
			}
		}
	}
	sort.Strings(omitted)
	outList := make([]any, len(omitted))
	for i, p := range omitted {
		outList[i] = p
	}
	return out, outList
}

func lensCanonicalJSTSCard(id, applicability any) bool {
	s, _ := id.(string)
	a, _ := applicability.(string)
	return map[string]string{
		"supabase-single-missing-row-response":             "Supabase/PostgREST JS/TS `.single()` by request-derived ID.",
		"environment-read-before-config-loader":            "Node.js JS/TS: process.env & dotenv/process.loadEnvFile/manual setup.",
		"react-render-state-and-eager-initializer-effects": "React function components in JSX/TSX.",
		"qwik-server-client-serialization":                 "Qwik/Qwik City components, routeLoader$/routeAction$/server$ and useStore/useSignal state.",
		"qwik-resumability-closure-capture":                "Qwik $()/component$/useTask$/useVisibleTask$ closures and useStore/useSignal contents.",
		"qwik-loader-action-validation":                    "Qwik City routeAction$/routeLoader$/server$ handlers or endpoints that read request-derived input.",
		"react-state-effect-ownership":                     "React function components with useEffect/useLayoutEffect that set state, subscribe, or fetch.",
	}[s] == a
}

func lensCanonicalCardVersion(id, version any) bool {
	s, _ := id.(string)
	v, _ := version.(string)
	if v != "1" {
		return false
	}
	switch s {
	case "return-key-consumer-migration", "interactive-state-derived-output", "upsert-replay-workflow-state", "migration-later-object-order", "postgres-definer-searchpath-and-public-execute", "supabase-single-missing-row-response", "qualified-function-create-unqualified-comment", "environment-read-before-config-loader", "react-render-state-and-eager-initializer-effects", "promise-all-independent-partial-effects", "qwik-server-client-serialization", "qwik-resumability-closure-capture", "qwik-loader-action-validation", "react-state-effect-ownership", "secret-serialization-through-logs-and-telemetry", "commerce-money-and-inventory-invariants", "webhook-idempotency-and-verification-order", "tenant-authorization-scope", "swift-actor-reentrancy-stale-state", "swift-task-cancellation-ignored", "swift-closure-retain-cycle", "kotlin-cancellation-swallowed", "android-lifecycle-scope-and-context-leak", "compose-state-ownership-and-side-effects", "rust-async-blocking-call", "rust-async-cancellation-safety", "rust-unsafe-invariant-evidence", "tauri-ipc-command-boundary", "tauri-capability-scope-breadth", "tauri-deeplink-and-update-trust", "rust-gui-per-frame-work", "migration-expand-contract-rollout", "version-gated-api-without-minimum-guard", "config-key-drift-between-code-and-environments", "a11y-interactive-name-role-keyboard", "privacy-collection-consent-and-disclosure", "outbound-call-timeout-and-retry-bound", "release-debug-surface-shipped", "component-decomposition-recommendation-contract", "ssrf-egress-url-fetch", "http-proxy-cache-smuggling", "auth-session-state-machine", "native-workspace-trust-auto-exec", "ai-memory-rag-poisoning-grounding", "admin-workflow-impersonation-bulk-abuse", "smart-contract-reentrancy-access-oracle", "embedded-firmware-update-debug-keys", "ics-ot-unauthenticated-control-safety":
		return true
	default:
		return false
	}
}

func lensExactKeys(m map[string]any, keys ...string) bool {
	want := make(map[string]bool, len(keys))
	for _, key := range keys {
		want[key] = true
	}
	if len(m) != len(want) {
		return false
	}
	for key := range m {
		if !want[key] {
			return false
		}
	}
	return true
}

func removeLensFields(m map[string]any, parent string, fields []string, keep func(string) bool, omitted *[]string) {
	for _, k := range fields {
		if keep != nil && keep(k) {
			if k == "schemaVersion" || k == "kind" {
				delete(m, k)
				if omitted != nil {
					*omitted = append(*omitted, "/"+k)
				}
			}
			continue
		}
		if _, ok := m[k]; ok {
			delete(m, k)
			if omitted != nil {
				*omitted = append(*omitted, parent+"/"+k)
			}
		}
	}
}
func removeLensFieldsAt(root map[string]any, ptr string, fields []string, omitted *[]string) {
	if m, ok := lensPointer(root, ptr).(map[string]any); ok {
		removeLensFields(m, ptr, fields, nil, omitted)
	}
}
func lensPointer(root map[string]any, ptr string) any {
	if ptr == "" {
		return root
	}
	var v any = root
	for _, p := range strings.Split(strings.TrimPrefix(ptr, "/"), "/") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")]
	}
	return v
}
func lensPacketArtifact(r ReasoningInvocation) string {
	name := r.ProviderID + ".json"
	if p, ok := lensPointer(mustMap(r.Packet), "/part").(map[string]any); ok {
		if n, ok := deliveryUint(p["number"]); ok {
			name = fmt.Sprintf("%s.part-%04d.json", r.ProviderID, n)
		}
	}
	return "lens-packets/" + name
}
func lensInvocationValue(r ReasoningInvocation) map[string]any {
	return map[string]any{"schemaVersion": r.SchemaVersion, "kind": r.Kind, "requestId": r.RequestID, "providerId": r.ProviderID, "contract": r.Contract, "planDigest": r.PlanDigest, "planSignature": r.PlanSignature, "repositoryId": r.RepositoryID, "inventoryGeneration": r.InventoryGeneration, "inventoryDigest": r.InventoryDigest, "denominatorDigest": r.DenominatorDigest, "denominatorCount": r.DenominatorCount, "denominatorPaths": r.DenominatorPaths, "packet": mustMap(r.Packet)}
}
func mustMap(raw []byte) map[string]any { var m map[string]any; _ = json.Unmarshal(raw, &m); return m }
func cloneLensMap(in map[string]any) map[string]any {
	var out map[string]any
	b, _ := json.Marshal(in)
	_ = json.Unmarshal(b, &out)
	return out
}
