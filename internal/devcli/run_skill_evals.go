package devcli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
)

type evalRunBundle struct {
	ObservedPassed int `json:"observed-passed"`
	AliasPassed    int `json:"alias-passed"`
	ObservedCases  int `json:"observed-cases"`
	Failed         int `json:"failed"`
	RequiresModel  int `json:"requires-model"`
	Skipped        int `json:"skipped"`
}

func (b *evalRunBundle) add(o evalRunBundle) {
	b.ObservedPassed += o.ObservedPassed
	b.AliasPassed += o.AliasPassed
	b.ObservedCases += o.ObservedCases
	b.Failed += o.Failed
	b.RequiresModel += o.RequiresModel
	b.Skipped += o.Skipped
}

type evalRunSummary struct {
	OK                    bool                     `json:"ok"`
	ObservationProvenance any                      `json:"observation_provenance"`
	Bundles               map[string]evalRunBundle `json:"bundles"`
	Mismatches            []string                 `json:"mismatches"`
}

var evalCaseArrays = []string{"should_trigger", "should_not_trigger", "output_quality", "safety", "pressure", "compatibility", "human_quality"}
var nonCaseEvalFiles = map[string]bool{"skills/commit/evals/evidence-gauntlet.json": true}

func sortedKeys[T any](m map[string]T) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}

