package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	maxRuntimeCalls   = 4096
	maxRuntimeDepth   = 64
	maxReceiptBytes   = 256 << 10
	runtimeCallDomain = "legion-audit-runtime-call:v1"
)

// VerifyRuntimeCalls authenticates host-minted runtime receipts with epoch key
// held in host custody. Receipt contents never select key material.
func VerifyRuntimeCalls(run string) (map[string]any, error) {
	root, err := regularDir(run)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"status": "not-run", "accountingRoot": root, "count": 0, "receiptCount": 0, "nativeReservationCount": nil, "calls": []any{}, "errors": []string{}}
	calls := []any{}
	errs := []string{}
	seenCall, seenReceipt, seenReservation := map[string]bool{}, map[string]bool{}, map[string]bool{}
	entries, runs := runtimeEntryCounts{}, map[string]bool{}
	root, err = runtimeAccountingRoot(root)
	if err == nil {
		result["accountingRoot"] = root
		err = walkRuntime(root, 0, &entries, runs, seenCall, seenReceipt, seenReservation, &calls, &errs)
	}
	if err == nil && len(errs) == 0 {
		result["nativeReservationCount"], err = reconcileRuntimeReservations(root, calls)
		if err == nil && result["nativeReservationCount"] == nil {
			result["nativeReservationCount"] = 0
		}
	}
	if err != nil {
		errs = append(errs, err.Error())
	}
	result["count"], result["receiptCount"], result["calls"], result["errors"] = len(calls), entries.json, calls, errs
	if len(errs) > 0 {
		result["status"] = "invalid"
	} else if len(calls) > 0 {
		result["status"] = "verified"
	}
	return result, nil
}

func regularDir(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("runtime run unavailable: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("runtime run must be a regular nonsymlink directory")
	}
	return filepath.Abs(path)
}
func boundedRuntimeJSON(path string, limit int) (map[string]any, error) {
	b, err := boundedRead(path, limit)
	if err != nil {
		return nil, err
	}
	if ValidateEvidenceJSON(b) != nil {
		return nil, errors.New("runtime JSON is malformed")
	}
	var v map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(b)))
	decoder.UseNumber()
	if decoder.Decode(&v) != nil || v == nil {
		return nil, errors.New("runtime JSON must be an object")
	}
	return v, nil
}
func boundedString(v any, max int) (string, bool) {
	s, ok := v.(string)
	return s, ok && strings.TrimSpace(s) != "" && len(s) <= max
}
func onlyKeys(v map[string]any, allowed map[string]bool) bool {
	for key := range v {
		if !allowed[key] {
			return false
		}
	}
	return true
}
func digestString(v any) bool {
	s, ok := v.(string)
	return ok && len(s) == 71 && strings.HasPrefix(s, "sha256:") && lowerHex(s[7:])
}

type runtimeEntryCounts struct{ all, json int }

