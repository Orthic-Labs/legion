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
		if ext := assuranceExtension(report); ext != nil {
			if !assuranceValid(ext) {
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
	if ext := assuranceExtension(report); ext != nil {
		if !assuranceValid(ext) {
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
	if n, ok := ext["schemaVersion"].(json.Number); !ok || n.String() != "1" {
		return false
	}
	profile, ok := ext["profile"].(map[string]any)
	if !ok || firstString(profile, "profile") == "" || firstString(profile, "revision") == "" {
		return false
	}
	if _, ok := ext["productTarget"].(map[string]any); !ok {
		return false
	}
	obligations, ok := ext["obligations"].([]any)
	if !ok {
		return false
	}
	summary, ok := ext["summary"].(map[string]any)
	if !ok {
		return false
	}
	var counted int64
	for _, key := range []string{"satisfied", "findings", "unmet", "deferred", "waived", "inapplicable"} {
		n, ok := summary[key].(json.Number)
		if !ok {
			return false
		}
		v, err := n.Int64()
		if err != nil || v < 0 || v > int64(len(obligations))-counted {
			return false
		}
		counted += v
	}
	total, ok := summary["total"].(json.Number)
	if !ok {
		return false
	}
	n, err := total.Int64()
	return err == nil && n == int64(len(obligations)) && counted == n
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
