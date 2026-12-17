//go:build windows

package hooks

import "testing"

func TestInScratchRootWindowsPathForms(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"verbatim prefix", `\\?\D:\scratch\x`, true},
		{"git bash drive form", "/d/scratch/x", true},
		{"wsl drive form", "/mnt/d/scratch/x", true},
		{"inner dot-dot stays inside", `D:\scratch\a\..\b`, true},
		{"dot-dot out and back in", `D:\scratch\..\scratch\x`, true},
		{"stream suffix on a file", `D:\scratch\x.txt:stream`, true},
		{"trailing dot on the root segment", `D:\scratch.\x`, true},
		{"unc path never qualifies", `\\server\share\scratch\x`, false},
		{"unc verbatim never qualifies", `\\?\UNC\D\scratch\x`, false},
		{"drive relative form", `D:scratch\x`, false},
		{"other directory on the same drive", `D:\Claude\legion\AGENTS.md`, false},
		{"root with a trailing separator", `D:\scratch\`, false},
		{"sibling with the root as a prefix", `D:\scratch2\x`, false},
	} {
		if got := inScratchRoot(tc.path); got != tc.want {
			t.Errorf("%s: inScratchRoot(%q) = %v, want %v", tc.name, tc.path, got, tc.want)
		}
	}
}
