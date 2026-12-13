package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// CompareShellLossLedger reconciles scanner candidates with Rust's loss ledger.
// Keys retain ordinal resets across batches because all five producer fields
// participate in the multiset key; a null path remains an unresolved anchor.
func CompareShellLossLedger(candidates json.RawMessage, ledger []json.RawMessage) (missing, unexpected int, err error) {
	if err := ValidateEvidenceJSON(candidates); err != nil {
		return 0, 0, fmt.Errorf("%w: candidates: %v", ErrShellReport, err)
	}
	var items []json.RawMessage
	if err := json.Unmarshal(candidates, &items); err != nil || items == nil {
		return 0, 0, fmt.Errorf("%w: candidates are not an array", ErrShellReport)
	}
	want := make(map[shellLedgerKey]int, len(items))
	for i, item := range items {
		key, err := shellCandidateLedgerKey(item)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: candidate %d: %v", ErrShellReport, i, err)
		}
		want[key]++
	}
	got := make(map[shellLedgerKey]int, len(ledger))
	for i, item := range ledger {
		if err := ValidateEvidenceJSON(item); err != nil {
			return 0, 0, fmt.Errorf("%w: ledger %d: %v", ErrShellReport, i, err)
		}
		key, err := shellLossLedgerKey(item)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: ledger %d: %v", ErrShellReport, i, err)
		}
		got[key]++
	}
	for key, count := range want {
		if count > got[key] {
			missing += count - got[key]
		}
	}
	for key, count := range got {
		if count > want[key] {
			unexpected += count - want[key]
		}
	}
	return missing, unexpected, nil
}

type shellLedgerKey struct {
	ordinal int
	digest  string
	path    string
	null    bool
	id      string
	dispose string
}

func shellCandidateLedgerKey(raw json.RawMessage) (shellLedgerKey, error) {
	fields, ok := shellObject(raw)
	if !ok {
		return shellLedgerKey{}, fmt.Errorf("candidate is not an object")
	}
	source, ok := shellObject(fields["source"])
	if !ok {
		return shellLedgerKey{}, fmt.Errorf("source is not an object")
	}
	if rule, _ := pwString(fields["ruleId"]); rule == "shellcheck.output-unresolved" {
		tool, _ := pwString(source["tool"])
		status, _ := pwString(fields["anchorStatus"])
		if tool != "shellcheck" || status != "unresolved" || string(fields["path"]) != "null" || string(fields["line"]) != "null" || source["recordOrdinal"] != nil || source["raw"] == nil {
			return shellLedgerKey{}, fmt.Errorf("invalid unresolved output")
		}
		return unresolvedOutputKey(fields["id"], source["rawFindingDigest"])
	}
	ordinal, err := shellLedgerInt(source["recordOrdinal"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("recordOrdinal: %v", err)
	}
	digest, err := shellLedgerString(source["rawFindingDigest"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("rawFindingDigest: %v", err)
	}
	id, err := shellLedgerString(fields["id"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("id: %v", err)
	}
	path, null, err := shellLedgerPath(fields["path"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("path: %v", err)
	}
	status, err := shellLedgerString(fields["anchorStatus"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("anchorStatus: %v", err)
	}
	var disposition string
	switch status {
	case "scanner-reported":
		disposition = "candidate"
	case "unresolved":
		disposition = "retained-unresolved"
	default:
		return shellLedgerKey{}, fmt.Errorf("anchorStatus %q is not a scanner disposition", status)
	}
	return shellLedgerKey{ordinal: ordinal, digest: digest, path: path, null: null, id: id, dispose: disposition}, nil
}

func shellLossLedgerKey(raw json.RawMessage) (shellLedgerKey, error) {
	fields, ok := shellObject(raw)
	if !ok {
		return shellLedgerKey{}, fmt.Errorf("row is not an object")
	}
	if kind, _ := pwString(fields["disposition"]); kind == "retained-unresolved-output" {
		if fields["path"] != nil || fields["ordinal"] != nil {
			return shellLedgerKey{}, fmt.Errorf("unexpected output anchor")
		}
		return unresolvedOutputKey(fields["candidateId"], fields["rawFindingDigest"])
	}
	ordinal, err := shellLedgerInt(fields["ordinal"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("ordinal: %v", err)
	}
	digest, err := shellLedgerString(fields["rawFindingDigest"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("rawFindingDigest: %v", err)
	}
	id, err := shellLedgerString(fields["candidateId"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("candidateId: %v", err)
	}
	path, null, err := shellLedgerPath(fields["path"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("path: %v", err)
	}
	disposition, err := shellLedgerString(fields["disposition"])
	if err != nil {
		return shellLedgerKey{}, fmt.Errorf("disposition: %v", err)
	}
	if disposition != "candidate" && disposition != "retained-unresolved" {
		return shellLedgerKey{}, fmt.Errorf("disposition %q is not a scanner disposition", disposition)
	}
	return shellLedgerKey{ordinal: ordinal, digest: digest, path: path, null: null, id: id, dispose: disposition}, nil
}

func shellLedgerString(raw json.RawMessage) (string, error) {
	var value string
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil || value == "" {
		return "", fmt.Errorf("must be a non-empty string")
	}
	return value, nil
}

func shellLedgerInt(raw json.RawMessage) (int, error) {
	value, ok := parseInt(raw)
	if !ok || value < 0 {
		return 0, fmt.Errorf("must be a non-negative integer")
	}
	return value, nil
}

func shellLedgerPath(raw json.RawMessage) (string, bool, error) {
	if len(raw) == 0 {
		return "", false, fmt.Errorf("must be a string or null")
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", true, nil
	}
	value, err := shellLedgerString(raw)
	return value, false, err
}

func unresolvedOutputKey(idRaw, digestRaw json.RawMessage) (shellLedgerKey, error) {
	id, err := pwID(idRaw)
	if err != nil {
		return shellLedgerKey{}, err
	}
	digest, err := pwID(digestRaw)
	if err != nil {
		return shellLedgerKey{}, err
	}
	return shellLedgerKey{ordinal: -1, id: id, digest: digest, null: true, dispose: "retained-unresolved-output"}, nil
}
