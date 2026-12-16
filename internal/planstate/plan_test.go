package planstate

import (
	"strings"
	"testing"
)

const planHead = "# Plan\n\n## Slices\n\n| id | goal | files | needs | depends | parallel | verify | criteria | final |\n|---|---|---|---|---|---|---|---|---|\n"

func planOf(rows ...string) string { return planHead + strings.Join(rows, "\n") + "\n" }

func TestValidatePlan(t *testing.T) {
	existing := map[string]bool{"go.mod": true}
	exists := func(p string) bool { return existing[p] }
	tests := []struct {
		name     string
		plan     string
		criteria []string
		task     bool
		want     string
	}{
		{"sound plan", planOf(
			"| S1 | a | `a/x.go` | go.mod | - | yes | `go test ./a` | ac1 | no |",
			"| S2 | b | b/y.go | - | START | yes | manual | ac2 | no |",
			"| S3 | c | c.go | a/x.go | S1, S2 | no | `go vet` | - | yes |"), []string{"ac1", "ac2"}, true, ""},
		{"cycle", planOf(
			"| S1 | a | a | - | - | no | `x` | - | no |",
			"| S2 | b | b | - | S3 | no | `x` | - | no |",
			"| S3 | c | c | - | S2 | no | `x` | - | no |"), nil, false, "dependency cycle: S2 -> S3 -> S2"},
		{"unknown dependency", planOf("| S1 | a | a | - | S9 | no | `x` | - | no |"), nil, false, "S1: depends on unknown slice S9"},
		{"self dependency", planOf("| S1 | a | a | - | S1 | no | `x` | - | no |"), nil, false, "S1: depends on itself"},
		{"duplicate id", planOf(
			"| S1 | a | a | - | - | no | `x` | - | no |",
			"| S1 | b | b | - | - | no | `x` | - | no |"), nil, false, "S1: duplicate slice id"},
		{"missing verify", planOf("| S1 | a | a | - | - | no | - | - | no |"), nil, false, "S1: no verify command"},
		{"bad parallel", planOf("| S1 | a | a | - | - | maybe | `x` | - | no |"), nil, false, "parallel must be yes or no"},
		{"empty goal", planOf("| S1 |  | a | - | - | no | `x` | - | no |"), nil, false, "S1: empty goal"},
		{"malformed id", planOf("| one | a | a | - | - | no | `x` | - | no |"), nil, false, "malformed slice id"},
		{"parallel overlap", planOf(
			"| S1 | a | src/a.go | - | - | yes | `x` | - | no |",
			"| S2 | b | src/a.go | - | - | yes | `x` | - | no |"), nil, false, "S1 and S2 run in parallel and both write src/a.go"},
		{"glob overlap", planOf(
			"| S1 | a | src/*.go | - | - | yes | `x` | - | no |",
			"| S2 | b | src/b.go | - | - | yes | `x` | - | no |"), nil, false, "src/*.go / src/b.go"},
		{"directory overlap", planOf(
			"| S1 | a | src/** | - | - | yes | `x` | - | no |",
			"| S2 | b | src/deep/b.go | - | - | yes | `x` | - | no |"), nil, false, "both write"},
		{"overlap allowed by dependency", planOf(
			"| S1 | a | src/a.go | - | - | yes | `x` | - | no |",
			"| S2 | b | src/a.go | - | S1 | yes | `x` | - | no |"), nil, false, ""},
		{"overlap allowed when sequential", planOf(
			"| S1 | a | src/a.go | - | - | no | `x` | - | no |",
			"| S2 | b | src/a.go | - | - | yes | `x` | - | no |"), nil, false, ""},
		{"missing producer", planOf("| S1 | a | a | gen/out.txt | - | no | `x` | - | no |"), nil, false, "S1: needs gen/out.txt"},
		{"needs from dependency", planOf(
			"| S1 | a | gen/out.txt | - | - | no | `x` | - | no |",
			"| S2 | b | b | gen/out.txt | S1 | no | `x` | - | no |"), nil, false, ""},
		{"needs from transitive dependency glob", planOf(
			"| S1 | a | gen/*.txt | - | - | no | `x` | - | no |",
			"| S2 | b | b | - | S1 | no | `x` | - | no |",
			"| S3 | c | c | gen/out.txt | S2 | no | `x` | - | no |"), nil, false, ""},
		{"needs from existing file", planOf("| S1 | a | a | go.mod | - | no | `x` | - | no |"), nil, false, ""},
		{"premature final", planOf(
			"| S1 | a | a | - | - | no | `x` | - | no |",
			"| S2 | b | b | - | - | no | `x` | - | yes |"), nil, false, "S2: final slice does not depend on S1"},
		{"two finals", planOf(
			"| S1 | a | a | - | - | no | `x` | - | yes |",
			"| S2 | b | b | - | S1 | no | `x` | - | yes |"), nil, false, "more than one final slice: S1, S2"},
		{"uncovered criterion", planOf("| S1 | a | a | - | - | no | `x` | ac1 | no |"), []string{"ac1", "ac2"}, true, "criterion ac2 is not covered"},
		{"unknown criterion", planOf("| S1 | a | a | - | - | no | `x` | ac1, ac7 | no |"), []string{"ac1"}, true, "names criterion ac7"},
		{"criteria skipped without a task", planOf("| S1 | a | a | - | - | no | `x` | ac7 | no |"), nil, false, ""},
		{"no Slices heading", "# Plan\n\nJust prose.\n", nil, false, "no Slices heading"},
		{"heading without table", "## Slices\n\nnothing\n", nil, false, "no slice table"},
		{"missing column", "## Slices\n| id | goal |\n|---|---|\n| S1 | a |\n", nil, false, `required column "files"`},
		{"zero rows", planHead, nil, false, "slice table has no rows"},
		{"escaped pipe in a cell", planOf("| S1 | a \\| b | a | - | - | no | `grep a\\|b f` | - | no |"), nil, false, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			slices, defects := Parse(tc.plan)
			if len(slices) > 0 {
				defects = append(defects, Validate(slices, tc.criteria, tc.task, exists)...)
			}
			joined := strings.Join(defects, "\n")
			if tc.want == "" {
				if len(defects) > 0 {
					t.Fatalf("want no defects, got:\n%s", joined)
				}
				return
			}
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("defects lack %q:\n%s", tc.want, joined)
			}
		})
	}
}

func TestParsePlanSlicesCells(t *testing.T) {
	slices, defects := Parse(planOf("| S1 | a \\| b | `x.go`, y.go | - | START | yes | `grep a\\|b f` | ac1, ac2 | yes |"))
	if len(defects) > 0 || len(slices) != 1 {
		t.Fatalf("defects %v slices %v", defects, slices)
	}
	s := slices[0]
	if s.Goal != "a | b" || strings.Join(s.Files, ",") != "x.go,y.go" || len(s.Depends) != 0 || !s.Parallel || !s.Final ||
		s.Verify != "grep a|b f" || strings.Join(s.Criteria, ",") != "ac1,ac2" {
		t.Fatalf("parsed %+v", s)
	}
}
