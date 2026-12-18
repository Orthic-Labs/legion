package gatetools

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// RetirementRows returns every path or glob named in the first cell of a row of
// docs/provenance/retirements.md and its lane fragments, retirements.d/*.md.
func RetirementRows(repo string) ([]string, error) {
	index, err := os.ReadFile(filepath.Join(repo, "docs", "provenance", "retirements.md"))
	if err != nil {
		return nil, err
	}
	all := RetirementEntries(string(index))
	frags, _ := filepath.Glob(filepath.Join(repo, "docs", "provenance", "retirements.d", "*.md"))
	sort.Strings(frags)
	for _, f := range frags {
		if b, e := os.ReadFile(f); e == nil {
			all = append(all, RetirementEntries(string(b))...)
		}
	}
	return all, nil
}

func RetirementEntries(text string) []string {
	var out []string
	scan := bufio.NewScanner(strings.NewReader(text))
	for scan.Scan() {
		line := strings.TrimSpace(scan.Text())
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cell := strings.Split(line, "|")[1]
		for {
			start := strings.IndexByte(cell, '`')
			if start < 0 {
				break
			}
			cell = cell[start+1:]
			end := strings.IndexByte(cell, '`')
			if end < 0 {
				break
			}
			entry := strings.TrimPrefix(strings.TrimSpace(cell[:end]), "./")
			if entry != "" {
				out = append(out, entry)
			}
			cell = cell[end+1:]
		}
	}
	return out
}

func RetirementGlob(pattern, path string) bool {
	var b strings.Builder
	b.WriteByte('^')
	for i := 0; i < len(pattern); {
		if pattern[i] == '*' {
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				b.WriteString(".*")
				i += 2
			} else {
				b.WriteString("[^/]*")
				i++
			}
			continue
		}
		end := strings.IndexByte(pattern[i:], '*')
		if end < 0 {
			end = len(pattern) - i
		}
		b.WriteString(regexp.QuoteMeta(pattern[i : i+end]))
		i += end
	}
	b.WriteString(`(?:/.*)?$`)
	r, err := regexp.Compile(b.String())
	return err == nil && r.MatchString(path)
}

func RetirementCovered(path string, entries []string) bool {
	for _, e := range entries {
		if strings.Contains(e, "*") {
			if RetirementGlob(e, path) {
				return true
			}
			continue
		}
		e = strings.TrimRight(e, "/")
		if path == e || strings.HasPrefix(path, e+"/") {
			return true
		}
	}
	return false
}
