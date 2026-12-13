package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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

const (
	aliasLockPath   = "adapters/plugin/library.lock.json"
	aliasLockSchema = 2
)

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
	name, desc, tier, domain, target, body string
	dmi, legion, targetBad                 bool
	frontmatterOK                          bool
	unknownTop, unknownLegion, libraryKeys []string
	err                                    *aliasParseError
}

type aliasParseError struct {
	dup bool
	msg string
}

func (e *aliasParseError) Error() string { return e.msg }

type aliasInt string

var aliasLinePattern = regexp.MustCompile(`^([A-Za-z0-9_-]+):(?:\s+(.*))?$`)

var aliasIntPattern = regexp.MustCompile(`^-?[0-9]+$`)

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
		data, err := readAliasFile(root, rel)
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
	data, err := readAliasFile(root, aliasLockPath)
	if err != nil {
		return nil, nil, fmt.Errorf("skills: read %s: %w", aliasLockPath, err)
	}
	var lock struct {
		Schema  json.RawMessage `json:"schema"`
		Skills  json.RawMessage `json:"skills"`
		Entries json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, nil, fmt.Errorf("skills: %s: invalid JSON: %w", aliasLockPath, err)
	}
	ids := make(map[string]int)
	var issues []AliasIssue
	bad := func(format string, args ...any) {
		issues = append(issues, AliasIssue{"lock", AliasMalformed, fmt.Sprintf(format, args...)})
	}
	if n, err := strconv.Atoi(string(lock.Schema)); err != nil || n != aliasLockSchema {
		bad("schema is %s, want %d", aliasRawText(lock.Schema), aliasLockSchema)
	}
	var raws []json.RawMessage
	if !bytes.HasPrefix(bytes.TrimSpace(lock.Entries), []byte("[")) || json.Unmarshal(lock.Entries, &raws) != nil {
		bad("entries is %s, want a list", aliasRawText(lock.Entries))
		raws = nil
	} else if n, err := strconv.Atoi(string(lock.Skills)); err != nil || n != len(raws) {
		bad("skills is %s, want the entry count %d", aliasRawText(lock.Skills), len(raws))
	}
	for i, raw := range raws {
		var e struct {
			ID   *string `json:"id"`
			Path *string `json:"path"`
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			bad("entries[%d] is not an object with string id and path", i)
			continue
		}
		if e.Path == nil || strings.TrimSpace(*e.Path) == "" {
			bad("entries[%d] has no path", i)
		}
		if e.ID == nil || strings.TrimSpace(*e.ID) == "" {
			bad("entries[%d] has no id", i)
			continue
		}
		if !libraryIDRE.MatchString(*e.ID) {
			bad("entries[%d] id %q is not a skill id", i, *e.ID)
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

func aliasRawText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "absent"
	}
	if len(raw) > 40 {
		return string(raw[:40]) + "..."
	}
	return string(raw)
}

func aliasParse(text string) aliasStub {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var s aliasStub
	if !strings.HasPrefix(text, "---") {
		return s
	}
	end := strings.Index(text[3:], "\n---")
	if end < 0 {
		return s
	}
	end += 3
	s.frontmatterOK = true
	s.body = strings.TrimLeft(text[end+4:], "\n")
	tree, err := aliasYAML(text[3:end])
	if err != nil {
		s.err = err
		return s
	}
	s.name, _ = tree["name"].(string)
	s.desc, _ = tree["description"].(string)
	s.dmi, _ = tree["disable-model-invocation"].(bool)
	meta, _ := tree["metadata"].(map[string]any)
	legion, ok := meta["legion"].(map[string]any)
	s.legion = ok
	for key := range tree {
		switch key {
		case "name", "description", "disable-model-invocation", "paths", "allowed-tools", "argument-hint", "context", "agent", "metadata":
		default:
			s.unknownTop = append(s.unknownTop, key)
		}
	}
	for key := range legion {
		switch key {
		case "domain", "tier", "triggers", "roles", "alias_of":
		case "version", "effects", "host_requirements", "phone_capable":
			s.libraryKeys = append(s.libraryKeys, key)
		default:
			s.unknownLegion = append(s.unknownLegion, key)
		}
	}
	s.domain, _ = legion["domain"].(string)
	s.tier, _ = legion["tier"].(string)
	switch v := legion["alias_of"].(type) {
	case nil:
	case string:
		s.target = v
	case map[string]any:
		s.targetBad = len(v) > 0
	default:
		s.targetBad = true
	}
	return s
}