func walkRuntime(run string, depth int, entries *runtimeEntryCounts, runs, calls, receipts, reservations map[string]bool, out *[]any, errs *[]string) error {
	if depth >= maxRuntimeDepth {
		return errors.New("runtime accounting traversal exceeds 64-run bound")
	}
	if _, err := regularDir(run); err != nil {
		return err
	}
	canonical, e := filepath.EvalSymlinks(run)
	if e != nil || runs[canonical] || len(runs) >= maxRuntimeCalls {
		return errors.New("runtime accounting duplicate, cycle or run bound exceeded")
	}
	runs[canonical] = true
	dir := filepath.Join(run, "runtime-calls")
	before := len(*out)
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("runtime-calls must be a regular nonsymlink directory")
		}
		f, err := os.Open(dir)
		if err != nil {
			return err
		}
		st, e := f.Stat()
		if e != nil || !os.SameFile(info, st) {
			f.Close()
			return errors.New("runtime directory changed")
		}
		items, err := f.ReadDir(maxRuntimeCalls - entries.all + 1)
		f.Close()
		if err != nil && err != io.EOF {
			return err
		}
		entries.all += len(items)
		if entries.all > maxRuntimeCalls {
			return errors.New("runtime-calls exceeds 4096-entry bound")
		}
		var paths []string
		for _, item := range items {
			if item.Name() != ".json" && filepath.Ext(item.Name()) == ".json" {
				paths = append(paths, item.Name())
			}
		}
		sort.Strings(paths)
		entries.json += len(paths)
		for _, name := range paths {
			receipt, err := boundedRuntimeJSON(filepath.Join(dir, name), maxReceiptBytes)
			if err != nil {
				*errs = append(*errs, "runtime call "+name+": "+err.Error())
				continue
			}
			projected, callID, receiptID, reservation, err := authenticateRuntimeCall(run, receipt)
			if err != nil {
				*errs = append(*errs, "runtime call "+name+": "+err.Error())
				continue
			}
			if calls[callID] || receipts[receiptID] || reservations[reservation] {
				*errs = append(*errs, "runtime call "+name+": duplicate call, receipt or reservation ID")
				continue
			}
			calls[callID], receipts[receiptID], reservations[reservation] = true, true, true
			projected["receiptRun"] = run
			*out = append(*out, projected)
		}
	} else if !os.IsNotExist(err) {
		return errors.New("runtime directory is unreadable")
	}
	var childCalls uint64
	if summary, e := optionalRuntimePlan(filepath.Join(run, "review-runtime.json")); e != nil {
		return e
	} else if summary != nil {
		if summary["kind"] != "legion-audit-runtime" {
			return errors.New("invalid runtime summary identity")
		}
		total := uint64(0)
		if n, exists := summary["calls"]; exists {
			value, ok := n.(json.Number)
			if !ok {
				return errors.New("invalid runtime call count")
			}
			total, e = strconv.ParseUint(value.String(), 10, 64)
			if e != nil {
				return errors.New("invalid runtime call count")
			}
		}
		observed := uint64(0)
		for _, raw := range (*out)[before:] {
			call, _ := raw.(map[string]any)
			process, _ := call["processIdentity"].(map[string]any)
			if id, ok := process["processId"].(json.Number); ok && id != "0" {
				observed++
			}
		}
		if total > observed {
			return errors.New("runtime summary exceeds authenticated process count")
		}
		if sub, ok := summary["followup"].(map[string]any); ok {
			if raw, exists := sub["calls"]; exists {
				n, _ := raw.(json.Number)
				childCalls, e = strconv.ParseUint(n.String(), 10, 64)
				if e != nil {
					return errors.New("invalid runtime follow-up count")
				}
			}
		}
	}
	child := filepath.Join(run, "followup")
	if _, err := os.Lstat(child); err == nil {
		if err := runtimeFollowupBinding(run, child); err != nil {
			return err
		}
		if err := walkRuntime(child, depth+1, entries, runs, calls, receipts, reservations, out, errs); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return errors.New("runtime followup is unreadable")
	}
	if childCalls != 0 {
		for _, raw := range (*out)[before:] {
			call, _ := raw.(map[string]any)
			process, _ := call["processIdentity"].(map[string]any)
			if id, ok := process["processId"].(json.Number); ok && id != "0" && call["receiptRun"] == child {
				childCalls--
				if childCalls == 0 {
					break
				}
			}
		}
		if childCalls > 0 {
			return errors.New("runtime follow-up summary exceeds authenticated child process count")
		}
	}
	if next, err := runtimeContinuationChild(run); err != nil {
		return err
	} else if next != "" {
		return walkRuntime(next, depth+1, entries, runs, calls, receipts, reservations, out, errs)
	}
	return nil
}

func runtimeContinuationChild(run string) (string, error) {
	owner, err := optionalRuntimePlan(filepath.Join(run, continuationActiveFile))
	if err != nil || owner == nil {
		return "", err
	}
	path := stringValue(owner["child"])
	if !filepath.IsAbs(path) {
		return "", errors.New("invalid runtime continuation child")
	}
	child, e := regularDir(path)
	if e != nil {
		return "", e
	}
	lineage, e := ValidateContinuationLineage(child)
	if e != nil || lineage == nil || !samePath(stringValue(lineage["parent"]), run) {
		return "", errors.New("invalid runtime continuation ownership")
	}
	return child, nil
}

