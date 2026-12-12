package main

import (
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

const variantRev = "abc123"

func variantScope() audit.Scope {
	return audit.Scope{Go: audit.Go{Modules: []string{"go.mod"}}}
}

const variantExpected = `{"module":"go.mod","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"check":"build"}`

func variantObserved(rev, evidence string) string {
	return `{"module":"go.mod","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"check":"build","revision":"` + rev + `","evidence":"` + evidence + `"}`
}

func variantInput(expected, observed string) []byte {
	return []byte(`{"expected":[` + expected + `],"observed":[` + observed + `]}`)
}

func TestReconcileGoVariantsComplete(t *testing.T) {
	gaps, err := reconcileGoVariants(variantScope(), variantInput(variantExpected, variantObserved(variantRev, "ok")), variantRev)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v err %v", gaps, err)
	}
}

func TestReconcileGoVariantsGaps(t *testing.T) {
	cases := map[string]struct {
		input []byte
		rev   string
		kind  string
	}{
		"missing observation": {variantInput(variantExpected, ""), variantRev, audit.GapMissing},
		"stale":               {variantInput(variantExpected, variantObserved("old", "ok")), variantRev, audit.GapStale},
		"empty evidence":      {variantInput(variantExpected, variantObserved(variantRev, " ")), variantRev, audit.GapEmpty},
		"duplicate":           {variantInput(variantExpected, variantObserved(variantRev, "a")+","+variantObserved(variantRev, "b")), variantRev, audit.GapDuplicate},
		"no expected":         {variantInput("", variantObserved(variantRev, "ok")), variantRev, audit.GapMissing},
	}
	for name, c := range cases {
		gaps, err := reconcileGoVariants(variantScope(), c.input, c.rev)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		found := false
		for _, g := range gaps {
			found = found || g.Kind == c.kind
		}
		if !found {
			t.Errorf("%s: want %s in %v", name, c.kind, gaps)
		}
	}
}

func TestReconcileGoVariantsRejectsRevision(t *testing.T) {
	in := variantInput(variantExpected, variantObserved(variantRev, "ok"))
	for _, rev := range []string{"", " ", " abc123"} {
		if _, err := reconcileGoVariants(variantScope(), in, rev); err == nil {
			t.Errorf("revision %q accepted", rev)
		}
	}
}

func TestDecodeGoVariantsStrict(t *testing.T) {
	obs := variantObserved(variantRev, "ok")
	bad := map[string]string{
		"not json":          `nope`,
		"array root":        `[]`,
		"trailing":          string(variantInput(variantExpected, obs)) + ` {}`,
		"unknown top":       `{"expected":[],"observed":[],"extra":1}`,
		"missing observed":  `{"expected":[]}`,
		"missing expected":  `{"observed":[]}`,
		"null expected":     `{"expected":null,"observed":[]}`,
		"duplicate top":     `{"expected":[],"expected":[],"observed":[]}`,
		"unknown field":     strings.Replace(string(variantInput(variantExpected, obs)), `"cgo":false,"check":"build"}`, `"cgo":false,"check":"build","x":1}`, 1),
		"case key":          strings.Replace(string(variantInput(variantExpected, obs)), `"module":"go.mod","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"check":"build"}`, `"Module":"go.mod","goos":"linux","goarch":"amd64","tags":[],"cgo":false,"check":"build"}`, 1),
		"revision expected": `{"expected":[{"module":"m","goos":"a","goarch":"b","tags":[],"cgo":false,"check":"build","revision":"r","evidence":"e"}],"observed":[]}`,
		"missing tags":      `{"expected":[{"module":"m","goos":"a","goarch":"b","cgo":false,"check":"build"}],"observed":[]}`,
		"null tags":         `{"expected":[{"module":"m","goos":"a","goarch":"b","tags":null,"cgo":false,"check":"build"}],"observed":[]}`,
		"missing cgo":       `{"expected":[{"module":"m","goos":"a","goarch":"b","tags":[],"check":"build"}],"observed":[]}`,
		"string cgo":        `{"expected":[{"module":"m","goos":"a","goarch":"b","tags":[],"cgo":"no","check":"build"}],"observed":[]}`,
		"missing evidence":  `{"expected":[],"observed":[{"module":"m","goos":"a","goarch":"b","tags":[],"cgo":false,"check":"build","revision":"r"}]}`,
		"duplicate field":   `{"expected":[{"module":"m","module":"n","goos":"a","goarch":"b","tags":[],"cgo":false,"check":"build"}],"observed":[]}`,
		"bad utf8":          "{\"expected\":[],\"observed\":[],\"\xff\":1}",
	}
	for name, in := range bad {
		if _, _, err := decodeGoVariants([]byte(in)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestReconcileGoVariantsOutOfScope(t *testing.T) {
	in := strings.ReplaceAll(string(variantInput(variantExpected, variantObserved(variantRev, "ok"))), `"module":"go.mod"`, `"module":"other/go.mod"`)
	gaps, err := reconcileGoVariants(variantScope(), []byte(in), variantRev)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, g := range gaps {
		found = found || g.Kind == audit.GapUnrecognized
	}
	if !found {
		t.Fatalf("want unrecognized in %v", gaps)
	}
}
