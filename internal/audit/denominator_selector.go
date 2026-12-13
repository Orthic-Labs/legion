package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// frozenProviderPaths re-derives Rust's inventory denominator, then binds the
// result to both the authenticated inventory and frozen provider configuration.
func frozenProviderPaths(inventory []byte, inventoryDigest string, config map[string]any) (map[string]bool, error) {
	if err := verifyInventoryDigest(inventory, inventoryDigest); err != nil {
		return nil, err
	}
	var doc inventoryDoc
	if err := json.Unmarshal(inventory, &doc); err != nil {
		return nil, fmt.Errorf("inventory: %w", err)
	}
	raw, ok := config["selector"]
	if !ok {
		return nil, fmt.Errorf("denominator selector is missing")
	}
	normalized, err := denominatorNormalize(raw)
	if err != nil {
		return nil, err
	}
	for i := range doc.Entries {
		e := &doc.Entries[i]
		if e.Dependencies == nil {
			e.Dependencies = []string{}
		}
		if e.PackageScripts == nil {
			e.PackageScripts = []string{}
		}
		if e.Symbols == nil {
			e.Symbols = []string{}
		}
	}
	selected, err := denominatorEval(doc.Entries, normalized)
	if err != nil {
		return nil, err
	}
	kept := selected[:0]
	for _, e := range selected {
		if !denominatorOversize(e.Digest) {
			kept = append(kept, e)
		}
	}
	selected = dedupInventoryEntries(kept)
	wantCount, ok := denominatorCount(config["denominatorCount"])
	if !ok {
		return nil, fmt.Errorf("denominatorCount must be a non-negative integer")
	}
	if wantCount != len(selected) {
		return nil, fmt.Errorf("denominator count %d does not match selected count %d", wantCount, len(selected))
	}
	wantDigest, ok := config["denominatorDigest"].(string)
	if !ok || strings.TrimSpace(wantDigest) == "" {
		return nil, fmt.Errorf("denominatorDigest must be a non-empty string")
	}
	gotDigest, err := denominatorDigest(inventoryDigest, normalized, selected)
	if err != nil {
		return nil, err
	}
	if wantDigest != gotDigest {
		return nil, fmt.Errorf("denominator digest does not match selected inventory")
	}
	out := make(map[string]bool, len(selected))
	for _, e := range selected {
		out[e.Path] = true
	}
	return out, nil
}

func denominatorCount(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		value, err := n.Int64()
		return int(value), err == nil && value >= 0 && int64(int(value)) == value
	case int:
		return n, n >= 0
	case int64:
		return int(n), n >= 0 && int64(int(n)) == n
	case uint64:
		return int(n), n <= uint64(^uint(0)>>1)
	case float64:
		return int(n), n >= 0 && n == float64(int(n))
	}
	return 0, false
}

func denominatorNormalize(v any) (any, error) {
	if s, ok := v.(string); ok {
		if s == "always" || s == "confirmedSecurityFinding" {
			return map[string]any{"op": s}, nil
		}
		return nil, fmt.Errorf("unsupported compact selector %q", s)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("provider selector must be string or object")
	}
	if op, ok := m["op"].(string); ok {
		if op == "securityCandidatesSelected" {
			return nil, fmt.Errorf("unsupported provider selector operation: %s", op)
		}
		if op == "any" || op == "all" {
			xs, ok := m["selectors"].([]any)
			if !ok || len(xs) == 0 {
				return nil, fmt.Errorf("selector.%s requires selectors", op)
			}
			out := make([]any, len(xs))
			for i, x := range xs {
				var err error
				out[i], err = denominatorNormalize(x)
				if err != nil {
					return nil, err
				}
			}
			return map[string]any{"op": op, "selectors": out}, nil
		}
		return m, nil
	}
	for _, x := range [][3]string{{"paths", "anyPath", "patterns"}, {"ext", "anyExtension", "extensions"}, {"deps", "anyDependency", "names"}, {"scripts", "anyPackageScript", "names"}} {
		if val, ok := m[x[0]]; ok {
			return map[string]any{"op": x[1], x[2]: val}, nil
		}
	}
	if val, ok := m["sourceAtLeast"]; ok {
		return map[string]any{"op": "sourceFilesAtLeast", "count": val}, nil
	}
	for _, op := range []string{"any", "all"} {
		if val, ok := m[op].([]any); ok {
			out := make([]any, len(val))
			for i, x := range val {
				var err error
				out[i], err = denominatorNormalize(x)
				if err != nil {
					return nil, err
				}
			}
			return map[string]any{"op": op, "selectors": out}, nil
		}
	}
	return nil, fmt.Errorf("selector has no supported operation")
}

