package legioncli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/audit"
	"io"
	"math"
	"os"
	"strings"
)

const maxQualityItems = 10000
const maxQualityText = 4096
const maxQualityCount = uint64(1000000000)

func runQuality(args []string, out, errOut io.Writer, jsonOut bool) int {
	if len(args) < 1 || args[0] != "summarize" {
		fmt.Fprintln(errOut, "Usage: legion quality summarize --input INPUT --report REPORT")
		return 2
	}
	in, rep := "", ""
	for i := 1; i < len(args); i++ {
		if i+1 >= len(args) {
			fmt.Fprintf(errOut, "legion quality: %s requires a file\n", args[i])
			return 2
		}
		switch args[i] {
		case "--input":
			in = args[i+1]
		case "--report":
			rep = args[i+1]
		default:
			fmt.Fprintf(errOut, "legion quality: unsupported option %q\n", args[i])
			return 2
		}
		i++
	}
	if in == "" || rep == "" {
		fmt.Fprintln(errOut, "legion quality: --input and --report are required")
		return 2
	}
	v, code, err := summarizeQuality(in, rep)
	if err != nil {
		fmt.Fprintln(errOut, "legion quality:", err)
		return code
	}
	d := v["_inputDigest"]
	delete(v, "_inputDigest")
	if writeJSON(out, map[string]any{"schemaVersion": 1, "kind": "legion-quality-observation", "provenance": map[string]any{"origin": "imported", "inputDigest": d, "authenticated": false, "reportBytesMatched": true}, "effectAuthority": "none", "assessment": v}) != 0 {
		return 1
	}
	switch v["state"] {
	case "measured":
		return 0
	case "policyAttention":
		return 1
	default:
		return 2
	}
}
func digestBytes(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func readQualityFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, fmt.Errorf("input must be a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return b, err
}
func summarizeQuality(inputPath, reportPath string) (map[string]any, int, error) {
	b, e := readQualityFile(inputPath, 2<<20)
	if e != nil {
		return nil, 1, e
	}
	if err := audit.ValidateEvidenceJSON(b); err != nil {
		return nil, 2, err
	}
	var in map[string]any
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	if e = d.Decode(&in); e != nil {
		return nil, 2, fmt.Errorf("invalid engineering input: %w", e)
	}
	if e := strict(in, "schemaVersion", "subject", "report", "coverage", "duplicationCandidates", "mutation", "thresholds"); e != nil {
		return nil, 2, e
	}
	rep, ok := in["report"].(map[string]any)
	if !ok {
		return nil, 2, fmt.Errorf("report is required")
	}
	rd, _ := rep["reportDigest"].(string)
	if !validDigest(rd) {
		return nil, 2, fmt.Errorf("report.reportDigest must be a lowercase 64-hex SHA-256 digest")
	}
	raw, e := readQualityFile(reportPath, 8<<20)
	if e != nil {
		return nil, 1, e
	}
	if digestBytes(raw) != rd {
		return nil, 2, fmt.Errorf("raw report bytes do not match reportDigest")
	}
	sv, _ := in["schemaVersion"].(json.Number)
	if sv != "1" {
		return nil, 2, fmt.Errorf("unsupported schemaVersion")
	}
	if e = validateQuality(in, rep); e != nil {
		return nil, 2, e
	}
	r := qualitySummary(in, rep)
	r["_inputDigest"] = digestBytes(b)
	return r, 0, nil
}
func strict(m map[string]any, keys ...string) error {
	a := map[string]bool{}
	for _, k := range keys {
		a[k] = true
	}
	for k := range m {
		if !a[k] {
			return fmt.Errorf("unsupported field %q", k)
		}
	}
	return nil
}
func text(s, f string) error {
	if strings.TrimSpace(s) == "" || len(s) > maxQualityText || strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return fmt.Errorf("%s must be nonempty bounded text without controls", f)
	}
	return nil
}
func get(m map[string]any, k string) (string, error) {
	v, ok := m[k]
	if !ok {
		return "", fmt.Errorf("%s is required", k)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s must be text", k)
	}
	return s, nil
}
func validDigest(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func safeQualityPath(s string) bool {
	if text(s, "path") != nil || strings.ContainsAny(s, "\\:") {
		return false
	}
	for _, p := range strings.Split(s, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}
func validateQuality(in, rep map[string]any) error {
	sub, ok := in["subject"].(map[string]any)
	if !ok {
		return fmt.Errorf("subject is required")
	}
	if e := strict(sub, "repository", "sourceDigest", "paths"); e != nil {
		return e
	}
	repo, e := get(sub, "repository")
	if e != nil {
		return e
	}
	if e = text(repo, "subject.repository"); e != nil {
		return e
	}
	src, _ := sub["sourceDigest"].(string)
	if !validDigest(src) {
		return fmt.Errorf("subject.sourceDigest must be a lowercase 64-hex SHA-256 digest")
	}
	rs, _ := rep["sourceDigest"].(string)
	if src != rs {
		return fmt.Errorf("report sourceDigest does not match current subject")
	}
	if e := strict(rep, "provider", "providerVersion", "reportDigest", "evidenceRef", "sourceDigest", "executionStatus", "completeness"); e != nil {
		return e
	}
	for _, k := range []string{"provider", "providerVersion"} {
		s, e := get(rep, k)
		if e != nil || text(s, "report."+k) != nil {
			return fmt.Errorf("invalid %s", k)
		}
	}
	er, _ := rep["evidenceRef"].(string)
	if !safeQualityPath(er) {
		return fmt.Errorf("report.evidenceRef must be a safe relative path")
	}
	if x, _ := rep["executionStatus"].(string); !map[string]bool{"succeeded": true, "failed": true, "timedOut": true, "infrastructureFailure": true, "notRun": true}[x] {
		return fmt.Errorf("unsupported report executionStatus")
	}
	if x, _ := rep["completeness"].(string); x != "complete" && x != "partial" {
		return fmt.Errorf("unsupported report completeness")
	}
	pa, ok := sub["paths"].([]any)
	if !ok || len(pa) == 0 || len(pa) > maxQualityItems {
		return fmt.Errorf("subject.paths has invalid length")
	}
	scope := map[string]bool{}
	for _, v := range pa {
		p, _ := v.(string)
		if !safeQualityPath(p) {
			return fmt.Errorf("subject.paths contains unsafe path")
		}
		if scope[p] {
			return fmt.Errorf("subject.paths contains duplicate paths")
		}
		scope[p] = true
	}
	if e := validateDup(in["duplicationCandidates"], scope); e != nil {
		return e
	}
	if e := validateCoverage(in["coverage"]); e != nil {
		return e
	}
	if e := validateMut(in["mutation"], scope, in["duplicationCandidates"].([]any)); e != nil {
		return e
	}
	return validateThreshold(in["thresholds"], scope)
}

func validateCoverage(raw any) error {
	m, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("coverage is required")
	}
	k, _ := m["kind"].(string)
	switch k {
	case "notRequested":
		return strict(m, "kind")
	case "unavailable":
		if e := strict(m, "kind", "reason"); e != nil {
			return e
		}
		s, _ := m["reason"].(string)
		return text(s, "coverage.reason")
	case "measured":
		if e := strict(m, "kind", "covered", "total", "evidenceRef"); e != nil {
			return e
		}
		c, cok := m["covered"].(json.Number)
		t, tok := m["total"].(json.Number)
		if !cok || !tok {
			return fmt.Errorf("coverage counts must be integers")
		}
		ci, ce := c.Int64()
		ti, te := t.Int64()
		if ce != nil || te != nil || ci < 0 || ti < 0 || uint64(ci) > uint64(ti) || uint64(ti) > maxQualityCount {
			return fmt.Errorf("invalid coverage denominator")
		}
		e, _ := m["evidenceRef"].(string)
		if !safeQualityPath(e) {
			return fmt.Errorf("invalid coverage evidenceRef")
		}
		return nil
	default:
		return fmt.Errorf("unsupported coverage kind")
	}
}
func validateDup(raw any, scope map[string]bool) error {
	a, ok := raw.([]any)
	if !ok || len(a) > maxQualityItems {
		return fmt.Errorf("duplicationCandidates has invalid length")
	}
	ids := map[string]bool{}
	for _, v := range a {
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("invalid duplication candidate")
		}
		if e := strict(m, "id", "firstPath", "secondPath", "evidenceRef"); e != nil {
			return e
		}
		id, _ := m["id"].(string)
		if text(id, "duplication candidate id") != nil || ids[id] {
			return fmt.Errorf("duplicate evidence id")
		}
		ids[id] = true
		for _, k := range []string{"firstPath", "secondPath"} {
			p, _ := m[k].(string)
			if !scope[p] {
				return fmt.Errorf("candidate path is outside subject.paths")
			}
		}
		er, _ := m["evidenceRef"].(string)
		if !safeQualityPath(er) {
			return fmt.Errorf("invalid duplication evidenceRef")
		}
	}
	return nil
}
func validateMut(raw any, scope map[string]bool, duplicates []any) error {
	m, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("mutation is required")
	}
	k, _ := m["kind"].(string)
	if k == "notRequested" {
		return strict(m, "kind")
	}
	if k == "unavailable" {
		if e := strict(m, "kind", "reason"); e != nil {
			return e
		}
		s, _ := m["reason"].(string)
		return text(s, "mutation.reason")
	}
	if k != "measured" {
		return fmt.Errorf("unsupported mutation kind")
	}
	if e := strict(m, "kind", "baselineStatus", "outcomes", "declaredDenominator"); e != nil {
		return e
	}
	o, ok := m["outcomes"].([]any)
	if !ok || len(o) > maxQualityItems {
		return fmt.Errorf("mutation outcomes has invalid length")
	}
	switch m["baselineStatus"] {
	case "succeeded", "failed", "timedOut", "infrastructureFailure", "notRun":
	default:
		return fmt.Errorf("invalid mutation baselineStatus")
	}
	eligible := 0
	ids := map[string]bool{}
	for _, candidate := range duplicates {
		ids[candidate.(map[string]any)["id"].(string)] = true
	}
	for _, v := range o {
		x, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("invalid mutation outcome")
		}
		if e := strict(x, "id", "path", "category", "upstreamLabel", "evidenceRef"); e != nil {
			return e
		}
		id, _ := x["id"].(string)
		if text(id, "mutation id") != nil || ids[id] {
			return fmt.Errorf("duplicate evidence id")
		}
		ids[id] = true
		p, _ := x["path"].(string)
		if !scope[p] {
			return fmt.Errorf("candidate path is outside subject.paths")
		}
		ul, _ := x["upstreamLabel"].(string)
		if e := text(ul, "mutation upstreamLabel"); e != nil {
			return e
		}
		er, _ := x["evidenceRef"].(string)
		if !safeQualityPath(er) {
			return fmt.Errorf("invalid mutation evidenceRef")
		}
		c, _ := x["category"].(string)
		switch c {
		case "assertionDetected", "survived", "uncovered":
			eligible++
		case "invalidCompilation", "timeout", "infrastructureFailure", "notRun", "upstreamKilledCauseUnclassified":
		default:
			return fmt.Errorf("unsupported mutation category")
		}
	}
	d, _ := m["declaredDenominator"].(json.Number)
	if string(d) != fmt.Sprint(eligible) {
		return fmt.Errorf("mutation declaredDenominator must equal assertionDetected + survived + uncovered")
	}
	return nil
}
func validateThreshold(raw any, scope map[string]bool) error {
	if raw == nil {
		return nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return fmt.Errorf("thresholds must be an object")
	}
	if e := strict(m, "paths", "minCoveragePercent", "minMutationDetectionPercent", "maxDuplicationCandidates"); e != nil {
		return e
	}
	p, ok := m["paths"].([]any)
	if !ok || len(p) != len(scope) {
		return fmt.Errorf("threshold scope must exactly match subject.paths")
	}
	seen := map[string]bool{}
	for _, v := range p {
		s, _ := v.(string)
		if !scope[s] || seen[s] {
			return fmt.Errorf("threshold scope must exactly match subject.paths")
		}
		seen[s] = true
	}
	for _, k := range []string{"minCoveragePercent", "minMutationDetectionPercent"} {
		if m[k] != nil {
			n, ok := m[k].(json.Number)
			if !ok {
				return fmt.Errorf("invalid threshold %s", k)
			}
			f, e := n.Float64()
			if e != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 100 {
				return fmt.Errorf("percent thresholds must be finite and within 0..=100")
			}
		}
	}
	if m["maxDuplicationCandidates"] != nil {
		n, ok := m["maxDuplicationCandidates"].(json.Number)
		if !ok {
			return fmt.Errorf("invalid duplication threshold")
		}
		x, e := n.Int64()
		if e != nil || x < 0 || uint64(x) > maxQualityCount {
			return fmt.Errorf("duplication threshold exceeds bound")
		}
	}
	return nil
}

