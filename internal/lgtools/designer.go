package lgtools

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// designerEntries maps each `legion designer` tool to the script that implements
// it, under the designer tree (tools/designer in a checkout,
// share/legion/assets/tools/designer in a release). Each script is a Node
// program that runs with the caller's standard streams. A subcommand the skills
// call with no script behind it is not listed: its skill step is written as
// not available rather than dispatched to a missing file.
var designerEntries = map[string]string{
	"detect":                   "engine/scripts/detector/cli/main.mjs",
	"context":                  "engine/scripts/context.mjs",
	"live-commit-manual-edits": "engine/scripts/live-commit-manual-edits.mjs",
}

// designerToolNames is the list shown in usage errors, in a fixed order.
var designerToolNames = []string{"detect", "context", "live-commit-manual-edits"}

// designerAncestors is how far above the program's directory a checkout's
// tools/designer is looked for: bin/legion finds the checkout root, and
// dist/bin/legion (the build output) finds it two levels up.
const designerAncestors = 3

func designerFail(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "legion designer: %s\n", message)
	return 2
}

// designerTreeCandidates lists where the designer tree may sit for the program
// at exe, in the order they are tried. The installed release comes first: its
// root is the parent of bin/, and the tree is an asset under share/legion.
// A checkout is found by walking up from the program's directory.
func designerTreeCandidates(exe string) []string {
	dir := filepath.Dir(exe)
	candidates := []string{filepath.Join(filepath.Dir(dir), "share", "legion", "assets", "tools", "designer")}
	here := dir
	for i := 0; i <= designerAncestors; i++ {
		candidates = append(candidates, filepath.Join(here, "tools", "designer"))
		parent := filepath.Dir(here)
		if parent == here {
			break
		}
		here = parent
	}
	return candidates
}

// resolveDesignerTree returns the first candidate tree that holds the script
// for tool. A candidate with the script missing is reported with the others
// it did not find, so the message names every place that was tried.
func resolveDesignerTree(exe, tool string) (string, []string) {
	var tried []string
	for _, tree := range designerTreeCandidates(exe) {
		entry := filepath.Join(tree, filepath.FromSlash(designerEntries[tool]))
		if info, err := os.Stat(entry); err == nil && !info.IsDir() {
			return tree, nil
		}
		tried = append(tried, tree)
	}
	return "", tried
}

// RunDesigner is `legion designer <tool> [args]`. exe is the path of the running
// program, which locates the designer tree (see designerTreeCandidates). The
// tool's script runs under node with the arguments, the standard input, output
// and error passed through, and its exit code is returned. A missing node, or a
// missing tree, is an error of this command (exit 2) that names the remedy.
func RunDesigner(exe string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return designerFail(stderr, "usage: legion designer <"+strings.Join(designerToolNames, "|")+"> [args]")
	}
	tool := args[0]
	if _, ok := designerEntries[tool]; !ok {
		return designerFail(stderr, fmt.Sprintf("no tool named '%s'. Known: %s", tool, strings.Join(designerToolNames, ", ")))
	}
	tree, tried := resolveDesignerTree(exe, tool)
	if tree == "" {
		return designerFail(stderr, fmt.Sprintf("the designer tools are not installed: %s was not found under %s. "+
			"An installed release ships them as share/legion/assets/tools/designer: reinstall the release (`legion update --check` shows what is available). "+
			"In a source checkout the tree is tools/designer at the checkout root: run the checkout's legion from that checkout",
			designerEntries[tool], strings.Join(tried, ", ")))
	}
	node, err := exec.LookPath("node")
	if err != nil {
		return designerFail(stderr, "node was not found on PATH; install Node.js so the designer tools can run")
	}
	entry := filepath.Join(tree, filepath.FromSlash(designerEntries[tool]))
	cmd := exec.Command(node, append([]string{entry}, args[1:]...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			if code := exit.ExitCode(); code >= 0 {
				return code
			}
			return 1
		}
		fmt.Fprintf(stderr, "legion designer: %v\n", err)
		return 1
	}
	return 0
}
