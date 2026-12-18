package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ReasoningAnchor is the immutable source assertion carried by a lens result.
type ReasoningAnchor struct {
	Path string
	Line uint64
	Text string
}

type ReasoningLensFinding struct {
	ID       string
	Anchor   ReasoningAnchor
	Evidence []string
}
type ReasoningLensWithdrawal struct {
	ID       string
	Reason   string
	Disproof ReasoningAnchor
}

// ReasoningLensResult is the trusted-ingest subset of legion-lens-result.
type ReasoningLensResult struct {
	Provider, PacketDigest, PlanDigest string
	Complete                           bool
	Findings                           []ReasoningLensFinding
	Withdrawn                          []ReasoningLensWithdrawal
	Raw                                []byte
}

func DecodeReasoningLensResult(raw []byte) (ReasoningLensResult, error) {
	var out ReasoningLensResult
	if err := ValidateEvidenceJSON(raw); err != nil {
		return out, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return out, err
	}
	for _, k := range []string{"schemaVersion", "kind", "provider", "packetDigest", "planDigest", "complete", "findings", "withdrawn", "verdicts"} {
		if _, ok := top[k]; !ok {
			return out, fmt.Errorf("lens result missing field %q", k)
		}
	}
	if v, err := rawString(top["kind"]); err != nil || v != LENSResultKind {
		return out, errors.New("lens result kind must be legion-lens-result")
	}
	if v, err := rawUint(top["schemaVersion"]); err != nil || v != 1 {
		return out, errors.New("lens result schemaVersion must be 1")
	}
	if out.Provider, _ = rawString(top["provider"]); strings.TrimSpace(out.Provider) == "" {
		return out, errors.New("lens result provider is blank")
	}
	if out.PacketDigest, _ = rawString(top["packetDigest"]); strings.TrimSpace(out.PacketDigest) == "" {
		return out, errors.New("lens result packetDigest is blank")
	}
	if out.PlanDigest, _ = rawString(top["planDigest"]); strings.TrimSpace(out.PlanDigest) == "" {
		return out, errors.New("lens result planDigest is blank")
	}
	var err error
	if out.Complete, err = rawBool(top["complete"]); err != nil || !out.Complete {
		return out, errors.New("lens result must attest complete")
	}
	var findingRaw, withdrawnRaw, verdictRaw []json.RawMessage
	if err := json.Unmarshal(top["findings"], &findingRaw); err != nil {
		return out, fmt.Errorf("findings: %w", err)
	}
	if err := json.Unmarshal(top["withdrawn"], &withdrawnRaw); err != nil {
		return out, fmt.Errorf("withdrawn: %w", err)
	}
	if err := json.Unmarshal(top["verdicts"], &verdictRaw); err != nil {
		return out, fmt.Errorf("verdicts: %w", err)
	}
	_ = verdictRaw // schema-specific adjudication is validated by its owner.
	for i, item := range findingRaw {
		f, err := decodeReasoningFinding(item)
		if err != nil {
			return out, fmt.Errorf("finding %d: %w", i, err)
		}
		out.Findings = append(out.Findings, f)
	}
	for i, item := range withdrawnRaw {
		w, err := decodeReasoningWithdrawal(item)
		if err != nil {
			return out, fmt.Errorf("withdrawn %d: %w", i, err)
		}
		out.Withdrawn = append(out.Withdrawn, w)
	}
	seen := map[string]bool{}
	for _, f := range out.Findings {
		if seen[f.ID] {
			return out, fmt.Errorf("duplicate finding id %q", f.ID)
		}
		seen[f.ID] = true
	}
	out.Raw = append([]byte(nil), raw...)
	return out, nil
}

const LENSResultKind = "legion-lens-result"

