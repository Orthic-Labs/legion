package legioncli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func reportStoreRoot(name string) (string, error) {
	pathName, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	entry, err := os.Lstat(pathName)
	if err != nil {
		return "", err
	}
	if pathContainsSymlink(pathName) || entry.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("report store path must not be a symlink")
	}
	if entry.IsDir() {
		return pathName, nil
	}
	if !entry.Mode().IsRegular() {
		return "", fmt.Errorf("report store path must be a regular file or directory")
	}
	raw, err := os.ReadFile(pathName)
	if err != nil {
		return "", err
	}
	var value map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := audit.ValidateEvidenceJSON(raw); err != nil {
		return "", err
	}
	if err := dec.Decode(&value); err != nil {
		return "", fmt.Errorf("invalid report: %w", err)
	}
	if _, err := reportSchema(raw, value); err != nil {
		return "", fmt.Errorf("invalid report: %w", err)
	}
	targets, ok := value["targets"].([]any)
	if !ok || len(targets) == 0 {
		return "", fmt.Errorf("report names no repository directory; pass repository root")
	}
	root, ok := targets[0].(string)
	if !ok {
		return "", fmt.Errorf("report names no repository directory; pass repository root")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rootInfo, err := os.Lstat(root)
	if err != nil || !rootInfo.IsDir() || pathContainsSymlink(root) || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("report names no repository directory; pass repository root")
	}
	return root, nil
}

