package gatetools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// BudgetLimits are the C12 byte and character budgets.
var BudgetLimits = map[string]int{
	"session_rules":     1200,
	"orders":            4096,
	"router_line":       300,
	"blueprint_line":    400,
	"role_card_body":    1536,
	"generated_agent":   2048,
	"skill_body":        6144,
	"soul":              1024,
	"skill_listing":     9000,
	"skill_description": 250,
}

const budgetPluginName = "legion"

var budgetCommands = map[string]bool{
	"alchemist": true, "oracle": true, "council": true, "watchdog": true, "wake": true,
	"debugger": true, "dispatch": true, "tasklist": true, "delivery": true, "gotchas": true,
}

var budgetLibraryDomains = map[string]bool{
	"core": true, "engineering": true, "design": true, "writing": true,
	"research": true, "marketing": true, "operations": true,
}

// SplitFrontmatter separates a leading `---` block from the body.
func SplitFrontmatter(text string) (string, string) {
	if !strings.HasPrefix(text, "---") {
		return "", text
	}
	end := strings.Index(text[3:], "\n---")
	if end < 0 {
		return "", text
	}
	end += 3
	return text[3:end], strings.TrimLeft(text[end+4:], "\n")
}

func walkNamed(repo, root, name string) []string {
	var out []string
	for _, p := range walkFiles(filepath.Join(repo, root), "node_modules", ".git", "target") {
		if filepath.Base(p) == name {
			out = append(out, p)
		}
	}
	return out
}

// BudgetCheckSkills reports skill bodies over the C12 limit.
func BudgetCheckSkills(repo string, errs *[]string) {
	for _, root := range []string{"library", "skills"} {
		for _, p := range walkNamed(repo, root, "SKILL.md") {
			rel := RelSlash(repo, p)
			parts := strings.Split(rel, "/")
			if root == "library" && !(len(parts) == 4 && budgetLibraryDomains[parts[1]]) {
				continue
			}
			if root == "skills" && !(len(parts) == 3 && budgetCommands[parts[1]]) {
				continue
			}
			text, err := ReadText(p)
			if err != nil {
				continue
			}
			_, body := SplitFrontmatter(text)
			if n := len(body); n > BudgetLimits["skill_body"] {
				*errs = append(*errs, fmt.Sprintf("%s: body %d bytes, limit %d", rel, n, BudgetLimits["skill_body"]))
			}
		}
	}
}

// budgetFrontmatterValue is the value of a top-level `key:` line, without matching quotes.
func budgetFrontmatterValue(front, key string) string {
	m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `:[ \t]*(.*)$`).FindStringSubmatch(front)
	if m == nil {
		return ""
	}
	v := strings.TrimSpace(m[1])
	if len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '"' || v[0] == '\'') {
		v = v[1 : len(v)-1]
	}
	return v
}

// BudgetPluginSkillFiles lists the SKILL.md files the plugin ships: the commands, then the library.
func BudgetPluginSkillFiles(repo string) []string {
	var out []string
	for _, e := range sortedDir(filepath.Join(repo, "skills")) {
		p := filepath.Join(repo, "skills", e.Name(), "SKILL.md")
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			out = append(out, p)
		}
	}
	library := filepath.Join(repo, "skill-library", "library")
	for _, d := range sortedDir(library) {
		if strings.HasPrefix(d.Name(), "_") || !isDir(filepath.Join(library, d.Name())) {
			continue
		}
		for _, e := range sortedDir(filepath.Join(library, d.Name())) {
			p := filepath.Join(library, d.Name(), e.Name(), "SKILL.md")
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				out = append(out, p)
			}
		}
	}
	return out
}

// BudgetListingEntry is one model-invocable skill and the characters of its description and when_to_use.
type BudgetListingEntry struct {
	Rel  string
	Text int
}

