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
