//go:build !windows

package hooks

import "testing"

func TestInScratchRootPosixPathForms(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"file in scratch", "/Volumes/D/scratch/run/out.log", true},
		{"root itself", "/Volumes/D/scratch", false},
		{"traversal out of scratch", "/Volumes/D/scratch/../etc/passwd", false},
		{"sibling with the root as a prefix", "/Volumes/D/scratch2/x", false},
		{"relative path never qualifies", "scratch/x", false},
	} {
		if got := inScratchRoot(tc.path); got != tc.want {
			t.Errorf("%s: inScratchRoot(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}
}