func authenticateRuntimeCall(run string, receipt map[string]any) (map[string]any, string, string, string, error) {
	if err := validateRuntimeObservation(receipt); err != nil {
		return nil, "", "", "", err
	}
	if receipt["schemaVersion"] != json.Number("1") || receipt["kind"] != "legion-runtime-call" {
		return nil, "", "", "", errors.New("runtime call schema or kind invalid")
	}
	allowed := map[string]bool{"schemaVersion": true, "kind": true, "callId": true, "seatId": true, "requestDigest": true, "snapshotKey": true, "requestBytes": true, "requestAccounting": true, "initialContext": true, "authorization": true, "observation": true, "modelAction": true, "budget": true, "execution": true, "repairOfCallId": true, "strictNoRetry": true, "authentication": true}
	if !onlyKeys(receipt, allowed) {
		return nil, "", "", "", errors.New("unknown runtime receipt field")
	}
	callID, ok := boundedString(receipt["callId"], 512)
	if !ok || !digestString(receipt["requestDigest"]) || !digestString(receipt["snapshotKey"]) {
		return nil, "", "", "", errors.New("runtime call identity/digest invalid")
	}
	auth, ok := receipt["authorization"].(map[string]any)
	if !ok || auth["authorized"] != true {
		return nil, "", "", "", errors.New("runtime authorization invalid")
	}
	if a, ok := boundedString(auth["callId"], 512); !ok || a != callID {
		return nil, "", "", "", errors.New("runtime authorization call binding invalid")
	}
	reservation, ok := boundedString(auth["reservationId"], 512)
	if !ok {
		return nil, "", "", "", errors.New("runtime reservation ID missing or invalid")
	}
	obs, ok := receipt["observation"].(map[string]any)
	if !ok || obs["physicalRequestDigest"] != receipt["requestDigest"] || !sameJSON(obs["physicalRequestBytes"], receipt["requestBytes"]) {
		return nil, "", "", "", errors.New("runtime physical request binding invalid")
	}
	usage, ok := obs["usage"].(map[string]any)
	if !ok || !onlyKeys(usage, map[string]bool{"reservationId": true, "receiptId": true, "inputTokens": true, "outputTokens": true, "cachedInputTokens": true, "retryTokens": true, "thinkingTokens": true, "failed": true}) {
		return nil, "", "", "", errors.New("runtime usage malformed")
	}
	if u, ok := boundedString(usage["reservationId"], 512); !ok || u != reservation {
		return nil, "", "", "", errors.New("runtime usage reservation differs from authorization")
	}
	receiptID, ok := boundedString(usage["receiptId"], 512)
	if !ok {
		return nil, "", "", "", errors.New("runtime usage receipt ID missing or invalid")
	}
	if _, ok := usage["failed"].(bool); !ok {
		return nil, "", "", "", errors.New("runtime usage failed flag invalid")
	}
	planRaw, err := boundedRead(filepath.Join(run, "plan.json"), 16<<20)
	if err != nil {
		return nil, "", "", "", errors.New("runtime plan unavailable")
	}
	var plan map[string]any
	if ValidateEvidenceJSON(planRaw) != nil || json.Unmarshal(planRaw, &plan) != nil {
		return nil, "", "", "", errors.New("runtime plan malformed")
	}
	epoch, ok := plan["epoch"].(map[string]any)
	if !ok {
		return nil, "", "", "", errors.New("runtime epoch binding missing")
	}
	epochDigest, ok := boundedString(epoch["digest"], 71)
	if !ok || !canonicalDigest(epochDigest) {
		return nil, "", "", "", errors.New("runtime epoch digest invalid")
	}
	ctx, _ := plan["reviewContext"].(map[string]any)
	if !sameJSON(ctx["snapshotKey"], receipt["snapshotKey"]) {
		return nil, "", "", "", errors.New("runtime snapshot binding invalid")
	}
	key, _, err := ResolveVerificationKey(run, planRaw, true)
	if err != nil {
		return nil, "", "", "", errors.New("runtime host epoch key unavailable")
	}
	defer clear(key)
	withoutAuth := cloneMap(receipt)
	delete(withoutAuth, "authentication")
	evidence := redactRuntime(withoutAuth)
	evidence["modelAction"] = boundedAction(receipt["modelAction"])
	if !sameJSON(evidence, withoutAuth) {
		return nil, "", "", "", errors.New("runtime evidence is not in signed diagnostic form")
	}
	message := map[string]any{"schemaVersion": 1, "kind": "legion-audit-runtime-call", "macDomain": runtimeCallDomain, "epochDigest": epochDigest, "callId": callID, "requestDigest": receipt["requestDigest"], "snapshotKey": receipt["snapshotKey"], "evidence": evidence}
	canon, _ := json.Marshal(message)
	canon, err = canonicalResultJSON(canon)
	if err != nil {
		return nil, "", "", "", errors.New("runtime receipt canonicalization failed")
	}
	want := hmac.New(sha256.New, key)
	_, _ = want.Write(canon)
	authn, ok := receipt["authentication"].(map[string]any)
	if !ok || authn["alg"] != "HMAC-SHA256" || authn["epochDigest"] != epochDigest || authn["macDomain"] != runtimeCallDomain {
		return nil, "", "", "", errors.New("runtime authentication binding invalid")
	}
	macText, ok := boundedString(authn["mac"], 128)
	presented, decErr := hex.DecodeString(macText)
	if !ok || decErr != nil || len(presented) != sha256.Size || !hmac.Equal(want.Sum(nil), presented) {
		return nil, "", "", "", errors.New("runtime call MAC invalid")
	}
	return runtimeProjection(receipt, usage), callID, receiptID, reservation, nil
}

