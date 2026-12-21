package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type fakeTool struct {
	recorded string
	exit     int
	toFile   string
	onStderr bool
}

func recordedToolVersion(name string) string {
	if name == "knip" {
		return "6.56.2"
	}
	return "fake 1.2.3"
}

func installFakeTools(t *testing.T, tools map[string]fakeTool) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	dir := t.TempDir()
	for name, tool := range tools {
		var body strings.Builder
		body.WriteString("#!/bin/sh\ncase \"$1\" in --version|-version|version) echo '" + recordedToolVersion(name) + "'; exit 0;; esac\n")
		body.WriteString("dir=\"\"\nprev=\"\"\nfor a in \"$@\"; do if [ \"$prev\" = \"--output\" ]; then dir=\"$a\"; fi; prev=\"$a\"; done\n")
		switch {
		case tool.toFile != "":
			fmt.Fprintf(&body, "/bin/cp '%s' \"$dir/%s\"\n", tool.recorded, tool.toFile)
		case tool.onStderr:
			fmt.Fprintf(&body, "/bin/cat '%s' >&2\n", tool.recorded)
		case tool.recorded != "":
			fmt.Fprintf(&body, "/bin/cat '%s'\n", tool.recorded)
		}
		fmt.Fprintf(&body, "exit %d\n", tool.exit)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body.String()), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func recordedFile(t *testing.T, parts ...string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join(append([]string{"testdata", "tools"}, parts...)...))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func scratchFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "recorded.out")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func frozenOf(t *testing.T, root string) FrozenFiles {
	t.Helper()
	inventory, err := ObserveFilesystemInventory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	files, err := FreezeFiles(context.Background(), root, inventory)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func runTable(t *testing.T, root, pathDir string, opt ToolTableOptions) ToolTableResult {
	t.Helper()
	t.Setenv("PATH", pathDir)
	return RunToolTable(context.Background(), realPath(t, root), frozenOf(t, root), opt)
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func only(checks ...string) ToolTableOptions {
	m := map[string]bool{}
	for _, c := range checks {
		m[c] = true
	}
	return ToolTableOptions{Applicable: m}
}

type benchEntry struct {
	ID       string `json:"id"`
	Planted  bool   `json:"planted"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Detector string `json:"detector"`
}

func loadBench(t *testing.T) []benchEntry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "bench", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Entries []benchEntry `json:"entries"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Entries
}

type benchDetector struct {
	check, tool string
	planted     fakeTool
	control     fakeTool
	setup       map[string]string
}

func benchDetectors() map[string]benchDetector {
	return map[string]benchDetector{
		"secrets":     {check: "legacy.security.secrets", tool: "gitleaks", planted: fakeTool{exit: 1}, control: fakeTool{exit: 0}},
		"deps_cve":    {check: "legacy.security.node-dependencies", tool: "npm", planted: fakeTool{exit: 1}, control: fakeTool{exit: 0}, setup: map[string]string{"package-lock.json": `{"lockfileVersion":3,"packages":{}}`}},
		"dead_code":   {check: "legacy.quality.dead-code", tool: "knip", planted: fakeTool{exit: 1}, control: fakeTool{exit: 0}, setup: map[string]string{"package.json": `{"name":"fixture"}`}},
		"duplication": {check: "legacy.quality.duplication", tool: "jscpd", planted: fakeTool{exit: 0, toFile: "jscpd-report.json"}, control: fakeTool{exit: 0, toFile: "jscpd-report.json"}},
		"types":       {check: "legacy.quality.types", tool: "tsc", planted: fakeTool{exit: 2}, control: fakeTool{exit: 0}},
	}
}

func TestScannerReadersDecodePositiveAndNegativeReports(t *testing.T) {
	entries := loadBench(t)
	detectors := benchDetectors()
	covered := map[string][2]int{}
	for _, e := range entries {
		d, ok := detectors[e.Detector]
		if !ok {
			continue
		}
		c := covered[e.Detector]
		if e.Planted {
			c[0]++
		} else {
			c[1]++
		}
		covered[e.Detector] = c
		t.Run(e.Detector+"/"+e.ID, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "..", "bench", filepath.FromSlash(filepath.Dir(e.File))))); err != nil {
				t.Fatal(err)
			}
			writeTree(t, root, d.setup)
			tool := d.control
			if e.Planted {
				tool = d.planted
			}
			tool.recorded = recordedFile(t, e.Detector, e.ID+".out")
			res := runTable(t, root, installFakeTools(t, map[string]fakeTool{d.tool: tool}), only(d.check))
			o := res.Outcomes[d.check]
			if !o.Active || len(o.Gaps) != 0 {
				t.Fatalf("outcome %+v", o)
			}
			if e.Planted {
				if len(o.Findings) == 0 || locationPath(o.Findings[0].Location) != filepath.Base(e.File) {
					t.Fatalf("the planted defect %s was not found at %s: %+v", e.ID, e.File, o.Findings)
				}
				if e.Detector == "secrets" || e.Detector == "dead_code" {
					want := fmt.Sprintf("%s:%d", filepath.Base(e.File), e.Line)
					if o.Findings[0].Location != want {
						t.Fatalf("finding at %s, planted at %s", o.Findings[0].Location, want)
					}
				}
			} else if len(o.Findings) != 0 {
				t.Fatalf("the negative control %s was flagged: %+v", e.ID, o.Findings)
			}
			if len(res.Records) != 1 || res.Records[0].Version != recordedToolVersion(d.tool) || res.Records[0].ExitCode == nil || *res.Records[0].ExitCode != tool.exit || res.Records[0].Output == "" || res.Outputs[res.Records[0].Output] == nil && tool.recorded != "" && e.ID != "AU20-013" {
				t.Fatalf("records %+v", res.Records)
			}
			if o.Evidence != res.Records[0].Output {
				t.Fatalf("evidence %q, output %q", o.Evidence, res.Records[0].Output)
			}
		})
	}
	for name := range detectors {
		if c := covered[name]; c[0] != 1 || c[1] < 1 {
			t.Errorf("detector %s: %d planted and %d controls in bench/manifest.json, want 1 and at least 1", name, c[0], c[1])
		}
	}
}

