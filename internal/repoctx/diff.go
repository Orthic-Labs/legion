package repoctx

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Hunk is one diff hunk (repo.parse_hunks). Its JSON form is the lg-hunks cache
// and --jsonl field set.
type Hunk struct {
	ID         string `json:"id"`
	File       string `json:"file"`
	Header     string `json:"header"`
	FileHeader string `json:"file_header"`
	NewFile    bool   `json:"new_file"`
	Add        int    `json:"add"`
	Del        int    `json:"del"`
	Text       string `json:"text"`
}

var hunkRE = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$`)

// DiffText returns the diff for a mode: "staged", "worktree", or the review
// scope against the merge base of base (default branch when empty) and HEAD
// (repo.diff_text).
func DiffText(mode, base, proj string) string {
	switch mode {
	case "staged":
		return Run(proj, []int{0}, "diff", "--cached", "-U3", "--no-color")
	case "worktree":
		return Run(proj, []int{0}, "diff", "-U3", "--no-color") + UntrackedDiff(proj)
	}
	ref := base
	if ref == "" {
		ref = BaseBranch(proj)
	}
	mb := strings.TrimSpace(Run(proj, []int{0}, "merge-base", ref, "HEAD"))
	if mb == "" {
		mb = ref
	}
	return Run(proj, []int{0}, "diff", "-U3", "--no-color", mb) + UntrackedDiff(proj)
}

// UntrackedDiff renders untracked text files under 200000 bytes as new-file
// diffs, skipping .legion state (repo.untracked_diff).
func UntrackedDiff(proj string) string {
	var b strings.Builder
	for _, f := range SplitLines(Run(proj, []int{0}, "ls-files", "--others", "--exclude-standard")) {
		if strings.HasPrefix(Slash(f), StateDir+"/") {
			continue
		}
		p := filepath.Join(proj, f)
		info, err := os.Stat(p)
		if err != nil || info.Size() > 200000 {
			continue
		}
		fh, err := os.Open(p)
		if err != nil {
			continue
		}
		head := make([]byte, 4096)
		n, _ := io.ReadFull(fh, head)
		fh.Close()
		if bytes.IndexByte(head[:n], 0) >= 0 {
			continue
		}
		b.WriteString(Run(proj, []int{0, 1}, "diff", "--no-color", "--no-index", "--", "/dev/null", f))
	}
	return b.String()
}

// ParseHunks splits a unified diff into hunks, skipping .legion state
// (repo.parse_hunks).
func ParseHunks(diff string) []Hunk {
	var hunks []Hunk
	var fileHdr []string
	path := ""
	pathNone := true
	newFile := false
	var cur *Hunk
	var lines []string

	closeHunk := func() {
		if cur != nil {
			cur.Text = strings.Join(lines, "\n")
			hunks = append(hunks, *cur)
			cur = nil
			lines = nil
		}
	}

	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") || strings.HasPrefix(line, "diff --no-index") {
			closeHunk()
			fileHdr = []string{line}
			path = ""
			pathNone = true
			newFile = false
			continue
		}
		if cur == nil && len(fileHdr) > 0 && !strings.HasPrefix(line, "@@") {
			fileHdr = append(fileHdr, line)
			if strings.HasPrefix(line, "+++ ") {
				p := strings.TrimSpace(line[4:])
				path = stripABPrefix(p)
				pathNone = false
			}
			if strings.HasPrefix(line, "--- ") && pathNone {
				p := strings.TrimSpace(line[4:])
				if p != "/dev/null" {
					path = stripABPrefix(p)
					pathNone = false
				}
			}
			if strings.HasPrefix(line, "new file mode") || line == "--- /dev/null" {
				newFile = true
			}
			continue
		}
		if m := hunkRE.FindStringIndex(line); m != nil {
			closeHunk()
			name := path
			if name == "" {
				name = "?"
			}
			cur = &Hunk{
				ID:         "h" + itoa(len(hunks)+1),
				File:       name,
				Header:     line,
				FileHeader: strings.Join(fileHdr, "\n"),
				NewFile:    newFile,
			}
			lines = []string{line}
			continue
		}
		if cur != nil {
			if strings.HasPrefix(line, "+") {
				cur.Add++
			} else if strings.HasPrefix(line, "-") {
				cur.Del++
			} else if strings.HasPrefix(line, "diff ") {
				closeHunk()
				continue
			}
			lines = append(lines, line)
		}
	}
	closeHunk()
	var out []Hunk
	for _, h := range hunks {
		if !strings.HasPrefix(Slash(h.File), StateDir+"/") {
			out = append(out, h)
		}
	}
	return out
}

func stripABPrefix(p string) string {
	if strings.HasPrefix(p, "a/") || strings.HasPrefix(p, "b/") {
		return p[2:]
	}
	return p
}

// FirstChange returns the first added or removed line with text, cut to 90
// characters (repo.first_change).
func FirstChange(h Hunk) string {
	lines := strings.Split(h.Text, "\n")
	for _, ln := range lines[minInt(1, len(lines)):] {
		if ln != "" && (ln[0] == '+' || ln[0] == '-') && strings.TrimSpace(ln[1:]) != "" {
			return RunePrefix(ln, 90)
		}
	}
	return ""
}
