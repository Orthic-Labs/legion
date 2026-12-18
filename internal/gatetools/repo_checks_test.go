package gatetools

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryBudgetsHold(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := CheckBudgets(repoRootForTest(t), nil, &out, &errOut); code != 0 || strings.TrimSpace(out.String()) != "budgets ok" {
		t.Fatalf("check-budgets exit %d\n%s%s", code, out.String(), errOut.String())
	}
}

func TestRepositoryFrozenPathsHold(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := FrozenPaths(repoRootForTest(t), []string{"check"}, &out, &errOut); code != 0 {
		t.Fatalf("frozen-paths check exit %d\n%s%s", code, out.String(), errOut.String())
	}
}

func TestRepositoryPythonLints(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := PythonLint(repoRootForTest(t), []string{"check"}, &out, &errOut); code != 0 {
		t.Fatalf("python-lint check exit %d\n%s%s", code, out.String(), errOut.String())
	}
}

const designerLoader = `
const [file, ...names] = process.argv.slice(1);
const mod = await import(file);
const missing = names.filter((n) => typeof mod[n] !== "function");
if (missing.length) { console.error("missing exports: " + missing.join(", ")); process.exit(1); }
`

func TestDesignerEngineModulesLoad(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("node is required to load the designer engine modules")
	}
	scripts := filepath.Join(repoRootForTest(t), "tools", "designer", "engine", "scripts")
	modules := map[string][]string{
		"live/manual-edit-routes.mjs":  {"createManualEditRoutes"},
		"lib/impeccable-paths.mjs":     nil,
		"context.mjs":                  {"loadContext", "resolveContextDir", "resolveProjectRoot"},
		"live-commit-manual-edits.mjs": {"commitManualEdits"},
	}
	for rel, names := range modules {
		path := filepath.Join(scripts, filepath.FromSlash(rel))
		if !isFile(path) {
			t.Errorf("%s is missing", rel)
			continue
		}
		url := "file://" + filepath.ToSlash(path)
		if !strings.HasPrefix(filepath.ToSlash(path), "/") {
			url = "file:///" + filepath.ToSlash(path)
		}
		cmd := exec.Command(node, append([]string{"--input-type=module", "-e", designerLoader, url}, names...)...)
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", rel, err, raw)
		}
	}
	text, err := ReadText(filepath.Join(scripts, "context.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"UPDATE_HOST", "UPDATE_AVAILABLE", "fetch(", "update-check.json"} {
		if strings.Contains(text, token) {
			t.Errorf("context.mjs contains %q: the designer engine makes no update check", token)
		}
	}
}
