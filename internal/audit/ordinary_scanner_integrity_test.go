package audit

import (
	"errors"
	"strings"
	"testing"
)

func TestScannerReadersRequireGroundedDiagnostics(t *testing.T) {
	const sem = `{"results":[{"check_id":"R1","path":"a.js","start":{"line":1},"extra":{"message":"diagnostic","severity":"ERROR"}}],"errors":[],"paths":{"scanned":["a.js"]}}`
	const ast = `[{"file":"a.js","ruleId":"R1","message":"diagnostic","severity":"warning","range":{"start":{"line":0}}}]`
	const sarif = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"detekt"}},"invocations":[{"executionSuccessful":true}],"results":[{"ruleId":"R1","level":"warning","message":{"text":"diagnostic"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":"a%2Ejs"},"region":{"startLine":1}}}]}]}]}`
	for _, test := range []struct {
		name    string
		read    func(ToolReadInput) ([]ToolFinding, error)
		body    string
		invalid []string
	}{
		{"semgrep", readSemgrepAsHigh, sem, []string{`{"results":[{}],"errors":[],"paths":{"scanned":["a.js"]}}`, strings.Replace(sem, "ERROR", "random", 1), strings.Replace(sem, "line\":1", "line\":0", 1), strings.Replace(sem, "[]", "[{}]", 1), strings.Replace(sem, `["a.js"]`, "[]", 1)}},
		{"ast-grep", readAstGrep, ast, []string{`[{}]`, strings.Replace(ast, `"line":0`, "", 1), strings.Replace(ast, "warning", "random", 1), strings.Replace(ast, `"line":0`, `"line":-1`, 1)}},
		{"detekt", readSarif("detekt"), sarif, []string{`{"version":"2.1.0","runs":[]}`, `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"detekt"}}}]}`, `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"detekt"}},"results":[]}]}`, strings.Replace(sarif, `"executionSuccessful":true`, `"executionSuccessful":true,"exitCode":1`, 1), strings.Replace(sarif, "true", "false", 1), strings.Replace(sarif, "2.1.0", "2.0", 1), strings.Replace(sarif, "a%2Ejs", "https://example.invalid/a.js", 1), strings.Replace(sarif, "startLine\":1", "startLine\":0", 1)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			read := func(body string) ([]ToolFinding, error) {
				return test.read(ToolReadInput{Stdout: []byte(body), Inv: ToolInvocation{Files: []string{"a.js"}}})
			}
			got, err := read(test.body)
			if err != nil || len(got) != 1 || got[0].Location != "a.js:1" {
				t.Fatalf("valid diagnostic rejected: %+v, %v", got, err)
			}
			for _, body := range append(test.invalid, "null", `{}`, strings.Replace(test.body, "R1", " ", 1), strings.Replace(test.body, "diagnostic", " ", 1), strings.Replace(strings.Replace(test.body, `"a.js"`, `"../a.js"`, 1), `"a%2Ejs"`, `"%2e%2e/a.js"`, 1)) {
				if _, err := read(body); err == nil {
					t.Errorf("accepted invalid %s report: %s", test.name, body)
				}
			}
		})
	}
	const empty = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"detekt"}},"invocations":[{"executionSuccessful":true}],"results":[]}]}`
	if _, err := readSarif("detekt")(ToolReadInput{Stdout: []byte(empty)}); err != nil {
		t.Fatal(err)
	}
	if _, err := readSarif("detekt")(ToolReadInput{Exit: 2, Stdout: []byte(empty)}); err == nil {
		t.Fatal("accepted nonzero producer exit with no diagnostics")
	}
	found, err := readSemgrep(ToolReadInput{Inv: ToolInvocation{Files: []string{"a.js", "b.js"}}, Stdout: []byte(sem)})
	if err == nil || len(found) != 1 {
		t.Fatal("partial coverage must keep valid observations and report a gap")
	}
}

func TestTrivyNeedsMatchingTargetsAndCheckTotals(t *testing.T) {
	const body = `{"SchemaVersion":2,"Results":[{"Class":"config","Target":"Dockerfile","MisconfSummary":{"Successes":1,"Failures":1},"Misconfigurations":[{"ID":"R1","Status":"PASS"},{"ID":"R2","Title":"diagnostic","Status":"FAIL","Severity":"HIGH"}]}]}`
	read := func(body string, files ...string) ([]ToolFinding, error) {
		return readTrivyConfig(ToolReadInput{Inv: ToolInvocation{Expected: files}, Stdout: []byte(body)})
	}
	if found, err := read(body, "Dockerfile"); err != nil || len(found) != 1 {
		t.Fatalf("bad target: %+v, %v", found, err)
	}
	for _, bad := range []string{"null", `{}`, `{"SchemaVersion":2}`, strings.Replace(body, "Dockerfile", "outside", 1), strings.Replace(body, "FAIL", "", 1), strings.Replace(body, `"Failures":1`, `"Failures":0`, 1)} {
		if _, err := read(bad, "Dockerfile"); err == nil {
			t.Fatalf("accepted report %s", bad)
		}
	}
	if _, err := read(strings.Replace(body, "config", "other", 1), "Dockerfile"); err == nil {
		t.Fatal("accepted non-configuration result")
	}
	if _, err := read(`{"SchemaVersion":2,"ArtifactType":"filesystem"}`, "project.yml"); !errors.Is(err, errTrivyUnexamined) {
		t.Fatal("missing targets should identify a coverage gap")
	}
	for _, candidate := range []string{"build/Dockerfile.web", "ops/Compose/compose.LOCAL.yaml", "infra/a.TF", "main.tf.json", "k8s/app/deploy.yaml", "charts/web/templates/svc.yml", "deploy/Chart.yaml"} {
		if !isIaC(candidate) {
			t.Fatalf("lost candidate %q", candidate)
		}
	}
	for _, other := range []string{"config/A.YAML", "src/SettingsComposeDefaultsSection.tsx", "src/compose_assets.rs", "docs/compose-and-send.md", "pnpm-lock.yaml"} {
		if isIaC(other) {
			t.Fatalf("selected non-IaC candidate %q", other)
		}
	}
	if found, err := read(body, "Dockerfile", "deployment.yml"); !errors.Is(err, errTrivyUnexamined) || len(found) != 1 {
		t.Fatal("unexamined target was not reported")
	}
	if _, err := readActionlint(ToolReadInput{Stdout: []byte("null")}); err != nil {
		t.Fatalf("known clean actionlint result: %v", err)
	}
}

func TestDirectDetektRequiresRecordedProcessAndMatchingPrivateFile(t *testing.T) {
	const clean = `{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"detekt","version":"1.23.8"}},"results":[]}]}`
	in := ToolReadInput{observedTool: "detekt", observedVersion: "1.23.8", Inv: ToolInvocation{Output: "detekt.sarif", Args: []string{"--input", "A.kt", "--report", "sarif:" + toolOutDir + "/detekt.sarif"}, Expected: []string{"A.kt"}}, File: []byte(clean)}
	read := readSarif("detekt")
	if _, err := read(in); err != nil {
		t.Fatalf("direct observed clean run: %v", err)
	}
	for _, alter := range []func(*ToolReadInput){
		func(i *ToolReadInput) { i.observedTool = "" },
		func(i *ToolReadInput) { i.observedVersion = "2" },
		func(i *ToolReadInput) { i.Inv.Expected = []string{"B.kt"} },
		func(i *ToolReadInput) { i.Exit = 2 },
		func(i *ToolReadInput) { i.File = nil },
	} {
		other := in
		alter(&other)
		if _, err := read(other); err == nil {
			t.Fatal("unobserved invocation accepted")
		}
	}
}
