package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type runtimeReservationLedger struct {
	run          string
	parent       string
	reservations map[string]any
}

// reconcileRuntimeReservations reconciles authenticated runtime projections
// with persisted native reservations. It returns nil only when no accounting
// ledger or authenticated call exists anywhere under root.
func reconcileRuntimeReservations(root string, calls []any) (any, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := regularDir(root); err != nil {
		return nil, err
	}
	ledgers := make([]runtimeReservationLedger, 0, maxRuntimeCalls)
	if err := collectRuntimeReservationLedgers(root, "", 0, &ledgers); err != nil {
		return nil, err
	}
	if len(ledgers) == 0 {
		if len(calls) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("native runtime evidence has no persisted next-state.json accounting ledger")
	}
	type expectedReservation struct {
		runID, callID string
		usage         map[string]any
		cost          any
	}
	expected, owners := map[string]expectedReservation{}, map[string]string{}
	frozen := map[string]any{}
	for _, ledger := range ledgers {
		for id, rawEntry := range ledger.reservations {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("runtime accounting reservation entry malformed")
			}
			if previous, ok := owners[id]; ok {
				if !sameJSON(frozen[id], entry) || previous != ledger.parent {
					return nil, fmt.Errorf("runtime accounting duplicate reservation differs or lacks validated inheritance")
				}
				continue
			}
			owners[id] = ledger.run
			frozen[id] = entry
			if len(frozen) > maxRuntimeCalls {
				return nil, fmt.Errorf("too many runtime reservations")
			}
			if entry["transportAuthorized"] != true || entry["nativeCostRequired"] != true {
				continue
			}
			callID, ok := boundedString(entry["callId"], 512)
			if !ok {
				return nil, fmt.Errorf("runtime accounting reservation callId missing/malformed")
			}
			usage, ok := entry["usage"].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("native accounting reservation invalid: usage missing/malformed")
			}
			if u, ok := boundedString(usage["reservationId"], 512); !ok || u != id {
				return nil, fmt.Errorf("native accounting reservation invalid: reservation ID mismatch")
			}
			if _, ok := boundedString(usage["receiptId"], 512); !ok {
				return nil, fmt.Errorf("native accounting reservation invalid: receipt ID missing/malformed")
			}
			cost := entry["reportedApiCostUsd"]
			if cost != nil {
				if _, ok := cost.(string); !ok {
					return nil, fmt.Errorf("native accounting reservation cost must be exact decimal string or unknown")
				}
			}
			expected[id] = expectedReservation{runID: ledger.run, callID: callID, usage: usage, cost: cost}
		}
	}
	if len(expected) == 0 && len(calls) == 0 {
		return 0, nil
	}
	matched := map[string]bool{}
	for _, raw := range calls {
		call, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("authenticated runtime call projection malformed")
		}
		callID, ok := boundedString(call["callId"], 512)
		if !ok {
			return nil, fmt.Errorf("authenticated runtime call projection callId missing/malformed")
		}
		receiptRun, ok := boundedString(call["receiptRun"], 4096)
		if !ok {
			return nil, fmt.Errorf("authenticated runtime call projection receiptRun missing/malformed")
		}
		receiptRun, err = filepath.Abs(receiptRun)
		if err != nil {
			return nil, err
		}
		usage, ok := call["usage"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("authenticated runtime usage projection malformed")
		}
		reservation, ok := boundedString(usage["reservationId"], 512)
		if !ok {
			return nil, fmt.Errorf("authenticated runtime usage reservation missing/malformed")
		}
		expectedCall, ok := expected[reservation]
		if !ok {
			return nil, fmt.Errorf("authenticated native runtime receipt has no matching native accounting reservation")
		}
		if !runtimeRunDescendsFrom(receiptRun, expectedCall.runID) || expectedCall.callID != callID || !sameJSON(expectedCall.usage, usage) || !sameJSON(expectedCall.cost, call["reportedApiEquivalentCostUsd"]) {
			return nil, fmt.Errorf("authenticated native runtime receipt differs from persisted callId, usage or exact API-equivalent cost")
		}
		if matched[reservation] {
			return nil, fmt.Errorf("duplicate authenticated runtime reservation")
		}
		matched[reservation] = true
	}
	if len(matched) != len(expected) {
		return nil, fmt.Errorf("native accounting reservations missing matching authenticated runtime receipts: %d", len(expected)-len(matched))
	}
	return len(expected), nil
}

func collectRuntimeReservationLedgers(run, parent string, depth int, out *[]runtimeReservationLedger) error {
	if depth >= maxRuntimeDepth {
		return fmt.Errorf("runtime accounting traversal exceeds 64-run bound")
	}
	statePath := filepath.Join(run, "next-state.json")
	if _, err := os.Lstat(statePath); err == nil {
		state, err := boundedRuntimeJSON(statePath, 16<<20)
		if err != nil {
			return fmt.Errorf("runtime accounting state unavailable: %w", err)
		}
		if state["kind"] != "legion-audit-next-state" {
			return fmt.Errorf("runtime accounting state identity invalid")
		}
		version, ok := state["schemaVersion"].(json.Number)
		if !ok || (version.String() != "1" && version.String() != "2") {
			return fmt.Errorf("runtime accounting state identity invalid")
		}
		reservations, ok := state["reservations"].(map[string]any)
		if !ok {
			_, present := state["reservations"]
			if !present && version.String() == "1" && (state["issuances"] == nil || state["issuances"] == json.Number("0")) {
				reservations = map[string]any{}
			} else {
				return fmt.Errorf("runtime accounting reservations missing/malformed")
			}
		}
		*out = append(*out, runtimeReservationLedger{run: run, parent: parent, reservations: reservations})
		if len(*out) > maxRuntimeCalls {
			return fmt.Errorf("runtime accounting exceeds 4096-run bound")
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("runtime accounting state unavailable: %w", err)
	}
	child := filepath.Join(run, "followup")
	if info, err := os.Lstat(child); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("runtime follow-up must be a regular nonsymlink directory")
		}
		if err := collectRuntimeReservationLedgers(child, "", depth+1, out); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("runtime follow-up is unreadable")
	}
	if next, err := runtimeContinuationChild(run); err != nil {
		return err
	} else if next != "" {
		return collectRuntimeReservationLedgers(next, run, depth+1, out)
	}
	return nil
}

func runtimeRunDescendsFrom(run, ancestor string) bool {
	relative, err := filepath.Rel(ancestor, run)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