func TestToolTableMissingToolIsAGapWithTheInstallCommand(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"app.js": "const a = 1;\n"})
	res := runTable(t, root, t.TempDir(), only("legacy.security.secrets"))
	o := res.Outcomes["legacy.security.secrets"]
	if !o.Active || !contains(o.Gaps, "gitleaks-tool-unavailable") || !strings.Contains(o.Close, "brew install gitleaks") || len(o.Findings) != 0 {
		t.Fatalf("%+v", o)
	}
	if len(res.Records) != 1 || res.Records[0].Status != "missing-executable" || res.Records[0].ExitCode != nil {
		t.Fatalf("%+v", res.Records)
	}
}

func TestToolTableUnreadableOutputIsAGapNeverZeroFindings(t *testing.T) {
	cases := map[string]struct {
		recorded string
		exit     int
		gap      string
	}{
		"garbage":           {"this is not a report\n", 0, "gitleaks-output-unreadable"},
		"nothing":           {"", 0, "gitleaks-output-unreadable"},
		"exit and report":   {"[]\n", 1, "gitleaks-output-unreadable"},
		"unexpected status": {"[]\n", 3, "gitleaks-exit-3"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeTree(t, root, map[string]string{"app.js": "const a = 1;\n"})
			dir := installFakeTools(t, map[string]fakeTool{"gitleaks": {recorded: scratchFile(t, c.recorded), exit: c.exit}})
			o := runTable(t, root, dir, only("legacy.security.secrets")).Outcomes["legacy.security.secrets"]
			if len(o.Gaps) != 1 || o.Gaps[0] != c.gap || len(o.Findings) != 0 {
				t.Fatalf("%+v", o)
			}
		})
	}
}

