package host

import (
	"bytes"
	"strings"
	"testing"
)

func TestEveryHarnessCommandIsAnnouncedBeforeItRuns(t *testing.T) {
	f := newHostFixture(t, "claude")
	var shown bytes.Buffer
	f.env.Progress = &shown
	if _, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}, Confirm: true}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(shown.String()), "\n")
	if len(lines) == 0 || len(lines) != len(f.runner.calls) {
		t.Fatalf("announced %d lines for %d commands: %q", len(lines), len(f.runner.calls), shown.String())
	}
	if !strings.Contains(shown.String(), "legion: Claude Code: running ") || !strings.Contains(shown.String(), "claude plugin install legion@orthic-labs --scope user") {
		t.Fatalf("the install command was not announced: %q", shown.String())
	}
}

func TestNothingIsAnnouncedWithoutConfirm(t *testing.T) {
	f := newHostFixture(t, "claude")
	var shown bytes.Buffer
	f.env.Progress = &shown
	if _, err := RunHostOperation(DefaultHosts(), f.env, OpInstall, HostOperationOptions{Only: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
	if shown.Len() != 0 {
		t.Fatalf("a plan without --confirm announced commands: %q", shown.String())
	}
}