// aliasYAML mirrors parse_yaml in contracts/tools/contract_tests.py and skill-library/tools/manifest.py.
func aliasYAML(text string) (map[string]any, *aliasParseError) {
	type frame struct {
		indent int
		node   map[string]any
	}
	root := map[string]any{}
	stack := []frame{{-1, root}}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.Contains(raw, "\t") {
			return nil, &aliasParseError{msg: "tab in frontmatter"}
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		m := aliasLinePattern.FindStringSubmatch(line)
		if m == nil {
			return nil, &aliasParseError{msg: "bad frontmatter line: " + line}
		}
		for stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1].node
		key, rest := m[1], strings.TrimSpace(m[2])
		if _, seen := parent[key]; seen {
			return nil, &aliasParseError{dup: true, msg: "duplicate key " + key}
		}
		if rest == "" {
			child := map[string]any{}
			parent[key] = child
			stack = append(stack, frame{indent, child})
			continue
		}
		v, err := aliasScalar(rest)
		if err != nil {
			return nil, &aliasParseError{msg: err.Error()}
		}
		parent[key] = v
	}
	return root, nil
}

func aliasScalar(v string) (any, error) {
	v = strings.TrimSpace(v)
	switch {
	case v == "" || v == "null" || v == "~":
		return nil, nil
	case v == "true":
		return true, nil
	case v == "false":
		return false, nil
	case aliasIntPattern.MatchString(v):
		return aliasInt(v), nil
	}
	switch v[0] {
	case '"':
		var s string
		if err := json.Unmarshal([]byte(v), &s); err != nil {
			return nil, fmt.Errorf("bad quoted scalar %s: %w", v, err)
		}
		return s, nil
	case '\'':
		if len(v) < 2 || !strings.HasSuffix(v, "'") {
			return nil, errors.New("unterminated quote: " + v)
		}
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'"), nil
	case '[':
		if !strings.HasSuffix(v, "]") {
			return nil, errors.New("unterminated list: " + v)
		}
		items := []any{}
		for _, part := range aliasSplitFlow(v[1 : len(v)-1]) {
			item, err := aliasScalar(part)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	}
	if strings.Contains(v, ": ") || strings.Contains(v, " #") || strings.HasSuffix(v, ":") {
		return nil, errors.New("unquoted scalar needs quotes: " + v)
	}
	return v, nil
}

func aliasSplitFlow(text string) []string {
	var items []string
	var cur strings.Builder
	depth, quote := 0, rune(0)
	for _, ch := range text {
		switch {
		case quote != 0:
			cur.WriteRune(ch)
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
			cur.WriteRune(ch)
		case ch == '[':
			depth++
			cur.WriteRune(ch)
		case ch == ']':
			depth--
			cur.WriteRune(ch)
		case ch == ',' && depth == 0:
			items = append(items, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteRune(ch)
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		items = append(items, strings.TrimSpace(cur.String()))
	}
	return items
}

func aliasCheckStub(name, rel string, s aliasStub) []AliasIssue {
	var out []AliasIssue
	add := func(code, detail string) { out = append(out, AliasIssue{name, code, rel + ": " + detail}) }
	if !s.frontmatterOK {
		add(AliasMalformed, "missing or unterminated frontmatter")
		return out
	}
	if s.err != nil {
		code := AliasMalformed
		if s.err.dup {
			code = AliasDuplicate
		}
		add(code, "frontmatter does not parse: "+s.err.msg)
		return out
	}
	if len(s.unknownTop) != 0 {
		add(AliasMalformed, "unknown top-level key "+s.unknownTop[0])
	}
	if len(s.unknownLegion) != 0 {
		add(AliasMalformed, "unknown metadata.legion key "+s.unknownLegion[0])
	}
	if len(s.libraryKeys) != 0 {
		add(AliasMalformed, "alias carries metadata.legion."+s.libraryKeys[0])
	}
	if !s.legion {
		add(AliasMalformed, "missing metadata.legion block")
	}
	if s.name != name {
		add(AliasMalformed, fmt.Sprintf("name %q does not match directory", s.name))
	}
	if s.domain != "core" {
		add(AliasMalformed, "alias requires metadata.legion.domain core")
	}
	if s.tier != "alias" {
		add(AliasMalformed, fmt.Sprintf("tier %q is not alias", s.tier))
	}
	if !s.dmi {
		add(AliasMalformed, "alias without disable-model-invocation: true")
	}
	switch {
	case s.targetBad:
		add(AliasMalformed, "alias_of is not a string")
	case s.target == "":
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
	if err := libraryDirError(filepath.Join(root, "skills")); err != nil {
		return []AliasIssue{{"skills", AliasMalformed, err.Error()}}
	}
	dirs, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return []AliasIssue{{"skills", AliasMalformed, err.Error()}}
	}
	var out []AliasIssue
	for _, d := range dirs {
		if d.Type()&fs.ModeSymlink != 0 {
			out = append(out, AliasIssue{d.Name(), AliasMalformed, "symbolic link in skills directory"})
			continue
		}
		if !d.IsDir() {
			continue
		}
		if _, known := aliasExpected[d.Name()]; known {
			continue
		}
		data, err := readAliasFile(root, "skills/"+d.Name()+"/SKILL.md")
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				out = append(out, AliasIssue{d.Name(), AliasMalformed, err.Error()})
			}
			continue
		}
		if s := aliasParse(string(data)); s.tier == "alias" {
			out = append(out, AliasIssue{d.Name(), AliasAmbiguous, "alias stub is not in the alias set"})
		}
	}
	return out
}