func denominatorEval(entries []inventoryEntryDoc, sel any) ([]inventoryEntryDoc, error) {
	m, ok := sel.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("selector is invalid")
	}
	op, _ := m["op"].(string)
	switch op {
	case "always":
		return append([]inventoryEntryDoc(nil), entries...), nil
	case "any", "all":
		xs, ok := m["selectors"].([]any)
		if !ok || len(xs) == 0 {
			return nil, fmt.Errorf("selector.%s requires selectors", op)
		}
		var out []inventoryEntryDoc
		for _, x := range xs {
			got, e := denominatorEval(entries, x)
			if e != nil {
				return nil, e
			}
			kept := got[:0]
			for _, item := range got {
				if !denominatorOversize(item.Digest) {
					kept = append(kept, item)
				}
			}
			got = kept
			if op == "all" && len(got) == 0 {
				return []inventoryEntryDoc{}, nil
			}
			out = append(out, got...)
		}
		return dedupInventoryEntries(out), nil
	case "anyPath":
		patterns, present := m["patterns"]
		if !present {
			patterns = m["paths"]
		}
		ps, e := denominatorStrings(patterns, "selector.patterns", true)
		if e != nil {
			return nil, e
		}
		var out []inventoryEntryDoc
		for _, x := range entries {
			for _, p := range ps {
				if denominatorGlob(p, x.Path) {
					out = append(out, x)
					break
				}
			}
		}
		return out, nil
	case "paths":
		ps, e := denominatorStrings(m["paths"], "selector.paths", true)
		if e != nil {
			return nil, e
		}
		set := map[string]bool{}
		for _, p := range ps {
			set[normalizeInventoryPath(p)] = true
		}
		var out []inventoryEntryDoc
		for _, x := range entries {
			if set[x.Path] {
				out = append(out, x)
			}
		}
		return out, nil
	case "anyExtension":
		xs, e := denominatorStrings(m["extensions"], "selector.extensions", false)
		if e != nil {
			return nil, e
		}
		set := map[string]bool{}
		for _, x := range xs {
			set[strings.ToLower(strings.TrimPrefix(x, "."))] = true
		}
		var out []inventoryEntryDoc
		for _, x := range entries {
			ext := denominatorExtension(x.Path)
			if ext != "" && set[strings.ToLower(strings.TrimPrefix(ext, "."))] {
				out = append(out, x)
			}
		}
		return out, nil
	case "anyDependency":
		return denominatorDependency(entries, m["names"], false)
	case "anyDependencyGroup":
		return denominatorDependency(entries, m["patterns"], true)
	case "anyPackageScript":
		return denominatorScripts(entries, m["names"])
	case "sourceFilesAtLeast":
		n := 1
		if f, ok := denominatorCount(m["count"]); ok {
			n = f
		}
		var src []inventoryEntryDoc
		for _, x := range entries {
			if x.SourceFile {
				src = append(src, x)
			}
		}
		if len(src) >= n {
			return src, nil
		}
		return []inventoryEntryDoc{}, nil
	case "confirmedSecurityFinding":
		if _, present := m["paths"]; !present || len(anySlice(m["paths"])) == 0 {
			return []inventoryEntryDoc{}, nil
		}
		return denominatorEval(entries, map[string]any{"op": "paths", "paths": m["paths"]})
	case "securityCandidatesSelected":
		return nil, fmt.Errorf("unsupported provider selector operation: %s", op)
	default:
		return nil, fmt.Errorf("unsupported provider selector operation: %s", op)
	}
}

func denominatorExtension(p string) string {
	name := p
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.LastIndexByte(name, '.'); i <= 0 {
		return ""
	} else {
		return name[i:]
	}
}

