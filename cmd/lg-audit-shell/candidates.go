package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/audit"
)

type candidateCounts struct {
	Records    int `json:"records"`
	Matched    int `json:"matched"`
	Mismatched int `json:"mismatched"`
	Unresolved int `json:"unresolved"`
}

func compareCandidates(data []byte, selected []string) (candidateCounts, error) {
	return collectCandidates(data, selected, nil)
}

func collectCandidates(data []byte, selected []string, persisted *[]audit.ShellPersistedRaw) (candidateCounts, error) {
	var items []json.RawMessage
	if !utf8.Valid(data) || json.Unmarshal(data, &items) != nil || items == nil {
		return candidateCounts{}, fmt.Errorf("%w", audit.ErrShellReport)
	}
	counts := candidateCounts{Records: len(items)}
	for ordinal, item := range items {
		anchor, ok := candidateAnchor(item)
		if ok && persisted != nil {
			*persisted = append(*persisted, audit.ShellPersistedRaw{Ordinal: anchor.Ordinal, Raw: anchor.Raw})
		}
		status := audit.ShellEvidenceUnresolved
		if ok && anchor.Ordinal != ordinal {
			status = audit.ShellEvidenceMismatch
		} else if ok {
			status = audit.CompareShellAnchor(anchor, selected).Status
			if status == audit.ShellEvidenceMatch {
				status = verifyCandidateEvidence(item, anchor)
			}
		}
		switch status {
		case audit.ShellEvidenceMatch:
			counts.Matched++
		case audit.ShellEvidenceMismatch:
			counts.Mismatched++
		default:
			counts.Unresolved++
		}
	}
	return counts, nil
}

// Only root-based ShellCheck candidates are comparable here. An unsupported
// base or missing provenance can never establish a match.
func verifyCandidateEvidence(item json.RawMessage, a audit.ShellAnchor) string {
	fields, _ := objectFields(item)
	source, _ := objectFields(fields["source"])
	var evidence []map[string]json.RawMessage
	if json.Unmarshal(fields["evidence"], &evidence) != nil || len(evidence) != 1 {
		return audit.ShellEvidenceUnresolved
	}
	d := audit.ShellDigestAnchor{Raw: a.Raw, Ordinal: a.Ordinal}
	var path, tool, rule string
	var line uint64
	if json.Unmarshal(source["tool"], &tool) != nil || tool != "shellcheck" ||
		json.Unmarshal(source["ruleId"], &rule) != nil ||
		json.Unmarshal(fields["id"], &d.CandidateID) != nil || d.CandidateID == "" ||
		json.Unmarshal(source["rawFindingDigest"], &d.RawFindingDigest) != nil || d.RawFindingDigest == "" ||
		json.Unmarshal(evidence[0]["rawFindingDigest"], &d.EvidenceDigest) != nil || d.EvidenceDigest == "" ||
		json.Unmarshal(evidence[0]["path"], &path) != nil || json.Unmarshal(evidence[0]["line"], &line) != nil {
		return audit.ShellEvidenceUnresolved
	}
	if _, err := audit.ShellRawDigest(a.Raw); err != nil {
		return audit.ShellEvidenceUnresolved
	}
	if rule != a.Rule || path != a.Path || line != a.Line || len(audit.VerifyShellDigests(d)) != 0 {
		return audit.ShellEvidenceMismatch
	}
	return audit.ShellEvidenceMatch
}

func candidateAnchor(item json.RawMessage) (audit.ShellAnchor, bool) {
	var a audit.ShellAnchor
	fields, ok := objectFields(item)
	if !ok {
		return a, false
	}
	source, ok := objectFields(fields["source"])
	if !ok {
		return a, false
	}
	pathRaw, hasPath := fields["path"]
	lineRaw, hasLine := fields["line"]
	ruleRaw, hasRule := fields["ruleId"]
	ordRaw, hasOrd := source["recordOrdinal"]
	raw, hasRaw := source["raw"]
	if !hasPath || !hasLine || !hasRule || !hasOrd || !hasRaw || !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) {
		return a, false
	}
	if !isNull(pathRaw) && json.Unmarshal(pathRaw, &a.Path) != nil {
		return a, false
	}
	if !isNull(lineRaw) {
		line, err := strconv.ParseUint(string(lineRaw), 10, 64)
		if err != nil {
			return a, false
		}
		a.Line = line
	}
	if json.Unmarshal(ruleRaw, &a.Rule) != nil || a.Rule == "" {
		return a, false
	}
	ordinal, err := strconv.Atoi(string(ordRaw))
	if err != nil {
		return a, false
	}
	a.Ordinal = ordinal
	a.Raw = raw
	return a, true
}

func objectFields(data json.RawMessage) (map[string]json.RawMessage, bool) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(trimmed, &fields) != nil {
		return nil, false
	}
	return fields, true
}

func isNull(data json.RawMessage) bool {
	return string(bytes.TrimSpace(data)) == "null"
}
