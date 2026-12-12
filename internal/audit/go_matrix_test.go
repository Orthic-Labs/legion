package audit

import "testing"

func mxVariant(mod, check string) GoVariant {
	return GoVariant{Module: mod, GOOS: "linux", GOARCH: "amd64", Check: check}
}

func mxKinds(gaps []GoGap) map[string]int {
	out := map[string]int{}
	for _, g := range gaps {
		out[g.Kind]++
	}
	return out
}

func TestGoMatrixComplete(t *testing.T) {
	sc := Go{Modules: []string{"go.mod", "tools/go.mod"}}
	m := []GoRequirement{{"go.mod", []string{"build", "test"}}, {"tools/go.mod", []string{"vet"}}}
	exp := []GoVariant{mxVariant("go.mod", "build"), mxVariant("go.mod", "test"), mxVariant("tools/go.mod", "vet")}
	if gaps := GoMatrixGaps(sc, m, exp); len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
}

func TestGoMatrixFailsClosed(t *testing.T) {
	sc := Go{Modules: []string{"go.mod", "tools/go.mod"}}
	full := []GoVariant{mxVariant("go.mod", "build"), mxVariant("go.mod", "test"), mxVariant("tools/go.mod", "build")}
	cases := []struct {
		name string
		m    []GoRequirement
		exp  []GoVariant
		kind string
	}{
		{"nil matrix", nil, full, GapMissing},
		{"omitted module", []GoRequirement{{"go.mod", []string{"build"}}}, full, GapMissing},
		{"omitted kind", []GoRequirement{{"go.mod", []string{"build", "race"}}, {"tools/go.mod", []string{"build"}}}, full, GapMissing},
		{"empty checks", []GoRequirement{{"go.mod", nil}, {"tools/go.mod", []string{"build"}}}, full, GapEmpty},
		{"unknown kind", []GoRequirement{{"go.mod", []string{"lint"}}, {"tools/go.mod", []string{"build"}}}, full, GapUnrecognized},
		{"unsupported kind", []GoRequirement{{"go.mod", []string{"unsupported"}}, {"tools/go.mod", []string{"build"}}}, full, GapUnrecognized},
		{"outside scope", []GoRequirement{{"go.mod", []string{"build"}}, {"tools/go.mod", []string{"build"}}, {"x/go.mod", []string{"build"}}}, full, GapUnrecognized},
		{"duplicate module", []GoRequirement{{"go.mod", []string{"build"}}, {"go.mod", []string{"build"}}, {"tools/go.mod", []string{"build"}}}, full, GapDuplicate},
		{"duplicate kind", []GoRequirement{{"go.mod", []string{"build", "build"}}, {"tools/go.mod", []string{"build"}}}, full, GapDuplicate},
		{"parent does not satisfy nested", []GoRequirement{{"go.mod", []string{"build"}}, {"tools/go.mod", []string{"test"}}}, full, GapMissing},
		{"unsupported variant no cover", []GoRequirement{{"go.mod", []string{"build"}}, {"tools/go.mod", []string{"build"}}},
			[]GoVariant{mxVariant("go.mod", "build"), mxVariant("tools/go.mod", "unsupported")}, GapMissing},
		{"invalid variant no cover", []GoRequirement{{"go.mod", []string{"build"}}, {"tools/go.mod", []string{"build"}}},
			[]GoVariant{mxVariant("go.mod", "build"), {Module: "tools/go.mod", Check: "build"}}, GapMissing},
	}
	for _, c := range cases {
		if got := mxKinds(GoMatrixGaps(sc, c.m, c.exp)); got[c.kind] == 0 {
			t.Errorf("%s: want %s gap, got %v", c.name, c.kind, got)
		}
	}
}

func TestGoMatrixEmptyScope(t *testing.T) {
	if gaps := GoMatrixGaps(Go{}, nil, nil); len(gaps) != 0 {
		t.Fatalf("empty scope must be quiet: %v", gaps)
	}
	if gaps := GoMatrixGaps(Go{Modules: []string{" "}}, nil, nil); len(gaps) == 0 {
		t.Fatal("blank scope module must gap")
	}
}
