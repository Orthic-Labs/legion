package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// ShellCandidateComparison counts comparisons against persisted Rust
// scanner candidates. It makes no execution or coverage claim.
type ShellCandidateComparison struct {
	Total      int
	Unresolved int
	Different  int
}

// CompareShellCandidates compares a complete persisted candidates array with
// its source records. Source recordOrdinal is authoritative; array position is
// deliberately ignored. Ambiguous duplicate ordinals stay unresolved.
func CompareShellCandidates(raw json.RawMessage, selected []string) (ShellCandidateComparison, error) {
	var items []json.RawMessage
	if ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &items) != nil || items == nil {
		return ShellCandidateComparison{}, fmt.Errorf("%w: candidates are not an array", ErrShellReport)
	}
	out := ShellCandidateComparison{Total: len(items)}
	ordinals := make(map[int]int)
	anchors := make([]candidateParts, len(items))
	for i, item := range items {
		anchors[i], _ = parseShellCandidate(item)
		if anchors[i].ok {
			ordinals[anchors[i].ordinal]++
		}
	}
	wanted := selectedSet(selected)
	for i := range items {
		c := anchors[i]
		if !c.ok || ordinals[c.ordinal] > 1 {
			out.Unresolved++
			continue
		}
		status := compareShellCandidate(c, wanted)
		switch status {
		case ShellEvidenceMismatch:
			out.Different++
		case ShellEvidenceUnresolved:
			out.Unresolved++
		}
	}
	return out, nil
}

type candidateParts struct {
	ok       bool
	fields   map[string]json.RawMessage
	source   map[string]json.RawMessage
	evidence map[string]json.RawMessage
	path     string
	line     uint64
	rule     string
	ordinal  int
	raw      json.RawMessage
}

func parseShellCandidate(item json.RawMessage) (candidateParts, bool) {
	var c candidateParts
	var ok bool
	if c.fields, ok = shellObject(item); !ok {
		return c, false
	}
	if c.source, ok = shellObject(c.fields["source"]); !ok {
		return c, false
	}
	var evidence []map[string]json.RawMessage
	if json.Unmarshal(c.fields["evidence"], &evidence) != nil || len(evidence) != 1 {
		return c, false
	}
	c.evidence = evidence[0]
	pathRaw, pathOK := c.fields["path"]
	lineRaw, lineOK := c.fields["line"]
	ruleRaw, ruleOK := c.fields["ruleId"]
	ordRaw, ordOK := c.source["recordOrdinal"]
	c.raw, ok = c.source["raw"]
	if !pathOK || !lineOK || !ruleOK || !ordOK || !ok || !bytes.HasPrefix(bytes.TrimSpace(c.raw), []byte("{")) {
		return candidateParts{}, false
	}
	if string(pathRaw) != "null" && json.Unmarshal(pathRaw, &c.path) != nil {
		return candidateParts{}, false
	}
	if string(lineRaw) != "null" {
		if c.line, ok = parseUint(lineRaw); !ok {
			return candidateParts{}, false
		}
	}
	if json.Unmarshal(ruleRaw, &c.rule) != nil || c.rule == "" {
		return candidateParts{}, false
	}
	if c.ordinal, ok = parseInt(ordRaw); !ok {
		return candidateParts{}, false
	}
	c.ok = true
	return c, true
}

func compareShellCandidate(c candidateParts, wanted map[string]bool) string {
	if c.ordinal < 0 {
		return ShellEvidenceUnresolved
	}
	rec := shellRecord(c.ordinal, c.raw, wanted)
	if !rec.Resolved {
		return ShellEvidenceUnresolved
	}
	if rec.Path != c.path || rec.Line != c.line || rec.Rule != c.rule {
		return ShellEvidenceMismatch
	}
	if _, err := ShellRawDigest(c.raw); err != nil {
		return ShellEvidenceUnresolved
	}
	fields := c.fields
	source := c.source
	var tool, sourceRule, digest, evidenceDigest, id, domain, severity, claim, status string
	if json.Unmarshal(source["tool"], &tool) != nil || tool != "shellcheck" ||
		json.Unmarshal(source["ruleId"], &sourceRule) != nil || sourceRule != c.rule ||
		json.Unmarshal(source["rawFindingDigest"], &digest) != nil || digest == "" ||
		json.Unmarshal(c.evidence["rawFindingDigest"], &evidenceDigest) != nil || evidenceDigest == "" ||
		json.Unmarshal(fields["id"], &id) != nil || id == "" ||
		json.Unmarshal(fields["domain"], &domain) != nil ||
		json.Unmarshal(fields["severityHint"], &severity) != nil ||
		json.Unmarshal(fields["claim"], &claim) != nil ||
		json.Unmarshal(fields["anchorStatus"], &status) != nil {
		return ShellEvidenceUnresolved
	}
	if base, present := source["base"]; present {
		var s string
		if json.Unmarshal(base, &s) != nil || s != "" {
			return ShellEvidenceMismatch
		}
	}
	wantSeverity := rec.Level
	if wantSeverity == "" {
		wantSeverity = "unknown"
	}
	wantStatus := "scanner-reported"
	if !rec.Resolved {
		wantStatus = "unresolved"
	}
	d := ShellDigestAnchor{Raw: c.raw, RawFindingDigest: digest, EvidenceDigest: evidenceDigest, Ordinal: c.ordinal, CandidateID: id}
	if c.rule != rec.Rule || domain != shellParityDomain(rec.Rule) || severity != wantSeverity || claim != rec.Message || status != wantStatus ||
		len(VerifyShellDigests(d)) != 0 || c.evidencePathDiffers() {
		return ShellEvidenceMismatch
	}
	return ShellEvidenceMatch
}

func (c candidateParts) evidencePathDiffers() bool {
	var p string
	if json.Unmarshal(c.evidence["path"], &p) != nil || p != c.path {
		return true
	}
	line, ok := parseUint(c.evidence["line"])
	return !ok || line != c.line
}

func shellObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var out map[string]json.RawMessage
	err := json.Unmarshal(trimmed, &out)
	return out, err == nil && out != nil
}

func parseInt(raw json.RawMessage) (int, bool) {
	n, err := strconv.ParseInt(string(bytes.TrimSpace(raw)), 10, 64)
	return int(n), err == nil && int64(int(n)) == n
}

func parseUint(raw json.RawMessage) (uint64, bool) {
	n, err := strconv.ParseUint(string(bytes.TrimSpace(raw)), 10, 64)
	return n, err == nil
}

func selectedSet(selected []string) map[string]bool {
	out := make(map[string]bool, len(selected))
	for _, p := range selected {
		out[p] = true
	}
	return out
}
