package audit

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// validateAssuranceDocument is the Go equivalent of AuditAssuranceV1::from_value.
// It deliberately validates decoded JSON rather than coercing values.
func validateAssuranceDocument(doc map[string]any, now time.Time) error {
	if err := objectFields(doc, "auditAssuranceV1", "schemaVersion", "profile", "runtimeConstraint", "productTarget", "obligations", "summary"); err != nil {
		return err
	}
	if !sameJSON(doc["schemaVersion"], json.Number("1")) {
		return fmt.Errorf("auditAssuranceV1.schemaVersion: unsupported version")
	}
	profile, err := validateFrozenProfile(doc["profile"])
	if err != nil {
		return err
	}
	runtime, ok := doc["runtimeConstraint"].(string)
	if !ok || (runtime != "no-node-python" && runtime != "unrestricted") {
		return fmt.Errorf("auditAssuranceV1.runtimeConstraint: invalid")
	}
	if runtime != profile.runtime {
		return fmt.Errorf("auditAssuranceV1.runtimeConstraint: disagrees with frozen profile constraint")
	}
	target, err := validateProductTarget(doc["productTarget"])
	if err != nil {
		return err
	}
	raw, ok := doc["obligations"].([]any)
	if !ok {
		return fmt.Errorf("auditAssuranceV1.obligations: must be an array")
	}
	seen := map[string]bool{}
	for i, item := range raw {
		ob, ok := item.(map[string]any)
		if !ok {
			return fmt.Errorf("auditAssuranceV1.obligations[%d]: must be an object", i)
		}
		id, status, required, err := validateProductionObligation(ob, fmt.Sprintf("auditAssuranceV1.obligations[%d]", i), now)
		if err != nil {
			return err
		}
		for _, field := range []string{"product", "target", "variant", "snapshots"} {
			if !sameJSON(id[field], target[field]) {
				return fmt.Errorf("auditAssuranceV1.obligations[%d].id.%s: differs from product target", i, field)
			}
		}
		if !assuranceContainsString(required, profile.profile) && status != "inapplicable" {
			return fmt.Errorf("auditAssuranceV1.obligations[%d].requiredIn: not required in frozen profile", i)
		}
		digest, e := canonicalResultDigest(marshalRuntimeJSON(id))
		if e != nil {
			return e
		}
		if seen[digest] {
			return fmt.Errorf("auditAssuranceV1.obligations: duplicate obligation identity")
		}
		seen[digest] = true
	}
	expected, err := summarizeObligations(profile.profile, raw)
	if err != nil {
		return err
	}
	if !sameJSON(expected, doc["summary"]) {
		return fmt.Errorf("auditAssuranceV1.summary: summary does not recompute from obligations")
	}
	return nil
}

type frozenProfileValue struct{ profile, runtime string }

func validateFrozenProfile(v any) (frozenProfileValue, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile: must be an object")
	}
	if err := objectFields(m, "auditAssuranceV1.profile", "profile", "revision", "runtimeConstraint", "mandatoryEvidenceKinds"); err != nil {
		return frozenProfileValue{}, err
	}
	p, ok := m["profile"].(string)
	if !ok || (p != "pre-pr" && p != "repository" && p != "release") {
		return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile.profile: invalid")
	}
	rev, ok := m["revision"].(string)
	if !ok || strings.TrimSpace(rev) == "" {
		return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile.revision: must be non-empty")
	}
	runtime, ok := m["runtimeConstraint"].(string)
	if !ok || (runtime != "no-node-python" && runtime != "unrestricted") {
		return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile.runtimeConstraint: invalid")
	}
	kinds, ok := m["mandatoryEvidenceKinds"].([]any)
	if !ok {
		return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile.mandatoryEvidenceKinds: must be an array")
	}
	want := map[string][]string{"pre-pr": {"provider-execution"}, "repository": {"provider-execution", "test", "build"}, "release": {"provider-execution", "test", "build", "runtime", "artifact", "review"}}[p]
	if len(kinds) != len(want) {
		return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile.mandatoryEvidenceKinds: disagree with profile %s", p)
	}
	for i, x := range kinds {
		s, ok := x.(string)
		if !ok || s != want[i] {
			return frozenProfileValue{}, fmt.Errorf("auditAssuranceV1.profile.mandatoryEvidenceKinds: disagree with profile %s", p)
		}
	}
	return frozenProfileValue{p, runtime}, nil
}

