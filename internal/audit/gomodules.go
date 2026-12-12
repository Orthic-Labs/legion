package audit

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

const (
	GapMissing      = "missing"
	GapStale        = "stale"
	GapDuplicate    = "duplicate"
	GapUnrecognized = "unrecognized"
	GapEmpty        = "empty"
)

type GoVariant struct {
	Module string
	GOOS   string
	GOARCH string
	Tags   []string
	CGO    bool
	Check  string
}

type GoObservation struct {
	GoVariant
	Revision string
	Evidence string
}

type GoGap struct {
	Kind    string
	Module  string
	Variant string
	Detail  string
}

type goKey struct {
	module string
	goos   string
	goarch string
	tags   string
	cgo    bool
	check  string
}

func goChecks(c string) bool {
	switch c {
	case "build", "vet", "test", "race", "unsupported":
		return true
	}
	return false
}

func (v GoVariant) key() (goKey, string) {
	tags := make([]string, 0, len(v.Tags))
	seen := make(map[string]struct{}, len(v.Tags))
	bad := ""
	for _, t := range v.Tags {
		if t == "" || strings.ContainsRune(t, ',') || strings.IndexFunc(t, unicode.IsSpace) >= 0 {
			bad = "invalid tag"
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		tags = append(tags, t)
	}
	sort.Strings(tags)
	k := goKey{v.Module, v.GOOS, v.GOARCH, strings.Join(tags, ","), v.CGO, v.Check}
	switch {
	case v.GOOS == "" || v.GOARCH == "":
		bad = "missing GOOS or GOARCH"
	case !goChecks(v.Check):
		bad = fmt.Sprintf("unknown check %q", v.Check)
	}
	return k, bad
}

func (k goKey) String() string {
	return fmt.Sprintf("%s %s/%s tags=%s cgo=%t", k.check, k.goos, k.goarch, k.tags, k.cgo)
}

// ReconcileGoModules keys modules by go.mod path, so a parent never satisfies a nested module.
func ReconcileGoModules(scope Go, expected []GoVariant, observed []GoObservation, revision string) []GoGap {
	var gaps []GoGap
	gap := func(kind, module, variant, detail string) {
		gaps = append(gaps, GoGap{Kind: kind, Module: module, Variant: variant, Detail: detail})
	}
	inScope := make(map[string]struct{}, len(scope.Modules))
	modules := make([]string, 0, len(scope.Modules))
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

	want := make(map[goKey]struct{}, len(expected))
	covered := make(map[string]struct{}, len(expected))
	for _, v := range expected {
		k, bad := v.key()
		if _, ok := inScope[v.Module]; !ok {
			bad = "module not in scope"
		}
		if bad != "" {
			gap(GapUnrecognized, v.Module, k.String(), "expected variant: "+bad)
			continue
		}
		if _, dup := want[k]; dup {
			gap(GapDuplicate, v.Module, k.String(), "expected variant listed twice")
			continue
		}
		want[k] = struct{}{}
		if v.Check != "unsupported" {
			covered[v.Module] = struct{}{}
		}
	}
	for _, m := range modules {
		if _, ok := covered[m]; !ok {
			gap(GapMissing, m, "", "no expected build, vet, test or race variant")
		}
	}

	got := make(map[goKey][]GoObservation, len(observed))
	for _, o := range observed {
		k, bad := o.key()
		if _, ok := inScope[o.Module]; !ok {
			bad = "module not in scope"
		}
		if bad == "" {
			if _, ok := want[k]; !ok {
				bad = "not an expected variant"
			}
		}
		if bad != "" {
			gap(GapUnrecognized, o.Module, k.String(), bad)
			continue
		}
		got[k] = append(got[k], o)
	}

	invalidRevision := revision == "" || strings.TrimSpace(revision) != revision
	for k := range want {
		obs := got[k]
		switch {
		case len(obs) == 0:
			gap(GapMissing, k.module, k.String(), "no observation")
		case len(obs) > 1:
			gap(GapDuplicate, k.module, k.String(), fmt.Sprintf("%d observations", len(obs)))
		case strings.TrimSpace(obs[0].Evidence) == "":
			gap(GapEmpty, k.module, k.String(), "no evidence")
		case invalidRevision || obs[0].Revision != revision:
			gap(GapStale, k.module, k.String(), fmt.Sprintf("observed %q, expected %q", obs[0].Revision, revision))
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
