package audit

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// VerdictReconstructionInput contains authenticated evidence projections. The
// function is deliberately pure: callers authenticate receipts and journal
// bytes before supplying these values.
type VerdictReconstructionInput struct {
	Receipts                               map[string]map[string]any
	Plan, Execution, StoredReport, Journal map[string]any
	Inventory                              []byte
	Replacements                           map[string]map[string]any
}

// ReconstructVerdict checks stored claims against the original execution,
// then overlays authenticated lens receipts. Persisted provider rows alone
// do not establish independent execution of a deterministic scanner.
func ReconstructVerdict(in VerdictReconstructionInput) (map[string]any, error) {
	ex, stored := in.Execution, in.StoredReport
	ids := providerIDs(in.Plan["providers"])
	rows := anySlice(ex["results"])
	if len(ids) == 0 || len(ids) != len(rows) || !sameJSON(ids, in.Plan["providers"]) || !sameJSON(ids, ex["plannedProviders"]) {
		return nil, errors.New("incomplete or duplicate provider scope")
	}
	if in.Journal["status"] != "verified" {
		return nil, errors.New("verified journal required")
	}
	claims, _ := nestedMap(stored, "claims")
	for reportKey, executionKey := range map[string]string{"selectedLenses": "selectedLenses", "executionPolicy": "executionPolicy", "executionPolicyIdentity": "executionPolicyIdentity", "deterministicLensTagCounts": "deterministicLensTags", "plannedProviders": "plannedProviders", "inventoryGeneration": "generation", "inventoryDigest": "inventoryDigest", "planDigest": "planDigest", "planSignature": "planSignature", "selectedReasoningLenses": "selectedReasoningLenses"} {
		original, exists := ex[executionKey]
		claim, present := claims[reportKey]
		if !exists || !present || !sameJSON(claim, original) {
			return nil, fmt.Errorf("stored %s differs from execution", reportKey)
		}
	}
	seal, _ := nestedMap(in.Plan, "seal")
	if sig, _ := seal["signature"].(string); sig == "" || sig != ex["planSignature"] || seal["digest"] != ex["planDigest"] {
		return nil, errors.New("verdict plan mismatch")
	}
	for _, field := range []string{"selectedLenses", "selectedReasoningLenses", "pendingHost", "coverageNotes"} {
		if !sameJSON(ex[field], stringSlice(ex[field])) || len(stringSet(ex[field])) != len(anySlice(ex[field])) {
			return nil, fmt.Errorf("invalid execution %s", field)
		}
	}
	selected := stringSet(ex["selectedReasoningLenses"])
	pending := stringSet(ex["pendingHost"])
	for id, repl := range in.Replacements {
		if !contains(ids, id) || !pending[id] || !reasoningPacketProviders[id] || repl["provider"] != id {
			return nil, errors.New("unauthorized provider replacement")
		}
	}
	pendingClaims := []any{}
	for _, id := range stringSlice(ex["pendingHost"]) {
		if !contains(ids, id) || !reasoningPacketProviders[id] {
			return nil, errors.New("unexpected pending provider")
		}
		if in.Replacements[id] == nil {
			pendingClaims = append(pendingClaims, map[string]any{"provider": id, "status": "pending-host"})
		}
	}
	if !sameJSON(claims["reasoningLensesPending"], pendingClaims) {
		return nil, errors.New("stored pending providers differ from authenticated receipts")
	}
	notes := stringSet(ex["coverageNotes"])
	inventoryDigest, _ := ex["inventoryDigest"].(string)
	repositoryRoot, _ := in.Plan["repository"].(string)
	gaps := stringSet(ex["gaps"])
	resolved := map[string]bool{}
	inherited := map[string]bool{}
	for _, raw := range rows {
		row, _ := raw.(map[string]any)
		id, _ := row["provider"].(string)
		orig, _ := nestedMap(row, "result")
		if repl, ok := in.Replacements[id]; ok {
			for _, gap := range stringSlice(orig["coverage_gaps"]) {
				resolved[gap] = true
			}
			resolved["reasoning-lens-pending-host:"+id] = true
			if repl["complete"] == true {
				resolved["provider-incomplete:"+id] = true
			}
		} else {
			for _, gap := range stringSlice(orig["coverage_gaps"]) {
				inherited[gap] = true
			}
		}
	}
	for gap := range resolved {
		if !inherited[gap] {
			delete(gaps, gap)
		}
	}
	ran := map[string]bool{}
	findings := map[string]map[string]any{}
	body, _ := nestedMap(in.Plan, "nativePlan", "plan")
	slots := anySlice(body["providers"])
	if len(slots) != len(ids) {
		return nil, errors.New("missing frozen provider denominators")
	}
	completed := 0
	for i, id := range ids {
		row, _ := rows[i].(map[string]any)
		value, _ := nestedMap(row, "result")
		skipped, typed := row["skipped"].(bool)
		if row["provider"] != id || value["provider"] != id || !typed {
			return nil, fmt.Errorf("execution slot %d is invalid", i)
		}
		slot, _ := slots[i].(map[string]any)
		if slot["id"] != id {
			return nil, errors.New("invalid frozen provider order")
		}
		if e := validateVerdictResult(slot, value, skipped, in.Inventory, inventoryDigest, repositoryRoot); e != nil {
			return nil, fmt.Errorf("invalid result for %s: %w", id, e)
		}
		repl, verified := in.Replacements[id]
		if verified {
			value, skipped = repl, false
			if e := validateVerdictResult(slot, value, skipped, in.Inventory, inventoryDigest, repositoryRoot); e != nil {
				return nil, fmt.Errorf("invalid replacement for %s: %w", id, e)
			}
		}
		complete := value["complete"] == true && !skipped && (value["status"] == "complete" || value["status"] == "ok")
		if complete {
			completed++
		} else if value["required"] == true && value["applicable"] == true {
			gaps["provider-incomplete:"+id] = true
		}
		if receipt, ok := in.Receipts[id]; ok {
			if receipt["provider"] != id || receipt["planDigest"] != ex["planDigest"] || !sameJSON(receipt["execution"], row) {
				return nil, fmt.Errorf("execution differs from authenticated receipt for %s", id)
			}
		} else if !verified {
			gaps["provider-execution-unverified:"+id] = true
		}
		for _, gap := range stringSlice(value["coverage_gaps"]) {
			gaps[gap] = true
		}
		details, _ := nestedMap(value, "details")
		if state, _ := nestedString(details, "availability", "state"); state == "unavailable" {
			if reason, ok := nestedString(details, "availability", "reason"); ok {
				notes["unavailable:"+id+":"+reason] = true
			}
		}
		if value["applicable"] == false && details["notApplicableReason"] == "host-declaration-absent" {
			if id == "governance.capability-ownership" {
				notes["ownership-scan-unavailable:no host scan command in a release build"] = true
			} else {
				notes["host-declaration-absent:"+id] = true
			}
		}
		if id == "governance.capability-ownership" && value["required"] == false {
			for _, reason := range stringSlice(value["degradation"]) {
				notes["ownership-scan-degraded:"+reason] = true
			}
		} else {
			for _, reason := range stringSlice(value["degradation"]) {
				gaps["provider-degradation:"+id+":"+reason] = true
			}
		}
		if axis := map[string]string{"reasoning.correctness": "spec", "reasoning.ai-slop": "standards"}[id]; axis != "" {
			status, _ := nestedString(value, "details", "semanticReview", "status")
			if status == "" || status == "unproven" {
				gaps["semantic-review-unproven:"+axis] = true
			}
		}
		if verified && complete {
			for _, lens := range resultDetailsStrings(value, "lensIds") {
				if !selected[lens] {
					return nil, errors.New("unexpected reasoning lens")
				}
				ran[lens] = true
			}
		}
		for _, f := range anySlice(value["findings"]) {
			m, _ := f.(map[string]any)
			key, _ := m["id"].(string)
			if key == "" || findings[key] != nil {
				return nil, errors.New("duplicate or missing provider finding")
			}
			rebuilt, err := reconstructedFinding(id, m, value)
			if err != nil {
				return nil, err
			}
			findings[key] = rebuilt
		}
	}
	for lens := range selected {
		if !ran[lens] {
			gaps["reasoning-lens-pending:"+lens] = true
		}
	}
	if !sameJSON(claims["executedProviderCount"], len(ids)) || !sameJSON(claims["completeProviderCount"], completed) {
		return nil, errors.New("stored provider counts differ from execution")
	}
	if !sameJSON(claims["coverageNotes"], sortedSet(notes)) {
		return nil, errors.New("stored coverage notes differ from execution")
	}
	if !sameJSON(claims["reasoningLensesRan"], sortedSet(ran)) || !sameJSON(claims["lensesRan"], sortedSet(ran)) {
		return nil, errors.New("stored reasoning completion differs from verified receipts")
	}
	storedIDs := map[string]bool{}
	for _, f := range anySlice(stored["findings"]) {
		m, _ := f.(map[string]any)
		key, _ := m["id"].(string)
		if key == "" || storedIDs[key] || findings[key] == nil || !sameJSON(m, findings[key]) {
			return nil, errors.New("stored finding differs from provider evidence")
		}
		storedIDs[key] = true
	}
	if len(storedIDs) != len(findings) {
		return nil, errors.New("stored report omits provider findings")
	}
	// Effect artifacts, advisory classifications and line anchors still need
	// separate proof before this projection can qualify the full report.
	gaps["report-effects-and-anchors-unverified"] = true
	return map[string]any{"status": "incomplete", "clean": false, "findingCount": len(findings), "gaps": sortedSet(gaps), "lensesRan": sortedSet(ran), "pendingLenses": sortedKeys(selected, sortedSet(ran)), "completeProviderCount": completed}, nil
}