func decodeReasoningFinding(raw []byte) (ReasoningLensFinding, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return ReasoningLensFinding{}, err
	}
	id, err := rawString(m["id"])
	if err != nil || strings.TrimSpace(id) == "" {
		return ReasoningLensFinding{}, errors.New("id must be non-empty string")
	}
	a, err := decodeReasoningAnchor(m["anchor"])
	if err != nil {
		return ReasoningLensFinding{}, err
	}
	ev, err := rawStrings(m["evidence"])
	if err != nil || len(ev) == 0 {
		return ReasoningLensFinding{}, errors.New("evidence must be non-empty string array")
	}
	for _, e := range ev {
		if !evidenceLocation(e) {
			return ReasoningLensFinding{}, fmt.Errorf("evidence %q is not file:line", e)
		}
	}
	return ReasoningLensFinding{ID: id, Anchor: a, Evidence: ev}, nil
}

func decodeReasoningWithdrawal(raw []byte) (ReasoningLensWithdrawal, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return ReasoningLensWithdrawal{}, err
	}
	id, err := rawString(m["id"])
	if err != nil || strings.TrimSpace(id) == "" {
		return ReasoningLensWithdrawal{}, errors.New("id must be non-empty string")
	}
	reason, err := rawString(m["reason"])
	if err != nil || strings.TrimSpace(reason) == "" {
		return ReasoningLensWithdrawal{}, errors.New("reason must be non-empty string")
	}
	a, err := decodeReasoningAnchor(m["disproof"])
	if err != nil {
		return ReasoningLensWithdrawal{}, err
	}
	return ReasoningLensWithdrawal{ID: id, Reason: reason, Disproof: a}, nil
}

func decodeReasoningAnchor(raw json.RawMessage) (ReasoningAnchor, error) {
	var m map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &m) != nil {
		return ReasoningAnchor{}, errors.New("anchor must be object")
	}
	p, err := rawString(m["path"])
	if err != nil || !safeReasoningPath(p) {
		return ReasoningAnchor{}, errors.New("anchor path must be safe relative path")
	}
	l, err := rawUint(m["line"])
	if err != nil || l == 0 {
		return ReasoningAnchor{}, errors.New("anchor line must be positive integer")
	}
	t, err := rawString(m["text"])
	if err != nil || strings.TrimSpace(t) == "" {
		return ReasoningAnchor{}, errors.New("anchor text must be non-empty string")
	}
	return ReasoningAnchor{Path: p, Line: l, Text: t}, nil
}

// MinReasoningQuoteRunes is the shortest quote a finding may anchor on, counted after trimming each line.
const MinReasoningQuoteRunes = 12

// ValidateReasoningAnchors checks every quote of a result and stops at the first failure.
func ValidateReasoningAnchors(result ReasoningLensResult, sources map[string][]byte) error {
	for _, f := range result.Findings {
		if err := ValidateReasoningFinding(f, sources); err != nil {
			return fmt.Errorf("finding %s: %w", f.ID, err)
		}
	}
	for _, w := range result.Withdrawn {
		if err := ValidateReasoningWithdrawal(w, sources); err != nil {
			return fmt.Errorf("withdrawn %s: %w", w.ID, err)
		}
	}
	return nil
}

// ValidateReasoningFinding checks one finding's quote and evidence against the frozen sources.
func ValidateReasoningFinding(f ReasoningLensFinding, sources map[string][]byte) error {
	if err := validateReasoningAnchor(f.Anchor, sources); err != nil {
		return err
	}
	if !coversReasoningEvidence(f.Evidence, f.Anchor) {
		return errors.New("evidence does not cover anchor")
	}
	return nil
}

// ValidateReasoningWithdrawal checks the disproof quote of one withdrawn finding.
func ValidateReasoningWithdrawal(w ReasoningLensWithdrawal, sources map[string][]byte) error {
	return validateReasoningAnchor(w.Disproof, sources)
}

