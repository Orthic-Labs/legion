package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

type gitScopeReport struct {
	DeclaredRevision string   `json:"declaredRevision"`
	TreeDigest       string   `json:"treeDigest"`
	Links            []string `json:"links"`
	Submodules       []string `json:"submodules"`
	Scope            struct {
		Total        int      `json:"total"`
		Classified   int      `json:"classified"`
		Unclassified []string `json:"unclassified"`
		Go           struct {
			Modules []string `json:"go_modules"`
			Sources []string `json:"go_sources"`
		} `json:"go"`
		Stacks struct {
			Python []string `json:"python"`
			Rust   []string `json:"rust"`
		} `json:"stacks"`
	} `json:"scope"`
}

func gitOutput(t *testing.T, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = "../.."
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.Bytes()
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func hasSuffixIn(list []string, suffix string) bool {
	for _, item := range list {
		if strings.HasSuffix(item, suffix) {
			return true
		}
	}
	return false
}

func TestCommittedLegionTreeInventory(t *testing.T) {
	revision := strings.TrimSpace(string(gitOutput(t, "rev-parse", "--verify", "HEAD^{commit}")))
	if !fullSHA.MatchString(revision) {
		t.Fatalf("git rev-parse returned %q, want a full lowercase hex SHA", revision)
	}
	raw := gitOutput(t, "ls-tree", "-rz", "--full-tree", revision)
	if len(raw) == 0 || raw[len(raw)-1] != 0 {
		t.Fatalf("ls-tree output of %d bytes is empty or not NUL terminated", len(raw))
	}

	records := bytes.Split(raw[:len(raw)-1], []byte{0})
	if len(records) != bytes.Count(raw, []byte{0}) {
		t.Fatalf("split produced %d records for %d NUL bytes", len(records), bytes.Count(raw, []byte{0}))
	}
	rawPaths := make(map[string]string, len(records))
	for _, record := range records {
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			t.Fatalf("ls-tree record %q has no tab", record)
		}
		path := string(record[tab+1:])
		if _, dup := rawPaths[path]; dup {
			t.Fatalf("git emitted duplicate path %q", path)
		}
		rawPaths[path] = strings.Fields(string(record[:tab]))[0]
	}

	code, stdout, stderr := runWith(t, []string{revision}, bytes.NewReader(raw))
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	var report gitScopeReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("stdout is not the scope JSON contract: %v", err)
	}

	sum := sha256.Sum256(raw)
	if report.TreeDigest != hex.EncodeToString(sum[:]) {
		t.Fatalf("treeDigest = %q, want sha256 of the raw ls-tree bytes %q", report.TreeDigest, hex.EncodeToString(sum[:]))
	}
	if report.DeclaredRevision != revision {
		t.Fatalf("declaredRevision = %q, want %q", report.DeclaredRevision, revision)
	}

	if got := report.Scope.Total + len(report.Links) + len(report.Submodules); got != len(records) {
		t.Fatalf("total %d + links %d + submodules %d = %d, want %d NUL records", report.Scope.Total, len(report.Links), len(report.Submodules), got, len(records))
	}
	if got := report.Scope.Classified + len(report.Scope.Unclassified); got != report.Scope.Total {
		t.Fatalf("classified %d + unclassified %d = %d, want total %d", report.Scope.Classified, len(report.Scope.Unclassified), got, report.Scope.Total)
	}

	wantRegular, wantLinks, wantSubmodules := 0, 0, 0
	for _, mode := range rawPaths {
		switch mode {
		case "120000":
			wantLinks++
		case "160000":
			wantSubmodules++
		default:
			wantRegular++
		}
	}
	if report.Scope.Total != wantRegular || len(report.Links) != wantLinks || len(report.Submodules) != wantSubmodules {
		t.Fatalf("total/links/submodules = %d/%d/%d, want %d/%d/%d from raw modes", report.Scope.Total, len(report.Links), len(report.Submodules), wantRegular, wantLinks, wantSubmodules)
	}

	reported := make(map[string]bool, len(records))
	for _, list := range [][]string{report.Links, report.Submodules} {
		for _, path := range list {
			if reported[path] {
				t.Fatalf("path %q reported twice", path)
			}
			reported[path] = true
			if _, ok := rawPaths[path]; !ok {
				t.Fatalf("path %q is not in the raw ls-tree output", path)
			}
		}
	}

	if !containsString(report.Scope.Go.Modules, "go.mod") {
		t.Fatalf("top-level go.mod missing from go_modules %v", report.Scope.Go.Modules)
	}
	if _, ok := rawPaths["go.mod"]; !ok {
		t.Fatal("top-level go.mod missing from the committed tree")
	}
	for path, mode := range rawPaths {
		if mode != "120000" && mode != "160000" && strings.HasSuffix(strings.ToLower(path), ".rs") && !containsString(report.Scope.Stacks.Rust, path) {
			t.Fatalf("Rust source %q missing from committed inventory", path)
		}
	}
	if !hasSuffixIn(report.Scope.Stacks.Python, ".py") {
		t.Fatalf("no Python source discovered in %d python entries", len(report.Scope.Stacks.Python))
	}
	if len(report.Scope.Go.Sources) == 0 {
		t.Fatal("no Go sources discovered")
	}
	for _, list := range [][]string{report.Scope.Go.Modules, report.Scope.Go.Sources, report.Scope.Stacks.Rust, report.Scope.Stacks.Python, report.Scope.Unclassified} {
		for _, path := range list {
			mode, ok := rawPaths[path]
			if !ok {
				t.Fatalf("reported path %q is not in the raw ls-tree output", path)
			}
			if mode == "120000" || mode == "160000" {
				t.Fatalf("reported path %q has mode %s, want a regular file", path, mode)
			}
		}
	}
}