func TestToolTableRefusesAToolInsideTheAuditedFolder(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"app.js": "const a = 1;\n"})
	dir := filepath.Join(root, "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := installFakeTools(t, map[string]fakeTool{"gitleaks": {recorded: scratchFile(t, "[]\n")}})
	raw, err := os.ReadFile(filepath.Join(inside, "gitleaks"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gitleaks"), raw, 0o755); err != nil {
		t.Fatal(err)
	}
	o := runTable(t, root, dir, only("legacy.security.secrets")).Outcomes["legacy.security.secrets"]
	if !contains(o.Gaps, "gitleaks-tool-unavailable") {
		t.Fatalf("a scanner shipped inside the folder was run: %+v", o)
	}
}

func TestScannerFailureIsIndependentOfPrivateDiagnosticPaths(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"app.js": "const a = 1;\n"})
	for _, folder := range []string{"legion-scanners-768248", "legion-scanners-842"} {
		raw := scratchFile(t, "error reading /tmp/"+folder+"/app.js\n")
		dir := installFakeTools(t, map[string]fakeTool{"gitleaks": {recorded: raw, onStderr: true, exit: 3}})
		res := runTable(t, root, dir, only("legacy.security.secrets"))
		o := res.Outcomes["legacy.security.secrets"]
		if len(res.Records) != 1 || !contains(o.Gaps, "gitleaks-exit-3") ||
			o.Reason != "gitleaks returned unexpected exit status 3. See "+res.Records[0].Output {
			t.Fatalf("failure is not reproducible from its tool record: %+v", o)
		}
	}
}

func TestToolTableUsesEmbeddedRulesOnFrozenFiles(t *testing.T) {
	in := toolPlanInput{Root: t.TempDir(), Paths: []string{"app.py", "app.ts", "README.md"}}
	for _, spec := range toolTable() {
		if spec.Name != "semgrep" && spec.Name != "ast-grep" {
			continue
		}
		plans, gaps := spec.Plan(in)
		if len(plans) != 1 || len(gaps) != 0 || plans[0].Rules == "" || !contains(plans[0].Args, toolRulesFile) ||
			!contains(plans[0].Files, "app.ts") || contains(plans[0].Files, "README.md") {
			t.Fatalf("%s: %+v, %v", spec.Name, plans, gaps)
		}
	}
}

func TestRustUnsafeUsesGateEvidenceWithoutCompiling(t *testing.T) {
	root := repoFixture(t, map[string]string{"Cargo.toml": "[package]\nname='sample'\n", "src/main.rs": "fn main() {}\n"})
	res := runTable(t, root, t.TempDir(), only("legacy.security.rust-unsafe"))
	row := res.Outcomes["legacy.security.rust-unsafe"]
	if !contains(row.Gaps, "gate-report-missing:legacy.security.rust-unsafe") || row.Close == "" {
		t.Fatalf("unobserved Rust code: %+v", row)
	}
	for _, r := range res.Records {
		if r.Name == "cargo-geiger" {
			t.Fatal("audit attempted to compile")
		}
	}
}

func TestToolTableLeavesTheLintersToTheGate(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.py": "x = 1\n", "b.js": "let y = 2;\n"})
	opt := only("legacy.quality.lint")
	if o := runTable(t, root, t.TempDir(), opt).Outcomes["legacy.quality.lint"]; !contains(o.Gaps, "ruff-tool-unavailable") || !contains(o.Gaps, "biome-tool-unavailable") {
		t.Fatalf("without a gate the table runs the linters: %+v", o)
	}
	opt.HasGate = true
	if o, ok := runTable(t, root, t.TempDir(), opt).Outcomes["legacy.quality.lint"]; ok {
		t.Fatalf("with a gate the table must not run a linter: %+v", o)
	}
}

func TestToolTableNoInputIsAGapWithItsReason(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"main.go": "package main\n"})
	o := runTable(t, root, t.TempDir(), only("legacy.quality.types")).Outcomes["legacy.quality.types"]
	if o.Active || !contains(o.Gaps, GapNoToolInput) || !strings.Contains(o.Reason, "no TypeScript file") {
		t.Fatalf("%+v", o)
	}
	row, _ := rowFromTool(PlannedProvider{ID: "legacy.quality.types", Required: true}, "tool", o)
	if row.Status != CheckGap || row.Rerun != "" || row.Close != "" || row.Reason == "" {
		t.Fatalf("%+v", row)
	}
}

