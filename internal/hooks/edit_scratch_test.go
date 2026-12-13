package hooks

import (
	"runtime"
	"testing"
)

func TestInScratchRoot(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{"relative never qualifies", "notes/scratch.txt", false},
		{"relative traversal never qualifies", "../../scratch/x", false},
		{"nul byte refused", "D:/scratch/x\x00", false},
		{"pipe refused", "D:/scratch/a|b", false},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, []struct {
			name string
			path string
			want bool
		}{
			{"file in scratch", `D:\scratch\note.md`, true},
			{"nested slash form", "D:/scratch/run/out.log", true},
			{"case folded", `d:\SCRATCH\note.md`, true},
			{"scratch root itself", `D:\scratch`, false},
			{"sibling prefix", `D:\scratch-other\x`, false},
			{"traversal out of scratch", `D:\scratch\..\Claude\legion\AGENTS.md`, false},
			{"other drive", `E:\scratch\x`, false},
		}...)
	}
	for _, tc := range cases {
		if got := inScratchRoot(tc.path); got != tc.want {
			t.Errorf("%s: inScratchRoot(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}
}
