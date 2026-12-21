package legioncli

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/audit"
)

func TestOrdinaryVisualReportsFrozenComparisons(t *testing.T) {
	root, assets := copyFixture(t, "app"), realTempDir(t)
	dest := func(name string) string { return filepath.Join(assets, name) }
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(dest(name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	frame := func(red uint8) []byte {
		img := image.NewRGBA(image.Rect(0, 0, 3, 2))
		img.SetRGBA(1, 0, color.RGBA{R: red, A: 255})
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		return data.Bytes()
	}
	const spec = `{"expected":{"cases":[{"route":"/"}]},"captures":[{"id":"home","route":"/","path":"actual.png"%s}]}`
	write("actual.png", frame(255))
	write("baseline.png", frame(255))
	write("changed.png", frame(0))
	write("invalid.png", []byte("invalid"))
	for _, tc := range []struct {
		name, baseline, status string
		findings               int
	}{
		{"match", "baseline.png", audit.CheckChecked, 0},
		{"mismatch", "changed.png", audit.CheckChecked, 1},
		{"review", "", audit.CheckGap, 0},
		{"missing", "missing.png", audit.CheckGap, 0},
		{"invalid", "invalid.png", audit.CheckGap, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			extra := ""
			if tc.baseline != "" {
				extra = fmt.Sprintf(`,"baseline":%q`, tc.baseline)
			}
			write("input.json", []byte(fmt.Sprintf(spec, extra)))
			run := newRun(t, root, "--visual-spec", dest("input.json"))
			facts := readFacts(t, run)
			row := mustRow(t, facts, "legacy.visual.core")
			if row.Status != tc.status || row.Findings != tc.findings || len(facts.Visual) < 2 {
				t.Fatalf("got %+v, outputs %v", row, facts.Visual)
			}
			if _, err := audit.WriteOrdinaryReport(run); err != nil {
				t.Fatal(err)
			}
			md, err := os.ReadFile(filepath.Join(run, "report.md"))
			if err != nil || !bytes.Contains(md, []byte("checks/visual-001-path.png")) {
				t.Fatal("capture link missing", err)
			}
			evidence := filepath.Join(run, "checks", "visual-001-path.png")
			if err := os.WriteFile(evidence, frame(22), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := audit.VerifyOrdinaryRun(run)
			if err != nil || report.Intact || !strings.Contains(strings.Join(report.Problems, " "), "visual-001-path.png") {
				t.Fatalf("altered capture: %+v %v", report, err)
			}
		})
	}
	for _, name := range []string{"actual.png", "../other.png", "http://example.invalid/x.png"} {
		write("input.json", []byte(fmt.Sprintf(spec, fmt.Sprintf(`,"baseline":%q`, name))))
		code, doc, diag := auditJSON(t, root, "--visual-spec", dest("input.json"))
		if code != 2 || doc != nil || !strings.Contains(diag, "--visual-spec") {
			t.Fatalf("accepted %q: %d %s", name, code, diag)
		}
	}
}

func TestOrdinaryVisualNeverModifiesSignedRoute(t *testing.T) {
	for _, arg := range []string{"--out", "--expected", "--plan", "--inventory", "--visual-spec"} {
		if code, _, diag := auditJSON(t, t.TempDir(), "--visual-spec", "spec.json", arg, "path"); code != 2 || !strings.Contains(diag, "--visual-spec") {
			t.Fatalf("%s: %d %s", arg, code, diag)
		}
	}
}
