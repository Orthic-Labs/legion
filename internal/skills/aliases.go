package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	AliasDuplicate = "duplicate"
	AliasAmbiguous = "ambiguous"
	AliasMissing   = "missing"
	AliasSelfLoop  = "self-loop"
	AliasMalformed = "malformed"
)

// aliasExpected is the actual alias mapping, mirroring ALIASES in contracts/tools/contract_tests.py.
var aliasExpected = map[string]string{
	"debugger": "debug",
	"dispatch": "build",
	"tasklist": "plan",
	"delivery": "commit",
	"gotchas":  "learn",
}

var aliasIDPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

const aliasLockPath = "adapters/plugin/library.lock.json"

type AliasMapping struct {
	Alias  string `json:"alias"`
	Target string `json:"target"`
	Path   string `json:"path"`
}

type AliasIssue struct {
	Alias  string `json:"alias"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (i AliasIssue) String() string {
	return fmt.Sprintf("%s: %s: %s", i.Alias, i.Code, i.Detail)
}

type aliasStub struct {
	name, desc, dmi, tier, target, body string
	targetCount, tierCount, nameCount   int
	metaCount, legionCount              int
	frontmatterOK                       bool
}

// ValidateAliases checks skills/<alias>/SKILL.md stubs against the library lock.
// A non-nil error means a file could not be read or parsed; issues are content failures.
// It reads source only and claims nothing about installed state.
func ValidateAliases(root string) ([]AliasMapping, []AliasIssue, error) {
	if root == "" {
		return nil, nil, errors.New("skills: root is empty")
	}
	ids, issues, err := aliasLockIDs(root)
	if err != nil {
		return nil, nil, err
	}
	var mappings []AliasMapping
	claimed := make(map[string][]string)
	names := make([]string, 0, len(aliasExpected))
	for name := range aliasExpected {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		rel := "skills/" + name + "/SKILL.md"
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			issues = append(issues, AliasIssue{name, AliasMissing, rel + " does not exist"})
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("skills: read %s: %w", rel, err)
		}
		stub := aliasParse(string(data))
		before := len(issues)
		issues = append(issues, aliasCheckStub(name, rel, stub)...)
		target := stub.target
		if target != "" && aliasIDPattern.MatchString(target) {
			claimed[target] = append(claimed[target], name)
			if target == name {
				issues = append(issues, AliasIssue{name, AliasSelfLoop, "alias_of names the alias itself"})
			} else if _, isAlias := aliasExpected[target]; isAlias {
				issues = append(issues, AliasIssue{name, AliasAmbiguous, "target " + target + " is itself an alias"})
			}
			if ids[target] == 0 {
				issues = append(issues, AliasIssue{name, AliasMissing, "target " + target + " has no entry in " + aliasLockPath})
			}
		}
		if ids[name] > 0 {
			issues = append(issues, AliasIssue{name, AliasAmbiguous, "alias name also has a lock entry"})
		}
		if target != "" && ids[target] > 1 {
			issues = append(issues, AliasIssue{name, AliasDuplicate, fmt.Sprintf("target %s has %d lock entries", target, ids[target])})
		}
		if len(issues) == before {
			mappings = append(mappings, AliasMapping{Alias: name, Target: target, Path: rel})
		}
	}
	for target, owners := range claimed {
		if len(owners) > 1 {
			sort.Strings(owners)
			issues = append(issues, AliasIssue{owners[0], AliasAmbiguous, "target " + target + " claimed by " + strings.Join(owners, ", ")})
		}
	}
	issues = append(issues, aliasUnexpected(root)...)
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].Alias != issues[j].Alias {
			return issues[i].Alias < issues[j].Alias
		}
		return issues[i].Code < issues[j].Code
	})
	return mappings, issues, nil
}

func aliasLockIDs(root string) (map[string]int, []AliasIssue, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(aliasLockPath)))
	if err != nil {
		return nil, nil, fmt.Errorf("skills: read %s: %w", aliasLockPath, err)
	}
	var lock struct {
		Entries []struct {
			ID *string `json:"id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, nil, fmt.Errorf("skills: %s: invalid JSON: %w", aliasLockPath, err)
	}
	ids := make(map[string]int)
	var issues []AliasIssue
	for i, e := range lock.Entries {
		if e.ID == nil || strings.TrimSpace(*e.ID) == "" {
			issues = append(issues, AliasIssue{"lock", AliasMalformed, fmt.Sprintf("entries[%d] has no id", i)})
			continue
		}
		ids[*e.ID]++
	}
	for id, n := range ids {
		if n > 1 {
			issues = append(issues, AliasIssue{id, AliasDuplicate, fmt.Sprintf("lock id appears %d times", n)})
		}
	}
	return ids, issues, nil
}