func TestToolTableGoAnalyzersNeedAModule(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"main.go": "package main\n"})
	if res := runTable(t, root, t.TempDir(), only()); res.Outcomes["go.staticcheck"].Active {
		t.Fatalf("staticcheck is active with no go.mod: %+v", res.Outcomes["go.staticcheck"])
	}
	writeTree(t, root, map[string]string{"go.mod": "module example.test/x\n\ngo 1.22\n"})
	rec := scratchFile(t, `{"code":"SA4006","severity":"error","location":{"file":"main.go","line":3,"column":2},"message":"value is never used"}`+"\n")
	dir := installFakeTools(t, map[string]fakeTool{"staticcheck": {recorded: rec, exit: 1}})
	o := runTable(t, root, dir, only()).Outcomes["go.staticcheck"]
	if !o.Active || o.Files != 1 || len(o.Gaps) != 0 || len(o.Findings) != 1 || o.Findings[0].Location != "main.go:3" || o.Findings[0].Severity != "medium" {
		t.Fatalf("%+v", o)
	}
	if g := runTable(t, root, dir, only()).Outcomes["go.govulncheck"]; !contains(g.Gaps, "govulncheck-tool-unavailable") {
		t.Fatalf("%+v", g)
	}
}

func TestToolTableDropsFindingsOutsideTheFrozenList(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"app.js": "const a = 1;\n"})
	rec := scratchFile(t, `[{"RuleID":"r","Description":"d","File":"app.js","StartLine":1},{"RuleID":"r","Description":"d","File":"vendor/other.js","StartLine":2}]`+"\n")
	dir := installFakeTools(t, map[string]fakeTool{"gitleaks": {recorded: rec, exit: 1}})
	o := runTable(t, root, dir, only("legacy.security.secrets")).Outcomes["legacy.security.secrets"]
	if len(o.Findings) != 1 || o.Findings[0].Location != "app.js:1" {
		t.Fatalf("%+v", o)
	}
}

func TestBuildCheckRowsSettlesToolRows(t *testing.T) {
	checked := ToolOutcome{Check: "x", Active: true, Evidence: "tools/x.t.0.out", Findings: []ToolFinding{{ID: "f", Severity: "low", Location: "a:1"}}}
	if row, found := rowFromTool(PlannedProvider{ID: "x", Required: true}, "tool", checked); row.Status != CheckChecked || row.Findings != 1 || len(found) != 1 || row.Evidence == "" {
		t.Fatalf("%+v", row)
	}
	gap := ToolOutcome{Check: "x", Active: true, Gaps: []string{"t-tool-unavailable"}, Close: "install t"}
	if row, _ := rowFromTool(PlannedProvider{ID: "x", Required: true}, "tool", gap); row.Status != CheckGap || row.Close != "install t" || row.Rerun == "" {
		t.Fatalf("%+v", row)
	}
}

