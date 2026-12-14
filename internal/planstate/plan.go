package planstate

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type Slice struct {
	ID       string   `json:"id"`
	Goal     string   `json:"goal"`
	Files    []string `json:"files"`
	Needs    []string `json:"needs"`
	Depends  []string `json:"depends"`
	Parallel bool     `json:"parallel"`
	Verify   string   `json:"verify"`
	Manual   bool     `json:"manual"`
	Criteria []string `json:"criteria"`
	Final    bool     `json:"final"`
}

type Doc struct {
	Schema int     `json:"schema"`
	Plan   string  `json:"plan"`
	SHA256 string  `json:"sha256"`
	Slices []Slice `json:"slices"`
}

var sliceIDPattern = regexp.MustCompile(`^S[0-9]+$`)

var planRequiredColumns = []string{"id", "goal", "files", "depends", "parallel", "verify"}

func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cur.WriteByte('|')
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	if rest := strings.TrimSpace(cur.String()); rest != "" {
		cells = append(cells, rest)
	}
	return cells
}

func isSeparatorRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if c == "" || strings.Trim(c, "-: ") != "" {
			return false
		}
	}
	return true
}

func splitList(cell string) []string {
	out := []string{}
	for _, part := range strings.Split(cell, ",") {
		part = strings.TrimSpace(strings.Trim(strings.TrimSpace(part), "`"))
		if part == "" || part == "-" {
			continue
		}
		out = append(out, part)
	}
	return out
}

func parseYesNo(cell string) (value, ok bool) {
	switch strings.ToLower(strings.TrimSpace(cell)) {
	case "yes":
		return true, true
	case "no":
		return false, true
	}
	return false, false
}

func tableLines(text string) []string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	start := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") && strings.EqualFold(strings.Trim(trimmed, "#* \t"), "slices") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return nil
	}
	var table []string
	for _, line := range lines[start:] {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "|") {
			table = append(table, trimmed)
			continue
		}
		if len(table) > 0 || strings.HasPrefix(trimmed, "#") {
			break
		}
	}
	return table
}

func Parse(text string) ([]Slice, []string) {
	table := tableLines(text)
	if table == nil {
		if !strings.Contains(strings.ToLower(text), "slices") {
			return nil, []string{"no Slices heading with a slice table (an active plan needs machine-readable slices)"}
		}
		return nil, []string{"no slice table after the Slices heading"}
	}
	header := splitRow(table[0])
	col := map[string]int{}
	for i, name := range header {
		name = strings.ToLower(strings.Trim(name, "*` "))
		if _, dup := col[name]; !dup {
			col[name] = i
		}
	}
	var defects []string
	for _, name := range planRequiredColumns {
		if _, ok := col[name]; !ok {
			defects = append(defects, fmt.Sprintf("slice table lacks the required column %q", name))
		}
	}
	if len(defects) > 0 {
		return nil, defects
	}
	cell := func(cells []string, name string) string {
		if i, ok := col[name]; ok && i < len(cells) {
			return cells[i]
		}
		return ""
	}
	var slices []Slice
	for n, line := range table[1:] {
		cells := splitRow(line)
		if isSeparatorRow(cells) {
			continue
		}
		s := Slice{
			ID:       cell(cells, "id"),
			Goal:     cell(cells, "goal"),
			Files:    splitList(cell(cells, "files")),
			Needs:    splitList(cell(cells, "needs")),
			Criteria: splitList(cell(cells, "criteria")),
			Depends:  []string{},
		}
		label := s.ID
		if label == "" {
			label = fmt.Sprintf("row %d", n+1)
		}
		if !sliceIDPattern.MatchString(s.ID) {
			defects = append(defects, fmt.Sprintf("%s: malformed slice id %q (want S1, S2, ...)", label, s.ID))
		}
		if s.Goal == "" {
			defects = append(defects, fmt.Sprintf("%s: empty goal", label))
		}
		for _, d := range splitList(cell(cells, "depends")) {
			if !strings.EqualFold(d, "START") {
				s.Depends = append(s.Depends, d)
			}
		}
		var ok bool
		if s.Parallel, ok = parseYesNo(cell(cells, "parallel")); !ok {
			defects = append(defects, fmt.Sprintf("%s: parallel must be yes or no, got %q", label, cell(cells, "parallel")))
		}
		if raw := cell(cells, "final"); raw != "" {
			if s.Final, ok = parseYesNo(raw); !ok {
				defects = append(defects, fmt.Sprintf("%s: final must be yes or no, got %q", label, raw))
			}
		}
		verify := strings.TrimSpace(strings.Trim(strings.TrimSpace(cell(cells, "verify")), "`"))
		s.Verify = verify
		s.Manual = strings.EqualFold(verify, "manual")
		if verify == "" || verify == "-" {
			s.Verify = ""
			defects = append(defects, fmt.Sprintf("%s: no verify command (write a command or manual)", label))
		}
		slices = append(slices, s)
	}
	if len(slices) == 0 {
		defects = append(defects, "slice table has no rows")
	}
	return slices, defects
}

func splitDirPattern(p string) (string, bool) {
	p = filepath.ToSlash(strings.TrimSpace(p))
	dir := false
	if strings.HasSuffix(p, "/**") {
		p, dir = strings.TrimSuffix(p, "/**"), true
	} else if strings.HasSuffix(p, "/") {
		p, dir = strings.TrimSuffix(p, "/"), true
	}
	p = strings.TrimPrefix(path.Clean(p), "./")
	return p, dir
}

