package audit

// ContinuationPlanningBudget authenticates a stopped parent's cumulative
// ledger before exposing capacity to a continuation planner.
import (
	"context"
	"math/big"
	"os"
	"path/filepath"
	"strings"
)

func continuationUint(v any, field string) (uint64, error) {
	if n, ok := uintValue(v); ok {
		return n, nil
	}
	return 0, continuationError("invalid " + field)
}

func continuationAdd(total, value uint64) (uint64, error) {
	if ^uint64(0)-total < value {
		return 0, continuationError("inherited spend overflow")
	}
	return total + value, nil
}

func continuationSummaryMatches(receipt, state map[string]any) bool {
	budget, ok := receipt["budget"].(map[string]any)
	if !ok {
		return false
	}
	summary, ok := budget["budget"].(map[string]any)
	if !ok {
		return false
	}
	reservations, ok := state["reservations"].(map[string]any)
	if !ok {
		return false
	}
	issuances, valid := uintValue(state["issuances"])
	if !valid || issuances != uint64(len(reservations)) || issuances == 0 {
		return false
	}
	totals := map[string]uint64{}
	var cost big.Rat
	places := 0
	add := func(field string, n uint64) bool {
		sum, e := continuationAdd(totals[field], n)
		totals[field] = sum
		return e == nil
	}
	for _, raw := range reservations {
		r, ok := raw.(map[string]any)
		if !ok || r["transportAuthorized"] != true {
			return false
		}
		u, _ := r["usage"].(map[string]any)
		for _, key := range []string{"plannedTokens", "reservedTokens"} {
			n, ok := uintValue(r[key])
			if !ok || !add(key, n) {
				return false
			}
		}
		for _, key := range []string{"inputTokens", "outputTokens", "cachedInputTokens", "retryTokens"} {
			n, ok := uintValue(u[key])
			if !ok || !add(key, n) {
				return false
			}
		}
		if r["retry"] == true {
			totals["retryCalls"]++
		}
		if u["failed"] == true {
			totals["failedCalls"]++
		}
		in, _ := uintValue(u["inputTokens"])
		out, _ := uintValue(u["outputTokens"])
		retry, _ := uintValue(u["retryTokens"])
		limit, ok := uintValue(r["outputTokenLimit"])
		if !ok {
			return false
		}
		var thinking uint64
		if u["thinkingTokens"] != nil {
			thinking, ok = uintValue(u["thinkingTokens"])
			if !ok {
				return false
			}
		}
		reserved, _ := uintValue(r["reservedTokens"])
		used, err := continuationAdd(in, out)
		if err != nil {
			return false
		}
		used, err = continuationAdd(used, retry)
		if err != nil || (used > reserved && !add("actualOverrunTokens", used-reserved)) {
			return false
		}
		text := out - min(out, thinking)
		if text > limit && !add("outputCapOverrunTokens", text-limit) {
			return false
		}
		decimal := normalizeRuntimeCost(stringValue(r["reportedApiCostUsd"]))
		amount, ok := new(big.Rat).SetString(decimal)
		if !ok {
			return false
		}
		_, fraction, _ := strings.Cut(decimal, ".")
		places = max(places, len(fraction))
		cost.Add(&cost, amount)
	}
	if totals["actualOverrunTokens"] == 0 && totals["outputCapOverrunTokens"] == 0 {
		return false
	}
	totalCost := normalizeRuntimeCost(cost.FloatString(places))
	if totalCost == "" {
		return false
	}
	actual := map[string]any{"status": "known"}
	for _, k := range []string{"inputTokens", "outputTokens", "cachedInputTokens", "retryTokens"} {
		actual[k] = totals[k]
		actual["known"+strings.ToUpper(k[:1])+k[1:]] = totals[k]
	}
	pricing := map[string]any{
		"currency": "USD", "basis": "provider-reported API-equivalent cost; not invoice charge", "status": "known",
		"reportedApiEquivalentCostUsd": totalCost, "knownReportedApiEquivalentSubtotalUsd": totalCost,
		"unknownCostCalls": 0, "legacyUnknownCostCalls": 0, "invoiceChargeStatus": "unknown", "invoiceChargeUsd": nil,
	}
	expected := map[string]any{"actual": actual, "cost": pricing, "chargedByTier": state["spent"], "terminalStatus": state["terminalStatus"]}
	for _, field := range []string{"plannedTokens", "reservedTokens", "unknownUsageCalls", "legacyUnknownUsageCalls", "retryCalls", "failedCalls", "actualOverrunTokens", "outputCapOverrunTokens"} {
		expected[field] = totals[field]
	}
	for key, want := range expected {
		if !sameJSON(want, summary[key]) {
			return false
		}
	}
	return true
}

