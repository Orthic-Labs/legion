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
	KindTrigger       = "trigger"
	KindSpecification = "specification"
)

const modelFreeCategory = "model_free"

const humanQualityCategory = "human_quality"

var triggerCategories = []string{
	"should_trigger",
	"should_not_trigger",
	"output_quality",
	"safety",
	"pressure",
	"compatibility",
}

type Summary struct {
	Skill      string     `json:"skill"`
	Path       string     `json:"path"`
	Kind       string     `json:"kind"`
	Categories []Category `json:"categories"`
}

type Category struct {
	Name     string         `json:"name"`
	Entries  int            `json:"entries"`
	Statuses map[string]int `json:"statuses"`
}

type entry struct {
	ID               *string `json:"id"`
	Prompt           *string `json:"prompt"`
	ExpectedBehavior *string `json:"expected_behavior"`
	Expected         *string `json:"expected"`
	Proof            *string `json:"proof"`
}

func Inventory(root string) ([]Summary, error) {
	if root == "" {
		return nil, errors.New("skills: root is empty")
	}
	dirs, err := os.ReadDir(filepath.Join(root, "skills"))
	if err != nil {
		return nil, fmt.Errorf("skills: read skills directory: %w", err)
	}
	var summaries []Summary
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
		summary, err := parseSummary(dir.Name(), rel, data)
		if err != nil {
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	if len(summaries) == 0 {
		return nil, errors.New("skills: no skills/*/evals/evals.json files")
	}
	sort.Slice(summaries, func(i, j int) bool { return summaries[i].Skill < summaries[j].Skill })
	return summaries, nil
}

func parseSummary(skill, rel string, data []byte) (Summary, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return Summary{}, fmt.Errorf("%s: invalid JSON: %w", rel, err)
	}
	if top == nil {
		return Summary{}, fmt.Errorf("%s: fixture must be a JSON object", rel)
	}
	kind := KindSpecification
	for _, name := range triggerCategories {
		if _, ok := top[name]; ok {
			kind = KindTrigger
		}
	}
	if raw, ok := top["skill"]; ok {
		var name string
		if err := decodeNonNull(raw, &name); err != nil {
			return Summary{}, fmt.Errorf("%s: skill: %w", rel, err)
		}
		if name != skill {
			return Summary{}, fmt.Errorf("%s: skill does not match its directory", rel)
		}
	} else if kind == KindTrigger {
		return Summary{}, fmt.Errorf("%s: missing skill", rel)
	}
	if kind == KindTrigger {
		raw, ok := top["schema_version"]
		if !ok {
			return Summary{}, fmt.Errorf("%s: missing schema_version", rel)
		}
		var version int
		if err := decodeNonNull(raw, &version); err != nil {
			return Summary{}, fmt.Errorf("%s: schema_version must be an integer: %w", rel, err)
		}
		if version != 1 {
			return Summary{}, fmt.Errorf("%s: unsupported schema version %d", rel, version)
		}
	}

	names := []string{modelFreeCategory}
	if kind == KindTrigger {
		names = append(names, triggerCategories...)
		names = append(names, humanQualityCategory)
	}
	seen := make(map[string]bool)
	var categories []Category
	for _, name := range names {
		list, present, err := entriesOf(top, name)
		if err != nil {
			return Summary{}, fmt.Errorf("%s: %w", rel, err)
		}
		if !present {
			if name == modelFreeCategory && kind == KindTrigger || name == humanQualityCategory {
				continue
			}
			return Summary{}, fmt.Errorf("%s: %s must be an array", rel, name)
		}
		trigger := kind == KindTrigger && name != modelFreeCategory
		category, err := summarize(name, list, trigger, seen)
		if err != nil {
			return Summary{}, fmt.Errorf("%s: %w", rel, err)
		}
		categories = append(categories, category)
	}
	if kind == KindTrigger && triggerCases(categories) == 0 {
		return Summary{}, fmt.Errorf("%s: no trigger coverage (should_trigger and should_not_trigger are both empty)", rel)
	}
	sort.Slice(categories, func(i, j int) bool { return categories[i].Name < categories[j].Name })
	return Summary{Skill: skill, Path: rel, Kind: kind, Categories: categories}, nil
}

func triggerCases(categories []Category) int {
	total := 0
	for _, c := range categories {
		if c.Name == "should_trigger" || c.Name == "should_not_trigger" {
			total += c.Entries
		}
	}
	return total
}

func entriesOf(top map[string]json.RawMessage, name string) ([]entry, bool, error) {
	raw, ok := top[name]
	if !ok {
		return nil, false, nil
	}
	var list []entry
	if err := decodeNonNull(raw, &list); err != nil {
		return nil, true, fmt.Errorf("%s: %w", name, err)
	}
	return list, true, nil
}

func summarize(name string, list []entry, trigger bool, seen map[string]bool) (Category, error) {
	category := Category{Name: name, Entries: len(list), Statuses: make(map[string]int)}
	for i, e := range list {
		where := fmt.Sprintf("%s[%d]", name, i)
		if !nonEmpty(e.ID) {
			return Category{}, fmt.Errorf("%s: missing id", where)
		}
		if seen[*e.ID] {
			return Category{}, fmt.Errorf("%s: duplicate id", where)
		}
		seen[*e.ID] = true
		if trigger {
			if !nonEmpty(e.Prompt) {
				return Category{}, fmt.Errorf("%s: missing prompt", where)
			}
			if !nonEmpty(e.ExpectedBehavior) {
				return Category{}, fmt.Errorf("%s: missing expected_behavior", where)
			}
		} else {
			if !nonEmpty(e.Expected) {
				return Category{}, fmt.Errorf("%s: missing expected", where)
			}
			if e.Proof == nil {
				return Category{}, fmt.Errorf("%s: missing proof", where)
			}
		}
		if e.Proof != nil {
			if strings.TrimSpace(*e.Proof) == "" {
				return Category{}, fmt.Errorf("%s: empty proof", where)
			}
			category.Statuses[*e.Proof]++
		} else {
			category.Statuses["unspecified"]++
		}
	}
	return category, nil
}

func nonEmpty(s *string) bool {
	return s != nil && strings.TrimSpace(*s) != ""
}

func decodeNonNull(raw json.RawMessage, v any) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("must not be null")
	}
	return json.Unmarshal(raw, v)
}
