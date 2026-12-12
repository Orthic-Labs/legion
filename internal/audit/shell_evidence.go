package audit

import (
	"encoding/json"
	"unicode/utf8"
)

// Sources mirrored here:
//   engine/crates/legion-audit/src/native_providers/security/scanners.rs normalize 325-433, source.raw and source.recordOrdinal at 418

// ShellEvidenceLimitations lists what a CompareShellAnchor result does not prove.
var ShellEvidenceLimitations = []string{
	"a match proves only that the persisted anchor agrees with its own raw record, not that ShellCheck ran or covered the file",
	"the legacy base prefix is not modelled, Path must already be repository-relative like the selected paths",
	"rawFindingDigest, severity and candidate domain are not compared",
}

const (
	ShellEvidenceMatch      = "match"
	ShellEvidenceMismatch   = "mismatch"
	ShellEvidenceUnresolved = "unresolved"
)

const (
	ShellMismatchOrdinal = "invalid-ordinal"
	ShellMismatchRaw     = "invalid-raw"
	ShellMismatchPath    = "path-differs"
	ShellMismatchLine    = "line-differs"
	ShellMismatchRule    = "rule-differs"
	ShellMismatchNoPath  = "path-without-raw-path"
)

// ShellAnchor is the persisted candidate anchor: path and line are the
// candidate fields (empty and zero when persisted as null), Rule is ruleId, and
// Ordinal and Raw are source.recordOrdinal and source.raw.
type ShellAnchor struct {
	Path    string
	Line    uint64
	Rule    string
	Ordinal int
	Raw     json.RawMessage
}

// ShellEvidence is the comparison result. Record is the raw record re-derived
// from Raw and kept even when it does not match or stays unresolved.
type ShellEvidence struct {
	Status     string
	Mismatches []string
	Record     ShellRecord
}

// CompareShellAnchor re-derives path, line and rule from the persisted raw
// record under the selected scope and compares them to the persisted anchor.
// It never certifies coverage, an unresolved record stays unresolved and any
// disagreement is a mismatch.
func CompareShellAnchor(a ShellAnchor, selected []string) ShellEvidence {
	want := make(map[string]bool, len(selected))
	for _, p := range selected {
		want[p] = true
	}
	var out ShellEvidence
	if a.Ordinal < 0 {
		out.Mismatches = append(out.Mismatches, ShellMismatchOrdinal)
	}
	if len(a.Raw) == 0 || !json.Valid(a.Raw) || !utf8.Valid(a.Raw) || rejectUnpairedEscapes(a.Raw) != nil {
		out.Mismatches = append(out.Mismatches, ShellMismatchRaw)
		out.Status = ShellEvidenceMismatch
		out.Record = ShellRecord{Ordinal: a.Ordinal, Raw: a.Raw, Reason: ShellReasonNoFile}
		return out
	}
	rec := shellRecord(a.Ordinal, a.Raw, want)
	out.Record = rec
	switch {
	case rec.Path != "":
		if a.Path != rec.Path {
			out.Mismatches = append(out.Mismatches, ShellMismatchPath)
		}
	case a.Path != "" && (rec.Reason == ShellReasonNoFile || rec.Reason == ShellReasonUnsafePath):
		out.Mismatches = append(out.Mismatches, ShellMismatchNoPath)
	}
	if a.Line != rec.Line {
		out.Mismatches = append(out.Mismatches, ShellMismatchLine)
	}
	if a.Rule != rec.Rule {
		out.Mismatches = append(out.Mismatches, ShellMismatchRule)
	}
	switch {
	case len(out.Mismatches) > 0:
		out.Status = ShellEvidenceMismatch
	case rec.Resolved:
		out.Status = ShellEvidenceMatch
	default:
		out.Status = ShellEvidenceUnresolved
	}
	return out
}
