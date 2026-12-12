package audit

import (
	"reflect"
	"sort"
	"testing"
)

const goRev = "abc123"

func goFixture(t *testing.T) (Go, []GoVariant) {
	t.Helper()
	s, err := Classify([]string{"go.mod", "tools/x/go.mod", "main.go"})
	if err != nil {
		t.Fatal(err)
	}
	v := func(mod, check string, cgo bool, tags ...string) GoVariant {
		return GoVariant{Module: mod, GOOS: "linux", GOARCH: "amd64", Tags: tags, CGO: cgo, Check: check}
	}
	return s.Go, []GoVariant{
		v("go.mod", "test", false),
		v("go.mod", "race", true, "integration"),
		v("tools/x/go.mod", "vet", false),
		v("tools/x/go.mod", "unsupported", false, "plan9"),
	}
}

func goObserved(exp []GoVariant) []GoObservation {
	out := make([]GoObservation, len(exp))
	for i, v := range exp {
		out[i] = GoObservation{GoVariant: v, Revision: goRev, Evidence: "log-" + v.Check}
	}
	return out
}

func kinds(gaps []GoGap) []string {
	out := make([]string, len(gaps))
	for i, g := range gaps {
		out[i] = g.Kind + ":" + g.Module
	}
	sort.Strings(out)
	return out
}

