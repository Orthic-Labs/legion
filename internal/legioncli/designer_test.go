package legioncli

import (
	"bytes"
	"strings"
	"testing"
)

// `legion designer` is a tool subcommand: it is listed with the others and its
// arguments reach the designer dispatch, which answers usage and unknown names
// before it looks for the tree or for node.
func TestDesignerIsAToolSubcommand(t *testing.T) {
	if !strings.Contains(strings.Join(toolNames(), " "), "designer") {
		t.Fatalf("designer is not a tool: %v", toolNames())
	}
	var out, errOut bytes.Buffer
	if code := RunIO([]string{"designer"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("no tool: code %d", code)
	}
	if !strings.HasPrefix(errOut.String(), "legion designer: usage: legion designer <") {
		t.Errorf("no tool: stderr %q", errOut.String())
	}
	errOut.Reset()
	if code := RunIO([]string{"designer", "lg-designer"}, strings.NewReader(""), &out, &errOut); code != 2 {
		t.Fatalf("unknown tool: code %d", code)
	}
	if !strings.Contains(errOut.String(), "no tool named 'lg-designer'") {
		t.Errorf("unknown tool: stderr %q", errOut.String())
	}
}
