package audit

import (
	"encoding/json"
	"fmt"
	"strings"
)

const selectionScopeBound = "auditSelectionScopeV1"

// auditScopeGaps mirrors the assurance gate's frozen selection and profile
// checks. nativePlanBody is nativePlan.plan; frozen is auditAssuranceV1.
func auditScopeGaps(nativePlanBody, frozen map[string]any, required string) (fullScope bool, gaps []string, err error) {
	if nativePlanBody == nil {
		return false, nil, fmt.Errorf("native plan body is required")
	}
	bounds, ok := nativePlanBody["bounds"].(map[string]any)
	if !ok {
		gaps = append(gaps, "selection-scope-not-frozen: plan cannot prove full scope")
	} else {
		raw, present := bounds[selectionScopeBound]
		if !present {
			gaps = append(gaps, "selection-scope-not-frozen: plan cannot prove full scope")
		} else {
			scope, ok := raw.(map[string]any)
			if !ok {
				return false, nil, fmt.Errorf("selection scope is malformed")
			}
			reasons, err := selectionScopeFilterReasons(scope)
			if err != nil {
				return false, nil, err
			}
			for _, reason := range reasons {
				gaps = append(gaps, "filtered-run:"+reason)
			}
			fullScope = len(reasons) == 0
		}
	}

	minimum, err := profileMinimumGaps(frozen, required)
	if err != nil {
		return false, nil, err
	}
	gaps = append(gaps, minimum...)
	return fullScope, gaps, nil
}

func selectionScopeFilterReasons(scope map[string]any) ([]string, error) {
	if err := objectFields(scope, "selection scope", "schemaVersion", "only", "skip", "scopeMode", "scopeType", "base", "baseCommit", "dir", "selectedProviderIds", "universeProviderIds"); err != nil {
		return nil, err
	}
	if _, ok := scope["scopeType"].(string); !ok {
		return nil, fmt.Errorf("selection scope type is malformed")
	}
	if n, ok := scope["schemaVersion"]; !ok || !jsonNumberIs(n, "1") {
		return nil, fmt.Errorf("selection scope schemaVersion is malformed")
	}
	only, err := selectionStringSlice(scope, "only")
	if err != nil {
		return nil, err
	}
	skip, err := selectionStringSlice(scope, "skip")
	if err != nil {
		return nil, err
	}
	mode, ok := scope["scopeMode"].(string)
	if !ok || strings.TrimSpace(mode) == "" {
		return nil, fmt.Errorf("selection scope scopeMode is malformed")
	}
	var out []string
	if len(only) > 0 {
		out = append(out, "only="+joinComma(only))
	}
	if len(skip) > 0 {
		out = append(out, "skip="+joinComma(skip))
	}
	if mode != "whole-repo" {
		out = append(out, "scope-mode="+mode)
	}
	for _, field := range []string{"dir", "base", "baseCommit"} {
		if value, present := scope[field]; present {
			if value == nil {
				continue
			}
			s, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("selection scope %s is malformed", field)
			}
			out = append(out, kebab(field)+"="+s)
		}
	}
	selected, err := selectionStringSlice(scope, "selectedProviderIds")
	if err != nil {
		return nil, err
	}
	universe, err := selectionStringSlice(scope, "universeProviderIds")
	if err != nil {
		return nil, err
	}
	selectedSet := make(map[string]struct{}, len(selected))
	for _, id := range selected {
		selectedSet[id] = struct{}{}
	}
	omitted := make([]string, 0)
	for _, id := range universe {
		if _, ok := selectedSet[id]; !ok {
			omitted = append(omitted, id)
		}
	}
	if len(omitted) > 0 {
		out = append(out, "providers-omitted="+joinComma(omitted))
	}
	return out, nil
}

func profileMinimumGaps(frozen map[string]any, required string) ([]string, error) {
	if frozen == nil {
		return nil, fmt.Errorf("frozen assurance is required")
	}
	profile, ok := frozen["profile"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("frozen assurance profile is malformed")
	}
	frozenProfile, ok := profile["profile"].(string)
	if !ok || !validAuditProfile(frozenProfile) || !validAuditProfile(required) {
		return nil, fmt.Errorf("audit profile is malformed")
	}
	mandatory := map[string][]string{
		"pre-pr":     {"provider-execution"},
		"repository": {"provider-execution", "test", "build"},
		"release":    {"provider-execution", "test", "build", "runtime", "artifact", "review"},
	}[required]
	obligations, ok := frozen["obligations"].([]any)
	if !ok {
		return nil, fmt.Errorf("frozen assurance obligations are malformed")
	}
	gaps := make([]string, 0)
	for _, kind := range mandatory {
		found := false
		for _, raw := range obligations {
			o, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("frozen assurance obligation is malformed")
			}
			id, ok := o["id"].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("frozen assurance obligation id is malformed")
			}
			if id["evidenceKind"] != kind || o["status"] == "inapplicable" {
				continue
			}
			requiredIn, ok := o["requiredIn"].([]any)
			if !ok {
				return nil, fmt.Errorf("frozen assurance obligation requiredIn is malformed")
			}
			for _, item := range requiredIn {
				if item == frozenProfile {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			gaps = append(gaps, "profile-minimum-missing:"+kind)
		}
	}
	return gaps, nil
}

func validAuditProfile(value string) bool {
	return value == "pre-pr" || value == "repository" || value == "release"
}

func selectionStringSlice(value map[string]any, key string) ([]string, error) {
	items, ok := value[key].([]any)
	if !ok {
		return nil, fmt.Errorf("selection scope %s is malformed", key)
	}
	out := make([]string, len(items))
	for i, item := range items {
		var ok bool
		out[i], ok = item.(string)
		if !ok {
			return nil, fmt.Errorf("selection scope %s is malformed", key)
		}
	}
	return out, nil
}

func jsonNumberIs(value any, expected string) bool {
	n, ok := value.(json.Number)
	return ok && n.String() == expected
}

func joinComma(values []string) string {
	result := ""
	for i, value := range values {
		if i > 0 {
			result += ","
		}
		result += value
	}
	return result
}

func kebab(value string) string {
	if value == "baseCommit" {
		return "base-commit"
	}
	return value
}
