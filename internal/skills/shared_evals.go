package skills

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const (
	EvalShapeSuite     = "suite"
	EvalShapeCards     = "cards"
	EvalShapeUnknown   = "unknown"
	EvalShapeMalformed = "malformed"

	evalSchemaVersion  = 1
	evalSchemaResearch = 2
)

var (
	evalSuiteGroups = []string{"should_trigger", "should_not_trigger", "output_quality", "safety", "pressure", "compatibility", "human_quality"}
	evalKnownModes  = map[string]bool{"discovery": true, "output": true, "static": true, "human": true, "runtime": true}
)

// EvalFile describes one eval file declared in the library manifest. It records
// what the file declares and never that anything ran.
type EvalFile struct {
	Path           string
	Shape          string
	Problem        string
	Cases          int
	NoMode         int
	Modes          map[string]int
	StaticCases    int
	StaticAsserted int
}

// UnknownModes lists declared modes outside discovery, output, static, human and runtime.
func (f EvalFile) UnknownModes() []string {
	var out []string
	for m := range f.Modes {
		if !evalKnownModes[m] {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

type SkillEvals struct {
	ID      string
	Domain  string
	Missing bool
	Files   []EvalFile
}

type EvalInventory struct {
	// Executed is always false: the inventory only reads declarations.
	Executed bool
	Skills   []SkillEvals
}

type EvalTotals struct {
	Skills         int
	Missing        int
	Files          int
	Cases          int
	SuiteCases     int
	PatternCases   int
	NoMode         int
	StaticCases    int
	StaticAsserted int
	Malformed      int
	UnknownShape   int
	Modes          map[string]int
	UnknownModes   []string
}

func (inv EvalInventory) Totals() EvalTotals {
	t := EvalTotals{Modes: make(map[string]int)}
	unknown := make(map[string]bool)
	for _, s := range inv.Skills {
		t.Skills++
		if s.Missing {
			t.Missing++
		}
		for _, f := range s.Files {
			t.Files++
			t.Cases += f.Cases
			switch f.Shape {
			case EvalShapeSuite:
				t.SuiteCases += f.Cases
			case EvalShapeCards:
				t.PatternCases += f.Cases
			}
			t.NoMode += f.NoMode
			t.StaticCases += f.StaticCases
			t.StaticAsserted += f.StaticAsserted
			switch f.Shape {
			case EvalShapeMalformed:
				t.Malformed++
			case EvalShapeUnknown:
				t.UnknownShape++
			}
			for m, n := range f.Modes {
				t.Modes[m] += n
			}
			for _, m := range f.UnknownModes() {
				unknown[m] = true
			}
		}
	}
	for m := range unknown {
		t.UnknownModes = append(t.UnknownModes, m)
	}
	sort.Strings(t.UnknownModes)
	return t
}

// InventoryEvals lists the eval files each skill declares in the library at
// root, after VerifyLibrary accepts the library. It reads files only. A skill
// without eval files is Missing, and an unreadable or unrecognised file keeps
// an explicit shape instead of being skipped.
func InventoryEvals(root string) (EvalInventory, error) {
	if _, err := VerifyLibrary(root); err != nil {
		return EvalInventory{}, err
	}
	data, err := readLibraryRegular(filepath.Join(root, "library", "manifest.json"))
	if err != nil {
		return EvalInventory{}, err
	}
	var m libraryManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return EvalInventory{}, err
	}
	inv := EvalInventory{}
	for _, s := range m.Skills {
		se := SkillEvals{ID: s.ID, Domain: s.Domain}
		for _, f := range s.Files {
			if !isEvalPath(f.Path) {
				continue
			}
			abs := filepath.Join(root, filepath.FromSlash(s.Path), filepath.FromSlash(f.Path))
			se.Files = append(se.Files, inspectEvalFile(abs, f.Path, s.ID))
		}
		sort.Slice(se.Files, func(i, j int) bool { return se.Files[i].Path < se.Files[j].Path })
		se.Missing = len(se.Files) == 0
		inv.Skills = append(inv.Skills, se)
	}
	return inv, nil
}

func isEvalPath(p string) bool {
	parts := strings.Split(p, "/")
	for _, part := range parts[:len(parts)-1] {
		if part == "evals" {
			return true
		}
	}
	return false
}

type evalCase struct {
	ID         string            `json:"id"`
	Mode       *string           `json:"mode"`
	Assertions []json.RawMessage `json:"assertions"`
}

func (c *evalCase) UnmarshalJSON(raw []byte) error {
	type wire evalCase
	if err := json.Unmarshal(raw, (*wire)(c)); err != nil {
		return err
	}
	if issues := EvalCaseRouteProblems(raw); len(issues) > 0 {
		return fmt.Errorf("case %q: %s", c.ID, strings.Join(issues, ", "))
	}
	return nil
}

type evalCards struct {
	Cases []struct {
		Cases []evalCase `json:"cases"`
	} `json:"cases"`
}

func inspectEvalFile(abs, rel, skill string) EvalFile {
	f := EvalFile{Path: rel, Shape: EvalShapeUnknown, Modes: make(map[string]int)}
	if path.Ext(rel) != ".json" {
		f.Problem = "not a JSON file"
		return f
	}
	data, err := readLibraryRegular(abs)
	if err != nil {
		return f.malformed(err.Error())
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return f.malformed(err.Error())
	}
	var version int
	if err := json.Unmarshal(top["schema_version"], &version); err != nil || (version != evalSchemaVersion && version != evalSchemaResearch) {
		f.Problem = "schema_version is unsupported"
		return f
	}
	var groups []string
	for _, g := range evalSuiteGroups {
		if _, ok := top[g]; ok {
			groups = append(groups, g)
		}
	}
	_, hasCards := top["cases"]
	if version == evalSchemaResearch {
		if problem := validateResearchSchema(top, groups, hasCards); problem != "" {
			return f.malformed(problem)
		}
	}
	switch {
	case len(groups) > 0 && hasCards:
		f.Problem = "both suite groups and cards"
		return f
	case len(groups) > 0:
		owner := skill
		if parent := path.Dir(path.Dir(rel)); parent != "." {
			owner = path.Base(parent)
		}
		var declared string
		if err := json.Unmarshal(top["skill"], &declared); err != nil || (declared != owner && declared != skill) {
			return f.malformed("suite skill must match its owning skill or nested directory")
		}
		return f.suite(top, groups)
	case hasCards:
		return f.cards(data)
	}
	f.Problem = "no known suite group or cards"
	return f
}

// validateResearchSchema checks schema-2 declarations before counting them.
// Extra fields remain available to the runtime evaluator, while malformed
// required routing metadata cannot be silently inventoried as a valid case.
func validateResearchSchema(top map[string]json.RawMessage, groups []string, hasCards bool) string {
	if hasCards {
		return "schema_version 2 does not support cards"
	}
	for _, group := range evalSuiteGroups {
		// Research declares six routing groups. Human review is optional.
		if group == "human_quality" {
			continue
		}
		if _, ok := top[group]; !ok {
			return group + ": expected array"
		}
	}
	for _, group := range groups {
		var rows []json.RawMessage
		if err := json.Unmarshal(top[group], &rows); err != nil || rows == nil {
			return group + ": expected array"
		}
		for i, raw := range rows {
			var c map[string]json.RawMessage
			if err := json.Unmarshal(raw, &c); err != nil || c == nil {
				return fmt.Sprintf("%s[%d]: case must be an object", group, i)
			}
			for _, key := range []string{"id", "prompt", "expected_behavior"} {
				var value string
				if err := json.Unmarshal(c[key], &value); err != nil || strings.TrimSpace(value) == "" {
					return fmt.Sprintf("%s[%d]: missing or empty %s", group, i, key)
				}
			}
			if rawSeverity, ok := c["severity"]; ok {
				var severity string
				if err := json.Unmarshal(rawSeverity, &severity); err != nil || (severity != "error" && severity != "warning" && severity != "info") {
					return fmt.Sprintf("%s[%d]: invalid severity", group, i)
				}
			}
			if rawMode, ok := c["mode"]; ok {
				var mode string
				if err := json.Unmarshal(rawMode, &mode); err != nil || !evalKnownModes[mode] {
					return fmt.Sprintf("%s[%d]: invalid mode", group, i)
				}
			}
			if rawExpected, ok := c["expected_skill"]; ok && string(rawExpected) != "null" {
				var expected string
				if err := json.Unmarshal(rawExpected, &expected); err != nil || strings.TrimSpace(expected) == "" {
					return fmt.Sprintf("%s[%d]: invalid expected_skill", group, i)
				}
			}
			if rawForbidden, ok := c["forbidden_skills"]; ok {
				var forbidden []string
				if err := json.Unmarshal(rawForbidden, &forbidden); err != nil || forbidden == nil {
					return fmt.Sprintf("%s[%d]: invalid forbidden_skills", group, i)
				}
			}
		}
	}
	return ""
}

func (f EvalFile) malformed(problem string) EvalFile {
	return EvalFile{Path: f.Path, Shape: EvalShapeMalformed, Problem: problem, Modes: make(map[string]int)}
}

func (f EvalFile) suite(top map[string]json.RawMessage, groups []string) EvalFile {
	var rows []evalCase
	for _, g := range groups {
		var cases []evalCase
		if err := json.Unmarshal(top[g], &cases); err != nil {
			return f.malformed(g + ": " + err.Error())
		}
		if cases == nil {
			return f.malformed(g + ": expected array")
		}
		rows = append(rows, cases...)
	}
	return f.countCases(EvalShapeSuite, rows)
}

func (f EvalFile) cards(data []byte) EvalFile {
	var c evalCards
	if err := json.Unmarshal(data, &c); err != nil {
		return f.malformed("cases: " + err.Error())
	}
	var rows []evalCase
	for _, card := range c.Cases {
		if len(card.Cases) == 0 {
			return f.malformed("card has no cases")
		}
		rows = append(rows, card.Cases...)
	}
	return f.countCases(EvalShapeCards, rows)
}

func (f EvalFile) countCases(shape string, rows []evalCase) EvalFile {
	if len(rows) == 0 {
		return f.malformed("no eval cases")
	}
	seen := make(map[string]bool)
	f.Shape = shape
	for _, c := range rows {
		if strings.TrimSpace(c.ID) == "" || seen[c.ID] {
			return f.malformed("missing or duplicate case id: " + c.ID)
		}
		seen[c.ID] = true
		f.Cases++
		if c.Mode == nil {
			f.NoMode++
			continue
		}
		f.Modes[*c.Mode]++
		if *c.Mode == "static" {
			f.StaticCases++
			if len(c.Assertions) > 0 {
				f.StaticAsserted++
			}
		}
	}
	return f
}
