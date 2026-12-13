package audit

// Deterministic ports of architecture providers. Inputs are already decoded;
// these helpers perform validation only and never infer execution evidence.
import (
	"errors"
	"fmt"
)

type ArchitectureAnalysis struct {
	Status             string
	Complete           bool
	Expected, Examined int
	Findings           []map[string]any
	Gaps               []map[string]any
}

func archObj(v any) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("input must be object")
	}
	return m, nil
}
func archTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case []any:
		return len(x) > 0
	default:
		return true
	}
}
func archArray(v any) ([]any, bool)   { a, ok := v.([]any); return a, ok }
func archGap(k string) map[string]any { return map[string]any{"kind": k} }

func ArchitectureFinding(value any) (map[string]any, error) {
	o, e := archObj(value)
	if e != nil {
		return nil, e
	}
	if a, ok := archArray(o["dependencyPath"]); !ok || len(a) == 0 {
		return nil, errors.New("architecture finding requires dependency path")
	}
	if !archTruthy(o["scenario"]) {
		return nil, errors.New("architecture finding requires representative scenario")
	}
	if a, ok := archArray(o["affectedConsumers"]); !ok || len(a) == 0 {
		return nil, errors.New("architecture finding requires affected consumers")
	}
	r := map[string]any{"schemaVersion": 1, "edgeConfidence": "observed"}
	for k, v := range o {
		r[k] = v
	}
	return r, nil
}
func AnalyzeArchitecture(input any) (ArchitectureAnalysis, error) {
	o, e := archObj(input)
	if e != nil {
		return ArchitectureAnalysis{}, e
	}
	edges := []any(nil)
	if p, ok := o["projection"].(map[string]any); ok {
		if f, ok := p["auditFacts"].(map[string]any); ok {
			edges, _ = archArray(f["dependencyEdges"])
		}
	}
	a := ArchitectureAnalysis{Status: "pass", Complete: len(edges) > 0, Expected: len(edges), Examined: len(edges)}
	if len(edges) == 0 {
		a.Status = "unproven"
		a.Gaps = []map[string]any{archGap("architecture-graph-unavailable")}
	}
	return a, nil
}

func CompatibilityFinding(value any) (map[string]any, error) {
	o, e := archObj(value)
	if e != nil {
		return nil, e
	}
	for _, k := range []string{"producerVersion", "consumerVersion", "platform", "contract"} {
		if !archTruthy(o[k]) {
			return nil, errors.New("bound compatibility context required")
		}
	}
	if _, ok := o["expected"]; !ok {
		return nil, errors.New("expected observed compatibility evidence required")
	}
	if _, ok := o["observed"]; !ok {
		return nil, errors.New("expected observed compatibility evidence required")
	}
	a, ok := archArray(o["evidenceRefs"])
	if !ok || len(a) == 0 {
		return nil, errors.New("expected observed compatibility evidence required")
	}
	r := map[string]any{"producerVersion": o["producerVersion"], "consumerVersion": o["consumerVersion"], "platform": o["platform"], "contract": o["contract"], "expected": o["expected"], "observed": o["observed"], "evidenceRefs": a, "status": "incompatible", "certificationClaim": false, "comparisonScope": "caller-supplied-values"}
	if fmt.Sprint(o["expected"]) == fmt.Sprint(o["observed"]) {
		r["status"] = "compatible"
	}
	return r, nil
}
func AnalyzeCompatibility(input any) (ArchitectureAnalysis, error) {
	o, e := archObj(input)
	if e != nil {
		return ArchitectureAnalysis{}, e
	}
	a := ArchitectureAnalysis{Status: "unproven"}
	arts, _ := o["artifacts"].(map[string]any)
	records, _ := archArray(arts["compatibility"])
	a.Expected = len(records)
	for _, v := range records {
		r, err := CompatibilityFinding(v)
		if err != nil {
			a.Gaps = append(a.Gaps, archGap("compatibility-evidence-invalid"))
			continue
		}
		a.Examined++
		a.Findings = append(a.Findings, r)
	}
	if len(records) == 0 {
		a.Gaps = append(a.Gaps, archGap("compatibility-denominator-unavailable"))
	}
	return a, nil
}

