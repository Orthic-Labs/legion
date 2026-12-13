package audit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
)

// FindingHistoryEvidence is supplied by an authenticated host adapter. This package never opens the host ledger/store.
type FindingHistoryEvidence struct{ Report, Ledger, Store []byte }
type FindingHistoryResult struct {
	KnownFindingIDs, OpenFindingIDs, ReportFindingIDs []string
	Consistent, CustodyProven                         bool
	Gaps                                              []string
}

// CheckFindingHistoryEvidence checks strict report/ledger/store identity consistency. It cannot prove host custody.
func CheckFindingHistoryEvidence(e FindingHistoryEvidence) (FindingHistoryResult, error) {
	var out FindingHistoryResult
	if len(e.Report) == 0 || len(e.Ledger) == 0 || len(e.Store) == 0 {
		out.Gaps = []string{"finding-history-custody-unverified"}
		return out, errors.New("finding-history evidence requires report, ledger and store bytes")
	}
	report, err := reportFindingIDs(e.Report)
	if err != nil {
		return out, fmt.Errorf("report: %w", err)
	}
	known, open, err := parseFindingHistoryLedger(e.Ledger)
	if err != nil {
		return out, fmt.Errorf("ledger: %w", err)
	}
	storeKnown, storeOpen, err := parseFindingHistoryStore(e.Store)
	if err != nil {
		return out, fmt.Errorf("store: %w", err)
	}
	out.ReportFindingIDs, out.KnownFindingIDs, out.OpenFindingIDs = report, known, open
	if !sameStringSet(known, storeKnown) || !sameStringSet(open, storeOpen) {
		out.Gaps = append(out.Gaps, "finding-history-store-mismatch")
	}
	if !containsAll(known, report) {
		out.Gaps = append(out.Gaps, "finding-history-report-mismatch")
	}
	out.Gaps = append(out.Gaps, "finding-history-custody-unverified")
	out.Consistent = len(out.Gaps) == 1
	return out, nil
}

