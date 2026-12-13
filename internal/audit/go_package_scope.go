package audit

import (
	"errors"
	"path"
	"strings"
)

// GoPackageScope is the source-first result of reconciling one go-list stream
// with a frozen Go module scope. It records observations and gaps; it never
// reports that a check ran or passed.
type GoPackageScope struct {
	Variant  GoVariant
	Expected []string
	Observed []GoPackage
	Gaps     []GoGap
}

// GoPackageScopeFor binds go-list evidence to one module in frozenScope and
// reconciles only caller-declared primary imports. The caller owns inventory
// authentication; this function performs no file reads or execution.
func GoPackageScopeFor(frozenScope Go, variant GoVariant, expected []string, raw []byte) (GoPackageScope, error) {
	result := GoPackageScope{
		Variant:  variant,
		Expected: append([]string(nil), expected...),
	}
	if !goModuleInScope(frozenScope, variant.Module) {
		result.Gaps = []GoGap{{Kind: GapUnrecognized, Module: variant.Module, Variant: goVariantLabel(variant), Detail: "variant module not in frozen scope"}}
		return result, errors.New("go package scope: module not in frozen scope")
	}
	observed, err := ParseGoListVariant(raw, variant)
	if err != nil {
		result.Gaps = []GoGap{{Kind: GapEmpty, Module: variant.Module, Variant: goVariantLabel(variant), Detail: "go list stream parse failed"}}
		return result, err
	}
	result.Observed = observed
	result.Gaps = GoPackageGaps(variant, expected, observed)
	// Module metadata can contradict a caller's declaration. Agreement
	// cannot authenticate the checkout or the target used to run go list.
	for _, pkg := range observed {
		if pkg.DepOnly {
			continue
		}
		m := pkg.Module
		if m == nil || m.Path == "" || m.GoMod == "" || m.Dir == "" {
			result.Gaps = append(result.Gaps, GoGap{Kind: GapMissing, Module: variant.Module, Variant: goVariantLabel(variant), Detail: "missing primary module identity"})
			continue
		}
		modFile := strings.ReplaceAll(m.GoMod, "\\", "/")
		dir := strings.ReplaceAll(m.Dir, "\\", "/")
		name, _, _ := strings.Cut(pkg.ImportPath, " [")
		if !m.Main || !strings.HasSuffix(modFile, "/"+variant.Module) || path.Join(dir, "go.mod") != modFile ||
			(name != m.Path && !strings.HasPrefix(name, m.Path+"/")) {
			result.Gaps = append(result.Gaps, GoGap{Kind: GapUnrecognized, Module: variant.Module, Variant: goVariantLabel(variant), Detail: "primary module contradicts declared scope"})
		}
	}
	return result, nil
}

func goModuleInScope(scope Go, module string) bool {
	for _, candidate := range scope.Modules {
		if candidate == module {
			return true
		}
	}
	return false
}

func goVariantLabel(variant GoVariant) string {
	key, _ := variant.key()
	return key.String()
}

// PackageVariantKey identifies a declared package stream using the same
// normalized tags and target semantics as module reconciliation.
func (v GoVariant) PackageVariantKey() ([2]string, error) {
	k, bad := v.key()
	if bad != "" || v.Module == "" {
		return [2]string{}, errors.New("invalid declared variant")
	}
	return [2]string{v.Module, k.String()}, nil
}