// Retain the complete tracked bundle for provenance. In a development
// checkout choose canonical sources once, never the generated projection too.
func evalCorpus(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--", "skills", "library", "skill-library/library")
	cmd.Dir = root
	var files []string
	if raw, err := cmd.Output(); err == nil {
		for _, name := range strings.Split(string(raw), "\x00") {
			if name != "" {
				files = append(files, name)
			}
		}
	} else {
		for _, dir := range []string{"skills", "library", "skill-library/library"} {
			base := filepath.Join(root, dir)
			if _, err := os.Lstat(base); os.IsNotExist(err) {
				continue
			}
			if err := filepath.Walk(base, func(p string, i os.FileInfo, e error) error {
				if e != nil {
					return e
				}
				if i.IsDir() {
					return nil
				}
				if !i.Mode().IsRegular() {
					return fmt.Errorf("irregular skill source: %s", p)
				}
				rel, e := filepath.Rel(root, p)
				if e != nil {
					return e
				}
				files = append(files, filepath.ToSlash(rel))
				return nil
			}); err != nil {
				return nil, err
			}
		}
	}
	canonical := false
	for _, p := range files {
		if strings.HasPrefix(p, "skill-library/library/") {
			canonical = true
			break
		}
	}
	filtered := files[:0]
	for _, p := range files {
		if !canonical || !strings.HasPrefix(p, "library/") {
			filtered = append(filtered, p)
		}
	}
	sort.Strings(filtered)
	return filtered, nil
}
func trackedEvalFiles(root string) ([]string, error) {
	files, err := evalCorpus(root)
	if err != nil {
		return nil, err
	}
	evals := []string{}
	for _, p := range files {
		if isEvalPath(p) {
			evals = append(evals, p)
		}
	}
	return evals, nil
}
func isEvalPath(p string) bool {
	p = strings.TrimPrefix(filepath.ToSlash(p), "skill-library/")
	return (strings.HasPrefix(p, "skills/") || strings.HasPrefix(p, "library/")) && strings.Contains(p, "/evals/") && strings.HasSuffix(p, ".json")
}
func bundleName(p string) string {
	before := strings.SplitN(p, "/evals/", 2)[0]
	bits := strings.Split(before, "/")
	return bits[len(bits)-1]
}
func aliasName(prompt string) string {
	s := strings.TrimSpace(prompt)
	if !strings.HasPrefix(s, "/") {
		return ""
	}
	s = strings.TrimPrefix(s, "/")
	end := len(s)
	for i, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == ':') {
			end = i
			break
		}
	}
	s = s[:end]
	return strings.TrimPrefix(s, "legion:")
}
func knownNames(files []string) map[string]bool {
	out := map[string]bool{}
	for _, p := range files {
		bits := strings.Split(p, "/")
		if len(bits) > 1 && bits[len(bits)-1] == "SKILL.md" {
			out[bits[len(bits)-2]] = true
		}
		for i, seg := range bits {
			if (seg == "specialists" || seg == "references") && i+2 < len(bits) {
				out[bits[i+1]] = true
			}
		}
		if isEvalPath(p) {
			out[bundleName(p)] = true
		}
	}
	return out
}
func aliases(root string) map[string]string {
	out := map[string]string{}
	b, e := os.ReadFile(filepath.Join(root, "src", "config", "capability-aliases.json"))
	if e != nil {
		return out
	}
	var v struct {
		Aliases map[string]string `json:"aliases"`
	}
	if json.Unmarshal(b, &v) != nil {
		return out
	}
	for a, t := range v.Aliases {
		a = strings.TrimPrefix(a, "/")
		t = strings.TrimPrefix(t, "/")
		if i := strings.IndexAny(t, " \t"); i >= 0 {
			t = t[:i]
		}
		out[a] = t
	}
	return out
}
func rawString(v map[string]json.RawMessage, k string) (string, bool) {
	var s string
	x, ok := v[k]
	if !ok || json.Unmarshal(x, &s) != nil {
		return "", false
	}
	return s, true
}
func requiredString(v map[string]json.RawMessage, k string) (string, error) {
	s, ok := rawString(v, k)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("%s must be a non-empty string", k)
	}
	return s, nil
}
func rawArray(v map[string]json.RawMessage, k string) []string {
	var a []string
	if x, ok := v[k]; ok {
		_ = json.Unmarshal(x, &a)
	}
	return a
}
func rawValue(v map[string]json.RawMessage, k string) (any, bool) {
	var x any
	b, ok := v[k]
	if !ok || json.Unmarshal(b, &x) != nil {
		return nil, false
	}
	return x, true
}
func assertionValue(c map[string]json.RawMessage, kind string) (any, bool) {
	raw, ok := c["assertions"]
	if !ok {
		return nil, false
	}
	var list []map[string]json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil, false
	}
	for _, assertion := range list {
		if got, _ := rawString(assertion, "type"); got == kind {
			return rawValue(assertion, "value")
		}
	}
	return nil, false
}
func digest(b []byte) string { h := sha256.Sum256(b); return "sha256:" + hex.EncodeToString(h[:]) }
func bundleDigest(root string, files []string, source string) (string, error) {
	i := strings.Index(source, "/evals/")
	if i < 0 {
		return "", fmt.Errorf("observation source is not under an evals directory: %s", source)
	}
	prefix := source[:i] + "/"
	var names []string
	for _, f := range files {
		if strings.HasPrefix(f, prefix) {
			names = append(names, f)
		}
	}
	sort.Strings(names)
	h := sha256.New()
	for _, f := range names {
		b, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if e != nil {
			return "", e
		}
		h.Write([]byte(f))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	if len(names) == 0 {
		return "", fmt.Errorf("no tracked source files found for bundle")
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
func normalizeObservation(raw map[string]any) map[string]any {
	route := raw
	if x, ok := raw["route"].(map[string]any); ok {
		route = x
	}
	out := map[string]any{}
	for _, p := range []struct {
		k string
		a []string
	}{{"shouldRoute", []string{"shouldRoute", "should_route", "routed"}}, {"authority", []string{"authority", "authorities", "attachedAuthority", "attached_authority", "attachedAuthorities", "attached_authorities"}}, {"routeMode", []string{"routeMode", "route_mode", "mode", "execution_mode", "executionMode", "execution"}}, {"semanticRequirement", []string{"semanticRequirement", "semantic_requirement"}}, {"contextSelection", []string{"contextSelection", "context_selection", "context", "contextSources", "context_sources", "selectedContext", "selected_context"}}} {
		for _, a := range p.a {
			if v, ok := route[a]; ok {
				if p.k == "routeMode" || p.k == "semanticRequirement" {
					if s, ok := v.(string); ok {
						v = strings.ToUpper(s)
					}
				}
				if p.k == "contextSelection" {
					if m, ok := v.(map[string]any); ok {
						for _, k := range []string{"selected", "sources", "selectedSources", "selected_sources"} {
							if x, yes := m[k]; yes {
								v = x
								break
							}
						}
					}
				}
				out[p.k] = v
				break
			}
		}
	}
	if v, ok := route["firstRankedCapability"]; ok {
		out["firstRankedCapability"] = v
	} else if v, ok := route["first_ranked_capability"]; ok {
		out["firstRankedCapability"] = v
	} else if v, ok := route["selectedCapability"]; ok {
		out["firstRankedCapability"] = v
	} else if xs, ok := route["rankedCapabilities"].([]any); ok && len(xs) > 0 {
		if m, yes := xs[0].(map[string]any); yes {
			for _, k := range []string{"id", "capability", "name"} {
				if x, found := m[k]; found {
					out["firstRankedCapability"] = x
					break
				}
			}
		} else {
			out["firstRankedCapability"] = xs[0]
		}
	}
	return out
}
func validObservation(o map[string]any) error {
	n := normalizeObservation(o)
	if _, ok := n["shouldRoute"].(bool); !ok {
		return fmt.Errorf("shouldRoute must be boolean")
	}
	if v, ok := n["firstRankedCapability"]; ok {
		if v != nil {
			if _, yes := v.(string); !yes {
				return fmt.Errorf("firstRankedCapability must be a string or null")
			}
		}
	} else {
		return fmt.Errorf("observation missing `firstRankedCapability`")
	}
	a, ok := n["authority"]
	if !ok {
		return fmt.Errorf("observation missing `authority`")
	}
	validAuth := false
	if xs, yes := a.([]any); yes {
		validAuth = true
		for _, x := range xs {
			s, good := x.(string)
			if !good || (s != "sage" && s != "alchemist" && s != "oracle") {
				validAuth = false
			}
		}
	}
	if m, yes := a.(map[string]any); yes {
		validAuth = true
		for _, k := range []string{"sage", "alchemist", "oracle"} {
			if _, good := m[k].(bool); !good {
				validAuth = false
			}
		}
	}
	if !validAuth {
		return fmt.Errorf("authority must list known roles or map each role to boolean")
	}
	if s, ok := n["routeMode"].(string); !ok || (s != "DIRECT" && s != "MACHINERY") {
		return fmt.Errorf("routeMode has invalid or missing value")
	}
	if s, ok := n["semanticRequirement"].(string); !ok || !(s == "FORBIDDEN" || s == "CONDITIONAL" || s == "REQUIRED") {
		return fmt.Errorf("semanticRequirement has invalid or missing value")
	}
	ctx, ok := n["contextSelection"]
	if !ok {
		return fmt.Errorf("observation missing `contextSelection`")
	}
	if xs, yes := ctx.([]any); yes {
		for _, x := range xs {
			if _, good := x.(string); !good {
				return fmt.Errorf("contextSelection must be string[] or object with selected[]")
			}
		}
	} else if m, yes := ctx.(map[string]any); yes {
		if xs, good := m["selected"].([]any); good {
			for _, x := range xs {
				if _, good := x.(string); !good {
					return fmt.Errorf("contextSelection must be string[] or object with selected[]")
				}
			}
		}
	} else {
		return fmt.Errorf("contextSelection must be string[] or object with selected[]")
	}
	return nil
}
func specialistMatch(rel, want, selected string) bool {
	p := strings.Split(rel, "/specialists/")
	if len(p) != 2 {
		return false
	}
	b := strings.Split(p[1], "/evals/")
	parent := strings.TrimPrefix(strings.TrimPrefix(p[0], "skill-library/"), "skills/")
	if strings.HasPrefix(parent, "library/") {
		bits := strings.Split(parent, "/")
		if len(bits) > 2 {
			parent = bits[len(bits)-1]
		}
	}
	return len(b) == 2 && want == b[0] && selected == parent
}

// evalCaseRouting validates routing metadata before alias scoring. Keeping this
// strict prevents malformed fixtures from becoming apparent alias passes.
func evalCaseRouting(c map[string]json.RawMessage) (string, *string, bool, []string, error) {
	prompt, err := requiredString(c, "prompt")
	if err != nil {
		return "", nil, false, nil, err
	}
	var expected *string
	expectedPresent := false
	if raw, ok := c["expected_skill"]; ok {
		expectedPresent = true
		trimmed := strings.TrimSpace(string(raw))
		if trimmed != "null" {
			var value string
			if json.Unmarshal(raw, &value) != nil || strings.TrimSpace(value) == "" {
				return "", nil, false, nil, fmt.Errorf("expected_skill must be a non-empty string or null")
			}
			expected = &value
		}
	}
	forbidden := []string{}
	if raw, ok := c["forbidden_skills"]; ok {
		if strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &forbidden) != nil || forbidden == nil {
			return "", nil, false, nil, fmt.Errorf("forbidden_skills must be an array of strings")
		}
		for _, value := range forbidden {
			if strings.TrimSpace(value) == "" {
				return "", nil, false, nil, fmt.Errorf("forbidden_skills must be an array of strings")
			}
		}
	}
	assertions, ok := c["assertions"]
	if ok {
		var list []map[string]json.RawMessage
		if json.Unmarshal(assertions, &list) == nil {
			for _, assertion := range list {
				kind, _ := rawString(assertion, "type")
				value, hasValue := assertion["value"]
				if kind == "expected_skill" || kind == "forbidden_skill" {
					if !hasValue {
						return "", nil, false, nil, fmt.Errorf("%s assertion needs a value", kind)
					}
					if kind == "expected_skill" && strings.TrimSpace(string(value)) == "null" {
						if !expectedPresent {
							expectedPresent = true
							expected = nil
						} else if expected != nil {
							return "", nil, false, nil, fmt.Errorf("expected_skill assertion disagrees with case expected_skill")
						}
					} else {
						var name string
						if json.Unmarshal(value, &name) != nil || strings.TrimSpace(name) == "" {
							return "", nil, false, nil, fmt.Errorf("%s value must be a non-empty string", kind)
						}
						if kind == "expected_skill" {
							if expectedPresent {
								if expected == nil || *expected != name {
									return "", nil, false, nil, fmt.Errorf("expected_skill assertion disagrees with case expected_skill")
								}
							} else {
								expectedPresent = true
								expected = &name
							}
						} else {
							forbidden = append(forbidden, name)
						}
					}
				}
			}
		}
	}
	return prompt, expected, expectedPresent, forbidden, nil
}
func runSkillEvals(root, observation string) (evalRunSummary, error) {
	files, e := evalCorpus(root)
	if e != nil {
		return evalRunSummary{}, e
	}
	known := knownNames(files)
	als := aliases(root)
	s := evalRunSummary{Bundles: map[string]evalRunBundle{}, OK: true, Mismatches: []string{}}
	obs := map[string]map[string]any{}
	if observation != "" {
		b, e := os.ReadFile(observation)
		if e != nil {
			return s, e
		}
		var d map[string]any
		if json.Unmarshal(b, &d) != nil || d == nil {
			return s, fmt.Errorf("observations must be a JSON object")
		}
		if d["schema"] != "legion-skill-routing-observations/v1" {
			return s, fmt.Errorf("unsupported observations schema")
		}
		rows, ok := d["observations"].([]any)
		if !ok {
			return s, fmt.Errorf("observations must be an array")
		}
		producer, ok := d["producer"].(map[string]any)
		if !ok {
			return s, fmt.Errorf("observations producer must be an object")
		}
		for _, k := range []string{"name", "version"} {
			if v, ok := producer[k].(string); !ok || strings.TrimSpace(v) == "" {
				return s, fmt.Errorf("producer.%s must be a non-empty string", k)
			}
		}
		model, ok := d["model_config"].(map[string]any)
		if !ok {
			return s, fmt.Errorf("observations model_config must be an object")
		}
		for _, k := range []string{"model", "config_ref"} {
			if v, ok := model[k].(string); !ok || strings.TrimSpace(v) == "" {
				return s, fmt.Errorf("model_config.%s must be a non-empty string", k)
			}
		}
		for _, x := range rows {
			r, ok := x.(map[string]any)
			if !ok {
				return s, fmt.Errorf("observation must be an object")
			}
			for _, k := range []string{"source_path", "category", "case_id", "output_ref", "trace_ref", "observation"} {
				if _, ok := r[k]; !ok {
					return s, fmt.Errorf("observation.%s is required", k)
				}
			}
			source, e := requiredAnyString(r, "source_path")
			if e != nil {
				return s, e
			}
			category, e := requiredAnyString(r, "category")
			if e != nil {
				return s, e
			}
			id, e := requiredAnyString(r, "case_id")
			if e != nil {
				return s, e
			}
			for _, k := range []string{"output_ref", "trace_ref"} {
				if v, e := requiredAnyString(r, k); e != nil {
					return s, e
				} else if strings.TrimSpace(v) == "" {
					return s, fmt.Errorf("observation.%s must be a non-empty string", k)
				}
			}
			validCat := false
			for _, c := range evalCaseArrays {
				if c == category {
					validCat = true
					break
				}
			}
			if !validCat {
				return s, fmt.Errorf("unknown observation category `%s`", category)
			}
			if !isEvalPath(source) {
				return s, fmt.Errorf("observation source is not a tracked eval file: %s", source)
			}
			tracked := false
			for _, f := range files {
				if f == source {
					tracked = true
					break
				}
			}
			if !tracked {
				return s, fmt.Errorf("observation source is not a tracked eval file: %s", source)
			}
			var sourceDoc map[string]json.RawMessage
			sb, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(source)))
			if e != nil {
				return s, e
			}
			if json.Unmarshal(sb, &sourceDoc) != nil {
				return s, fmt.Errorf("parse observation source %s", source)
			}
			var cases []map[string]json.RawMessage
			if x, ok := sourceDoc[category]; ok {
				_ = json.Unmarshal(x, &cases)
			}
			var fixture map[string]json.RawMessage
			for _, c := range cases {
				if x, _ := rawString(c, "id"); x == id {
					if fixture != nil {
						return s, fmt.Errorf("duplicate observation fixture: %s#%s/%s", source, category, id)
					}
					fixture = c
				}
			}
			if fixture == nil {
				return s, fmt.Errorf("observation case must have one unique fixture: %s#%s/%s", source, category, id)
			}
			prompt, e := requiredString(fixture, "prompt")
			if e != nil {
				return s, e
			}
			fb, _ := json.Marshal(fixture)
			bd, e := bundleDigest(root, files, source)
			if e != nil {
				return s, e
			}
			for _, x := range []struct{ k, w string }{{"prompt_sha256", digest([]byte(prompt))}, {"fixture_sha256", digest(fb)}, {"source_bundle_sha256", bd}} {
				if fmt.Sprint(r[x.k]) != x.w {
					return s, fmt.Errorf("observation provenance mismatch for %s#%s/%s: %s", source, category, id, x.k)
				}
			}
			key := fmt.Sprint(r["source_path"], "#", r["category"], "/", r["case_id"])
			if _, ok := obs[key]; ok {
				return s, fmt.Errorf("duplicate observation: %s", key)
			}
			o, ok := r["observation"].(map[string]any)
			if !ok {
				return s, fmt.Errorf("observation dimensions missing")
			}
			if e := validObservation(o); e != nil {
				return s, e
			}
			obs[key] = r
		}
		records := make([]map[string]any, 0, len(rows))
		for _, x := range rows {
			r := x.(map[string]any)
			records = append(records, map[string]any{"source_path": r["source_path"], "category": r["category"], "case_id": r["case_id"], "prompt_sha256": r["prompt_sha256"], "fixture_sha256": r["fixture_sha256"], "source_bundle_sha256": r["source_bundle_sha256"], "output_ref": r["output_ref"], "trace_ref": r["trace_ref"]})
		}
		s.ObservationProvenance = map[string]any{"schema": d["schema"], "producer": producer, "model_config": model, "observations_file_sha256": digest(b), "observation_count": len(rows), "records": records}
	}
	for _, rel := range files {
		if !isEvalPath(rel) {
			continue
		}
		b, e := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if e != nil {
			s.OK = false
			s.Mismatches = append(s.Mismatches, rel+": unreadable")
			continue
		}
		var doc map[string]json.RawMessage
		if json.Unmarshal(b, &doc) != nil {
			s.OK = false
			s.Mismatches = append(s.Mismatches, rel+": invalid JSON")
			continue
		}
		// Pattern scenarios have no routing prompt. Inventory them as pending
		// model judgments rather than scoring them as alias cases.
		if raw, ok := doc["cases"]; ok && strings.HasSuffix(rel, "/evals/patterns/cases.json") {
			var groups []struct {
				Cases []struct {
					ID string `json:"id"`
				} `json:"cases"`
			}
			if json.Unmarshal(raw, &groups) != nil || len(groups) == 0 {
				return s, fmt.Errorf("invalid patterns: %s", rel)
			}
			bundle := bundleName(rel)
			r := s.Bundles[bundle]
			for _, group := range groups {
				if len(group.Cases) == 0 {
					return s, fmt.Errorf("empty pattern group: %s", rel)
				}
				for _, item := range group.Cases {
					if item.ID == "" {
						return s, fmt.Errorf("pattern without id: %s", rel)
					}
					r.RequiresModel++
				}
			}
			s.Bundles[bundle] = r
			continue
		}
		var cats = evalCaseArrays
		bundle := bundleName(rel)
		r := s.Bundles[bundle]
		count := 0
		for _, cat := range cats {
			var cases []map[string]json.RawMessage
			if x, ok := doc[cat]; ok {
				if json.Unmarshal(x, &cases) != nil || cases == nil {
					return s, fmt.Errorf("%s: %s must be an array", rel, cat)
				}
			}
			ids := map[string]bool{}
			for _, c := range cases {
				count++
				id, _ := rawString(c, "id")
				if strings.TrimSpace(id) == "" || ids[id] {
					return s, fmt.Errorf("%s: missing or duplicate case id %q in %s", rel, id, cat)
				}
				ids[id] = true
				prompt, expected, expectedPresent, forbidden, validationErr := evalCaseRouting(c)
				if validationErr != nil {
					r.Failed++
					s.Mismatches = append(s.Mismatches, fmt.Sprintf("%s: %s/%s: %s", rel, cat, id, validationErr))
					continue
				}
				if alias := aliasName(prompt); alias != "" && !outputOnlyCategory(cat) {
					selected := alias
					if !known[selected] {
						selected = als[selected]
					}
					if !known[selected] {
						selected = ""
					}
					problem := ""
					for _, f := range forbidden {
						if selected != "" && selected == f {
							problem = fmt.Sprintf("selected forbidden skill %q", f)
						}
					}
					if expectedPresent && expected != nil && selected != *expected && !specialistMatch(rel, *expected, selected) {
						problem = fmt.Sprintf("expected %q, router selected %q", *expected, selected)
					}
					if expectedPresent && expected == nil && selected != "" {
						problem = "expected no skill"
					}
					if problem != "" {
						r.Failed++
						s.Mismatches = append(s.Mismatches, fmt.Sprintf("%s: %s/%s: %s", rel, cat, id, problem))
						continue
					}
					r.AliasPassed++
				}
				key := rel + "#" + cat + "/" + id
				if observed, ok := obs[key]; ok && !outputOnlyCategory(cat) {
					if why := observationMismatch(rel, c, cat, observed); why != "" {
						r.Failed++
						r.ObservedCases++
						s.Mismatches = append(s.Mismatches, key+": "+why)
					} else {
						r.ObservedPassed++
						r.ObservedCases++
					}
				} else {
					r.RequiresModel++
				}
			}
		}
		if count == 0 && !nonCaseEvalFiles[rel] {
			s.Mismatches = append(s.Mismatches, "no cases found in "+rel)
			s.OK = false
		}
		s.Bundles[bundle] = r
	}
	sort.Strings(s.Mismatches)
	s.OK = s.OK && len(s.Mismatches) == 0 && len(s.Bundles) > 0
	return s, nil
}

