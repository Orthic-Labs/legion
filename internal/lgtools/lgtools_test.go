package lgtools

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/decide"
	"github.com/Orthic-Labs/legion/internal/repoctx"
)

func TestFormatFloatMatchesPythonRepr(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{1.0, "1.0"},
		{100.0, "100.0"},
		{0.5, "0.5"},
		{1234.5, "1234.5"},
		{1e-7, "1e-7"},
		{-2.5, "-2.5"},
	}
	for _, c := range cases {
		if got := formatFloat(c.in); got != c.want {
			t.Errorf("formatFloat(%v) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := formatFloat(negZero()); got != "-0.0" {
		t.Errorf("formatFloat(-0) = %q, want -0.0", got)
	}
}

func negZero() float64 {
	z := 0.0
	return -z
}

func TestRoundRustHalfAwayFromZero(t *testing.T) {
	cases := []struct{ in, want float64 }{{2.5, 3}, {-2.5, -3}, {2.4, 2}, {0, 0}}
	for _, c := range cases {
		if got := roundRust(c.in); got != c.want {
			t.Errorf("roundRust(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestHexToRGBNegativeCases(t *testing.T) {
	if rgb, err := hexToRGB("#fff"); err != nil || rgb != [3]float64{255, 255, 255} {
		t.Errorf("#fff = %v, err %v", rgb, err)
	}
	for _, bad := range []string{"zz", "#12345", "#gggggg", ""} {
		if _, err := hexToRGB(bad); err == nil {
			t.Errorf("hexToRGB(%q) accepted a bad colour", bad)
		} else if !strings.HasPrefix(err.Error(), "bad hex: ") {
			t.Errorf("hexToRGB(%q) error = %q", bad, err.Error())
		}
	}
}

func TestContrastRatioBlackWhite(t *testing.T) {
	ratio, err := contrastRatio("#000", "#fff")
	if err != nil {
		t.Fatal(err)
	}
	if d := ratio - 21.0; d > 1e-9 || d < -1e-9 {
		t.Errorf("black/white ratio = %v, want 21", ratio)
	}
}

func TestDumpValueShape(t *testing.T) {
	got := dumpValue(repoctx.Object{{Key: "a", Value: []any{}}, {Key: "b", Value: repoctx.Object{}}}, 0)
	want := "{\n  \"a\": [],\n  \"b\": {}\n}"
	if got != want {
		t.Errorf("dumpValue = %q, want %q", got, want)
	}
}

func TestRunBrandIdentityContrast(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunBrandIdentity([]string{"contrast", "#000", "#fff"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), `"ratio": 21.0`) || !strings.Contains(out.String(), `"AA_normal": true`) {
		t.Errorf("contrast output = %s", out.String())
	}
}

func TestRunBrandIdentityNegative(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantErr  string
	}{
		{"bad hex", []string{"contrast", "zz", "#fff"}, 2, "error: bad hex: zz"},
		{"missing args", []string{"contrast", "#fff"}, 2, "error: usage: contrast <fg> <bg>"},
		{"unknown command", []string{"nope"}, 2, "usage: contrast"},
		{"no command", nil, 2, "usage: contrast"},
		{"audit not a list", []string{"audit", "{}"}, 2, "invalid type: map, expected a sequence"},
		{"audit missing bg", []string{"audit", `[{"fg":"#000"}]`}, 2, "missing field `bg`"},
		{"oklch-to-hex not numbers", []string{"oklch-to-hex", "x", "0", "0"}, 2, "L, C, H must be numbers"},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		code := RunBrandIdentity(c.args, &out, &errOut)
		if code != c.wantCode || !strings.Contains(errOut.String(), c.wantErr) {
			t.Errorf("%s: exit %d stderr %q, want exit %d containing %q", c.name, code, errOut.String(), c.wantCode, c.wantErr)
		}
	}
}

func TestRunBrandIdentityAudit(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunBrandIdentity([]string{"audit", `[{"fg":"#000","bg":"#fff","min":4.5}]`}, &out, &errOut); code != 0 {
		t.Errorf("passing audit exit %d", code)
	}
	if !strings.Contains(out.String(), `"allPass": true`) {
		t.Errorf("passing audit output = %s", out.String())
	}
	out.Reset()
	if code := RunBrandIdentity([]string{"audit", `[{"fg":"#777","bg":"#888"}]`}, &out, &errOut); code != 1 {
		t.Errorf("failing audit exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), `"allPass": false`) {
		t.Errorf("failing audit output = %s", out.String())
	}
}

func TestRunRouteArgumentErrors(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunRoute([]string{"--cwd"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Errorf("--cwd without value exit %d", code)
	}
	out.Reset()
	errOut.Reset()
	if code := RunRoute(nil, strings.NewReader("   \n"), &out, &errOut); code != 2 {
		t.Errorf("empty prompt exit %d", code)
	}
}

func TestRunRouteRecordsTheRouteUnlessToldNotTo(t *testing.T) {
	dir := t.TempDir()
	var gotProj string
	var got map[string]any
	rec := RouteDeps{Record: func(proj string, data map[string]any) bool { gotProj, got = proj, data; return true }}
	var out, errOut bytes.Buffer
	if code := RunRouteWith([]string{"--cwd", dir, "fix", "the", "parser"}, strings.NewReader(""), &out, &errOut, rec); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	if got == nil || got["intent"] == nil || got["risk"] == nil || gotProj != repoctx.ProjectRootFor(dir) || errOut.Len() != 0 {
		t.Fatalf("recorded %v for %q, stderr %q", got, gotProj, errOut.String())
	}
	got = nil
	if code := RunRouteWith([]string{"--no-record", "fix", "the", "parser"}, strings.NewReader(""), &out, &errOut, rec); code != 0 || got != nil {
		t.Fatalf("--no-record still recorded %v (exit %d)", got, code)
	}
	errOut.Reset()
	if code := RunRouteWith([]string{"fix", "the", "parser"}, strings.NewReader(""), &out, &errOut, RouteDeps{Record: func(string, map[string]any) bool { return false }}); code != 0 || !strings.Contains(errOut.String(), "route event not recorded") {
		t.Fatalf("a failed write must be reported and not fail the route: exit %d, stderr %q", code, errOut.String())
	}
}

func TestRunRouteHonoursTheProjectDirOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LEGION_PROJECT_DIR", dir)
	var gotProj string
	rec := RouteDeps{Record: func(proj string, _ map[string]any) bool { gotProj = proj; return true }}
	var out, errOut bytes.Buffer
	if code := RunRouteWith([]string{"fix", "the", "parser"}, strings.NewReader(""), &out, &errOut, rec); code != 0 || gotProj != repoctx.Slash(dir) {
		t.Fatalf("without --cwd the route goes to LEGION_PROJECT_DIR: exit %d, recorded for %q, want %q", code, gotProj, repoctx.Slash(dir))
	}
}

func TestRunRouteLine(t *testing.T) {
	var out, errOut bytes.Buffer
	code := RunRoute([]string{"--line", "--no-record", "fix", "the", "parser"}, strings.NewReader(""), &out, &errOut)
	if code != 0 || !strings.HasPrefix(out.String(), "legion route: role=") {
		t.Errorf("route line exit %d output %q", code, out.String())
	}
}

func TestClassifyConflictsLabelsEachBlock(t *testing.T) {
	saved := conflictsDecide
	defer func() { conflictsDecide = saved }()
	var asked decide.Request
	conflictsDecide = func(_ context.Context, req decide.Request) (decide.Result, error) {
		asked = req
		return decide.Result{Answers: map[string]map[string]any{"c1": {"choice": "both", "p": 0.9}, "c2": {"p": 0.4}}}, nil
	}
	found := []conflictEntry{
		{ID: "c1", File: "a.go", Block: repoctx.Conflict{Ours: "x", Theirs: "y"}},
		{ID: "c2", File: "b.go", Block: repoctx.Conflict{Ours: "p", Theirs: "q"}},
	}
	labels, err := classifyConflicts(found)
	if err != nil || len(labels) != 1 || labels["c1"] != (conflictLabel{"both", 0.9}) {
		t.Fatalf("labels %v err %v", labels, err)
	}
	if asked.Label != "conflict" || len(asked.Questions) != 2 {
		t.Fatalf("request %+v", asked)
	}
	conflictsDecide = func(context.Context, decide.Request) (decide.Result, error) {
		return decide.Result{}, errors.New("the decision model is off")
	}
	if _, err := classifyConflicts(found); err == nil {
		t.Fatal("a decision failure must be returned so the listing reports it")
	}
}
