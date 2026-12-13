package audit

import (
	"path"
	"sort"
)

// GoPackageGaps compares one expected go-list variant with its declared primary
// import paths and observed packages. Dependency-only records never satisfy a
// primary selection and are not reported as extras.
func GoPackageGaps(variant GoVariant, expected []string, observed []GoPackage) []GoGap {
	var gaps []GoGap
	wantKey, bad := variant.key()
	add := func(kind, detail string) {
		gaps = append(gaps, GoGap{Kind: kind, Module: variant.Module, Variant: wantKey.String(), Detail: detail})
	}

	if bad != "" || !goRequiredKind(variant.Check) || goListPath(variant.Module, false) != nil || path.Base(variant.Module) != "go.mod" {
		add(GapUnrecognized, "invalid expected variant")
		return gaps
	}

	want := make(map[string]struct{}, len(expected))
	for _, importPath := range expected {
		if goListImport(importPath) != nil {
			add(GapUnrecognized, "invalid expected import path")
			continue
		}
		if _, duplicate := want[importPath]; duplicate {
			add(GapDuplicate, "expected import path listed twice")
			continue
		}
		want[importPath] = struct{}{}
	}
	if len(expected) == 0 {
		add(GapEmpty, "no expected import paths")
	}

	have := make(map[string]int, len(observed))
	seen := map[string]bool{}
	for _, p := range observed {
		key, variantBad := p.Variant.key()
		if variantBad != "" || key != wantKey {
			add(GapUnrecognized, "package has wrong variant")
			continue
		}
		if goListImport(p.ImportPath) != nil {
			add(GapUnrecognized, "invalid observed import path")
			continue
		}
		if seen[p.ImportPath] {
			add(GapDuplicate, "observed import path listed more than once")
		}
		seen[p.ImportPath] = true
		if !p.DepOnly {
			have[p.ImportPath]++
		}
		if p.Incomplete {
			add(GapEmpty, "package is incomplete")
		}
		if len(p.InvalidGoFiles) != 0 {
			add(GapEmpty, "package has invalid Go files")
		}
		if p.Error != nil || len(p.DepsErrors) != 0 || goPackageModuleError(p.Module) {
			add(GapEmpty, "package or dependency has an error")
		}
	}
	if len(observed) == 0 {
		add(GapEmpty, "no observed packages")
	}
	for importPath := range want {
		if have[importPath] == 0 {
			add(GapMissing, "expected import path not observed")
		}
	}
	for importPath := range have {
		if _, ok := want[importPath]; !ok {
			add(GapUnrecognized, "observed import path not expected")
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

func goPackageModuleError(module *GoPackageModule) bool {
	if module == nil {
		return false
	}
	return module.Error != nil || goPackageModuleError(module.Replace) || goPackageModuleError(module.Update)
}