func runtimeProjection(receipt, usage map[string]any) map[string]any {
	obs, _ := receipt["observation"].(map[string]any)
	exec, _ := receipt["execution"].(map[string]any)
	text := func(v any) any {
		if s, ok := v.(string); ok {
			return s
		}
		return nil
	}
	boolean := func(v any) any {
		if b, ok := v.(bool); ok {
			return b
		}
		return nil
	}
	var created, models any
	if obs["processCreationTime"] != nil {
		m, _ := obs["processCreationTime"].(map[string]any)
		created = map[string]any{"source": text(m["source"]), "unixSeconds": runtimeUnsigned(m["unixSeconds"]), "nanoseconds": runtimeUnsigned(m["nanoseconds"])}
	}
	if list, ok := obs["observedModels"].([]any); ok {
		kept := []string{}
		for _, item := range list {
			if s, ok := item.(string); ok {
				kept = append(kept, s)
			}
		}
		models = kept
	}
	return map[string]any{
		"callId":          text(receipt["callId"]),
		"execution":       map[string]any{"stage": text(exec["stage"]), "modelTier": text(exec["modelTier"]), "authorizedModel": text(exec["model"])},
		"processIdentity": map[string]any{"processId": runtimeUnsigned(obs["processId"]), "contextId": text(obs["contextId"]), "processCreated": boolean(obs["processCreated"]), "processCreationTicks": runtimeUnsigned(obs["processCreationTicks"]), "processCreationTime": created},
		"usage":           usage, "reportedApiEquivalentCostUsd": text(obs["reportedApiEquivalentCostUsd"]), "observedModels": models, "modelPolicyViolation": text(obs["modelPolicyViolation"]),
	}
}
func runtimeUnsigned(v any) any {
	n, ok := v.(json.Number)
	if !ok {
		return nil
	}
	if _, err := strconv.ParseUint(n.String(), 10, 64); err != nil {
		return nil
	}
	return n
}
func cloneMap(v map[string]any) map[string]any {
	out := make(map[string]any, len(v))
	for k, x := range v {
		out[k] = x
	}
	return out
}
func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
func redactRuntime(v any) map[string]any {
	m, _ := v.(map[string]any)
	out := cloneMap(m)
	for k, x := range out {
		n := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(k, "-", ""), "_", ""))
		if strings.Contains(n, "password") || strings.Contains(n, "secret") || strings.Contains(n, "apikey") || strings.Contains(n, "accesstoken") || strings.Contains(n, "refreshtoken") || strings.Contains(n, "authorization") || strings.Contains(n, "credential") || strings.Contains(n, "privatekey") {
			if _, ok := x.(string); ok {
				out[k] = "[REDACTED]"
				continue
			}
		}
		out[k] = redactValue(x)
	}
	return out
}
func redactValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return redactRuntime(x)
	case []any:
		xs := make([]any, len(x))
		for i := range x {
			xs[i] = redactValue(x[i])
		}
		return xs
	default:
		return x
	}
}
func boundedAction(v any) any {
	m, ok := v.(map[string]any)
	if !ok {
		return map[string]any{"kind": "unavailable"}
	}
	kind, _ := m["kind"].(string)
	if kind == "toolRequest" {
		req, _ := m["toolRequest"].(map[string]any)
		var tool any
		switch req["tool"] {
		case "audit.read_file", "audit.search_code", "audit.list_files", "audit.read_diff", "audit.find_callers":
			tool = req["tool"]
		}
		truncated, _ := m["truncated"].(bool)
		diag := map[string]any{"kind": kind, "toolRequest": map[string]any{"tool": tool, "arguments": redactValue(req["arguments"])}, "truncated": truncated}
		b, _ := json.Marshal(diag)
		if canonical, e := canonicalResultJSON(b); e == nil && len(canonical) <= 8192 {
			return diag
		}
		return map[string]any{"kind": kind, "toolRequest": map[string]any{"tool": nil, "arguments": nil}, "truncated": true}
	}
	if kind == "finalResult" {
		var complete any
		if c, ok := m["complete"].(bool); ok {
			complete = c
		}
		return map[string]any{"kind": kind, "complete": complete, "findingCount": runtimeUnsigned(m["findingCount"])}
	}
	if kind == "other-structured-result" {
		return map[string]any{"kind": kind}
	}
	return map[string]any{"kind": "unavailable"}
}