func pathContainsSymlink(path string) bool {
	volume := filepath.VolumeName(path)
	rest := strings.TrimPrefix(path, volume)
	current := volume + string(filepath.Separator)
	for _, part := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

func storeReports(root string) ([]map[string]any, error) {
	dir := filepath.Join(root, ".audit", "state", "reports")
	if pathContainsSymlink(dir) {
		return nil, fmt.Errorf("report store contains a symlinked path")
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	type item struct {
		value map[string]any
		at    time.Time
		id    string
	}
	items := make([]item, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		meta, err := os.Lstat(path)
		if err != nil || !meta.Mode().IsRegular() {
			continue
		}
		if meta.Size() > 64*1024*1024 {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		hash := sha256.Sum256(raw)
		digest := hex.EncodeToString(hash[:])
		if strings.TrimSuffix(entry.Name(), ".json") != digest {
			continue
		}
		var value map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if audit.ValidateEvidenceJSON(raw) != nil || dec.Decode(&value) != nil {
			continue
		}
		if _, err := reportSchema(raw, value); err != nil {
			continue
		}
		items = append(items, item{value, meta.ModTime(), firstString(value, "report_id")})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].at.Equal(items[j].at) {
			return items[i].id < items[j].id
		}
		return items[i].at.Before(items[j].at)
	})
	out := make([]map[string]any, len(items))
	for i := range items {
		out[i] = items[i].value
	}
	return out, nil
}

func trendProjection(root, format string) (string, error) {
	if format != "json" && format != "md" && format != "markdown" {
		return "", fmt.Errorf("unsupported report/format combination: --report trend --format %s", format)
	}
	reports, err := storeReports(root)
	if err != nil {
		return "", err
	}
	points := make([]any, 0, len(reports))
	for _, report := range reports {
		findings, _ := report["findings"].([]any)
		point := map[string]any{"runId": firstString(report, "report_id"), "openFindings": len(findings), "complete": (reportStatus(report) == "clean" || reportStatus(report) == "findings") && len(stringList(report, "gaps")) == 0}
		if scope, ok := report["scope"]; ok {
			point["cohort"] = map[string]any{"scopeDigest": canonicalDigest(scope)}
		}
		if raw, present := report["auditAssuranceV1"]; present {
			ext, _ := raw.(map[string]any)
			if ext == nil || !assuranceValid(ext) {
				point["complete"] = false
			} else {
				profile, _ := ext["profile"].(map[string]any)
				summary, _ := ext["summary"].(map[string]any)
				cohort, _ := point["cohort"].(map[string]any)
				if cohort == nil {
					cohort = map[string]any{}
					point["cohort"] = cohort
				}
				cohort["profile"] = firstString(profile, "profile")
				cohort["targetsDigest"] = canonicalDigest(ext["productTarget"])
				cohort["rulesDigest"] = firstString(profile, "revision")
				if summary["completion"] != "complete" {
					point["complete"] = false
				}
				point["denominator"] = summary["total"]
				point["examined"] = numberSum(summary, "satisfied", "findings")
				point["excluded"] = summary["inapplicable"]
				point["unknown"] = numberSum(summary, "unmet", "deferred", "waived")
			}
		}
		points = append(points, point)
	}
	if format == "json" {
		b, _ := json.MarshalIndent(map[string]any{"points": points, "order": "report-file-modification-time"}, "", "  ")
		return string(b) + "\n", nil
	}
	var b strings.Builder
	b.WriteString("## Audit trend\n\n| Run | Open findings | Complete |\n| --- | ---: | --- |\n")
	for _, raw := range points {
		p := raw.(map[string]any)
		fmt.Fprintf(&b, "| %v | %v | %v |\n", p["runId"], p["openFindings"], p["complete"])
	}
	return b.String(), nil
}

func mustJSON(value any) []byte { b, _ := json.Marshal(value); return b }

func assuranceProjection(report map[string]any, format string) (string, error) {
	if format != "json" && format != "md" && format != "markdown" {
		return "", fmt.Errorf("unsupported report/format combination: --report assurance --format %s", format)
	}
	if raw, present := report["auditAssuranceV1"]; present {
		ext, _ := raw.(map[string]any)
		if ext == nil || !assuranceValid(ext) {
			return "", fmt.Errorf("invalid assurance extension")
		}
		projection := map[string]any{"schemaVersion": 1, "kind": "audit-assurance-projection", "status": report["status"], "gaps": report["gaps"], "assurance": ext}
		if format == "json" {
			b, _ := json.MarshalIndent(projection, "", "  ")
			return string(b) + "\n", nil
		}
		profile, _ := ext["profile"].(map[string]any)
		summary, _ := ext["summary"].(map[string]any)
		constraint := fmt.Sprint(ext["runtimeConstraint"])
		out := fmt.Sprintf("## Audit assurance\n\nProfile: %s (revision %s), runtime constraint: %s\n\nCompletion: %s; findings: %s; release eligibility: %s\n\n", firstString(profile, "profile"), firstString(profile, "revision"), constraint, summary["completion"], summary["findingOutcome"], summary["releaseEligibility"])
		out += fmt.Sprintf("Total %v, satisfied %v, findings %v, unmet %v, deferred %v, waived %v, inapplicable %v\n\n", summary["total"], summary["satisfied"], summary["findings"], summary["unmet"], summary["deferred"], summary["waived"], summary["inapplicable"])
		out += "| Target | Concern | Evidence | Status | Reason |\n| --- | --- | --- | --- | --- |\n"
		if obligations, ok := ext["obligations"].([]any); ok {
			for _, raw := range obligations {
				obligation, _ := raw.(map[string]any)
				id, _ := obligation["id"].(map[string]any)
				out += fmt.Sprintf("| %s | %s | %v | %v | %s |\n", cellValue(id["target"]), cellValue(id["concern"]), id["evidenceKind"], obligation["status"], cellValue(obligation["reason"]))
			}
		}
		return out, nil
	}
	return "", fmt.Errorf("report has no assurance extension")
}

func cellValue(value any) string {
	return strings.ReplaceAll(strings.ReplaceAll(fmt.Sprint(value), "|", "\\|"), "\n", " ")
}

func stringList(v map[string]any, key string) []any { a, _ := v[key].([]any); return a }

func assuranceExtension(report map[string]any) map[string]any {
	ext, _ := report["auditAssuranceV1"].(map[string]any)
	return ext
}

func assuranceValid(ext map[string]any) bool {
	return validateAssurance(ext, time.Now().UTC()).valid
}

// validateAssurance mirrors AuditAssuranceV1::from_value/validate. Reports
// are untrusted JSON: malformed or future values must never become a clean
// projection merely because their summary fields look plausible.
func validateAssurance(ext map[string]any, now time.Time) (result struct {
	valid  bool
	counts map[string]int64
}) {
	result.counts = map[string]int64{}
	if !assuranceKeys(ext, "schemaVersion", "profile", "runtimeConstraint", "productTarget", "obligations", "summary") {
		return
	}
	version, ok := assuranceInt(ext["schemaVersion"])
	if !ok || version != 1 {
		return
	}
	profile, ok := ext["profile"].(map[string]any)
	if !ok {
		return
	}
	if !assuranceKeys(profile, "profile", "revision", "runtimeConstraint", "mandatoryEvidenceKinds") {
		return
	}
	profileName, ok := profile["profile"].(string)
	if !ok || !validAssuranceProfile(profileName) {
		return
	}
	revision, ok := profile["revision"].(string)
	if !ok || strings.TrimSpace(revision) == "" {
		return
	}
	constraint, ok := ext["runtimeConstraint"].(string)
	if !ok || (constraint != "no-node-python" && constraint != "unrestricted") {
		return
	}
	if c, ok := profile["runtimeConstraint"].(string); !ok || c != constraint {
		return
	}
	if kinds, ok := profile["mandatoryEvidenceKinds"].([]any); ok {
		expected := map[string][]string{"pre-pr": {"provider-execution"}, "repository": {"provider-execution", "test", "build"}, "release": {"provider-execution", "test", "build", "runtime", "artifact", "review"}}[profileName]
		if len(kinds) != len(expected) {
			return
		}
		for i, raw := range kinds {
			s, ok := raw.(string)
			if !ok || s != expected[i] {
				return
			}
		}
	} else {
		return
	}
	target, ok := ext["productTarget"].(map[string]any)
	if !ok || !validProductTarget(target) {
		return
	}
	targetSnapshots, _ := target["snapshots"].([]any)
	obligations, ok := ext["obligations"].([]any)
	if !ok {
		return
	}
	seen := map[string]bool{}
	for _, raw := range obligations {
		o, ok := raw.(map[string]any)
		if !ok || !validObligation(o, target, targetSnapshots, profileName, revision, now, seen) {
			return
		}
		status, _ := o["status"].(string)
		result.counts[status]++
	}
	summary, ok := ext["summary"].(map[string]any)
	if !ok {
		return
	}
	if !assuranceKeys(summary, "completion", "findingOutcome", "releaseEligibility", "total", "satisfied", "findings", "unmet", "deferred", "waived", "inapplicable") {
		return
	}
	for _, key := range []string{"total", "satisfied", "findings", "unmet", "deferred", "waived", "inapplicable"} {
		n, ok := assuranceInt(summary[key])
		if !ok || n < 0 || n != result.counts[key] && key != "total" {
			return
		}
		result.counts[key] = n
	}
	if result.counts["total"] != int64(len(obligations)) {
		return
	}
	if result.counts["total"] != result.counts["satisfied"]+result.counts["findings"]+result.counts["unmet"]+result.counts["deferred"]+result.counts["waived"]+result.counts["inapplicable"] {
		return
	}
	applicable := result.counts["total"] - result.counts["inapplicable"]
	examined := result.counts["satisfied"] + result.counts["findings"]
	allHost := true
	for _, raw := range obligations {
		o := raw.(map[string]any)
		if o["status"] == "inapplicable" {
			reason, _ := o["reason"].(string)
			if !strings.HasPrefix(reason, "host-proven:") && !strings.HasPrefix(reason, "provider-not-applicable-at-freeze:") {
				allHost = false
			}
		}
	}
	completion := "not-examined"
	if applicable == 0 && len(obligations) > 0 && allHost {
		completion = "complete"
	} else if examined > 0 && result.counts["unmet"] == 0 && result.counts["deferred"] == 0 && result.counts["waived"] == 0 {
		completion = "complete"
	} else if examined > 0 {
		completion = "partial"
	}
	findingOutcome := "unproven"
	if result.counts["findings"] > 0 {
		findingOutcome = "findings"
	} else if completion == "complete" {
		findingOutcome = "clean"
	}
	release := "not-assessed"
	if profileName == "release" {
		release = "not-eligible"
		if completion == "complete" && findingOutcome == "clean" && result.counts["waived"] == 0 {
			release = "eligible"
		}
	}
	if summary["completion"] != completion || summary["findingOutcome"] != findingOutcome || summary["releaseEligibility"] != release {
		return
	}
	result.valid = true
	return
}

func assuranceInt(value any) (int64, bool) {
	n, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	v, err := n.Int64()
	return v, err == nil
}
func validAssuranceProfile(s string) bool {
	return s == "pre-pr" || s == "repository" || s == "release"
}

func validProductTarget(target map[string]any) bool {
	if !assuranceKeys(target, "product", "snapshots", "target", "variant") {
		return false
	}
	if variant, exists := target["variant"]; exists && variant != nil {
		if _, ok := variant.(string); !ok {
			return false
		}
	}
	product, pOK := target["product"].(string)
	name, tOK := target["target"].(string)
	snapshots, sOK := target["snapshots"].([]any)
	if !pOK || !tOK || strings.TrimSpace(product) == "" || strings.TrimSpace(name) == "" || !sOK || len(snapshots) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, raw := range snapshots {
		s, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		if !assuranceKeys(s, "repositoryId", "snapshotDigest") {
			return false
		}
		repo, rok := s["repositoryId"].(string)
		digest, dok := s["snapshotDigest"].(string)
		if !rok || !dok || strings.TrimSpace(repo) == "" || !strings.HasPrefix(digest, "sha256:") || len(digest) != 71 || strings.Trim(digest[7:], "0123456789abcdef") != "" || seen[repo] {
			return false
		}
		seen[repo] = true
	}
	return true
}

func validObligation(o, target map[string]any, targetSnapshots []any, profile, revision string, now time.Time, seen map[string]bool) bool {
	if !assuranceKeys(o, "id", "requiredIn", "providerIds", "denominator", "requiredDenominatorDigest", "status", "evidenceRefs", "reason", "waiver") {
		return false
	}
	id, ok := o["id"].(map[string]any)
	if !ok {
		return false
	}
	if !assuranceKeys(id, "product", "snapshots", "target", "variant", "concern", "evidenceKind", "ruleProfileRevision") {
		return false
	}
	for _, key := range []string{"product", "target", "concern", "ruleProfileRevision"} {
		s, ok := id[key].(string)
		if !ok || strings.TrimSpace(s) == "" {
			return false
		}
	}
	if id["product"] != target["product"] || id["target"] != target["target"] || id["ruleProfileRevision"] != revision || strings.TrimSpace(fmt.Sprint(id["concern"])) == "" {
		return false
	}
	evidenceKind, ok := id["evidenceKind"].(string)
	if !ok || !map[string]bool{"provider-execution": true, "authenticated-upstream-receipt": true, "build": true, "test": true, "runtime": true, "artifact": true, "review": true}[evidenceKind] {
		return false
	}
	if !equalJSON(id["snapshots"], targetSnapshots) {
		return false
	}
	if !equalJSON(id["variant"], target["variant"]) {
		return false
	}
	required, ok := o["requiredIn"].([]any)
	if !ok || len(required) == 0 {
		return false
	}
	requiredHere := false
	for _, raw := range required {
		s, ok := raw.(string)
		if !ok || !validAssuranceProfile(s) {
			return false
		}
		if s == profile {
			requiredHere = true
		}
	}
	if !requiredHere && o["status"] != "inapplicable" {
		return false
	}
	if providers, exists := o["providerIds"]; exists {
		items, ok := providers.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			if _, ok := item.(string); !ok {
				return false
			}
		}
	}
	if refs, exists := o["evidenceRefs"]; exists {
		items, ok := refs.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			if _, ok := item.(string); !ok {
				return false
			}
		}
	}
	if digest, exists := o["requiredDenominatorDigest"]; exists && digest != nil {
		if _, ok := digest.(string); !ok {
			return false
		}
	}
	if denominator, exists := o["denominator"]; exists && denominator != nil {
		d, ok := denominator.(map[string]any)
		if !ok || !validDenominator(d, o["status"] == "satisfied" || o["status"] == "findings") {
			return false
		}
	}
	status, ok := o["status"].(string)
	if !ok || !map[string]bool{"satisfied": true, "findings": true, "unmet": true, "deferred": true, "waived": true, "inapplicable": true}[status] {
		return false
	}
	keyBytes, _ := json.Marshal(id)
	key := string(keyBytes)
	if seen[key] {
		return false
	}
	seen[key] = true
	evidence, _ := o["evidenceRefs"].([]any)
	reason, _ := o["reason"].(string)
	if (status == "satisfied" || status == "findings") && (len(evidence) == 0 || o["waiver"] != nil) {
		return false
	}
	if (status == "unmet" || status == "deferred") && strings.TrimSpace(reason) == "" {
		return false
	}
	if status == "inapplicable" && strings.TrimSpace(reason) == "" && len(evidence) == 0 {
		return false
	}
	if status == "waived" {
		waiver, ok := o["waiver"].(map[string]any)
		if !ok {
			return false
		}
		if !assuranceKeys(waiver, "grantedBy", "rationale", "scope", "expiresAt") {
			return false
		}
		grant, gok := waiver["grantedBy"].(string)
		rationale, rok := waiver["rationale"].(string)
		scope, sok := waiver["scope"].([]any)
		expires, eok := waiver["expiresAt"].(string)
		if !gok || !rok || !sok || !eok || strings.TrimSpace(grant) == "" || strings.TrimSpace(rationale) == "" || len(scope) == 0 || !strings.HasSuffix(expires, "Z") {
			return false
		}
		lower := strings.ToLower(grant)
		for _, bad := range []string{"tool", "model", "provider", "agent", "bot", "ci"} {
			if lower == bad || strings.HasPrefix(lower, bad+":") {
				return false
			}
		}
		parsed, err := time.Parse(time.RFC3339, expires)
		if err != nil || !parsed.After(now) {
			return false
		}
		for _, item := range scope {
			if s, ok := item.(string); !ok || strings.TrimSpace(s) == "" {
				return false
			}
		}
	}
	return true
}