// BudgetSkillListing totals the characters the host lists for the skills the model may load.
func BudgetSkillListing(repo string, paths []string) (int, []BudgetListingEntry) {
	total := 0
	var entries []BudgetListingEntry
	for _, p := range paths {
		text, err := ReadText(p)
		if err != nil {
			continue
		}
		front, _ := SplitFrontmatter(text)
		if strings.ToLower(budgetFrontmatterValue(front, "disable-model-invocation")) == "true" {
			continue
		}
		name := budgetFrontmatterValue(front, "name")
		n := utf8.RuneCountInString(budgetFrontmatterValue(front, "description")) + utf8.RuneCountInString(budgetFrontmatterValue(front, "when_to_use"))
		total += utf8.RuneCountInString(budgetPluginName+":"+name) + n
		entries = append(entries, BudgetListingEntry{RelSlash(repo, p), n})
	}
	return total, entries
}

// BudgetCheckSkillListing reports descriptions and a total listing over the C12 limits.
func BudgetCheckSkillListing(repo string, errs *[]string) {
	total, entries := BudgetSkillListing(repo, BudgetPluginSkillFiles(repo))
	for _, e := range entries {
		if e.Text > BudgetLimits["skill_description"] {
			*errs = append(*errs, fmt.Sprintf("%s: description %d characters, limit %d", e.Rel, e.Text, BudgetLimits["skill_description"]))
		}
	}
	if total > BudgetLimits["skill_listing"] {
		*errs = append(*errs, fmt.Sprintf("skill listing: %d characters for %d skills the model may load, limit %d", total, len(entries), BudgetLimits["skill_listing"]))
	}
}

func sortedDir(dir string) []os.DirEntry {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	sort.Slice(ents, func(i, j int) bool { return ents[i].Name() < ents[j].Name() })
	return ents
}

// BudgetCheckRoster reports SOUL files and role cards over the C12 limits.
func BudgetCheckRoster(repo string, errs *[]string) {
	root := filepath.Join(repo, "roster")
	if isDir(root) {
		for _, e := range sortedDir(root) {
			p := filepath.Join(root, e.Name(), "SOUL.md")
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				if n := int(st.Size()); n > BudgetLimits["soul"] {
					*errs = append(*errs, fmt.Sprintf("roster/%s/SOUL.md: %d bytes, limit %d", e.Name(), n, BudgetLimits["soul"]))
				}
			}
		}
	}
	cards := filepath.Join(repo, "adapters", "cards")
	if isDir(cards) {
		for _, e := range sortedDir(cards) {
			if !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			text, err := ReadText(filepath.Join(cards, e.Name()))
			if err != nil {
				continue
			}
			_, body := SplitFrontmatter(text)
			if n := len(body); n > BudgetLimits["role_card_body"] {
				*errs = append(*errs, fmt.Sprintf("adapters/cards/%s: body %d bytes, limit %d", e.Name(), n, BudgetLimits["role_card_body"]))
			}
		}
	}
}

// BudgetCheckGeneratedAgents reports generated agent files over the C12 limit.
func BudgetCheckGeneratedAgents(repo string, errs *[]string) {
	for _, pair := range [][2]string{{"adapters/claude/agents", ".md"}, {"adapters/codex/agents", ".toml"}} {
		root := filepath.Join(repo, filepath.FromSlash(pair[0]))
		if !isDir(root) {
			continue
		}
		for _, e := range sortedDir(root) {
			if strings.HasSuffix(e.Name(), pair[1]) {
				if st, err := os.Stat(filepath.Join(root, e.Name())); err == nil {
					if n := int(st.Size()); n > BudgetLimits["generated_agent"] {
						*errs = append(*errs, fmt.Sprintf("%s/%s: %d bytes, limit %d", pair[0], e.Name(), n, BudgetLimits["generated_agent"]))
					}
				}
			}
		}
	}
}

func budgetCheckFile(errs *[]string, label, path string, limit int, chars bool) error {
	text, err := ReadText(path)
	if err != nil {
		return err
	}
	n := len(text)
	if chars {
		n = len([]rune(text))
	}
	if n > limit {
		*errs = append(*errs, fmt.Sprintf("%s: %d, limit %d", label, n, limit))
	}
	return nil
}