func TestToolReadersParseTheirTools(t *testing.T) {
	in := func(exit int, stdout string) ToolReadInput {
		return ToolReadInput{Root: "/r", Exit: exit, Stdout: []byte(stdout), Stderr: []byte(stdout)}
	}
	cases := []struct {
		name  string
		read  func(ToolReadInput) ([]ToolFinding, error)
		input ToolReadInput
		want  int
		bad   ToolReadInput
	}{
		{"mypy", readMypy, in(1, "a.py:3:5: error: bad type  [assignment]\nFound 1 error in 1 file (checked 1 source file)\n"), 1, in(1, "a.py:3:5: error: x  [y]\nFound 2 errors in 1 file\n")},
		{"mypy clean", readMypy, in(0, "Success: no issues found in 1 source file\n"), 0, in(0, "")},
		{"ruff", readRuff, in(1, `[{"code":"F401","message":"unused","filename":"/r/a.py","location":{"row":1,"column":1}}]`), 1, in(1, `[]`)},
		{"biome", readBiome, in(1, `{"summary":{},"diagnostics":[{"category":"lint/a","severity":"error","description":"d","location":{"path":{"file":"a.js"}}}],"command":"lint"}`), 1, in(0, `{"summary":{}}`)},
		{"swiftlint", readSwiftlint, in(2, `[{"file":"/r/A.swift","line":3,"severity":"Error","rule_id":"force_cast","reason":"no"}]`), 1, in(0, `not json`)},
		{"hadolint", readHadolint, in(1, `[{"code":"DL3006","file":"Dockerfile","level":"warning","line":1,"message":"tag"}]`), 1, in(1, `[]`)},
		{"actionlint", readActionlint, in(1, `[{"message":"m","filepath":".github/workflows/a.yml","line":3,"kind":"expression"}]`), 1, in(1, `null`)},
		{"actionlint clean", readActionlint, in(0, `null`), 0, in(0, "")},
		{"pip-audit", readPipAudit, in(1, `{"dependencies":[{"name":"flask","version":"0.5","vulns":[{"id":"PYSEC-1","description":"d"}]}]}`), 1, in(1, `{"dependencies":[]}`)},
		{"cargo-audit", readCargoAudit, in(1, `{"vulnerabilities":{"found":true,"count":1,"list":[{"advisory":{"id":"RUSTSEC-1","title":"t"},"package":{"name":"a","version":"1"}}]}}`), 1, in(0, `{}`)},
		{"cargo-deny", readCargoDeny, ToolReadInput{Root: "/r", Exit: 1, Stderr: []byte(`{"type":"diagnostic","fields":{"code":"banned","message":"m","severity":"error"}}` + "\n" + `{"type":"summary","fields":{"advisories":{"errors":0,"warnings":0},"bans":{"errors":1,"warnings":0},"licenses":{"errors":0,"warnings":0},"sources":{"errors":0,"warnings":0}}}` + "\n")}, 1, ToolReadInput{Root: "/r", Stderr: []byte(`{"type":"diagnostic","fields":{"severity":"error"}}` + "\n")}},
		{"cargo-machete", readCargoMachete, in(1, "cargo-machete found the following unused dependencies in this directory:\nfoo -- ./Cargo.toml:\n\tserde\n"), 1, in(1, "something else\n")},
		{"cargo-machete clean", readCargoMachete, in(0, "cargo-machete didn't find any unused dependencies in this directory. Good job!\n"), 0, in(0, "")},
		{"cargo-outdated", readCargoOutdated, in(0, `{"crate_name":"x","dependencies":[{"name":"a","project":"1.0.0","latest":"2.0.0"},{"name":"b","project":"1.0.0","latest":"1.0.0"}]}`), 1, in(0, `{}`)},
		{"staticcheck", readStaticcheck, in(1, `{"code":"S1000","severity":"warning","location":{"file":"/r/a.go","line":4,"column":1},"message":"m"}`+"\n"), 1, in(1, "")},
		{"staticcheck clean", readStaticcheck, in(0, ""), 0, in(0, "garbage")},
		{"govulncheck", readGovulncheck, in(0, `{"config":{"protocol_version":"v1.0.0"}}`+"\n"+`{"finding":{"osv":"GO-2024-1","fixed_version":"v1.2.3","trace":[{"module":"m","version":"v1.0.0","function":"F","position":{"filename":"/r/vuln.go","line":9}},{"module":"x","position":{"filename":"/r/main.go","line":5}}]}}`+"\n"), 1, in(0, `{"progress":{}}`)},
		{"npm audit v6", readNodeAudit, in(1, `{"advisories":{"1":{"module_name":"lodash","severity":"high","title":"t","vulnerable_versions":"<1"}},"metadata":{}}`), 1, in(1, `{"error":{"code":"ENOLOCK"}}`)},
		{"npm outdated", readNodeOutdated, in(1, `{"left-pad":{"current":"1.0.0","wanted":"1.0.0","latest":"2.0.0"}}`), 1, in(1, "")},
		{"license-checker", readLicenseChecker, in(0, `{"a@1.0.0":{"licenses":"GPL-3.0"},"b@1.0.0":{"licenses":"MIT"}}`), 1, in(0, `[]`)},
		{"jscpd", readJscpd, in(0, `{"duplicates":[],"statistics":{}}`), 0, in(0, `{"statistics":{}}`)},
		{"knip", readKnip, in(1, `{"files":["unused.js"],"issues":[]}`), 1, in(1, `{"other":1}`)},
		{"tsc", readTsc, in(2, "a.ts(1,2): error TS1005: ';' expected.\n"), 1, in(2, "something broke\n")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.read(c.input)
			if err != nil || len(got) != c.want {
				t.Fatalf("got %d findings, err %v; want %d", len(got), err, c.want)
			}
			for _, f := range got {
				if f.ID == "" || f.Severity == "" || f.Location == "" {
					t.Fatalf("incomplete finding %+v", f)
				}
			}
			if _, err := c.read(c.bad); err == nil {
				t.Fatal("an unreadable or inconsistent output was accepted")
			}
		})
	}
}