// validateReasoningAnchor accepts a quote that equals whole source lines from the named line on, ignoring only leading and trailing space.
func validateReasoningAnchor(a ReasoningAnchor, sources map[string][]byte) error {
	b, ok := sources[a.Path]
	if !ok {
		return errors.New("anchor path is not in frozen sources")
	}
	source := strings.Split(normalizeReasoningNewlines(string(b)), "\n")
	quote := strings.Split(strings.TrimRight(normalizeReasoningNewlines(a.Text), "\n"), "\n")
	trimmed := make([]string, len(quote))
	for i, line := range quote {
		trimmed[i] = strings.TrimSpace(line)
	}
	if trimmed[0] == "" {
		return errors.New("quote starts with a blank line")
	}
	if utf8.RuneCountInString(strings.Join(trimmed, "\n")) < MinReasoningQuoteRunes {
		return fmt.Errorf("quote is shorter than %d characters", MinReasoningQuoteRunes)
	}
	if a.Line == 0 || a.Line > uint64(len(source)) || uint64(len(source))-a.Line < uint64(len(quote)-1) {
		return fmt.Errorf("anchor text does not appear at %s:%d", a.Path, a.Line)
	}
	for i, want := range trimmed {
		if strings.TrimSpace(source[a.Line-1+uint64(i)]) != want {
			return fmt.Errorf("anchor text does not equal whole lines at %s:%d", a.Path, a.Line)
		}
	}
	return nil
}

func normalizeReasoningNewlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func coversReasoningEvidence(evidence []string, a ReasoningAnchor) bool {
	for _, e := range evidence {
		p, n, ok := strings.Cut(e, ":")
		if ok && p == a.Path {
			if x, err := strconv.ParseUint(n, 10, 64); err == nil && x == a.Line {
				return true
			}
			if x, end, ok := strings.Cut(n, "-"); ok {
				start, startErr := strconv.ParseUint(x, 10, 64)
				finish, endErr := strconv.ParseUint(end, 10, 64)
				if startErr == nil && endErr == nil && start > 0 && finish >= start && start <= a.Line && a.Line <= finish {
					return true
				}
			}
		}
	}
	return false
}
func evidenceLocation(s string) bool {
	p, n, ok := strings.Cut(s, ":")
	if !ok || p == "" || n == "" {
		return false
	}
	parts := strings.Split(n, "-")
	for _, x := range parts {
		if x == "" {
			return false
		}
		line, err := strconv.ParseUint(x, 10, 64)
		if err != nil || line == 0 {
			return false
		}
	}
	if len(parts) == 2 {
		start, _ := strconv.ParseUint(parts[0], 10, 64)
		finish, _ := strconv.ParseUint(parts[1], 10, 64)
		if finish < start {
			return false
		}
	}
	return true
}
func safeReasoningPath(s string) bool {
	if s == "" || path.IsAbs(s) || strings.ContainsAny(s, "\\\x00") {
		return false
	}
	for _, part := range strings.Split(s, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
func rawString(r json.RawMessage) (string, error) {
	var s string
	if len(r) == 0 || r[0] != '"' || json.Unmarshal(r, &s) != nil {
		return "", errors.New("expected string")
	}
	return s, nil
}
func rawUint(r json.RawMessage) (uint64, error) {
	if len(r) == 0 || r[0] < '0' || r[0] > '9' {
		return 0, errors.New("expected unsigned integer")
	}
	var n uint64
	if _, err := fmt.Sscan(string(bytes.TrimSpace(r)), &n); err != nil || strconv.FormatUint(n, 10) != string(bytes.TrimSpace(r)) {
		return 0, errors.New("expected unsigned integer")
	}
	return n, nil
}
func rawBool(r json.RawMessage) (bool, error) {
	switch string(r) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, errors.New("expected boolean")
}
func rawStrings(r json.RawMessage) ([]string, error) {
	var x []string
	if len(r) == 0 || r[0] != '[' || json.Unmarshal(r, &x) != nil {
		return nil, errors.New("expected string array")
	}
	return x, nil
}
