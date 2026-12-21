package audit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGateReportNeedsEveryCellAndMatchingTargetInputs(t *testing.T) {
	root := repoFixture(t, map[string]string{".gate.toml": "", "app/src/main/AndroidManifest.xml": "<manifest/>", "app/src/main/Main.kt": "class Main\n"})
	frozen := frozenOf(t, root)
	hashes := map[string]string{}
	for _, f := range frozen.Files {
		if strings.HasPrefix(f.Path, "app/") {
			hashes[f.Path] = f.Digest
		}
	}
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "audit"), 0755); err != nil {
		t.Fatal(err)
	}
	const id = "code.android.lint"
	const name = "audit/" + id + ".json"
	zero := 0
	result := targetResult{ID: "app:debug", Target: "app", Variant: "debug", Tool: "android-lint", Version: "31", Configuration: "debug",
		Status: "complete", Command: []string{"lint"}, ExitCode: &zero, Inputs: hashes, Diagnostics: []targetDiagnostic{{Rule: "Resource", Severity: "low", Path: "app/src/main/Main.kt", Line: 1, Message: "Resource not found"}}}
	report := targetReport{SchemaVersion: 1, Kind: "legion-target-report", Check: id, Commit: "abc", Tree: "tree", Workspace: "app", Required: []string{"app:debug"}, Results: []targetResult{result}}
	run := func(doc targetReport, alter bool) ToolOutcome {
		t.Helper()
		raw, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		digest := strings.TrimPrefix(bytesDigest(raw), "sha256:")
		if alter {
			raw = append(raw, ' ')
		}
		if err := os.WriteFile(filepath.Join(folder, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
		response, _ := json.Marshal(map[string]any{"class_a": "pass", "commit": "abc", "tree": "tree", "tests_status": "pass", "workspaces": map[string]any{"app": map[string]any{"stored": []gateArtifact{{Step: "build:1", Folder: folder, SHA256: map[string]string{name: digest}}}}}})
		var seen []string
		runner := func(dir string, args ...string) (string, int, bool) {
			if strings.Join(args, " ") == "preflight "+root+" --commit abc --dry-run" {
				return `{"commit":"abc","workspaces":[{"id":"app","reads":["app"]}]}`, 0, true
			}
			return fakeGate(string(response), 0, true, &seen)(dir, args...)
		}
		g, _ := ImportGate(runner, root, GitFacts{Available: true, Commit: "abc", Tree: "tree"})
		serialized, _ := json.Marshal(g)
		if strings.Contains(string(serialized), "audit/") {
			t.Fatal("artifact path leaked into gate facts")
		}
		opt := only(id)
		opt.Gate = g
		return RunToolTable(context.Background(), root, frozen, opt).Outcomes[id]
	}
	if o := run(report, false); !o.Active || len(o.Gaps) != 0 || len(o.Findings) != 1 {
		t.Fatalf("complete target: %+v", o)
	}
	if o := run(report, true); len(o.Gaps) == 0 || len(o.Findings) > 0 {
		t.Fatalf("modified report accepted: %+v", o)
	}
	report.Required = append(report.Required, "app:release")
	if o := run(report, false); !contains(o.Gaps, "app/app:release:target-not-run") {
		t.Fatalf("missing variant: %+v", o)
	}
	report.Required = report.Required[:1]
	delete(hashes, "app/src/main/AndroidManifest.xml")
	if o := run(report, false); !contains(o.Gaps, "target-inputs-uncovered:1") {
		t.Fatalf("missing input: %+v", o)
	}
	report.Tree = "different"
	if o := run(report, false); len(o.Gaps) == 0 || len(o.Findings) > 0 {
		t.Fatalf("other tree accepted: %+v", o)
	}
}

func TestOrdinaryTypedChecksNeverUseSourceOnlyEvidence(t *testing.T) {
	root := repoFixture(t, map[string]string{"build.gradle.kts": "plugins {}\n", "src/Test.kt": "fun main() {}\n", "layout.xml": "<resources/>"})
	if o := repoOutcome(t, root, KotlinTypedProviderID); !contains(o.Gaps, "gate-report-missing:"+KotlinTypedProviderID) {
		t.Fatalf("missing classpath marked covered: %+v", o)
	}
	if o := repoOutcome(t, root, "code.android.lint"); o.Active || !o.NoMatch {
		t.Fatalf("ordinary Kotlin is not Android: %+v", o)
	}
}

func TestChangedReviewUsesOneLocalBaseAndIncludesUntracked(t *testing.T) {
	root := repoGitFixture(t, map[string]string{"one.go": "one", "two.go": "two", "gone.go": "gone"})
	if err := os.WriteFile(filepath.Join(root, "two.go"), []byte("edited"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "new.txt"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "gone.go")); err != nil {
		t.Fatal(err)
	}
	base, paths, omitted, err := changedReviewFiles(root, "HEAD", []FrozenFile{{Path: "new.txt"}, {Path: "one.go"}, {Path: "two.go"}})
	if err != nil || len(base) < 40 || strings.Join(paths, ",") != "new.txt,two.go" || strings.Join(omitted, ",") != "gone.go" {
		t.Fatalf("%q %v %v %v", base, paths, omitted, err)
	}
	if _, _, _, err := changedReviewFiles(root, "--help", nil); err == nil {
		t.Fatal("option passed as ref")
	}
}
