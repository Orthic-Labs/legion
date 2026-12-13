package hooks

import "testing"

func TestCompactInstructionsRemainStable(t *testing.T) {
	if compactInstructions == "" || len(compactInstructions) < 100 {
		t.Fatal("missing compaction instructions")
	}
}

func TestLiveCompactGit(t *testing.T) {
	if liveCompactGit(t.TempDir()) {
		t.Fatal("empty directory is not a git repository")
	}
}
