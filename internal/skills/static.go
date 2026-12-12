package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	StatusPassed     = "passed"
	StatusFailed     = "failed"
	StatusUnverified = "unverified"
)

const (
	modeStatic        = "static"
	assertRequired    = "required_text"
	assertForbidden   = "forbidden_text"
	frontmatterFence  = "---\n"
	frontmatterMiddle = "\n---\n"
	frontmatterEnd    = "\n---"
)

type Check struct {
	Skill   string   `json:"skill"`
	CaseID  string   `json:"caseId"`
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
}

type staticEntry struct {
	ID         *string         `json:"id"`
	Mode       *string         `json:"mode"`
	Assertions json.RawMessage `json:"assertions"`
}

type staticAssertion struct {
	Type  *string         `json:"type"`
	Value json.RawMessage `json:"value"`
}

func StaticChecks(root string) ([]Check, error) {
	if root == "" {
		return nil, errors.New("skills: root is empty")
	}
	dirs, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return nil, fmt.Errorf("skills: read skills directory: %w", err)
	}
	var checks []Check
	found := 0
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		rel := filepath.ToSlash(filepath.Join("skills", dir.Name(), "evals", "evals.json"))
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("skills: read %s: %w", rel, err)
		}
		found++
		skillChecks, err := staticChecksFor(root, dir.Name(), rel, data)
		if err != nil {
			return nil, err
		}
		checks = append(checks, skillChecks...)
	}
	if found == 0 {
		return nil, errors.New("skills: no skills/*/evals/evals.json files")
	}
	sort.Slice(checks, func(i, j int) bool {
		if checks[i].Skill != checks[j].Skill {
			return checks[i].Skill < checks[j].Skill
		}
		return checks[i].CaseID < checks[j].CaseID
	})
	return checks, nil
}

func staticChecksFor(root, skill, rel string, data []byte) ([]Check, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", rel, err)
	}
	if top == nil {
		return nil, fmt.Errorf("%s: fixture must be a JSON object", rel)
	}
	if raw, ok := top["skill"]; ok {
		var name string
		if err := decodeNonNull(raw, &name); err != nil {
			return nil, fmt.Errorf("%s: skill: %w", rel, err)
		}
		if name != skill {
			return nil, fmt.Errorf("%s: skill does not match its directory", rel)
		}
	}
	docRel := filepath.ToSlash(filepath.Join("skills", skill, "SKILL.md"))
	doc, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(docRel)))
	if err != nil {
		return nil, fmt.Errorf("%s: read referenced %s: %w", rel, docRel, err)
	}
	body, err := entryBody(string(doc))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", docRel, err)
	}

	names := make([]string, 0, len(top))
	for name := range top {
		names = append(names, name)
	}
	sort.Strings(names)

	seen := make(map[string]bool)
	var checks []Check
	for _, name := range names {
		raw := bytes.TrimSpace(top[name])
		if len(raw) == 0 || raw[0] != '[' {
			continue
		}
		list, err := decodeEntries(name, raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", rel, name, err)
		}
		for i, e := range list {
			if e.Mode == nil || *e.Mode != modeStatic {
				continue
			}
			where := fmt.Sprintf("%s[%d]", name, i)
			if !nonEmpty(e.ID) {
				return nil, fmt.Errorf("%s: %s: missing id", rel, where)
			}
			if seen[*e.ID] {
				return nil, fmt.Errorf("%s: %s: duplicate id", rel, where)
			}
			seen[*e.ID] = true
			check, err := evaluate(skill, *e.ID, body, e.Assertions)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", rel, where, err)
			}
			checks = append(checks, check)
		}
	}
	return checks, nil
}

func isCaseCategory(name string) bool {
	if name == modelFreeCategory || name == humanQualityCategory {
		return true
	}
	for _, category := range triggerCategories {
		if name == category {
			return true
		}
	}
	return false
}

func decodeEntries(name string, raw json.RawMessage) ([]staticEntry, error) {
	if isCaseCategory(name) {
		var list []staticEntry
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		return list, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	list := make([]staticEntry, len(items))
	for i, item := range items {
		trimmed := bytes.TrimSpace(item)
		if len(trimmed) == 0 || trimmed[0] != '{' {
			continue
		}
		if err := json.Unmarshal(trimmed, &list[i]); err != nil {
			return nil, fmt.Errorf("[%d]: %w", i, err)
		}
	}
	return list, nil
}

func evaluate(skill, id, body string, raw json.RawMessage) (Check, error) {
	check := Check{Skill: skill, CaseID: id, Reasons: []string{}}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		check.Status = StatusUnverified
		check.Reasons = append(check.Reasons, "no assertions")
		return check, nil
	}
	var assertions []staticAssertion
	if err := decodeNonNull(trimmed, &assertions); err != nil {
		return Check{}, fmt.Errorf("assertions: %w", err)
	}
	if len(assertions) == 0 {
		check.Status = StatusUnverified
		check.Reasons = append(check.Reasons, "no assertions")
		return check, nil
	}
	failed := false
	unverified := false
	for i, a := range assertions {
		if a.Type == nil || strings.TrimSpace(*a.Type) == "" {
			return Check{}, fmt.Errorf("assertions[%d]: missing type", i)
		}
		switch *a.Type {
		case assertRequired, assertForbidden:
			value, err := textValue(a.Value)
			if err != nil {
				return Check{}, fmt.Errorf("assertions[%d]: %s: %w", i, *a.Type, err)
			}
			present := strings.Contains(body, value)
			if *a.Type == assertRequired && !present {
				failed = true
				check.Reasons = append(check.Reasons, fmt.Sprintf("required_text not found: %q", value))
			}
			if *a.Type == assertForbidden && present {
				failed = true
				check.Reasons = append(check.Reasons, fmt.Sprintf("forbidden_text found: %q", value))
			}
		default:
			unverified = true
			check.Reasons = append(check.Reasons, fmt.Sprintf("unsupported assertion type %q", *a.Type))
		}
	}
	switch {
	case failed:
		check.Status = StatusFailed
	case unverified:
		check.Status = StatusUnverified
	default:
		check.Status = StatusPassed
	}
	return check, nil
}

func textValue(raw json.RawMessage) (string, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return "", errors.New("missing value")
	}
	var value string
	if err := decodeNonNull(raw, &value); err != nil {
		return "", fmt.Errorf("value must be a non-empty string: %w", err)
	}
	if strings.TrimSpace(value) == "" {
		return "", errors.New("value must be a non-empty string")
	}
	return value, nil
}

func entryBody(doc string) (string, error) {
	text := strings.ReplaceAll(doc, "\r\n", "\n")
	if !strings.HasPrefix(text, frontmatterFence) {
		return "", errors.New("missing frontmatter")
	}
	rest := text[len(frontmatterFence):]
	var body string
	switch {
	case strings.HasPrefix(rest, frontmatterFence):
		body = rest[len(frontmatterFence):]
	case strings.Contains(rest, frontmatterMiddle):
		body = rest[strings.Index(rest, frontmatterMiddle)+len(frontmatterMiddle):]
	case strings.HasSuffix(rest, frontmatterEnd):
		body = ""
	default:
		return "", errors.New("unterminated frontmatter")
	}
	if strings.TrimSpace(body) == "" {
		return "", errors.New("empty entry body")
	}
	return body, nil
}
