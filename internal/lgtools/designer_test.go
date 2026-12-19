package lgtools

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// designerWriteTree writes the entry script of every designer tool under tree.
func designerWriteTree(t *testing.T, tree string) {
	t.Helper()
	for _, rel := range designerEntries {
		path := filepath.Join(tree, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("// entry\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// designerPATH points PATH at a directory that holds no node, unless
// nodeScript is given, which is then written there as node.
func designerPATH(t *testing.T, nodeScript string) {
	t.Helper()
	dir := t.TempDir()
	if nodeScript != "" {
		if err := os.WriteFile(filepath.Join(dir, "node"), []byte(nodeScript), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestDesignerDispatchRejectsNoToolAndUnknownTool(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := RunDesigner(filepath.Join(t.TempDir(), "bin", "legion"), nil, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("no tool: code %d", code)
	}
	if !strings.HasPrefix(errOut.String(), "legion designer: usage: legion designer <detect|context|live-commit-manual-edits>") {
		t.Errorf("no tool: stderr %q", errOut.String())
	}
	errOut.Reset()
	if code := RunDesigner(filepath.Join(t.TempDir(), "bin", "legion"), []string{"lg-designer"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("unknown tool: code %d", code)
	}
	if !strings.Contains(errOut.String(), "no tool named 'lg-designer'. Known: detect, context, live-commit-manual-edits") {
		t.Errorf("unknown tool: stderr %q", errOut.String())
	}
}

// The installed release keeps the tree under share/legion/assets beside bin/.
func TestDesignerFindsTheTreeInAnInstalledRelease(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "share", "legion", "assets", "tools", "designer")
	designerWriteTree(t, tree)
	exe := filepath.Join(root, "bin", "legion")
	got, tried := resolveDesignerTree(exe, "detect")
	if got != tree || tried != nil {
		t.Errorf("installed layout: tree %q (tried %v), want %q", got, tried, tree)
	}
}

// A source checkout keeps tools/designer at its root; the build writes the
// program under dist/bin, so the root is found above the program's directory.
func TestDesignerFindsTheTreeInACheckout(t *testing.T) {
	repo := t.TempDir()
	tree := filepath.Join(repo, "tools", "designer")
	designerWriteTree(t, tree)
	for _, exe := range []string{filepath.Join(repo, "bin", "legion"), filepath.Join(repo, "dist", "bin", "legion")} {
		got, tried := resolveDesignerTree(exe, "detect")
		if got != tree || tried != nil {
			t.Errorf("checkout program %s: tree %q (tried %v), want %q", exe, got, tried, tree)
		}
	}
}

// A tool whose script is missing names every place that was tried and the remedy.
func TestDesignerMissingTreeNamesTheRemedy(t *testing.T) {
	root := t.TempDir()
	designerPATH(t, "")
	var out, errOut bytes.Buffer
	code := RunDesigner(filepath.Join(root, "bin", "legion"), []string{"detect", "--json"}, strings.NewReader(""), &out, &errOut)
	if code != 2 {
		t.Fatalf("missing tree: code %d", code)
	}
	msg := errOut.String()
	for _, want := range []string{"the designer tools are not installed", "engine/scripts/detector/cli/main.mjs",
		filepath.Join(root, "share", "legion", "assets", "tools", "designer"), "reinstall the release", "source checkout"} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing tree: stderr lacks %q: %s", want, msg)
		}
	}
}

// Without node the command exits 2 and names node; the tree is present so the
// check that fails is the one under test.
func TestDesignerMissingNodeNamesNode(t *testing.T) {
	root := t.TempDir()
	designerWriteTree(t, filepath.Join(root, "share", "legion", "assets", "tools", "designer"))
	designerPATH(t, "")
	var out, errOut bytes.Buffer
	code := RunDesigner(filepath.Join(root, "bin", "legion"), []string{"detect"}, strings.NewReader(""), &out, &errOut)
	if code != 2 || !strings.Contains(errOut.String(), "node was not found on PATH") {
		t.Errorf("missing node: code %d, stderr %q", code, errOut.String())
	}
}

// The tool runs under node with the script first and the arguments after it,
// the standard input is passed through, and the exit code is the tool's.
func TestDesignerRunsTheScriptWithPassthrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake node is a shell script")
	}
	root := t.TempDir()
	tree := filepath.Join(root, "share", "legion", "assets", "tools", "designer")
	designerWriteTree(t, tree)
	designerPATH(t, "#!/bin/sh\necho \"entry=$1\"\nshift\necho \"args=$*\"\nwhile IFS= read -r l; do echo \"$l\"; done\nexit 3\n")
	var out, errOut bytes.Buffer
	code := RunDesigner(filepath.Join(root, "bin", "legion"), []string{"detect", "--json", "x.html"}, strings.NewReader("stdin-text\n"), &out, &errOut)
	if code != 3 {
		t.Fatalf("exit code: %d, stderr %q", code, errOut.String())
	}
	want := "entry=" + filepath.Join(tree, "engine", "scripts", "detector", "cli", "main.mjs") + "\nargs=--json x.html\nstdin-text\n"
	if out.String() != want {
		t.Errorf("stdout %q, want %q", out.String(), want)
	}
}