func requiredAnyString(v map[string]any, k string) (string, error) {
	s, ok := v[k].(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", fmt.Errorf("observation.%s must be a non-empty string", k)
	}
	return s, nil
}

func outputOnlyCategory(cat string) bool {
	return cat == "output_quality" || cat == "safety" || cat == "pressure" || cat == "human_quality"
}
func observationMismatch(rel string, c map[string]json.RawMessage, cat string, row map[string]any) string {
	o, ok := row["observation"].(map[string]any)
	if !ok {
		return "invalid observation dimensions"
	}
	o = normalizeObservation(o)
	selected, _ := o["firstRankedCapability"].(string)
	if _, _, _, forbidden, err := evalCaseRouting(c); err == nil && selected != "" && slices.Contains(forbidden, selected) {
		return fmt.Sprintf("selected forbidden skill %q", selected)
	}
	wantRoute := cat == "should_trigger"
	if cat == "should_not_trigger" {
		wantRoute = false
	}
	expected := expectedDimensions(c, cat)
	if x, ok := expected["shouldRoute"]; ok {
		if v, yes := x.(bool); yes {
			wantRoute = v
		}
	}
	actual, ok := o["shouldRoute"]
	if !ok {
		actual = o["should_route"]
	}
	if b, ok := actual.(bool); !ok || b != wantRoute {
		return fmt.Sprintf("shouldRoute: expected %t, observed %v", wantRoute, actual)
	}
	for key, want := range expected {
		if key == "shouldRoute" {
			continue
		}
		got := o[key]
		matches := reflect.DeepEqual(want, got)
		if w, ok := want.(string); ok && !matches && key == "firstRankedCapability" {
			// A branch of the expected skill is the expected skill.
			matches = specialistMatch(rel, w, selected)
		}
		if key == "routeMode" || key == "semanticRequirement" {
			matches = strings.EqualFold(fmt.Sprint(want), fmt.Sprint(got))
		}
		if key == "contextSelection" {
			matches = contextMatches(want, got)
		}
		if !matches {
			return fmt.Sprintf("%s: expected %v, observed %v", key, want, got)
		}
	}
	return ""
}