func authenticateContinuationParent(parent string, state map[string]any) error {
	planRaw, err := boundedRead(filepath.Join(parent, "plan.json"), 16<<20)
	if err != nil {
		return continuationError("continuation frozen source snapshot missing")
	}
	key, err := ResolvePlanKey(parent, planRaw)
	defer clear(key)
	if err != nil || VerifySealedPlan(planRaw, key) != nil {
		return continuationError("continuation plan authorization missing")
	}
	plan, err := parseSnapshotPlan(planRaw)
	if err != nil || plan.SnapshotManifest == "" {
		return continuationError("continuation frozen source snapshot missing")
	}
	if _, err = CollectSnapshotInventory(context.Background(), plan.RepositoryID, planRaw); err != nil {
		return continuationError("continuation frozen source snapshot changed")
	}
	reservations, ok := state["reservations"].(map[string]any)
	if !ok {
		return continuationError("parent reservations missing")
	}
	dir := filepath.Join(parent, "runtime-calls")
	if _, err := regularDir(dir); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return continuationError("continuation authenticated call evidence missing")
	}
	authenticated := map[string]map[string]any{}
	finalSummary := false
	for i, entry := range entries {
		if i >= maxRuntimeCalls {
			return continuationError("continuation parent call evidence exceeds bound")
		}
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		receipt, err := boundedRuntimeJSON(filepath.Join(dir, entry.Name()), maxReceiptBytes)
		if err != nil {
			return err
		}
		if _, _, _, id, err := authenticateRuntimeCall(parent, receipt); err != nil {
			return continuationError(err.Error())
		} else {
			if _, exists := authenticated[id]; exists {
				return continuationError("duplicate parent reservation authentication")
			}
			authenticated[id] = receipt
		}
		if continuationSummaryMatches(receipt, state) {
			finalSummary = true
		}
	}
	for id, raw := range reservations {
		reservation, ok := raw.(map[string]any)
		if !ok {
			return continuationError("parent reservation malformed")
		}
		receipt, exists := authenticated[id]
		if !exists {
			return continuationError("parent reservation lacks authenticated runtime call")
		}
		auth, _ := receipt["authorization"].(map[string]any)
		obs, _ := receipt["observation"].(map[string]any)
		if auth == nil || obs == nil {
			return continuationError("missing authorization or observation")
		}
		if !sameJSON(receipt["callId"], reservation["callId"]) || !sameJSON(auth["reservedTokens"], reservation["reservedTokens"]) || !sameJSON(auth["outputTokenLimit"], reservation["outputTokenLimit"]) || !sameJSON(obs["usage"], reservation["usage"]) || !sameJSON(obs["reportedApiEquivalentCostUsd"], reservation["reportedApiCostUsd"]) {
			return continuationError("parent ledger does not match authenticated usage/cost")
		}
		for _, field := range []string{"tier", "retry", "plannedTokens"} {
			if value, present := auth[field]; present && !sameJSON(value, reservation[field]) {
				return continuationError("parent reservation disagrees with authenticated authorization")
			}
		}
		delete(authenticated, id)
	}
	if len(authenticated) != 0 {
		return continuationError("authenticated parent calls missing from cumulative ledger")
	}
	if !finalSummary {
		return continuationError("parent cumulative charge/retry/failure/usage/cost lacks authenticated final reconciliation")
	}
	return nil
}

// ContinuationPlanningBudget returns remaining cumulative capacity for parent.
func ContinuationPlanningBudget(parent string) (map[string]any, error) {
	parent, err := filepath.Abs(parent)
	if err != nil {
		return nil, continuationError("invalid parent path")
	}
	if _, err = regularDir(parent); err != nil {
		return nil, err
	}
	dispatch, dispatchDigest, err := readContinuation(filepath.Join(parent, "lens-dispatch.json"))
	if err != nil {
		return nil, continuationError("continuation dispatch unavailable")
	}
	state, err := boundedRuntimeJSON(filepath.Join(parent, "next-state.json"), 16<<20)
	if err != nil {
		return nil, continuationError("continuation parent state unavailable")
	}
	if stringValue(state["terminalStatus"]) != continuationStop {
		return nil, continuationError("parent lacks incomplete budget-overrun authorization")
	}
	if err := authenticateContinuationParent(parent, state); err != nil {
		return nil, err
	}
	if state["kind"] != "legion-audit-next-state" || state["dispatchDigest"] != dispatchDigest || state["continuationDigest"] != nil {
		return nil, continuationError("parent ledger does not bind original dispatch")
	}
	budget, ok := dispatch["reasoningBudget"].(map[string]any)
	if !ok {
		return nil, continuationError("continuation reasoning budget missing")
	}
	version, err := continuationUint(budget["schemaVersion"], "reasoning budget schema")
	if err != nil || version != 2 {
		return nil, continuationError("continuation requires version 2 frozen reasoning budget")
	}
	spent, ok := state["spent"].(map[string]any)
	if !ok {
		return nil, continuationError("missing inherited spend")
	}
	var charged uint64
	for _, raw := range spent {
		n, e := continuationUint(raw, "inherited spend")
		if e != nil {
			return nil, e
		}
		charged, e = continuationAdd(charged, n)
		if e != nil {
			return nil, e
		}
	}
	total, err := continuationUint(budget["totalTokens"], "totalTokens")
	if err != nil {
		return nil, err
	}
	calls, err := continuationUint(budget["maxSeats"], "maxSeats")
	if err != nil {
		return nil, err
	}
	perCall, err := continuationUint(budget["perCallTokens"], "perCallTokens")
	if err != nil {
		return nil, err
	}
	if perCall == 0 {
		return nil, continuationError("continuation per-call allowance must be positive")
	}
	issuances, err := continuationUint(state["issuances"], "issuances")
	if err != nil {
		return nil, err
	}
	remainingTokens := total - min(total, charged)
	remainingCalls := calls - min(calls, issuances)
	if byTokens := remainingTokens / perCall; remainingCalls > byTokens {
		remainingCalls = byTokens
	}
	outputTokens, err := continuationUint(budget["outputTokens"], "outputTokens")
	if err != nil {
		return nil, err
	}
	wave := uint64(16)
	if limits, ok := dispatch["limits"].(map[string]any); ok {
		if n, valid := uintValue(limits["waveWidth"]); valid {
			wave = n
		}
	}
	return map[string]any{"remainingTokens": remainingTokens, "remainingCalls": remainingCalls, "perCallTokens": perCall, "outputTokens": outputTokens, "waveWidth": wave, "originalReasoningBudget": budget}, nil
}
