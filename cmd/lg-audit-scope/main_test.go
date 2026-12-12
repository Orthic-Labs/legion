package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const (
	testRevision    = "0123456789abcdef0123456789abcdef01234567"
	testRevision256 = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testBlob        = "1111111111111111111111111111111111111111"
	testSubmodule   = "2222222222222222222222222222222222222222"
)

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

func lsTreeOutput(records ...string) []byte {
	var buf bytes.Buffer
	for _, record := range records {
		buf.WriteString(record)
		buf.WriteByte(0)
	}
	return buf.Bytes()
}

func runWith(t *testing.T, args []string, stdin io.Reader) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, stdin, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func decodeObject(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("stdout is not a JSON object: %v\n%s", err, raw)
	}
	return doc
}

func TestHelpExitsZeroWithPipelineGuidance(t *testing.T) {
	for _, arg := range []string{"-h", "--help", "help"} {
		code, stdout, stderr := runWith(t, []string{arg}, strings.NewReader(""))
		if code != 0 {
			t.Fatalf("%s: exit code = %d, want 0", arg, code)
		}
		if stderr != "" {
			t.Fatalf("%s: stderr = %q, want empty", arg, stderr)
		}
		for _, want := range []string{"Usage", "git ls-tree -rz --full-tree", "HEAD^{commit}", "PowerShell", "inventory only"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("%s: stdout lacks %q", arg, want)
			}
		}
	}
}

func TestInvalidArgumentsExitTwo(t *testing.T) {
	cases := map[string][]string{
		"no argument":       {},
		"two arguments":     {testRevision, testRevision},
		"short sha":         {"abc123"},
		"41 hex digits":     {testRevision + "0"},
		"uppercase hex":     {strings.ToUpper(testRevision)},
		"non-hex character": {"g" + testRevision[1:]},
		"ref name":          {"HEAD"},
		"trailing newline":  {testRevision + "\n"},
	}
	for name, args := range cases {
		code, stdout, stderr := runWith(t, args, strings.NewReader(""))
		if code != 2 {
			t.Fatalf("%s: exit code = %d, want 2", name, code)
		}
		if stdout != "" {
			t.Fatalf("%s: stdout = %q, want empty", name, stdout)
		}
		if strings.TrimSpace(stderr) == "" {
			t.Fatalf("%s: stderr is empty, want an error message", name)
		}
	}
}

func TestOversizedInputExitsTwo(t *testing.T) {
	code, stdout, stderr := runWith(t, []string{testRevision}, io.LimitReader(zeroReader{}, maxInputBytes+1))
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, "exceeds") {
		t.Fatalf("stderr = %q, want a size error", stderr)
	}
}

func TestMalformedTreeExitsTwo(t *testing.T) {
	code, stdout, stderr := runWith(t, []string{testRevision}, strings.NewReader("not an ls-tree record\x00"))
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty", stdout)
	}
	if strings.TrimSpace(stderr) == "" {
		t.Fatal("stderr is empty, want a parse error")
	}
}