// An OSV advisory with no CVSS score (an informational RUSTSEC notice) is medium; a scored one keeps its band.
func TestOsvScorelessAdvisoryIsMedium(t *testing.T) {
	body := `{"results":[{"source":{"path":"/r/Cargo.lock"},"packages":[{"package":{"name":"unic-char-range","version":"0.9.0"},` +
		`"vulnerabilities":[{"id":"RUSTSEC-2025-0098","summary":"unmaintained"},{"id":"RUSTSEC-2024-0001","summary":"scored"}],` +
		`"groups":[{"ids":["RUSTSEC-2024-0001"],"max_severity":"9.8"}]}]}]}`
	got, err := readOsv(ToolReadInput{Root: "/r", Exit: 1, Stdout: []byte(body), Stderr: []byte(body)})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d findings, err %v; want 2", len(got), err)
	}
	want := map[string]string{"RUSTSEC-2025-0098": "medium", "RUSTSEC-2024-0001": "high"}
	for _, f := range got {
		id := strings.Split(f.ID, ":")[1]
		if want[id] == "" || f.Severity != want[id] {
			t.Fatalf("%s severity %q; want %q", f.ID, f.Severity, want[id])
		}
	}
}

// The jscpd row leaves out legal notices and third-party license files, and an absent tool is not qualified.
func TestJscpdIgnoresLegalAndMissingToolIsNotQualified(t *testing.T) {
	var plan func(toolPlanInput) ([]ToolInvocation, []string)
	for _, spec := range toolTable() {
		if spec.Name == "jscpd" {
			plan = spec.Plan
		}
	}
	invs, _ := plan(toolPlanInput{Paths: []string{"src/a.ts"}, Has: map[string]bool{"src/a.ts": true}})
	if len(invs) != 1 || !strings.Contains(strings.Join(invs[0].Args, " "), "**/legal/**,**/THIRD_PARTY*") {
		t.Fatalf("jscpd args %v; want legal and THIRD_PARTY ignores", invs)
	}
	if ToolQualifiedOnPath(context.Background(), "legion-no-such-tool-7f3a") {
		t.Fatal("an absent tool was qualified")
	}
}

// cargo-deny runs only where the workspace has a deny.toml policy; without one the row has no input.
func TestCargoDenyNeedsPolicyFile(t *testing.T) {
	var plan func(toolPlanInput) ([]ToolInvocation, []string)
	for _, spec := range toolTable() {
		if spec.Check == "legacy.security.rust-policy" {
			plan = spec.Plan
		}
	}
	if plan == nil {
		t.Fatal("no cargo-deny row")
	}
	bare := toolPlanInput{Paths: []string{"Cargo.toml", "Cargo.lock"}, Has: map[string]bool{"Cargo.toml": true, "Cargo.lock": true}}
	if invs, gaps := plan(bare); len(invs) != 0 || len(gaps) != 0 {
		t.Fatalf("no deny.toml: got %d invocations and gaps %v; want none", len(invs), gaps)
	}
	withPolicy := toolPlanInput{Paths: []string{"Cargo.toml", "Cargo.lock", "deny.toml"}, Has: map[string]bool{"Cargo.toml": true, "Cargo.lock": true, "deny.toml": true}}
	if invs, _ := plan(withPolicy); len(invs) != 1 {
		t.Fatalf("deny.toml present: got %d invocations; want 1", len(invs))
	}
}