func denominatorStrings(v any, name string, nonempty bool) ([]string, error) {
	xs, ok := v.([]any)
	if !ok || nonempty && len(xs) == 0 {
		return nil, fmt.Errorf("%s must be an array", name)
	}
	out := make([]string, len(xs))
	for i, x := range xs {
		s, ok := x.(string)
		if !ok || nonempty && normalizeInventoryPath(s) == "" {
			return nil, fmt.Errorf("%s must contain strings", name)
		}
		out[i] = s
	}
	return out, nil
}
func denominatorDependency(es []inventoryEntryDoc, v any, group bool) ([]inventoryEntryDoc, error) {
	xs, e := denominatorStrings(v, "selector.names", false)
	if e != nil {
		return nil, e
	}
	var out []inventoryEntryDoc
	for _, x := range es {
		for _, d := range x.Dependencies {
			for _, n := range xs {
				if (!group && d == n) || (group && strings.IndexByte(d, ':') > 0 && strings.IndexByte(d, ':') < len(d)-1 && denominatorGlob(n, strings.SplitN(d, ":", 2)[0])) {
					out = append(out, x)
					goto next
				}
			}
		}
	next:
	}
	if len(out) == 0 {
		return out, nil
	}
	var src []inventoryEntryDoc
	for _, x := range es {
		if x.SourceFile {
			src = append(src, x)
		}
	}
	if len(src) > 0 {
		return src, nil
	}
	return out, nil
}
func denominatorScripts(es []inventoryEntryDoc, v any) ([]inventoryEntryDoc, error) {
	xs, e := denominatorStrings(v, "selector.names", false)
	if e != nil {
		return nil, e
	}
	set := map[string]bool{}
	for _, x := range xs {
		set[x] = true
	}
	var out []inventoryEntryDoc
	for _, x := range es {
		for _, s := range x.PackageScripts {
			if set[s] {
				out = append(out, x)
				break
			}
		}
	}
	if len(out) == 0 {
		return out, nil
	}
	var src []inventoryEntryDoc
	for _, x := range es {
		if x.SourceFile {
			src = append(src, x)
		}
	}
	if len(src) > 0 {
		return src, nil
	}
	return out, nil
}
func dedupInventoryEntries(es []inventoryEntryDoc) []inventoryEntryDoc {
	sort.Slice(es, func(i, j int) bool { return es[i].Path < es[j].Path })
	out := es[:0]
	for _, x := range es {
		if len(out) == 0 || out[len(out)-1].Path != x.Path {
			out = append(out, x)
		}
	}
	return out
}
func normalizeInventoryPath(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimPrefix(s, "./")
	return strings.TrimRight(s, "/")
}
func denominatorOversize(d *string) bool {
	return shellOversize(d)
}
func denominatorGlob(pattern, p string) bool {
	pattern = normalizeInventoryPath(pattern)
	p = normalizeInventoryPath(p)
	return denominatorGlobParts(strings.Split(pattern, "/"), strings.Split(p, "/"))
}

// Backtrack to the last wildcard only. Segment wildcards match bytes,
// including '?' in non-ASCII filenames, like inventory.rs.
func denominatorGlobParts(a, b []string) bool {
	i, j, star, mark := 0, 0, -1, 0
	for j < len(b) {
		switch {
		case i < len(a) && a[i] == "**":
			star, mark = i, j
			i++
		case i < len(a) && denominatorGlobSegment(a[i], b[j]):
			i++
			j++
		case star >= 0:
			mark++
			i, j = star+1, mark
		default:
			return false
		}
	}
	for i < len(a) && a[i] == "**" {
		i++
	}
	return i == len(a)
}
func denominatorGlobSegment(a, b string) bool {
	i, j, star, mark := 0, 0, -1, 0
	for j < len(b) {
		switch {
		case i < len(a) && a[i] == '*':
			star, mark = i, j
			i++
		case i < len(a) && (a[i] == '?' || a[i] == b[j]):
			i++
			j++
		case star >= 0:
			mark++
			i, j = star+1, mark
		default:
			return false
		}
	}
	for i < len(a) && a[i] == '*' {
		i++
	}
	return i == len(a)
}
func denominatorDigest(inv string, sel any, es []inventoryEntryDoc) (string, error) {
	if m, ok := sel.(map[string]any); ok && m["op"] == "always" {
		return inv, nil
	}
	if es == nil {
		es = []inventoryEntryDoc{}
	}
	canon, err := canonicalResultJSON(marshalRuntimeJSON([]any{inv, sel, es}))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canon)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
