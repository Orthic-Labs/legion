package repoctx

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ChangedPaths lists the paths changed against base plus untracked files, sorted,
// without .legion state (repo.changed_paths). An empty base means the merge base.
func ChangedPaths(proj, base string) []string {
	if base == "" {
		base = MergeBase(proj)
	}
	names := map[string]bool{}
	if base != "" {
		for _, n := range SplitLines(repoGit(proj, "diff", "--name-only", base)) {
			names[n] = true
		}
	}
	for _, n := range SplitLines(repoGit(proj, "ls-files", "--others", "--exclude-standard")) {
		names[n] = true
	}
	var out []string
	for n := range names {
		s := Slash(n)
		if n == "" || strings.HasPrefix(s, StateDir+"/") {
			continue
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// ChangedLines counts added and removed lines against base plus the lines of
// untracked text files (repo.changed_lines). An empty base means the merge base.
func ChangedLines(proj, base string) int {
	if base == "" {
		base = MergeBase(proj)
	}
	total := 0
	if base != "" {
		for _, line := range SplitLines(repoGit(proj, "diff", "--numstat", base)) {
			parts := strings.Split(line, "\t")
			if len(parts) < 3 {
				continue
			}
			for _, v := range parts[:2] {
				if isDigits(v) {
					total += atoiSafe(v)
				}
			}
		}
	}
	for _, f := range SplitLines(repoGit(proj, "ls-files", "--others", "--exclude-standard")) {
		if strings.HasPrefix(Slash(f), StateDir+"/") {
			continue
		}
		data, err := readPrefix(filepath.Join(proj, f), 400000)
		if err != nil {
			continue
		}
		if bytes.IndexByte(data[:minInt(len(data), 4096)], 0) < 0 {
			total += bytes.Count(data, []byte("\n"))
			if len(data) > 0 && data[len(data)-1] != '\n' {
				total++
			}
		}
	}
	return total
}

// DirtyPaths lists the paths git reports as modified, added, deleted or
// untracked, without .legion state (repo.dirty_paths).
func DirtyPaths(proj string) []string {
	parts := strings.Split(repoGit(proj, "status", "--porcelain=v1", "-z", "--untracked-files=all"), "\x00")
	var paths []string
	for i := 0; i < len(parts); {
		entry := parts[i]
		i++
		if len(entry) < 4 {
			continue
		}
		status, path := entry[:2], entry[3:]
		if status[0] == 'R' || status[0] == 'C' {
			i++
		}
		if !strings.HasPrefix(Slash(path), StateDir+"/") {
			paths = append(paths, Slash(path))
		}
	}
	return paths
}

func readPrefix(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, limit)
	n := 0
	for n < limit {
		k, err := f.Read(buf[n:])
		n += k
		if err != nil {
			break
		}
	}
	return buf[:n], nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}
