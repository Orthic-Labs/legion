package audit

import (
	"strings"
	"testing"
)

func TestZizmorAcceptsTheTwoRecordedLocalPathFormats(t *testing.T) {
	for _, field := range []string{"given_path", "verbatim_path"} {
		raw := `[{"ident":"example","desc":"recorded alert","determinations":{"severity":"Medium"},"locations":[{"symbolic":{"key":{"Local":{"` + field + `":".github/workflows/go.yml"}}},"concrete":{"location":{"start_point":{"row":11}}}}]}]`
		rows, err := readZizmor(ToolReadInput{Stdout: []byte(raw)})
		if err != nil || len(rows) != 1 || rows[0].Location != ".github/workflows/go.yml:12" {
			t.Fatalf("%s: %+v %v", field, rows, err)
		}
	}
	raw := `[{"locations":[{"symbolic":{"key":{"Local":{"given_path":"a","verbatim_path":"b"}}}}]}]`
	if _, err := readZizmor(ToolReadInput{Stdout: []byte(raw)}); err == nil {
		t.Fatal("disagreeing workflow paths accepted")
	}
}

func TestPipAuditBindingsAreCompleteAndNeverRunAResolver(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"python/requirements.txt":    "First_Package==1.2.3\nsecond==4.5.6\n",
		"other/requirements-dev.txt": "library>=2.0,<3\n",
		"indirect/requirements.txt":  "-r nested.txt\n",
	}
	writeTree(t, root, files)
	in := toolPlanInput{Root: root, Has: map[string]bool{}, digests: map[string]string{}}
	for p, v := range files {
		in.Paths = append(in.Paths, p)
		in.Has[p] = true
		in.digests[p] = bytesDigest([]byte(v))
	}
	jobs, gaps := planPipAudit(in)
	if len(jobs) != 1 || len(gaps) != 2 || len(jobs[0].Expected) != 2 {
		t.Fatal(jobs, gaps)
	}
	sample := `{"dependencies":[{"name":"first-package","version":"1.2.3","vulns":[{"id":"test","description":"sample"}]},{"name":"second","version":"4.5.6","vulns":[]}]}`
	input := ToolReadInput{Inv: jobs[0], Stdout: []byte(sample), Exit: 1}
	rows, err := readPipAudit(input)
	if err != nil || len(rows) != 1 || !strings.HasPrefix(rows[0].Location, "python/requirements.txt") {
		t.Fatal(rows, err)
	}
	for _, bad := range []string{strings.Replace(sample, "4.5.6", "1.1.1", 1), strings.Replace(sample, `"vulns":[]`, `"skip_reason":"unavailable"`, 1), `{"dependencies":[]}`} {
		input.Stdout = []byte(bad)
		if _, err := readPipAudit(input); err == nil {
			t.Fatal("incomplete report accepted")
		}
	}
}

func TestMypyKeepsPackagesAndSeparatesIndependentScriptRoots(t *testing.T) {
	paths := []string{"app/main.py", "pkg/main.py", "test-data/a/model.py", "test-data/b/model.py", "test-data/b/other.py", "README.md"}
	jobs, gaps := planMypy(toolPlanInput{Paths: paths})
	if len(gaps) != 0 || len(jobs) != 3 {
		t.Fatal(jobs, gaps)
	}
	for i, want := range []string{"app/main.py,pkg/main.py", "test-data/a/model.py", "test-data/b/model.py,test-data/b/other.py"} {
		if strings.Join(jobs[i].Files, ",") != want || !strings.Contains(strings.Join(jobs[i].Args, " "), "--explicit-package-bases") {
			t.Fatal(jobs[i])
		}
	}
}