// commentLine is the C12 comment-line pattern: ^\s*(#(?!!)|//|--\s|/\*|\*).
func commentLine(line string) bool {
	s := trimLeftSpace(line)
	switch {
	case strings.HasPrefix(s, "#"):
		return !strings.HasPrefix(s, "#!")
	case strings.HasPrefix(s, "//"), strings.HasPrefix(s, "/*"), strings.HasPrefix(s, "*"):
		return true
	case strings.HasPrefix(s, "--"):
		rest := []rune(s[2:])
		return len(rest) > 0 && unicode.IsSpace(rest[0])
	}
	return false
}

// BudgetCheckNewFileComments refuses a comment line in each new file.
func BudgetCheckNewFileComments(repo string, errs *[]string, files []string) {
	for _, rel := range files {
		codeExt := false
		for _, ext := range []string{".py", ".mjs", ".js", ".sh", ".rs", ".json"} {
			if strings.HasSuffix(rel, ext) {
				codeExt = true
			}
		}
		if !codeExt && strings.Contains(rel, "/") && !strings.HasPrefix(rel, "bin/") {
			continue
		}
		p := filepath.Join(repo, filepath.FromSlash(rel))
		if !isFile(p) || strings.HasSuffix(rel, ".json") {
			continue
		}
		text, err := ReadText(p)
		if err != nil {
			continue
		}
		for i, line := range strings.SplitAfter(text, "\n") {
			if commentLine(line) {
				*errs = append(*errs, fmt.Sprintf("%s:%d: comment line in a new file", rel, i+1))
				break
			}
		}
	}
}

// CheckBudgets is `legion-dev check-budgets`, the port of contracts/tools/check_budgets.py.
func CheckBudgets(repo string, args []string, out, errOut io.Writer) int {
	var sessionRules, orders, routerLine, blueprintLine string
	var newFiles []string
	skipSkills := false
	for i := 0; i < len(args); i++ {
		flag := args[i]
		value := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		ok := true
		switch flag {
		case "--session-rules":
			sessionRules, ok = value()
		case "--orders":
			orders, ok = value()
		case "--router-line":
			routerLine, ok = value()
		case "--blueprint-line":
			blueprintLine, ok = value()
		case "--skip-skills":
			skipSkills = true
		case "--new-files":
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				newFiles = append(newFiles, args[i])
			}
		default:
			fmt.Fprintf(errOut, "check-budgets: unrecognized arguments: %s\n", flag)
			return 2
		}
		if !ok {
			fmt.Fprintf(errOut, "check-budgets: %s expects an argument\n", flag)
			return 2
		}
	}
	var errs []string
	if !skipSkills {
		BudgetCheckSkills(repo, &errs)
		BudgetCheckSkillListing(repo, &errs)
	}
	BudgetCheckRoster(repo, &errs)
	BudgetCheckGeneratedAgents(repo, &errs)
	for _, f := range []struct {
		label, path string
		limit       int
		chars       bool
	}{
		{"session rules", sessionRules, BudgetLimits["session_rules"], false},
		{"orders", orders, BudgetLimits["orders"], false},
		{"router line", routerLine, BudgetLimits["router_line"], true},
		{"blueprint line", blueprintLine, BudgetLimits["blueprint_line"], true},
	} {
		if f.path == "" {
			continue
		}
		if err := budgetCheckFile(&errs, f.label, f.path, f.limit, f.chars); err != nil {
			fmt.Fprintf(errOut, "check-budgets: %v\n", err)
			return 1
		}
	}
	if len(newFiles) > 0 {
		BudgetCheckNewFileComments(repo, &errs, newFiles)
	}
	if len(errs) > 0 {
		shown := errs
		if len(shown) > 60 {
			shown = shown[:60]
		}
		fmt.Fprintf(errOut, "%s\n%d budget error(s)\n", strings.Join(shown, "\n"), len(errs))
		return 1
	}
	fmt.Fprintln(out, "budgets ok")
	return 0
}