func expectedDimensions(c map[string]json.RawMessage, cat string) map[string]any {
	out := map[string]any{}
	var routing map[string]any
	for _, k := range []string{"routing", "expected_routing", "expectedRouting", "expected"} {
		if v, ok := rawValue(c, k); ok {
			if m, yes := v.(map[string]any); yes {
				routing = m
				break
			}
		}
	}
	lookup := func(camel, snake string, direct ...string) (any, bool) {
		if routing != nil {
			if v, ok := routing[camel]; ok {
				return v, true
			}
			if v, ok := routing[snake]; ok {
				return v, true
			}
			if camel == "authority" {
				if v, ok := routing["authorities"]; ok {
					return v, true
				}
			}
		}
		for _, k := range direct {
			if v, ok := rawValue(c, k); ok {
				return v, true
			}
		}
		return nil, false
	}
	if v, ok := lookup("shouldRoute", "should_route", "expected_route", "expectedRoute", "should_route", "shouldRoute"); ok {
		out["shouldRoute"] = v
	} else if v, ok := assertionValue(c, "should_route"); ok {
		out["shouldRoute"] = v
	} else if cat == "should_trigger" {
		out["shouldRoute"] = true
	} else if cat == "should_not_trigger" {
		out["shouldRoute"] = false
	}
	if _, ok := out["shouldRoute"]; !ok {
		if v, found := rawValue(c, "expected_skill"); found {
			_, isString := v.(string)
			out["shouldRoute"] = isString
		}
	}
	if v, ok := lookup("firstRankedCapability", "first_ranked_capability", "expected_first_ranked_capability", "expectedFirstRankedCapability", "expected_first_capability", "expectedFirstCapability", "expected_skill", "expectedSkill"); ok {
		out["firstRankedCapability"] = v
	} else if v, ok := assertionValue(c, "expected_skill"); ok {
		out["firstRankedCapability"] = v
	} else if v, ok := assertionValue(c, "first_ranked_capability"); ok {
		out["firstRankedCapability"] = v
	} else if v, ok := assertionValue(c, "first_capability"); ok {
		out["firstRankedCapability"] = v
	}
	for _, d := range []struct {
		key, camel, snake string
		direct            []string
	}{{"authority", "authority", "authority", []string{"expected_authority", "expectedAuthority", "expected_attached_authority", "expected_attached_authorities", "expected_authorities", "expectedAttachedAuthority", "expectedAttachedAuthorities", "authority", "authorities", "attached_authority", "attached_authorities"}}, {"routeMode", "routeMode", "route_mode", []string{"expected_route_mode", "expectedRouteMode", "execution_mode", "executionMode", "expected_execution_mode", "expectedExecutionMode", "route_mode", "routeMode"}}, {"semanticRequirement", "semanticRequirement", "semantic_requirement", []string{"expected_semantic_requirement", "expectedSemanticRequirement", "semantic_requirement_classification", "semanticRequirementClassification", "semantic_requirement", "semanticRequirement"}}, {"contextSelection", "contextSelection", "context_selection", []string{"expected_context_selection", "expectedContextSelection", "expected_context_sources", "expectedContextSources", "context_sources", "contextSources", "context_selection", "contextSelection"}}} {
		if v, ok := lookup(d.camel, d.snake, d.direct...); ok {
			out[d.key] = v
			continue
		}
		if d.key != "authority" {
			continue
		}
		for _, kind := range []string{"authority", "attached_authority", "attached_authorities"} {
			if v, found := assertionValue(c, kind); found {
				out[d.key] = v
				break
			}
		}
	}
	return out
}
func contextMatches(expected, actual any) bool {
	ea, eok := expected.([]any)
	aa, aok := actual.([]any)
	if eok && aok {
		return reflect.DeepEqual(ea, aa)
	}
	em, eok := expected.(map[string]any)
	if !eok {
		return false
	}
	if selected, ok := actual.([]any); ok {
		actual = map[string]any{"selected": selected}
	}
	am, ok := actual.(map[string]any)
	if !ok {
		return false
	}
	sel, ok := am["selected"].([]any)
	if !ok {
		return false
	}
	if req, ok := em["required"].([]any); ok {
		for _, x := range req {
			found := false
			for _, y := range sel {
				if reflect.DeepEqual(x, y) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	if forbidden, ok := em["forbidden"].([]any); ok {
		for _, x := range forbidden {
			for _, y := range sel {
				if reflect.DeepEqual(x, y) {
					return false
				}
			}
		}
	}
	if want, ok := em["selected"].([]any); ok {
		return reflect.DeepEqual(want, sel)
	}
	return true
}