// qualitySummary consumes only the validated, digest-bound observation.
func qualitySummary(in, rep map[string]any) map[string]any {
	succeeded := rep["executionStatus"] == "succeeded"
	complete := rep["completeness"] == "complete"
	c := in["coverage"].(map[string]any)
	m := in["mutation"].(map[string]any)
	coverage := map[string]any{"state": "unavailable", "covered": nil, "total": nil, "percent": nil, "evidenceRef": nil, "reason": c["reason"]}
	switch c["kind"] {
	case "notRequested":
		coverage["reason"] = "not requested"
	case "measured":
		coverage["covered"], coverage["total"], coverage["evidenceRef"] = c["covered"], c["total"], c["evidenceRef"]
		covered, _ := c["covered"].(json.Number).Float64()
		total, _ := c["total"].(json.Number).Float64()
		if !succeeded {
			coverage["reason"] = "report command did not succeed; supplied counts are unverified"
		} else if total == 0 {
			coverage["state"] = "partial"
			coverage["reason"] = "zero denominator; no coverage percentage"
		} else {
			coverage["percent"] = covered * 100 / total
			coverage["state"] = "measured"
			if !complete {
				coverage["state"] = "partial"
			}
		}
	}
	mutation := map[string]any{"state": "unavailable", "baselineStatus": nil, "assertionDetected": 0, "denominator": 0, "denominatorDefinition": "assertionDetected + survived + uncovered; all other categories excluded", "detectionPercent": nil, "outcomes": []any{}, "reason": m["reason"]}
	switch m["kind"] {
	case "notRequested":
		mutation["reason"] = "not requested"
	case "measured":
		detected := 0
		rows := m["outcomes"].([]any)
		for _, v := range rows {
			if v.(map[string]any)["category"] == "assertionDetected" {
				detected++
			}
		}
		eligible, _ := m["declaredDenominator"].(json.Number).Int64()
		mutation["assertionDetected"], mutation["denominator"], mutation["baselineStatus"], mutation["outcomes"] = detected, eligible, m["baselineStatus"], rows
		if !succeeded || m["baselineStatus"] != "succeeded" {
			mutation["reason"] = "successful report command and passing baseline required; outcomes are unverified"
		} else {
			mutation["state"] = "measured"
			if !complete {
				mutation["state"] = "partial"
			}
			if eligible > 0 {
				mutation["detectionPercent"] = float64(detected) * 100 / float64(eligible)
			}
			if int64(len(rows)) != eligible || eligible == 0 {
				mutation["state"] = "partial"
				mutation["reason"] = "excluded or absent outcomes prevent a complete effectiveness measurement"
			}
		}
	}
	policy := []string{}
	t, _ := in["thresholds"].(map[string]any)
	for _, metric := range []struct {
		key, label string
		actual     any
	}{{"minCoveragePercent", "coverage", coverage["percent"]}, {"minMutationDetectionPercent", "mutation assertion detection", mutation["detectionPercent"]}} {
		if n, ok := t[metric.key].(json.Number); ok {
			min, _ := n.Float64()
			if value, ok := metric.actual.(float64); !ok {
				policy = append(policy, metric.label+" threshold cannot be evaluated from available evidence")
			} else if value < min {
				policy = append(policy, fmt.Sprintf("%s %.2f%% is below scoped minimum %.2f%%", metric.label, value, min))
			}
		}
	}
	if n, ok := t["maxDuplicationCandidates"].(json.Number); ok {
		max, _ := n.Int64()
		if !succeeded {
			policy = append(policy, "duplication threshold cannot be evaluated after command failure")
		} else if int64(len(in["duplicationCandidates"].([]any))) > max {
			policy = append(policy, "imported duplication candidates exceed scoped investigation threshold; candidates are not proven defects")
		}
	}
	st := "measured"
	switch {
	case len(policy) > 0:
		st = "policyAttention"
	case !succeeded || (coverage["percent"] == nil && mutation["detectionPercent"] == nil):
		st = "unavailable"
	case !complete || (c["kind"] != "notRequested" && coverage["state"] != "measured") || (m["kind"] != "notRequested" && mutation["state"] != "measured"):
		st = "partial"
	}
	return map[string]any{"schemaVersion": 1, "origin": "imported", "authoritative": false, "subject": in["subject"], "report": rep, "state": st, "coverage": coverage, "duplicationCandidates": in["duplicationCandidates"], "mutation": mutation, "policyAttention": policy, "limitations": []string{"Imported evidence is not independently verified; no repository quality verdict is implied.", "Duplication pairs are investigation candidates; mutation assertion detection excludes unclassified upstream kills."}}
}
