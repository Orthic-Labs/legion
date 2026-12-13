package audit

// VerifyRuntimeCalls inspects bounded runtime evidence without treating model
// supplied fields as proof. Authentication is deliberately not attempted: the
// Go API has no trusted epoch-key input and must not read secrets from disk.
// Consequently receipts are returned only as invalid/unverified evidence.
import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxRuntimeCalls = 4096
	maxRuntimeDepth = 64
	maxReceiptBytes = 1 << 20
)

// VerifyRuntimeCalls returns a Rust-compatible diagnostic map. It never emits
// a verified call: authenticating a runtime receipt requires host epoch-key
// custody, which is intentionally outside this read-only API.
func VerifyRuntimeCalls(run string) (map[string]any, error) {
	root, err := regularDir(run)
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"status": "not-run", "accountingRoot": root, "count": 0,
		"receiptCount": 0, "nativeReservationCount": nil,
		"calls": []any{}, "errors": []string{},
	}
	var calls []any
	var errs []string
	seenCall, seenReceipt, seenReservation := map[string]bool{}, map[string]bool{}, map[string]bool{}
	entries, runs := 0, 0
	err = walkRuntime(root, 0, &entries, &runs, seenCall, seenReceipt, seenReservation, &calls, &errs)
	if err != nil {
		errs = append(errs, err.Error())
	}
	if len(calls) > 0 || entries > 0 {
		// A syntactically plausible receipt is still not evidence until its MAC
		// has been checked by a trusted host integration.
		errs = append(errs, "runtime receipts are unverified: trusted epoch-key input is required")
	}
	result["count"], result["receiptCount"], result["calls"], result["errors"] = len(calls), entries, calls, errs
	if len(errs) > 0 || entries > 0 {
		result["status"] = "invalid"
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

func readRuntimeJSON(path string, limit int64) (map[string]any, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > limit {
		return nil, errors.New("runtime JSON must be a bounded regular nonsymlink file")
	}
	b, err := os.ReadFile(path)
	if err != nil || int64(len(b)) > limit {
		return nil, errors.New("runtime JSON could not be read within bound")
	}
	var v map[string]any
	if json.Unmarshal(b, &v) != nil {
		return nil, errors.New("runtime JSON is malformed")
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

func walkRuntime(run string, depth, entries, runs *int, calls, receipts, reservations map[string]bool, out *[]any, errs *[]string) error {
	if depth >= maxRuntimeDepth {
		return errors.New("runtime accounting traversal exceeds 64-run bound")
	}
	if *runs >= maxRuntimeCalls {
		return errors.New("runtime accounting exceeds 4096-run bound")
	}
	*runs++
	if _, err := regularDir(run); err != nil {
		return err
	}
	dir := filepath.Join(run, "runtime-calls")
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("runtime-calls must be a regular nonsymlink directory")
		}
		items, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var paths []string
		for _, item := range items {
			if strings.EqualFold(filepath.Ext(item.Name()), ".json") {
				paths = append(paths, item.Name())
			}
		}
		sort.Strings(paths)
		for _, name := range paths {
			*entries++
			if *entries > maxRuntimeCalls {
				return errors.New("runtime-calls exceeds 4096-entry bound")
			}
			receipt, err := readRuntimeJSON(filepath.Join(dir, name), maxReceiptBytes)
			if err != nil {
				*errs = append(*errs, "runtime call "+name+": "+err.Error())
				continue
			}
			if !onlyKeys(receipt, map[string]bool{"schemaVersion": true, "kind": true, "callId": true, "authorization": true, "observation": true, "execution": true, "requestDigest": true, "snapshotKey": true, "modelAction": true, "initialContext": true, "budget": true, "strictNoRetry": true}) {
				*errs = append(*errs, "runtime call "+name+": unknown runtime receipt field")
				continue
			}
			callID, ok := boundedString(receipt["callId"], 512)
			res, _ := receipt["authorization"].(map[string]any)
			reservation, okRes := boundedString(res["reservationId"], 512)
			obs, _ := receipt["observation"].(map[string]any)
			usage, okUsage := obs["usage"].(map[string]any)
			if !onlyKeys(usage, map[string]bool{"reservationId": true, "receiptId": true, "inputTokens": true, "outputTokens": true, "cachedInputTokens": true, "retryTokens": true, "thinkingTokens": true, "failed": true}) {
				*errs = append(*errs, "runtime call "+name+": unknown usage field")
				continue
			}
			receiptID, okReceipt := boundedString(usage["receiptId"], 512)
			if !ok || !okRes || !okUsage || !okReceipt {
				*errs = append(*errs, "runtime call "+name+": runtime call identity/usage missing or invalid")
				continue
			}
			if calls[callID] || receipts[receiptID] || reservations[reservation] {
				*errs = append(*errs, "runtime call "+name+": duplicate call, receipt or reservation ID")
				continue
			}
			calls[callID], receipts[receiptID], reservations[reservation] = true, true, true
			*out = append(*out, map[string]any{"callId": callID, "receiptRun": run, "verification": "unverified"})
		}
	} else if !os.IsNotExist(err) {
		return errors.New("runtime directory is unreadable")
	}
	child := filepath.Join(run, "followup")
	if _, err := os.Lstat(child); err == nil {
		if err := walkRuntime(child, depth+1, entries, runs, calls, receipts, reservations, out, errs); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return errors.New("runtime followup is unreadable")
	}
	return nil
}