func validateProductTarget(v any) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("auditAssuranceV1.productTarget: must be an object")
	}
	if err := objectFields(m, "auditAssuranceV1.productTarget", "product", "snapshots", "target", "variant"); err != nil {
		return nil, err
	}
	if value, present := m["variant"]; present && value != nil {
		if _, ok := value.(string); !ok {
			return nil, fmt.Errorf("auditAssuranceV1.productTarget.variant: must be a string or null")
		}
	}
	for _, k := range []string{"product", "target"} {
		s, ok := m[k].(string)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, fmt.Errorf("auditAssuranceV1.productTarget.%s: must be non-empty", k)
		}
	}
	if err := validateSnapshots(m["snapshots"], "auditAssuranceV1.productTarget.snapshots"); err != nil {
		return nil, err
	}
	return m, nil
}

func validateProductionObligation(m map[string]any, path string, now time.Time) (map[string]any, string, []string, error) {
	if err := objectFields(m, path, "id", "requiredIn", "providerIds", "denominator", "requiredDenominatorDigest", "status", "evidenceRefs", "reason", "waiver"); err != nil {
		return nil, "", nil, err
	}
	id, ok := m["id"].(map[string]any)
	if !ok {
		return nil, "", nil, fmt.Errorf("%s.id: must be an object", path)
	}
	if err := validateID(id, path+".id"); err != nil {
		return nil, "", nil, err
	}
	required, err := assuranceStringArray(m["requiredIn"], path+".requiredIn")
	if err != nil || len(required) == 0 {
		if err == nil {
			err = fmt.Errorf("must contain at least one profile")
		}
		return nil, "", nil, err
	}
	for _, p := range required {
		if p != "pre-pr" && p != "repository" && p != "release" {
			return nil, "", nil, fmt.Errorf("%s.requiredIn: invalid profile", path)
		}
	}
	if _, err := optionalAssuranceArray(m, "providerIds", path); err != nil {
		return nil, "", nil, err
	}
	if v, present := m["requiredDenominatorDigest"]; present && v != nil {
		if _, ok := v.(string); !ok {
			return nil, "", nil, fmt.Errorf("%s.requiredDenominatorDigest: must be a string or null", path)
		}
	}
	if m["denominator"] != nil {
		if err := validateDenominator(m["denominator"], path+".denominator"); err != nil {
			return nil, "", nil, err
		}
	}
	status, ok := m["status"].(string)
	if !ok || !map[string]bool{"satisfied": true, "findings": true, "unmet": true, "deferred": true, "waived": true, "inapplicable": true}[status] {
		return nil, "", nil, fmt.Errorf("%s.status: invalid", path)
	}
	refs, err := optionalAssuranceArray(m, "evidenceRefs", path)
	if err != nil {
		return nil, "", nil, err
	}
	reason, hasReason := m["reason"]
	if hasReason && reason != nil {
		if _, ok := reason.(string); !ok {
			return nil, "", nil, fmt.Errorf("%s.reason: must be a string or null", path)
		}
	}
	switch status {
	case "satisfied", "findings":
		if len(refs) == 0 || m["waiver"] != nil {
			return nil, "", nil, fmt.Errorf("%s: examined obligation requires evidence and no waiver", path)
		}
		if m["denominator"] != nil && !denominatorComplete(m["denominator"].(map[string]any)) {
			return nil, "", nil, fmt.Errorf("%s.denominator: examined obligation requires complete denominator", path)
		}
	case "waived":
		if err := validateWaiver(m["waiver"], path+".waiver", now); err != nil {
			return nil, "", nil, err
		}
	case "inapplicable":
		if strings.TrimSpace(assuranceStringValue(reason)) == "" && len(refs) == 0 {
			return nil, "", nil, fmt.Errorf("%s.reason: inapplicable requires proven reason or evidence", path)
		}
	case "unmet", "deferred":
		if strings.TrimSpace(assuranceStringValue(reason)) == "" {
			return nil, "", nil, fmt.Errorf("%s.reason: unmet/deferred requires a reason", path)
		}
	}
	return id, status, required, nil
}