func reportFindingIDs(raw []byte) ([]string, error) {
	var d struct {
		Findings []json.RawMessage `json:"findings"`
	}
	if err := strictJSON(raw, &d); err != nil {
		return nil, err
	}
	if d.Findings == nil {
		return nil, errors.New("missing findings array")
	}
	return findingIDs(d.Findings, "report findings")
}
func parseFindingHistoryLedger(raw []byte) ([]string, []string, error) {
	var d struct {
		SchemaVersion uint32   `json:"schemaVersion"`
		Known         []string `json:"knownFindingIds"`
		Open          []string `json:"openFindingIds"`
	}
	if err := strictJSON(raw, &d); err != nil {
		return nil, nil, err
	}
	var fields map[string]json.RawMessage
	if err := strictJSON(raw, &fields); err != nil || fields["knownFindingIds"] == nil || fields["openFindingIds"] == nil {
		return nil, nil, errors.New("ledger requires knownFindingIds and openFindingIds arrays")
	}
	if d.SchemaVersion != 1 || d.Known == nil || d.Open == nil {
		return nil, nil, errors.New("unsupported schemaVersion")
	}
	k, err := canonicalIDs(d.Known)
	if err != nil {
		return nil, nil, err
	}
	o, err := canonicalIDs(d.Open)
	if err != nil {
		return nil, nil, err
	}
	if !containsAll(k, o) {
		return nil, nil, errors.New("openFindingIds contains unknown id")
	}
	return k, o, nil
}
func parseFindingHistoryStore(raw []byte) ([]string, []string, error) {
	latest := map[string]json.RawMessage{}
	s := bufio.NewScanner(bytes.NewReader(raw))
	s.Buffer(make([]byte, 1024), 64<<20)
	for line := 1; s.Scan(); line++ {
		b := bytes.TrimSpace(s.Bytes())
		if len(b) == 0 {
			continue
		}
		var d map[string]json.RawMessage
		if err := strictJSON(b, &d); err != nil {
			return nil, nil, fmt.Errorf("line %d: %w", line, err)
		}
		if err := validateFindingSnapshot(d); err != nil {
			return nil, nil, fmt.Errorf("line %d: %w", line, err)
		}
		id, err := nonEmptyString(d["id"])
		if err != nil {
			return nil, nil, fmt.Errorf("line %d id: %w", line, err)
		}
		st, err := nonEmptyString(d["status"])
		if err != nil {
			return nil, nil, fmt.Errorf("line %d status: %w", line, err)
		}
		switch st {
		case "open", "resolved", "dismissed", "superseded":
		default:
			return nil, nil, fmt.Errorf("line %d invalid status", line)
		}
		latest[id] = append(json.RawMessage(nil), b...)
	}
	if err := s.Err(); err != nil {
		return nil, nil, err
	}
	k, o := []string{}, []string{}
	for id, b := range latest {
		var d map[string]json.RawMessage
		_ = json.Unmarshal(b, &d)
		k = append(k, id)
		st, _ := nonEmptyString(d["status"])
		if st == "open" {
			o = append(o, id)
		}
	}
	sort.Strings(k)
	sort.Strings(o)
	return k, o, nil
}
func findingIDs(items []json.RawMessage, label string) ([]string, error) {
	ids := make([]string, 0, len(items))
	for i, b := range items {
		var d map[string]json.RawMessage
		if err := strictJSON(b, &d); err != nil {
			return nil, fmt.Errorf("%s %d: %w", label, i, err)
		}
		id, err := nonEmptyString(d["id"])
		if err != nil {
			return nil, fmt.Errorf("%s %d id: %w", label, i, err)
		}
		ids = append(ids, id)
	}
	return canonicalIDs(ids)
}
func canonicalIDs(ids []string) ([]string, error) {
	out := append([]string(nil), ids...)
	for _, id := range out {
		if id == "" {
			return nil, errors.New("id must be non-empty")
		}
	}
	sort.Strings(out)
	for i := 1; i < len(out); i++ {
		if out[i] == out[i-1] {
			return nil, fmt.Errorf("duplicate id %q", out[i])
		}
	}
	return out, nil
}
func nonEmptyString(raw json.RawMessage) (string, error) {
	var s string
	if len(raw) == 0 || json.Unmarshal(raw, &s) != nil || s == "" {
		return "", errors.New("must be non-empty string")
	}
	return s, nil
}
func strictJSON(raw []byte, dst any) error {
	if err := ValidateEvidenceJSON(raw); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	err := dec.Decode(&extra)
	if err == nil {
		return errors.New("trailing JSON")
	}
	if err != io.EOF {
		return err
	}
	return nil
}
func sameStringSet(a, b []string) bool {
	return len(a) == len(b) && containsAll(a, b) && containsAll(b, a)
}
func containsAll(h, n []string) bool {
	set := map[string]bool{}
	for _, v := range h {
		set[v] = true
	}
	for _, v := range n {
		if !set[v] {
			return false
		}
	}
	return true
}

// validateFindingSnapshot mirrors the persistent store before folding.
// An invalid older row cannot be repaired by appending a newer valid row.
func validateFindingSnapshot(d map[string]json.RawMessage) error {
	for _, field := range []string{"schemaVersion", "id", "repositoryId", "scopeId", "auditGeneration", "linkedGraphGeneration", "severity", "category", "title", "evidenceLoci", "confidence", "status", "firstSeenGeneration", "lastSeenGeneration", "firstSeenAt", "lastSeenAt", "provenance"} {
		if _, ok := d[field]; !ok {
			return fmt.Errorf("missing finding field %s", field)
		}
	}
	if string(d["schemaVersion"]) != "1" {
		return errors.New("unsupported finding schema")
	}
	var loci []map[string]json.RawMessage
	if json.Unmarshal(d["evidenceLoci"], &loci) != nil || len(loci) == 0 {
		return errors.New("missing evidence loci")
	}
	for _, locus := range loci {
		var start, end int64
		if _, err := nonEmptyString(locus["path"]); err != nil || json.Unmarshal(locus["startLine"], &start) != nil || json.Unmarshal(locus["endLine"], &end) != nil || start < 1 || end < start {
			return errors.New("invalid evidence locus")
		}
	}
	return nil
}