func DocClaim(value any) (map[string]any, error) {
	o, e := archObj(value)
	if e != nil {
		return nil, e
	}
	if !archTruthy(o["claim"]) || !archTruthy(o["authority"]) {
		return nil, errors.New("document claim requires authority")
	}
	s, _ := o["status"].(string)
	if s == "" {
		s = "unproven"
	}
	ev, _ := archArray(o["evidence"])
	if s == "verified" && len(ev) == 0 {
		return nil, errors.New("verified document claim requires evidence")
	}
	return map[string]any{"claim": o["claim"], "authority": o["authority"], "status": s, "evidence": ev, "implementationInferred": false}, nil
}
func AnalyzeDocs(input any) (ArchitectureAnalysis, error) {
	o, e := archObj(input)
	if e != nil {
		return ArchitectureAnalysis{}, e
	}
	arts, _ := o["artifacts"].(map[string]any)
	claims, _ := archArray(arts["docClaims"])
	a := ArchitectureAnalysis{Status: "pass", Complete: true, Expected: len(claims)}
	for _, v := range claims {
		r, err := DocClaim(v)
		if err != nil {
			a.Gaps = append(a.Gaps, archGap("doc-claim-invalid"))
			continue
		}
		if r["status"] == "verified" {
			if err := validateDocEvidenceRefs(r["evidence"], o); err != nil {
				a.Gaps = append(a.Gaps, archGap("doc-claim-invalid"))
				continue
			}
		}
		a.Examined++
		if r["status"] == "contradicted" {
			a.Findings = append(a.Findings, r)
		}
	}
	if len(claims) == 0 {
		a.Gaps = append(a.Gaps, archGap("doc-claim-denominator-zero"))
	}
	if len(a.Gaps) > 0 {
		a.Status = "unproven"
		a.Complete = false
	}
	return a, nil
}

func validateDocEvidenceRefs(value any, input map[string]any) error {
	refs, ok := archArray(value)
	if !ok || len(refs) == 0 {
		return errors.New("evidence-refs-empty")
	}
	artifacts, _ := input["artifacts"].(map[string]any)
	index, _ := artifacts["evidenceIndex"].(map[string]any)
	for _, raw := range refs {
		ref, ok := raw.(string)
		if !ok || ref == "" {
			return errors.New("evidence-ref-invalid")
		}
		record, ok := index[ref].(map[string]any)
		if !ok || !archTruthy(record["digest"]) || !archTruthy(record["binding"]) || !archTruthy(record["path"]) {
			return fmt.Errorf("evidence-ref-missing:%s", ref)
		}
		storage, _ := record["storageReceipt"].(map[string]any)
		if storage["immutable"] != true {
			return fmt.Errorf("evidence-storage-unproven:%s", ref)
		}
		tool, _ := record["toolReceipt"].(map[string]any)
		if tool["complete"] != true {
			return fmt.Errorf("evidence-tool-unproven:%s", ref)
		}
	}
	return nil
}

func ClassifyTestGap(v string) string {
	switch v {
	case "missing":
		return "missing-coverage"
	case "weak":
		return "weak-oracle"
	case "fake":
		return "fake-completion"
	default:
		return "unproven-pattern"
	}
}
func TestQualityFinding(value any) (map[string]any, error) {
	o, e := archObj(value)
	if e != nil {
		return nil, e
	}
	if !archTruthy(o["evidencePath"]) || !archTruthy(o["contract"]) {
		return nil, errors.New("test-quality evidence and contract required")
	}
	r := map[string]any{}
	for k, v := range o {
		r[k] = v
	}
	r["kind"] = ClassifyTestGap(fmt.Sprint(o["kind"]))
	r["adjudicationRequired"] = archTruthy(o["subjective"])
	return r, nil
}
func AnalyzeTestQuality(input any) (ArchitectureAnalysis, error) {
	o, e := archObj(input)
	if e != nil {
		return ArchitectureAnalysis{}, e
	}
	arts, _ := o["artifacts"].(map[string]any)
	rows, _ := archArray(arts["testQuality"])
	a := ArchitectureAnalysis{Status: "pass", Complete: true, Expected: len(rows)}
	for _, v := range rows {
		r, err := TestQualityFinding(v)
		if err != nil {
			a.Gaps = append(a.Gaps, archGap("test-quality-evidence-invalid"))
			continue
		}
		a.Examined++
		a.Findings = append(a.Findings, r)
	}
	if len(rows) == 0 {
		a.Gaps = append(a.Gaps, archGap("test-quality-denominator-zero"))
	}
	if len(a.Gaps) > 0 {
		a.Status = "unproven"
		a.Complete = false
	} else if len(a.Findings) > 0 {
		a.Status = "fail"
	}
	return a, nil
}
