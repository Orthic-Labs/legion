package repoctx

import (
	"os"
	"path/filepath"
	"strings"
)

// Conflict is one merge conflict block. Start and End are the line indexes of
// the "<<<<<<<" and ">>>>>>>" markers (End is len(lines) when unclosed).
type Conflict struct {
	Start  int
	End    int
	Ours   string
	Base   string
	Theirs string
}

// ConflictedFiles lists the files git reports as unmerged (repo.conflicted_files).
func ConflictedFiles(proj string) []string {
	var out []string
	for _, x := range SplitLines(Run(proj, []int{0}, "diff", "--name-only", "--diff-filter=U")) {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

// ParseConflicts returns the conflict blocks of a file (repo.parse_conflicts).
func ParseConflicts(path string) ([]Conflict, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(NormalizeText(string(data)), "\n")
	var out []Conflict
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "<<<<<<<") {
			continue
		}
		start := i
		var ours, base, theirs []string
		section := "ours"
		i++
		for i < len(lines) && !strings.HasPrefix(lines[i], ">>>>>>>") {
			switch {
			case strings.HasPrefix(lines[i], "|||||||"):
				section = "base"
			case strings.HasPrefix(lines[i], "=======") && (section == "ours" || section == "base"):
				section = "theirs"
			default:
				switch section {
				case "ours":
					ours = append(ours, lines[i])
				case "base":
					base = append(base, lines[i])
				default:
					theirs = append(theirs, lines[i])
				}
			}
			i++
		}
		out = append(out, Conflict{
			Start:  start,
			End:    i,
			Ours:   strings.Join(ours, "\n"),
			Base:   strings.Join(base, "\n"),
			Theirs: strings.Join(theirs, "\n"),
		})
	}
	return out, nil
}

func splitBlock(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// ResolveConflict replaces block index with its ours, theirs or both sides and
// writes the file (repo.resolve_conflict). It returns false for an unknown index
// or an unknown choice, and leaves the file unchanged in those cases.
func ResolveConflict(path string, index int, how string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	lines := strings.Split(NormalizeText(string(data)), "\n")
	blocks, err := ParseConflicts(path)
	if err != nil {
		return false, err
	}
	if index < 0 || index >= len(blocks) {
		return false, nil
	}
	b := blocks[index]
	var repl []string
	switch how {
	case "ours":
		repl = splitBlock(b.Ours)
	case "theirs":
		repl = splitBlock(b.Theirs)
	case "both":
		repl = append(splitBlock(b.Ours), splitBlock(b.Theirs)...)
	default:
		return false, nil
	}
	tail := b.End + 1
	if tail > len(lines) {
		tail = len(lines)
	}
	out := make([]string, 0, len(lines)+len(repl))
	out = append(out, lines[:b.Start]...)
	out = append(out, repl...)
	out = append(out, lines[tail:]...)
	if err := os.WriteFile(path, WriteText(strings.Join(out, "\n")), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// ConflictPath joins a repository-relative conflicted file to proj.
func ConflictPath(proj, file string) string {
	return filepath.Join(proj, file)
}
