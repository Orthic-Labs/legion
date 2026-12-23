package hooks

import (
	"testing"
)

func TestLiveSkillCommandClassification(t *testing.T) {
	if !liveIsCommit([]string{"git", "commit", "-m", "x"}) {
		t.Fatal("commit command not recognized")
	}
	if liveIsCommit([]string{"git", "push"}) {
		t.Fatal("push treated as commit")
	}
	if !liveIsCheckCommand([]string{"cargo", "test"}) || !liveIsCheckCommand([]string{"pnpm", "build"}) {
		t.Fatal("check command not recognized")
	}
}

func TestAskingForHelpIsNotABuild(t *testing.T) {
	for _, command := range []string{"gate build --help", "gate preflight -h", "cargo build --help"} {
		if liveIsCheckCommand(shellCommandWords(command)) {
			t.Errorf("%q was read as a build", command)
		}
	}
	if !liveIsCheckCommand(shellCommandWords("gate build . --workspace root")) {
		t.Error("a gate build was not read as a build")
	}
}

func TestAShellCommandIsNotRefusedWhenItsClassIsUnknown(t *testing.T) {
	shell := classifyFailure(Envelope{Event: "pre_tool", Tool: &Tool{Kind: "shell"}}, "deadline exceeded")
	if shell.Decision == "deny" || shell.Reason != "" {
		t.Fatalf("a build was refused: %+v", shell)
	}
	edit := classifyFailure(Envelope{Event: "pre_tool", Tool: &Tool{Kind: "edit"}}, "deadline exceeded")
	if edit.Decision != "deny" || edit.Code != "operation_classification" {
		t.Fatalf("an edit that was not checked went on: %+v", edit)
	}
}
