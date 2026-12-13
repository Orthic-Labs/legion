package devcli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type evalRunBundle struct{ ObservedPassed, AliasPassed, ObservedCases, Failed, RequiresModel, Skipped int }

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

func sortedKeys[T any](m map[string]T) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}

func trackedEvalFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = root
	var files []string
	if b, e := cmd.Output(); e == nil {
		for _, p := range strings.Split(string(b), "\x00") {
			if isEvalPath(p) {
				files = append(files, p)
			}
		}
		return files, nil
	}
	for _, base := range []string{"skills", "library"} {
		_ = filepath.Walk(filepath.Join(root, base), func(p string, i os.FileInfo, e error) error {
			if e == nil && i != nil && !i.IsDir() {
				rel, _ := filepath.Rel(root, p)
				rel = filepath.ToSlash(rel)
				if isEvalPath(rel) {
					files = append(files, rel)
				}
			}
			return e
		})
	}
	sort.Strings(files)
	return files, nil
}
func isEvalPath(p string) bool {
	p = strings.ReplaceAll(p, "\\", "/")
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
		if !isEvalPath(p) {
			continue
		}
		s := strings.TrimPrefix(p, "skills/")
		s = strings.TrimPrefix(s, "library/")
		if i := strings.Index(s, "/"); i >= 0 {
			s = s[:i]
		}
		out[s] = true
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
func rawArray(v map[string]json.RawMessage, k string) []string {
	var a []string
	if x, ok := v[k]; ok {
		_ = json.Unmarshal(x, &a)
	}
	return a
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
	parent := strings.TrimPrefix(p[0], "skills/")
	if strings.HasPrefix(parent, "library/") {
		bits := strings.Split(parent, "/")
		if len(bits) > 2 {
			parent = bits[len(bits)-1]
		}
	}
	return len(b) == 2 && want == b[0] && selected == parent
}
func runSkillEvals(root, observation string) (evalRunSummary, error) {
	files, e := trackedEvalFiles(root)
	if e != nil {
		return evalRunSummary{}, e
	}
	known := knownNames(files)
	als := aliases(root)
	s := evalRunSummary{Bundles: map[string]evalRunBundle{}, OK: true}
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
			source, _ := r["source_path"].(string)
			category, _ := r["category"].(string)
			id, _ := r["case_id"].(string)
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
					fixture = c
					break
				}
			}
			if fixture == nil {
				return s, fmt.Errorf("observation case must have one unique fixture: %s#%s/%s", source, category, id)
			}
			prompt, _ := rawString(fixture, "prompt")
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
		s.ObservationProvenance = map[string]any{"schema": d["schema"], "observation_count": len(rows)}
	}
	for _, rel := range files {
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
		var cats = []string{"should_trigger", "should_not_trigger", "output_quality", "safety", "pressure", "compatibility", "human_quality"}
		bundle := bundleName(rel)
		r := s.Bundles[bundle]
		count := 0
		for _, cat := range cats {
			var cases []map[string]json.RawMessage
			if x, ok := doc[cat]; ok {
				_ = json.Unmarshal(x, &cases)
			}
			for _, c := range cases {
				count++
				id, _ := rawString(c, "id")
				expectedRaw := c["expected_skill"]
				var expected *string
				if len(expectedRaw) > 0 && string(expectedRaw) != "null" {
					var x string
					if json.Unmarshal(expectedRaw, &x) == nil {
						expected = &x
					}
				}
				prompt, _ := rawString(c, "prompt")
				selected := aliasName(prompt)
				if selected != "" && !known[selected] {
					selected = als[selected]
				}
				forbidden := rawArray(c, "forbidden_skills")
				if selected != "" {
					for _, x := range forbidden {
						if x == selected {
							r.Failed++
							s.Mismatches = append(s.Mismatches, fmt.Sprintf("%s: %s/%s: selected forbidden skill `%s`", rel, cat, id, selected))
							selected = ""
							break
						}
					}
				}
				if selected != "" || aliasName(prompt) != "" {
					r.AliasPassed++
				}
				if expected != nil && selected != *expected && !specialistMatch(rel, *expected, selected) {
					r.Failed++
					s.Mismatches = append(s.Mismatches, fmt.Sprintf("%s: %s/%s: expected `%s`, router selected `%s`", rel, cat, id, *expected, selected))
					continue
				}
				if expectedRaw != nil && string(expectedRaw) == "null" && selected != "" {
					r.Failed++
					s.Mismatches = append(s.Mismatches, fmt.Sprintf("%s: %s/%s: expected no skill", rel, cat, id))
					continue
				}
				key := rel + "#" + cat + "/" + id
				if observed, ok := obs[key]; ok && !outputOnlyCategory(cat) {
					if why := observationMismatch(c, cat, observed); why != "" {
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
		if count == 0 {
			s.Mismatches = append(s.Mismatches, "no cases found in "+rel)
			s.OK = false
		}
		s.Bundles[bundle] = r
	}
	sort.Strings(s.Mismatches)
	s.OK = s.OK && len(s.Mismatches) == 0 && len(s.Bundles) > 0
	return s, nil
}

func outputOnlyCategory(cat string) bool {
	return cat == "output_quality" || cat == "safety" || cat == "pressure" || cat == "human_quality"
}
func observationMismatch(c map[string]json.RawMessage, cat string, row map[string]any) string {
	o, ok := row["observation"].(map[string]any)
	if !ok {
		return "invalid observation dimensions"
	}
	o = normalizeObservation(o)
	wantRoute := cat == "should_trigger"
	if cat == "should_not_trigger" {
		wantRoute = false
	}
	if x, ok := c["expected_route"]; ok {
		_ = json.Unmarshal(x, &wantRoute)
	}
	actual, ok := o["shouldRoute"]
	if !ok {
		actual = o["should_route"]
	}
	if b, ok := actual.(bool); !ok || b != wantRoute {
		return fmt.Sprintf("shouldRoute: expected %t, observed %v", wantRoute, actual)
	}
	if x, ok := c["expected_skill"]; ok && string(x) != "null" {
		var want string
		if json.Unmarshal(x, &want) == nil {
			got := fmt.Sprint(o["firstRankedCapability"])
			if got != want {
				return fmt.Sprintf("firstRankedCapability: expected %q, observed %v", want, o["firstRankedCapability"])
			}
		}
	}
	for _, d := range []struct {
		key     string
		aliases []string
	}{{"authority", []string{"expected_authority", "authority", "authorities"}}, {"routeMode", []string{"expected_route_mode", "route_mode", "routeMode"}}, {"semanticRequirement", []string{"expected_semantic_requirement", "semantic_requirement", "semanticRequirement"}}, {"contextSelection", []string{"expected_context_selection", "context_selection", "contextSelection"}}} {
		var want any
		found := false
		for _, k := range d.aliases {
			if x, yes := c[k]; yes {
				_ = json.Unmarshal(x, &want)
				found = true
				break
			}
		}
		if found && fmt.Sprint(want) != fmt.Sprint(o[d.key]) {
			return fmt.Sprintf("%s: expected %v, observed %v", d.key, want, o[d.key])
		}
	}
	return ""
}