func TestGoReconcileClean(t *testing.T) {
	sc, exp := goFixture(t)
	if gaps := ReconcileGoModules(sc, exp, goObserved(exp), goRev); len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestGoReconcileStale(t *testing.T) {
	sc, exp := goFixture(t)
	obs := goObserved(exp)
	obs[2].Revision = "old"
	got := kinds(ReconcileGoModules(sc, exp, obs, goRev))
	if want := []string{"stale:tools/x/go.mod"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if gaps := ReconcileGoModules(sc, exp, goObserved(exp), ""); len(gaps) != len(exp) {
		t.Fatalf("empty expected revision must stale every variant, got %v", gaps)
	}
}

func TestGoReconcileExactRevision(t *testing.T) {
	sc, exp := goFixture(t)
	for _, padded := range []string{" " + goRev, goRev + "\n", goRev + "\t"} {
		obs := goObserved(exp)
		obs[0].Revision = padded
		if gaps := ReconcileGoModules(sc, exp, obs, goRev); len(gaps) != 1 || gaps[0].Kind != GapStale {
			t.Fatalf("padded observation %q: %v", padded, gaps)
		}
		if gaps := ReconcileGoModules(sc, exp, obs, padded); len(gaps) != len(exp) {
			t.Fatalf("padded expected revision %q: %v", padded, gaps)
		}
	}
}

func TestGoReconcileOmittedRace(t *testing.T) {
	sc, exp := goFixture(t)
	obs := goObserved(exp)
	obs = append(obs[:1], obs[2:]...)
	gaps := ReconcileGoModules(sc, exp, obs, goRev)
	if len(gaps) != 1 || gaps[0].Kind != GapMissing || gaps[0].Module != "go.mod" {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestGoReconcileVariantMismatchIsMissing(t *testing.T) {
	sc, exp := goFixture(t)
	for name, mutate := range map[string]func(*GoObservation){
		"os":   func(o *GoObservation) { o.GOOS = "windows" },
		"arch": func(o *GoObservation) { o.GOARCH = "arm64" },
		"tags": func(o *GoObservation) { o.Tags = nil },
		"cgo":  func(o *GoObservation) { o.CGO = false },
		"check": func(o *GoObservation) {
			o.Check = "test"
		},
	} {
		obs := goObserved(exp)
		mutate(&obs[1])
		got := kinds(ReconcileGoModules(sc, exp, obs, goRev))
		want := []string{"missing:go.mod", "unrecognized:go.mod"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v want %v", name, got, want)
		}
	}
}

func TestGoReconcileTagOrderIgnored(t *testing.T) {
	sc, _ := goFixture(t)
	exp := []GoVariant{{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Tags: []string{"b", "a"}, Check: "build"}, {Module: "tools/x/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"}}
	obs := goObserved(exp)
	obs[0].Tags = []string{"a", "b", "a"}
	if gaps := ReconcileGoModules(sc, exp, obs, goRev); len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestGoReconcileNestedModuleNotSatisfiedByParent(t *testing.T) {
	sc, exp := goFixture(t)
	obs := goObserved(exp)
	obs[2].Module = "go.mod"
	obs[3].Module = "go.mod"
	got := kinds(ReconcileGoModules(sc, exp, obs, goRev))
	want := []string{"missing:tools/x/go.mod", "missing:tools/x/go.mod", "unrecognized:go.mod", "unrecognized:go.mod"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestGoReconcileModuleWithoutExpectations(t *testing.T) {
	sc, exp := goFixture(t)
	gaps := ReconcileGoModules(sc, exp[:2], goObserved(exp[:2]), goRev)
	if len(gaps) != 1 || gaps[0].Kind != GapMissing || gaps[0].Module != "tools/x/go.mod" || gaps[0].Variant != "" {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestGoReconcileDuplicateEmptyUnrecognized(t *testing.T) {
	sc, exp := goFixture(t)
	obs := goObserved(exp)
	obs = append(obs, obs[0])
	obs[1].Evidence = "  "
	obs = append(obs, GoObservation{GoVariant: GoVariant{Module: "other/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "test"}, Revision: goRev, Evidence: "x"})
	obs = append(obs, GoObservation{GoVariant: GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "lint"}, Revision: goRev, Evidence: "x"})
	got := kinds(ReconcileGoModules(sc, exp, obs, goRev))
	want := []string{"duplicate:go.mod", "empty:go.mod", "unrecognized:go.mod", "unrecognized:other/go.mod"}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestGoReconcileBlankRevisionNeverCovers(t *testing.T) {
	sc, exp := goFixture(t)
	obs := goObserved(exp)
	for i := range obs {
		obs[i].Revision = " \t"
	}
	if gaps := ReconcileGoModules(sc, exp, obs, " \t"); len(gaps) != len(exp) {
		t.Fatalf("blank revision must stale every variant, got %v", gaps)
	}
}

func TestGoReconcileUnsupportedAloneIsNotCoverage(t *testing.T) {
	sc, exp := goFixture(t)
	only := []GoVariant{exp[0], exp[3]}
	got := kinds(ReconcileGoModules(sc, only, goObserved(only), goRev))
	if want := []string{"missing:tools/x/go.mod"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	obs := goObserved(exp)
	obs[0].Check = "unsupported"
	got = kinds(ReconcileGoModules(sc, exp, obs, goRev))
	if want := []string{"missing:go.mod", "unrecognized:go.mod"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unsupported record satisfied a required check: %v", got)
	}
}

func TestGoReconcileScopeAndTagHygiene(t *testing.T) {
	sc, exp := goFixture(t)
	sc.Modules = append(sc.Modules, "go.mod", " ")
	got := kinds(ReconcileGoModules(sc, exp, goObserved(exp), goRev))
	if want := []string{"duplicate:go.mod", "empty: "}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	bad := []GoVariant{{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Tags: []string{"a\r"}, Check: "build"}}
	sc, _ = goFixture(t)
	got = kinds(ReconcileGoModules(sc, bad, nil, goRev))
	if want := []string{"missing:go.mod", "missing:tools/x/go.mod", "unrecognized:go.mod"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestGoReconcileNoGoScope(t *testing.T) {
	if gaps := ReconcileGoModules(Go{}, nil, nil, ""); len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestGoReconcileOrphanSources(t *testing.T) {
	s, err := Classify([]string{"a/go.mod", "a/b/x.go", "a/b/c/go.mod", "orphan/y.go", "z.go", "README.md"})
	if err != nil {
		t.Fatal(err)
	}
	exp := []GoVariant{
		{Module: "a/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"},
		{Module: "a/b/c/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"},
	}
	got := kinds(ReconcileGoModules(s.Go, exp, goObserved(exp), goRev))
	if want := []string{"orphan:orphan/y.go", "orphan:z.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// a root go.mod covers every source beneath it
	sc, exp2 := goFixture(t)
	if gaps := ReconcileGoModules(sc, exp2, goObserved(exp2), goRev); len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestGoReconcileWorkspaceOnlyAndSourcesWithoutModule(t *testing.T) {
	s, err := Classify([]string{"go.work", "cmd/m.go", "cmd/m.go.txt"})
	if err != nil {
		t.Fatal(err)
	}
	got := kinds(ReconcileGoModules(s.Go, nil, nil, goRev))
	if want := []string{"orphan:cmd/m.go", "orphan:go.work"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	s, _ = Classify([]string{"go.work", "m/go.mod"})
	exp := []GoVariant{{Module: "m/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"}}
	if gaps := ReconcileGoModules(s.Go, exp, goObserved(exp), goRev); len(gaps) != 0 {
		t.Fatalf("workspace with a module is not orphaned: %v", gaps)
	}
	g := Go{Sources: []string{"a.go", "a.go"}}
	if gaps := ReconcileGoModules(g, nil, nil, goRev); len(gaps) != 1 {
		t.Fatalf("duplicate source reported once, got %v", gaps)
	}
}

func TestGoReconcileNoGapOnNonGoScope(t *testing.T) {
	s, err := Classify([]string{"README.md", "app/main.py", "Cargo.toml"})
	if err != nil {
		t.Fatal(err)
	}
	if gaps := ReconcileGoModules(s.Go, nil, nil, goRev); len(gaps) != 0 {
		t.Fatalf("pure non-Go scope produced %v", gaps)
	}
}

func TestGoReconcileTargetSyntaxNotAvailability(t *testing.T) {
	sc, _ := goFixture(t)
	mk := func(goos, goarch, check string) []GoVariant {
		return []GoVariant{
			{Module: "go.mod", GOOS: goos, GOARCH: goarch, Check: check},
			{Module: "tools/x/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"},
		}
	}
	for _, bad := range [][2]string{{"linux ", "amd64"}, {"linux", " amd64"}, {"li nux", "amd64"}, {"linux", "amd\t64"}, {"linux\n", "amd64"}, {"linux", "amd64/v2"}, {"Linux", "amd64"}, {"linux", "arm64,"}, {"lin-ux", "amd64"}, {"linux", ""}} {
		exp := mk(bad[0], bad[1], "build")
		got := kinds(ReconcileGoModules(sc, exp, nil, goRev))
		want := []string{"missing:go.mod", "missing:tools/x/go.mod", "unrecognized:go.mod"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%q/%q: got %v want %v", bad[0], bad[1], got, want)
		}
		obs := goObserved(mk("linux", "amd64", "build"))
		obs[0].GOOS, obs[0].GOARCH = bad[0], bad[1]
		got = kinds(ReconcileGoModules(sc, mk("linux", "amd64", "build"), obs, goRev))
		want = []string{"missing:go.mod", "unrecognized:go.mod"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("observed %q/%q: got %v want %v", bad[0], bad[1], got, want)
		}
	}
	// well-formed targets the host cannot run are valid syntax: no catalog, no gap.
	for _, tgt := range [][2]string{{"plan9", "386"}, {"madeup", "arch9"}, {"wasip1", "wasm"}, {"linux", "ppc64le"}} {
		exp := mk(tgt[0], tgt[1], "unsupported")
		exp = append(exp, GoVariant{Module: "go.mod", GOOS: "linux", GOARCH: "amd64", Check: "build"})
		if gaps := ReconcileGoModules(sc, exp, goObserved(exp), goRev); len(gaps) != 0 {
			t.Fatalf("%v: syntax-valid target gapped: %v", tgt, gaps)
		}
	}
}

func TestGoReconcileBadExpectations(t *testing.T) {
	sc, exp := goFixture(t)
	bad := append([]GoVariant{}, exp...)
	bad = append(bad, exp[0], GoVariant{Module: "ghost/go.mod", GOOS: "linux", GOARCH: "amd64", Check: "test"}, GoVariant{Module: "go.mod", Check: "test"})
	got := kinds(ReconcileGoModules(sc, bad, goObserved(exp), goRev))
	want := []string{"duplicate:go.mod", "unrecognized:ghost/go.mod", "unrecognized:go.mod"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
