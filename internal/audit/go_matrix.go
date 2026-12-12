package audit

import (
	"fmt"
	"sort"
	"strings"
)

// GoRequirement names the check kinds one declared Go module must have an expected variant for.
type GoRequirement struct {
	Module string
	Checks []string
}

func goRequiredKind(c string) bool {
	return goChecks(c) && c != "unsupported"
}

// GoMatrixGaps compares the declared required-check matrix with the scope's Go modules and the
// expected variants. It is pure: it authorizes nothing and proves no execution. It fails closed on a
// missing matrix, an omitted module, an omitted or empty check list, an unknown or "unsupported"
// kind, a module outside scope, duplicates, and any required kind with no valid expected variant.
func GoMatrixGaps(scope Go, matrix []GoRequirement, expected []GoVariant) []GoGap {
	var gaps []GoGap
	gap := func(kind, module, variant, detail string) {
		gaps = append(gaps, GoGap{Kind: kind, Module: module, Variant: variant, Detail: detail})
	}
	inScope := make(map[string]struct{}, len(scope.Modules))
	var modules []string
	for _, m := range scope.Modules {
		if strings.TrimSpace(m) == "" {
			gap(GapEmpty, m, "", "blank module in scope")
			continue
		}
		if _, dup := inScope[m]; dup {
			gap(GapDuplicate, m, "", "module in scope twice")
			continue
		}
		inScope[m] = struct{}{}
		modules = append(modules, m)
	}
	if len(modules) > 0 && len(matrix) == 0 {
		gap(GapMissing, "", "", "no required-check matrix for scope modules")
	}

	have := make(map[string]map[string]struct{})
	for _, v := range expected {
		if _, bad := v.key(); bad != "" || !goRequiredKind(v.Check) {
			continue
		}
		if have[v.Module] == nil {
			have[v.Module] = make(map[string]struct{})
		}
		have[v.Module][v.Check] = struct{}{}
	}

	declared := make(map[string]struct{}, len(matrix))
	for _, r := range matrix {
		if strings.TrimSpace(r.Module) == "" {
			gap(GapEmpty, r.Module, "", "blank module in matrix")
			continue
		}
		if _, ok := inScope[r.Module]; !ok {
			gap(GapUnrecognized, r.Module, "", "matrix module not in scope")
			continue
		}
		if _, dup := declared[r.Module]; dup {
			gap(GapDuplicate, r.Module, "", "module in matrix twice")
			continue
		}
		declared[r.Module] = struct{}{}
		if len(r.Checks) == 0 {
			gap(GapEmpty, r.Module, "", "no required checks declared")
			continue
		}
		seen := make(map[string]struct{}, len(r.Checks))
		for _, c := range r.Checks {
			if !goRequiredKind(c) {
				gap(GapUnrecognized, r.Module, c, fmt.Sprintf("unknown required check %q", c))
				continue
			}
			if _, dup := seen[c]; dup {
				gap(GapDuplicate, r.Module, c, "required check listed twice")
				continue
			}
			seen[c] = struct{}{}
			if _, ok := have[r.Module][c]; !ok {
				gap(GapMissing, r.Module, c, "no valid expected variant for required check")
			}
		}
	}
	for _, m := range modules {
		if _, ok := declared[m]; !ok {
			gap(GapMissing, m, "", "module omitted from required-check matrix")
		}
	}

	sort.Slice(gaps, func(i, j int) bool {
		a, b := gaps[i], gaps[j]
		if a.Module != b.Module {
			return a.Module < b.Module
		}
		if a.Variant != b.Variant {
			return a.Variant < b.Variant
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Detail < b.Detail
	})
	return gaps
}
