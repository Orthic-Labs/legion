package audit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTargetEvidenceCannotCoverAnotherWorkspace(t *testing.T) {
	const id = "code.android.lint"
	const name = "audit/" + id + ".json"
	const scope = `{"commit":"abc","workspaces":[{"id":"app","reads":["app","shared"]},{"id":"lib","reads":["lib","shared"]}]}`
	digests := map[string]string{}
	expected := []string{"app/Main.kt", "lib/Foo.kt", "shared/Bar.kt"}
	for _, p := range expected {
		digests[p] = bytesDigest([]byte(p))
	}
	root := repoFixture(t, map[string]string{".gate.toml": ""})
	artifact := func(ws string, files ...string) gateArtifact {
		t.Helper()
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "audit"), 0700); err != nil {
			t.Fatal(err)
		}
		inputs := map[string]string{}
		for _, file := range files {
			inputs[file] = digests[file]
		}
		zero := 0
		result := targetResult{ID: "debug", Target: ws, Variant: "debug", Tool: "android-lint", Version: "31", Configuration: "debug", Status: "complete", Command: []string{"lint"}, ExitCode: &zero, Inputs: inputs, Diagnostics: []targetDiagnostic{}}
		report := targetReport{SchemaVersion: 1, Kind: "legion-target-report", Check: id, Commit: "abc", Tree: "tree", Workspace: ws, Required: []string{"debug"}, Results: []targetResult{result}}
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
		return gateArtifact{Step: "build:1", Folder: dir, SHA256: map[string]string{name: bytesDigest(raw)}}
	}
	probe := func(plan string, a, b gateArtifact) []string {
		t.Helper()
		m := map[string]any{}
		for ws, ar := range map[string]gateArtifact{"app": a, "lib": b} {
			var entries []gateArtifact
			if ar.Step != "" {
				entries = append(entries, ar)
			}
			m[ws] = map[string]any{"stored": entries, "not_stored": []string{}}
		}
		raw, err := json.Marshal(map[string]any{"class_a": "pass", "commit": "abc", "tree": "tree", "tests_status": "pass", "workspaces": m})
		if err != nil {
			t.Fatal(err)
		}
		runner := func(dir string, args ...string) (string, int, bool) {
			if dir != root {
				t.Fatal("unexpected workdir")
			}
			if slices.Equal(args, []string{"stored", root, "--commit", "abc", "--to", "build"}) {
				return string(raw), 0, true
			}
			if !slices.Equal(args, []string{"preflight", root, "--commit", "abc", "--dry-run"}) {
				t.Fatalf("unexpected gate command: %q", args)
			}
			return plan, 0, true
		}
		g, _ := ImportGate(runner, root, GitFacts{Available: true, Commit: "abc", Tree: "tree"})
		in := toolPlanInput{gate: g, digests: digests, observed: map[string]any{}}
		_, gaps, ran := inspectTargetReports(in, id, expected, nil)
		if !ran {
			t.Fatal("report not inspected")
		}
		return gaps
	}
	a := artifact("app", "app/Main.kt", "shared/Bar.kt")
	b := artifact("lib", "lib/Foo.kt", "shared/Bar.kt")
	if gaps := probe(scope, a, b); len(gaps) > 0 {
		t.Fatalf("valid reports: %v", gaps)
	}
	if gaps := probe(scope, artifact("app", expected...), gateArtifact{}); !slices.Contains(gaps, "lib:workspace-report-missing") || !slices.Contains(gaps, "app/debug:target-input-outside-workspace") {
		t.Fatalf("accepted cross-coverage: %v", gaps)
	}
	if gaps := probe(scope, a, artifact("lib", "lib/Foo.kt")); !slices.Contains(gaps, "target-inputs-uncovered:1") {
		t.Fatalf("lost shared input: %v", gaps)
	}
	for _, invalid := range []string{`{}`, strings.Replace(scope, "abc", "other", 1), strings.Replace(scope, `"lib"`, `"app"`, 1), strings.Replace(scope, `"lib","shared"`, `"../lib","shared"`, 1)} {
		if gaps := probe(invalid, a, b); !slices.Contains(gaps, "gate-workspace-scope-unverified") {
			t.Fatalf("trusted invalid scope %s: %v", invalid, gaps)
		}
	}
}

func TestOneWorkspaceCannotClaimFilesOutsideItsReadSet(t *testing.T) {
	g := GateFacts{Workspaces: map[string]GateWorkspace{"app": {}}}
	if _, gaps := g.requiredWorkspaceInputs([]string{"app/Main.kt"}); !slices.Contains(gaps, "gate-workspace-scope-unverified") {
		t.Fatal("missing dry run trusted")
	}
	g.reads = map[string][]string{"app": {"app"}}
	required, gaps := g.requiredWorkspaceInputs([]string{"app/Main.kt", "lib/Foo.kt"})
	if !required[workspaceInput{"app", "app/Main.kt"}] || len(required) != 1 || !slices.Contains(gaps, "target-input-without-workspace:lib/Foo.kt") {
		t.Fatalf("required %v, gaps %v", required, gaps)
	}
	digest := bytesDigest([]byte("code"))
	zero := 0
	r := targetResult{Target: "app", Variant: "debug", Tool: "lint", Version: "1", Configuration: "debug", Status: "complete", Command: []string{"lint"}, ExitCode: &zero, Inputs: map[string]string{"lib/Foo.kt": digest}, Diagnostics: []targetDiagnostic{}}
	in := toolPlanInput{gate: g, digests: r.Inputs}
	if _, err := validateTargetResult(in, "code.android.lint", gateReport{workspace: "app"}, r); err == nil || err.Error() != "target-input-outside-workspace" {
		t.Fatalf("accepted unrelated source: %v", err)
	}
}