func TestInventoryOutputCarriesScopeFieldsOnly(t *testing.T) {
	wantKeys := []string{"claim", "declaredRevision", "kind", "links", "schemaVersion", "scope", "submodules", "treeDigest"}
	for _, tc := range []struct{ revision, blob, submodule string }{
		{testRevision, testBlob, testSubmodule},
		{testRevision256, strings.Repeat("1", 64), strings.Repeat("2", 64)},
	} {
		revision := tc.revision
		input := lsTreeOutput(
			"100644 blob "+tc.blob+"\tREADME.md",
			"100644 blob "+tc.blob+"\tcmd/lg-audit-scope/main.go",
			"160000 commit "+tc.submodule+"\tvendor/sub",
		)
		code, stdout, stderr := runWith(t, []string{revision}, bytes.NewReader(input))
		if code != 0 {
			t.Fatalf("%s: exit code = %d, want 0; stderr: %s", revision, code, stderr)
		}
		if stderr != "" {
			t.Fatalf("%s: stderr = %q, want empty", revision, stderr)
		}
		doc := decodeObject(t, stdout)

		keys := make([]string, 0, len(doc))
		for key := range doc {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if !reflect.DeepEqual(keys, wantKeys) {
			t.Fatalf("keys = %v, want %v", keys, wantKeys)
		}

		var declared string
		if err := json.Unmarshal(doc["declaredRevision"], &declared); err != nil || declared != revision {
			t.Fatalf("declaredRevision = %s, want %q", doc["declaredRevision"], revision)
		}
		var claim string
		if err := json.Unmarshal(doc["claim"], &claim); err != nil {
			t.Fatalf("claim is not a string: %v", err)
		}
		for _, want := range []string{"inventory only", "no coverage", "no revision authentication", "no PASS"} {
			if !strings.Contains(claim, want) {
				t.Fatalf("claim = %q, want it to contain %q", claim, want)
			}
		}
		var digest string
		if err := json.Unmarshal(doc["treeDigest"], &digest); err != nil || digest == "" {
			t.Fatalf("treeDigest = %s, want a non-empty string", doc["treeDigest"])
		}
		if string(doc["links"]) == "null" {
			t.Fatal("links = null, want an array")
		}
		var submodules []string
		if err := json.Unmarshal(doc["submodules"], &submodules); err != nil {
			t.Fatalf("submodules is not an array: %v", err)
		}
		if !reflect.DeepEqual(submodules, []string{"vendor/sub"}) {
			t.Fatalf("submodules = %v, want [vendor/sub]", submodules)
		}
	}
}

func TestRevisionWidthMustMatchTree(t *testing.T) {
	sha1Input := lsTreeOutput("100644 blob " + testBlob + "\tREADME.md")
	sha256Input := lsTreeOutput("100644 blob " + strings.Repeat("1", 64) + "\tREADME.md")
	cases := map[string]struct {
		revision string
		input    []byte
	}{
		"40-char revision, 64-char tree": {testRevision, sha256Input},
		"64-char revision, 40-char tree": {testRevision256, sha1Input},
	}
	for name, tc := range cases {
		code, stdout, stderr := runWith(t, []string{tc.revision}, bytes.NewReader(tc.input))
		if code != 2 {
			t.Fatalf("%s: exit code = %d, want 2", name, code)
		}
		if stdout != "" {
			t.Fatalf("%s: stdout = %q, want empty", name, stdout)
		}
		if !strings.Contains(stderr, "object ids") {
			t.Fatalf("%s: stderr = %q, want a width mismatch error", name, stderr)
		}
	}
}

func TestRevisionWidthNotCheckedForEmptyTree(t *testing.T) {
	code, _, stderr := runWith(t, []string{testRevision256}, strings.NewReader(""))
	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (empty tree has no paths to classify)", code)
	}
	if strings.Contains(stderr, "object ids") {
		t.Fatalf("stderr = %q, width check must not fire on empty tree", stderr)
	}
}

func TestInventoryOutputIsStable(t *testing.T) {
	input := lsTreeOutput("100644 blob " + testBlob + "\tREADME.md")
	_, first, _ := runWith(t, []string{testRevision}, bytes.NewReader(input))
	_, second, _ := runWith(t, []string{testRevision}, bytes.NewReader(input))
	if first == "" || first != second {
		t.Fatalf("outputs differ or are empty:\n%s\n---\n%s", first, second)
	}
}

func TestWorkspaceEvidenceCLI(t *testing.T) {
	tree := lsTreeOutput("100644 blob "+testBlob+"\tgo.work", "100644 blob "+testBlob+"\tpkg/go.mod")
	file := filepath.Join(t.TempDir(), "uses.json")
	for _, tc := range []struct {
		data string
		code int
	}{
		{`[{"workspace":"go.work","uses":["./pkg"]}]`, 0},
		{`[]`, 2},
		{`[{"workspace":"go.work","uses":["./absent"]}]`, 2},
		{`[{"workspace":"go.work","uses":["../pkg"]}]`, 2},
	} {
		if err := os.WriteFile(file, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		code, out, stderr := runWith(t, []string{testRevision, "--workspace-uses", file}, bytes.NewReader(tree))
		if code != tc.code || (code != 0 && out != "") {
			t.Fatalf("%s: %d %s %s", tc.data, code, out, stderr)
		}
		if code == 0 && !strings.Contains(string(decodeObject(t, out)["workspaceMembership"]), "pkg/go.mod") {
			t.Fatal(out)
		}
	}
}

func TestDeclaredVariantsUseRevisionAndRequirements(t *testing.T) {
	dir := t.TempDir()
	req, obs := filepath.Join(dir, "requirements"), filepath.Join(dir, "observations")
	args := []string{testRevision, "--go-variants", obs, "--go-requirements", req}
	tree := lsTreeOutput("100644 blob " + testBlob + "\tgo.mod")
	for _, tc := range []struct {
		revision, checks string
		gaps             int
	}{
		{testRevision, `["build"]`, 0}, {testRevision, `["build","test"]`, 1}, {strings.Repeat("f", 40), `["build"]`, 1},
	} {
		if err := os.WriteFile(req, []byte(`[{"module":"go.mod","checks":`+tc.checks+`}]`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(obs, variantInput(variantExpected, variantObserved(tc.revision, "ok")), 0600); err != nil {
			t.Fatal(err)
		}
		code, out, errout := runWith(t, args, bytes.NewReader(tree))
		var got report
		if code != 0 || errout != "" || json.Unmarshal([]byte(out), &got) != nil || got.GoVariantGaps == nil || len(*got.GoVariantGaps) != tc.gaps {
			t.Fatalf("case %+v got %d %s %s", tc, code, out, errout)
		}
	}
	if code, _, _ := runWith(t, args[:3], bytes.NewReader(tree)); code != 2 {
		t.Fatal("accepted evidence without requirements")
	}
}