func PathCovers(pattern, name string) bool {
	pat, dir := splitDirPattern(pattern)
	lit, _ := splitDirPattern(name)
	return coverSegs(strings.Split(pat, "/"), strings.Split(lit, "/"), dir)
}

func coverSegs(pat, lit []string, dir bool) bool {
	if len(pat) == 0 {
		return dir || len(lit) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(lit); i++ {
			if coverSegs(pat[1:], lit[i:], dir) {
				return true
			}
		}
		return false
	}
	if len(lit) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], lit[0])
	return err == nil && ok && coverSegs(pat[1:], lit[1:], dir)
}

func pathsOverlap(a, b string) bool {
	return PathCovers(a, b) || PathCovers(b, a)
}

func anyOverlap(as, bs []string) (string, bool) {
	for _, a := range as {
		for _, b := range bs {
			if pathsOverlap(a, b) {
				if a == b {
					return a, true
				}
				return a + " / " + b, true
			}
		}
	}
	return "", false
}

func Exists(proj string) func(string) bool {
	return func(p string) bool {
		pat, dir := splitDirPattern(p)
		full := filepath.Join(proj, filepath.FromSlash(pat))
		if strings.ContainsAny(pat, "*?[") {
			matches, err := filepath.Glob(full)
			return err == nil && len(matches) > 0
		}
		info, err := os.Stat(full)
		if err != nil {
			return false
		}
		return !dir || info.IsDir()
	}
}

func Validate(slices []Slice, criteria []string, haveTask bool, exists func(string) bool) []string {
	var defects []string
	byID := map[string]*Slice{}
	for i := range slices {
		s := &slices[i]
		if _, dup := byID[s.ID]; dup {
			defects = append(defects, fmt.Sprintf("%s: duplicate slice id", s.ID))
			continue
		}
		byID[s.ID] = s
	}
	for _, s := range slices {
		for _, d := range s.Depends {
			switch {
			case d == s.ID:
				defects = append(defects, fmt.Sprintf("%s: depends on itself", s.ID))
			case byID[d] == nil:
				defects = append(defects, fmt.Sprintf("%s: depends on unknown slice %s", s.ID, d))
			}
		}
	}
	defects = append(defects, dependencyCycles(slices, byID)...)

	ancestors := map[string]map[string]bool{}
	for _, s := range slices {
		seen := map[string]bool{}
		var walk func(id string)
		walk = func(id string) {
			if t := byID[id]; t != nil {
				for _, d := range t.Depends {
					if !seen[d] {
						seen[d] = true
						walk(d)
					}
				}
			}
		}
		walk(s.ID)
		delete(seen, s.ID)
		ancestors[s.ID] = seen
	}

	for i, a := range slices {
		for _, b := range slices[i+1:] {
			if !a.Parallel || !b.Parallel || a.ID == b.ID || ancestors[a.ID][b.ID] || ancestors[b.ID][a.ID] {
				continue
			}
			if file, clash := anyOverlap(a.Files, b.Files); clash {
				defects = append(defects, fmt.Sprintf("%s and %s run in parallel and both write %s", a.ID, b.ID, file))
			}
		}
	}

	for _, s := range slices {
		for _, need := range s.Needs {
			if exists != nil && exists(need) {
				continue
			}
			produced := false
			for id := range ancestors[s.ID] {
				if _, ok := anyOverlap([]string{need}, byID[id].Files); ok {
					produced = true
					break
				}
			}
			if !produced {
				defects = append(defects, fmt.Sprintf("%s: needs %s, which does not exist and no slice it depends on writes", s.ID, need))
			}
		}
	}

	var finals []string
	for _, s := range slices {
		if !s.Final {
			continue
		}
		finals = append(finals, s.ID)
		var missing []string
		for _, o := range slices {
			if o.ID != s.ID && !ancestors[s.ID][o.ID] {
				missing = append(missing, o.ID)
			}
		}
		if len(missing) > 0 {
			defects = append(defects, fmt.Sprintf("%s: final slice does not depend on %s", s.ID, strings.Join(missing, ", ")))
		}
	}
	if len(finals) > 1 {
		defects = append(defects, fmt.Sprintf("more than one final slice: %s", strings.Join(finals, ", ")))
	}

	if haveTask {
		known := map[string]bool{}
		for _, c := range criteria {
			known[c] = true
		}
		covered := map[string]bool{}
		for _, s := range slices {
			for _, c := range s.Criteria {
				covered[c] = true
				if !known[c] {
					defects = append(defects, fmt.Sprintf("%s: names criterion %s, which the active task does not have", s.ID, c))
				}
			}
		}
		for _, c := range criteria {
			if !covered[c] {
				defects = append(defects, fmt.Sprintf("criterion %s is not covered by any slice", c))
			}
		}
	}
	return defects
}

func dependencyCycles(slices []Slice, byID map[string]*Slice) []string {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var stack []string
	var defects []string
	var visit func(id string)
	visit = func(id string) {
		state[id] = visiting
		stack = append(stack, id)
		for _, d := range byID[id].Depends {
			if d == id || byID[d] == nil {
				continue
			}
			switch state[d] {
			case visiting:
				at := 0
				for i, s := range stack {
					if s == d {
						at = i
					}
				}
				cycle := append(append([]string{}, stack[at:]...), d)
				defects = append(defects, "dependency cycle: "+strings.Join(cycle, " -> "))
			case 0:
				visit(d)
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = done
	}
	for _, s := range slices {
		if state[s.ID] == 0 {
			visit(s.ID)
		}
	}
	return defects
}