func validateID(m map[string]any, path string) error {
	if err := objectFields(m, path, "product", "snapshots", "target", "variant", "concern", "evidenceKind", "ruleProfileRevision"); err != nil {
		return err
	}
	for _, k := range []string{"product", "target", "concern", "ruleProfileRevision"} {
		s, ok := m[k].(string)
		if !ok || strings.TrimSpace(s) == "" {
			return fmt.Errorf("%s.%s: must be non-empty", path, k)
		}
	}
	kind, ok := m["evidenceKind"].(string)
	if !ok || !map[string]bool{"provider-execution": true, "authenticated-upstream-receipt": true, "build": true, "test": true, "runtime": true, "artifact": true, "review": true}[kind] {
		return fmt.Errorf("%s.evidenceKind: invalid", path)
	}
	if v, present := m["variant"]; present && v != nil {
		if _, ok := v.(string); !ok {
			return fmt.Errorf("%s.variant: must be a string or null", path)
		}
	}
	return validateSnapshots(m["snapshots"], path+".snapshots")
}
func validateSnapshots(v any, path string) error {
	a, ok := v.([]any)
	if !ok || len(a) == 0 {
		return fmt.Errorf("%s: requires at least one snapshot", path)
	}
	seen := map[string]bool{}
	for i, x := range a {
		m, ok := x.(map[string]any)
		if !ok {
			return fmt.Errorf("%s[%d]: must be an object", path, i)
		}
		if err := objectFields(m, path, "repositoryId", "snapshotDigest"); err != nil {
			return err
		}
		r, rok := m["repositoryId"].(string)
		d, dok := m["snapshotDigest"].(string)
		if !rok || strings.TrimSpace(r) == "" || !dok || !strings.HasPrefix(d, "sha256:") {
			return fmt.Errorf("%s[%d]: repository id and sha256 digest required", path, i)
		}
		if seen[r] {
			return fmt.Errorf("%s: duplicate repository", path)
		}
		seen[r] = true
	}
	return nil
}
func validateDenominator(v any, path string) error {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: must be an object", path)
	}
	if err := objectFields(m, path, "applicableUniverse", "required", "examined", "gaps", "provenInapplicable"); err != nil {
		return err
	}
	u, e := assuranceUintValue(m["applicableUniverse"])
	r, er := assuranceUintValue(m["required"])
	x, ee := assuranceUintValue(m["examined"])
	p, ep := assuranceUintValue(m["provenInapplicable"])
	if _, exists := m["provenInapplicable"]; !exists {
		p, ep = 0, true
	}
	if !e || !er || !ee || !ep || r > u || u-r != p || x > r {
		return fmt.Errorf("%s: invalid denominator bounds", path)
	}
	_, err := optionalAssuranceArray(m, "gaps", path)
	return err
}
func denominatorComplete(m map[string]any) bool {
	u, e := assuranceUintValue(m["applicableUniverse"])
	r, er := assuranceUintValue(m["required"])
	x, ex := assuranceUintValue(m["examined"])
	g, err := optionalAssuranceArray(m, "gaps", "denominator")
	return err == nil && e && er && ex && ((u == 0 && r == 0 && len(g) == 0) || (u > 0 && r > 0 && x >= r && len(g) == 0))
}
func validateWaiver(v any, path string, now time.Time) error {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: waived requires a waiver", path)
	}
	if err := objectFields(m, path, "grantedBy", "rationale", "scope", "expiresAt"); err != nil {
		return err
	}
	g, gok := m["grantedBy"].(string)
	r, rok := m["rationale"].(string)
	if !gok || !rok || strings.TrimSpace(g) == "" || strings.TrimSpace(r) == "" {
		return fmt.Errorf("%s: waiver requires grantor and rationale", path)
	}
	low := strings.ToLower(g)
	for _, x := range []string{"tool", "model", "provider", "agent", "bot", "ci"} {
		if low == x || strings.HasPrefix(low, x+":") {
			return fmt.Errorf("%s.grantedBy: forbidden grantor", path)
		}
	}
	scope, e := assuranceStringArray(m["scope"], path+".scope")
	if e != nil || len(scope) == 0 {
		return fmt.Errorf("%s.scope: non-empty scope required", path)
	}
	for _, item := range scope {
		if strings.TrimSpace(item) == "" {
			return fmt.Errorf("%s.scope: blank scope", path)
		}
	}
	exp, ok := m["expiresAt"].(string)
	if !ok || !strings.HasSuffix(exp, "Z") {
		return fmt.Errorf("%s.expiresAt: RFC3339 UTC required", path)
	}
	t, e := time.Parse(time.RFC3339, exp)
	if e != nil || !t.After(now) {
		return fmt.Errorf("%s.expiresAt: waiver is expired or invalid", path)
	}
	return nil
}
func objectFields(m map[string]any, path string, allowed ...string) error {
	set := map[string]bool{}
	for _, k := range allowed {
		set[k] = true
	}
	for k := range m {
		if !set[k] {
			return fmt.Errorf("%s.%s: unknown field", path, k)
		}
	}
	return nil
}
func optionalAssuranceArray(m map[string]any, key, path string) ([]string, error) {
	v, present := m[key]
	if !present {
		return []string{}, nil
	}
	return assuranceStringArray(v, path+"."+key)
}
func assuranceStringArray(v any, path string) ([]string, error) {
	a, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: must be an array", path)
	}
	out := make([]string, len(a))
	for i, x := range a {
		s, ok := x.(string)
		if !ok {
			return nil, fmt.Errorf("%s[%d]: must be a string", path, i)
		}
		out[i] = s
	}
	return out, nil
}
func assuranceContainsString(a []string, want string) bool {
	for _, x := range a {
		if x == want {
			return true
		}
	}
	return false
}
func assuranceStringValue(v any) string { s, _ := v.(string); return s }
func assuranceUintValue(v any) (uint64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	return numberAny(n)
}
