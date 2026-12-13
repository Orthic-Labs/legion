package audit

import (
	"encoding/json"
	"fmt"
)

// ShellParityFinding is the lossless, provider-facing view of one ShellCheck
// record. Domain follows the Rust scanner router; unknown rules stay unknown.
type ShellParityFinding struct {
	Ordinal          int
	Rule             string
	Domain           string
	Severity         string
	Path             string
	Line             uint64
	Message          string
	Raw              json.RawMessage
	RawFindingDigest string
	CandidateID      string
	Resolved         bool
}

// ShellParityResult translates the native ShellCheck report into the common
// comparison vocabulary. Complete is deliberately never inferred from a
// report: execution and coverage are separate evidence.
type ShellParityResult struct {
	Status   string
	Complete bool
	Findings []ShellParityFinding
	Gaps     []string
}

const (
	ShellParityUnknown  = "unknown"
	ShellParityFindings = "findings"
)

// TranslateShellCheckReport preserves every parsed record, including records
// whose path, line or rule cannot be anchored. It adds the same severity and
// domain used by Rust scanners.rs. Missing evidence remains a gap.
func TranslateShellCheckReport(stdout []byte, selected []string) (ShellParityResult, error) {
	report, err := ParseShellReport(stdout, selected)
	if err != nil {
		return ShellParityResult{}, err
	}
	out := ShellParityResult{Status: ShellParityUnknown}
	for _, rec := range report.Records {
		severity := rec.Level
		if severity == "" {
			severity = "unknown"
		}
		f := ShellParityFinding{
			Ordinal: rec.Ordinal, Rule: rec.Rule, Domain: shellParityDomain(rec.Rule),
			Severity: severity, Path: rec.Path, Line: rec.Line, Message: rec.Message,
			Raw: append(json.RawMessage(nil), rec.Raw...), Resolved: rec.Resolved,
		}
		if f.Message == "" {
			f.Message = "Scanner record requires source inspection"
		}
		if digest, digestErr := ShellRawDigest(rec.Raw); digestErr == nil {
			f.RawFindingDigest = digest
			if id, idErr := ShellCandidateID("", rec.Ordinal, digest); idErr == nil {
				f.CandidateID = id
			}
		} else {
			out.Gaps = append(out.Gaps, fmt.Sprintf("shellcheck-record-%d:non-digestible", rec.Ordinal))
		}
		out.Findings = append(out.Findings, f)
		if !rec.Resolved {
			out.Gaps = append(out.Gaps, fmt.Sprintf("shellcheck-record-%d:%s", rec.Ordinal, rec.Reason))
		}
		if f.Domain == "unknown" {
			out.Gaps = append(out.Gaps, fmt.Sprintf("shellcheck-domain-unknown:%s", f.Rule))
		}
	}
	for _, finding := range out.Findings {
		if finding.Resolved {
			out.Status = ShellParityFindings
			break
		}
	}
	return out, nil
}

func shellParityDomain(rule string) string {
	if len(rule) > 2 && rule[:2] == "SC" {
		ascii := true
		for _, c := range rule[2:] {
			if c < '0' || c > '9' {
				ascii = false
				break
			}
		}
		if ascii {
			return "reliability"
		}
	}
	return "unknown"
}