func aliasParse(text string) aliasStub {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var s aliasStub
	if !strings.HasPrefix(text, "---\n") {
		return s
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return s
	}
	s.frontmatterOK = true
	s.body = rest[end+5:]
	inMeta, inLegion := false, false
	for _, line := range strings.Split(rest[:end], "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch indent := len(line) - len(strings.TrimLeft(line, " ")); indent {
		case 0:
			inLegion = false
			inMeta = key == "metadata" && val == ""
			if inMeta {
				s.metaCount++
			}
			switch key {
			case "name":
				s.name, s.nameCount = val, s.nameCount+1
			case "description":
				s.desc = val
			case "disable-model-invocation":
				s.dmi = val
			}
		case 2:
			inLegion = inMeta && key == "legion" && val == ""
			if inLegion {
				s.legionCount++
			}
		case 4:
			if !inLegion {
				continue
			}
			switch key {
			case "tier":
				s.tier, s.tierCount = val, s.tierCount+1
			case "alias_of":
				s.target, s.targetCount = val, s.targetCount+1
			}
		}
	}
	return s
}

func aliasCheckStub(name, rel string, s aliasStub) []AliasIssue {
	var out []AliasIssue
	add := func(code, detail string) { out = append(out, AliasIssue{name, code, rel + ": " + detail}) }
	if !s.frontmatterOK {
		add(AliasMalformed, "missing or unterminated frontmatter")
		return out
	}
	if s.nameCount > 1 || s.tierCount > 1 || s.targetCount > 1 || s.metaCount > 1 || s.legionCount > 1 {
		add(AliasDuplicate, "repeated name, metadata, legion, tier or alias_of key")
	}
	if s.legionCount == 0 {
		add(AliasMalformed, "missing metadata.legion block")
	}
	if s.name != name {
		add(AliasMalformed, fmt.Sprintf("name %q does not match directory", s.name))
	}
	if s.tier != "alias" {
		add(AliasMalformed, fmt.Sprintf("tier %q is not alias", s.tier))
	}
	if s.dmi != "true" {
		add(AliasMalformed, "alias without disable-model-invocation: true")
	}
	switch {
	case s.targetCount == 0 || s.target == "":
		add(AliasMissing, "alias_of is absent or empty")
	case !aliasIDPattern.MatchString(s.target):
		add(AliasMalformed, fmt.Sprintf("alias_of %q is not a skill id", s.target))
	default:
		if want := aliasExpected[name]; s.target != want {
			add(AliasAmbiguous, fmt.Sprintf("alias_of %q, want %q", s.target, want))
		}
		line := "Alias of `legion:" + s.target + "`. Load that skill."
		if strings.TrimSpace(s.body) != line {
			add(AliasMalformed, "body is not the one line "+line)
		}
		if s.desc != "Alias of legion:"+s.target+"." {
			add(AliasMalformed, "description does not name the target")
		}
	}
	return out
}

func aliasUnexpected(root string) []AliasIssue {
	dirs, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return nil
	}
	var out []AliasIssue
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		if _, known := aliasExpected[d.Name()]; known {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, "skills", d.Name(), "SKILL.md"))
		if err != nil {
			continue
		}
		if s := aliasParse(string(data)); s.tier == "alias" {
			out = append(out, AliasIssue{d.Name(), AliasAmbiguous, "alias stub is not in the alias set"})
		}
	}
	return out
}