func providerIDs(raw any) []string {
	ids := []string{}
	for _, item := range anySlice(raw) {
		switch value := item.(type) {
		case string:
			if value != "" {
				ids = append(ids, value)
			}
		case map[string]any:
			if id, ok := value["id"].(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	}
	return unique(ids)
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for value := range set {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func validateVerdictResult(slot, value map[string]any, skipped bool, inventory []byte, inventoryDigest, repositoryRoot string) error {
	wire, err := DecodeProviderResultWire(marshalRuntimeJSON(value))
	if err != nil {
		return err
	}
	if skipped && (wire.Complete || wire.Status != "cancelled") {
		return errors.New("skipped result must be cancelled")
	}
	required, ok := slot["required"].(bool)
	if !ok || wire.Required != required || (!wire.Applicable && !skipped) {
		return errors.New("provider applicability or requirement differs from frozen plan")
	}
	details, _ := nestedMap(value, "details")
	role, _ := slot["role"].(string)
	candidate := strings.Contains(role, "candidate")
	if candidate && (len(wire.Findings) != 0 || details["adjudicated"] == true) {
		return errors.New("candidate generator cannot adjudicate findings")
	}
	if (candidate || slot["kind"] == "host-service") && (details["selfCertifies"] == true || details["closesFindings"] == true) {
		return errors.New("provider cannot self-certify findings")
	}
	if slot["kind"] == "typed-external-project-tool" && !skipped {
		if err := validateExternalProjection(wire.ProviderID, details, wire.Complete); err != nil {
			return err
		}
	}
	config, _ := nestedMap(slot, "configuration")
	digest, _ := config["denominatorDigest"].(string)
	count, ok := numberAny(config["denominatorCount"])
	if len(wire.Coverage) > 0 && (!ok || !canonicalDigest(digest)) {
		return errors.New("coverage lacks frozen denominator")
	}
	if err := ValidateResultCoverage(wire.Coverage, wire.Complete, wire.Status, wire.Gaps, CoverageExpectation{DenominatorDigest: digest, Expected: count}); err != nil {
		return err
	}
	if !skipped && wire.Applicable && wire.ProviderID == visualProviderID && (wire.Status == "complete" || wire.Status == "partial" || wire.Status == "ok") {
		if err := verifyVisualObservation(repositoryRoot, slot, value, inventory, inventoryDigest); err != nil {
			return err
		}
	}
	if wire.Complete && !skipped && wire.Applicable {
		// Validate affirmative evidence even for reports with zero findings.
		// Absence of findings alone says nothing about dependency coverage.
		if wire.ProviderID == "legacy.stack.rust-outdated" || wire.ProviderID == "legacy.security.python-dependencies" {
			if err := validateExternalProjection(wire.ProviderID, details, true); err != nil {
				return err
			}
		}
		switch wire.ProviderID {
		case "legacy.stack.node-outdated":
			err = verifyNodeOutdatedObservation(repositoryRoot, slot, value, inventory, inventoryDigest)
		case "legacy.stack.rust-outdated":
			err = verifyRustOutdatedObservation(repositoryRoot, slot, value, inventory, inventoryDigest)
		case "legacy.security.python-dependencies":
			err = verifyPythonDependencyObservation(repositoryRoot, slot, value, inventory, inventoryDigest)
		}
		if err != nil {
			return fmt.Errorf("dependency evidence: %w", err)
		}
	}
	if len(wire.Findings) == 0 {
		return nil
	}
	var paths map[string]bool
	if wire.ProviderID != "legacy.visual.core" {
		paths, err = frozenProviderPaths(inventory, inventoryDigest, config)
		if err != nil {
			return fmt.Errorf("finding denominator: %w", err)
		}
	}
	for _, f := range wire.Findings {
		evidence, _ := nestedMap(value, "details", "findingEvidence", f.ID)
		locations, _ := nestedMap(value, "details", "findingLocations")
		anchors, ok := locations[f.ID].([]any)
		if len(evidence) == 0 || !ok {
			return fmt.Errorf("missing evidence or locations for %s", f.ID)
		}
		if wire.ProviderID == "legacy.visual.core" {
			if len(anchors) != 0 || !validVerdictVisual(config, evidence) {
				return fmt.Errorf("invalid visual evidence for %s", f.ID)
			}
			continue
		}
		if len(anchors) == 0 {
			return fmt.Errorf("missing or unproven source for %s", f.ID)
		}
		for _, a := range anchors {
			location, _ := a.(string)
			if pos := strings.LastIndexByte(location, ':'); pos >= 0 {
				location = location[:pos]
			}
			location = strings.ReplaceAll(location, "\\", "/")
			if evidence["mode"] == "history" {
				proof, _ := nestedMap(details, "analysis", "historyProof")
				line, ok := numberAny(evidence["line"])
				if wire.ProviderID != "secrets.current-history" || !ok || location == "" || location != evidence["path"] || a != fmt.Sprintf("%s:%d", location, line) || !verifyHistoryAnchor(repositoryRoot, evidence, proof) {
					return fmt.Errorf("finding %s lacks historical proof", f.ID)
				}
				continue
			}
			if location == "" || !paths[location] {
				return fmt.Errorf("finding %s outside frozen denominator", f.ID)
			}
		}
	}
	return nil
}

func validVerdictVisual(config, evidence map[string]any) bool {
	visual, _ := nestedMap(config, "runner", "visual")
	spec, _ := nestedMap(visual, "spec")
	digest, _ := visual["specDigest"].(string)
	captureID, ok := evidence["captureId"].(string)
	if !ok || !canonicalDigest(digest) || evidence["kind"] != "visual-artifact-difference" || evidence["specDigest"] != digest {
		return false
	}
	if _, ok := nestedMap(evidence, "diff"); !ok {
		return false
	}
	var capture map[string]any
	for _, raw := range anySlice(spec["captures"]) {
		item, _ := raw.(map[string]any)
		if item["id"] == captureID {
			if capture != nil {
				return false
			}
			capture = item
		}
	}
	for role, key := range map[string]string{"actual": "path", "baseline": "baseline"} {
		artifact, _ := nestedMap(evidence, role)
		expected, ok := capture[key].(string)
		hash, _ := artifact["digest"].(string)
		size, valid := numberAny(artifact["bytes"])
		if !ok || artifact["path"] != expected || !canonicalDigest(hash) || !valid || size == 0 {
			return false
		}
		if _, bound := visual["baselines"]; bound && role == "baseline" {
			baselines, _ := nestedMap(visual, "baselines")
			found := false
			for _, raw := range anySlice(baselines["files"]) {
				file, _ := raw.(map[string]any)
				if file["path"] == expected {
					found = file["sha256"] == hash
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}
