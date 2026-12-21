package audit

import (
	"slices"
	"strings"
	"testing"
)

func TestWheelMetadataResolutionBindsEveryDependency(t *testing.T) {
	root := t.TempDir()
	const file = "scripts/requirements.txt"
	const body = "# workflow\npackage_a>=2.10, <3\npackage-b==0.9.1\n"
	writeTree(t, root, map[string]string{file: body})
	in := toolPlanInput{Root: root, Paths: []string{file}, Has: map[string]bool{file: true}, digests: map[string]string{file: bytesDigest([]byte(body))}}
	jobs, gaps := planPythonDependencies(in)
	if len(gaps) != 0 || len(jobs) != 1 || jobs[0].Exe != "uv" || jobs[0].Source != file || jobs[0].Rules != "package-a>=2.10,<3\npackage-b==0.9.1\n" {
		t.Fatal(jobs, gaps)
	}
	job := jobs[0]
	for _, arg := range []string{"--no-config", "--no-build", "--no-sources", "--no-python-downloads", "--no-cache", toolRulesFile} {
		if !slices.Contains(job.Args, arg) {
			t.Fatal(arg)
		}
	}
	const resolved = "package-a==2.14.4\npackage-b==0.9.1\ntransitive==1.0\n"
	input := ToolReadInput{Inv: job, Stdout: []byte(resolved)}
	next, err := resolvedPythonAudit(input)
	if err != nil || next.Exe != "pip-audit" || next.Source != file || next.Rules != resolved || len(next.Expected) != 3 || !slices.Contains(next.Args, "--no-deps") || !slices.Contains(next.Args, "--disable-pip") {
		t.Fatal(next, err)
	}
	report := `{"dependencies":[{"name":"package-a","version":"2.14.4","vulns":[]},{"name":"package-b","version":"0.9.1","vulns":[]}]}`
	if _, err := readPipAudit(ToolReadInput{Inv: next, Stdout: []byte(report)}); err == nil {
		t.Fatal("missing transitive result accepted")
	}
	for _, bad := range []string{"", "package-a==2.10\n", strings.Replace(resolved, "2.14.4", "2.9", 1), strings.Replace(resolved, "2.14.4", "3.0", 1), resolved + "-r /tmp/input\n", resolved + "package_a==2.11\n"} {
		input.Stdout = []byte(bad)
		if _, err := resolvedPythonAudit(input); err == nil {
			t.Fatal("bad version set accepted")
		}
	}
}
func TestNumericRequirementsExcludeExecutableAndRedirectedInputs(t *testing.T) {
	for _, s := range []string{"-r other", "--index-url https://example.org/", "pkg>=1\n--find-links .", "pkg @ file:///a", "pkg>=1 # comment", "pkg>=1; python_version<'3.10'", "pkg[extra]>=1", "../pkg==1", "pkg==1\npkg>=1", "pkg==1.0.*", "pkg==1\n@file"} {
		if _, ok := numericRequirements(s); ok {
			t.Errorf("accepted %q", s)
		}
	}
}