// A pinned 64-hex digest is not a generic API key; a credential-shaped value on the next line still reports.
func TestGitleaksDigestIsNotReportedAndIgnoreFileIsHonored(t *testing.T) {
	digest := strings.Repeat("ab12", 16)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	digestLine := `  "checksum": "` + digest + `"`
	keyLine := `  "apiKey": "` + "sk_live_" + "notahexvalue_0123456789abcdef" + `"`
	src := "const pins = {\n" + digestLine + ",\n" + keyLine + "\n}\n"
	if err := os.WriteFile(filepath.Join(root, "scripts", "fetch.mjs"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	report := fmt.Sprintf(`[{"RuleID":"generic-api-key","Description":"d","StartLine":2,"EndLine":2,"StartColumn":3,"EndColumn":%d,"File":"scripts/fetch.mjs"},`+
		`{"RuleID":"generic-api-key","Description":"d","StartLine":3,"EndLine":3,"StartColumn":3,"EndColumn":%d,"File":"scripts/fetch.mjs"}]`, len(digestLine), len(keyLine))
	got, err := readGitleaks(ToolReadInput{Root: root, Exit: 1, Stdout: []byte(report), Stderr: []byte(report)})
	if err != nil || len(got) != 1 || got[0].Location != "scripts/fetch.mjs:3" {
		t.Fatalf("got %+v, err %v; want only the credential-shaped line 3", got, err)
	}
	if args := gitleaksIgnoreArgs(toolPlanInput{Has: map[string]bool{gitleaksIgnoreFile: true}}); strings.Join(args, " ") != "--gitleaks-ignore-path .gitleaksignore" {
		t.Fatalf("ignore file present: args %v", args)
	}
	if args := gitleaksIgnoreArgs(toolPlanInput{Has: map[string]bool{}}); len(args) != 0 {
		t.Fatalf("no ignore file: args %v; want none", args)
	}
}

func TestCapSeverityKeepsStyleToolsBelowHigh(t *testing.T) {
	if CapSeverity("high", "medium") != "medium" || CapSeverity("medium", "low") != "low" || CapSeverity("low", "medium") != "low" || CapSeverity("high", "") != "high" {
		t.Fatal("CapSeverity")
	}
	for _, spec := range toolTable() {
		switch spec.Name {
		case "swiftlint", "ruff", "biome", "tsc", "mypy", "hadolint", "actionlint", "staticcheck", "jscpd", "knip":
			if spec.MaxSeverity == "" || spec.MaxSeverity == "high" {
				t.Errorf("%s has no cap below high", spec.Name)
			}
		}
	}
}

// Gitleaks reports the span from the key name to the value, as it did for mailright's pinned model files.
func TestGitleaksDigestMatchesTheReportedSpan(t *testing.T) {
	root := t.TempDir()
	digest := strings.Repeat("61f5ea3e", 8)
	line := `  "special_tokens_map.json": "` + digest + `",`
	if err := os.WriteFile(filepath.Join(root, "pins.mjs"), []byte("const pins = {\n"+line+"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	leak := gitleaksLeak{RuleID: "generic-api-key", File: "pins.mjs", StartLine: 2, EndLine: 2, StartColumn: 5, EndColumn: 96}
	if !gitleaksDigest(ToolReadInput{Root: root}, leak) {
		t.Fatal("a pinned SHA-256 digest was kept as a secret")
	}
	leak.StartLine, leak.EndLine = 1, 1
	if gitleaksDigest(ToolReadInput{Root: root}, leak) {
		t.Fatal("a line with no digest was dropped")
	}
	// A table tool with nothing to read stays a visible GAP but is not required, whatever the plan's denominator says.
	row, _ := rowFromTool(PlannedProvider{ID: "container.iac", Required: true, DenominatorCount: 404}, "script", ToolOutcome{Gaps: []string{GapNoToolInput}, Reason: "nothing to read"})
	if row.Status != CheckGap || row.Required || row.Reason == "" {
		t.Fatalf("%+v", row)
	}
}