func assuranceKeys(value map[string]any, allowed ...string) bool {
	set := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		set[key] = true
	}
	for key := range value {
		if !set[key] {
			return false
		}
	}
	return true
}

func validDenominator(value map[string]any, requireComplete bool) bool {
	if !assuranceKeys(value, "applicableUniverse", "required", "examined", "gaps", "provenInapplicable") {
		return false
	}
	applicable, aok := assuranceInt(value["applicableUniverse"])
	required, rok := assuranceInt(value["required"])
	examined, eok := assuranceInt(value["examined"])
	proven, pok := int64(0), true
	if raw, exists := value["provenInapplicable"]; exists {
		proven, pok = assuranceInt(raw)
	}
	if !aok || !rok || !eok || !pok || applicable < 0 || required < 0 || examined < 0 || proven < 0 || required > applicable || applicable-required != proven || examined > required {
		return false
	}
	if requireComplete && (examined != required || (applicable > 0 && required == 0)) {
		return false
	}
	if gaps, exists := value["gaps"]; exists {
		items, ok := gaps.([]any)
		if !ok || (requireComplete && len(items) != 0) {
			return false
		}
		for _, item := range items {
			if _, ok := item.(string); !ok {
				return false
			}
		}
	}
	return true
}

func equalJSON(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}

func numberSum(v map[string]any, keys ...string) any {
	var sum int64
	for _, key := range keys {
		if n, ok := v[key].(json.Number); ok {
			x, _ := n.Int64()
			sum += x
		}
	}
	return json.Number(fmt.Sprintf("%d", sum))
}

func canonicalDigest(value any) string {
	digest, _ := audit.CanonicalEvidenceDigest(mustJSON(value))
	return digest
}
