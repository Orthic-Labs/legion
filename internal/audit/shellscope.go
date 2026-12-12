package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sources mirrored here:
//   engine/crates/legion-audit/src/inventory.rs
//     InventoryEntry and InventoryEnvelope lines 18-42, validation 796-850,
//     denominator_entries 889-1221, anyExtension 997-1030, is_oversize_entry 367-382,
//     normalize_selector 1236-1290
//   engine/crates/legion-audit/src/snapshot.rs valid_blob_digest line 49
//   src/registry/providers.json security.scanner-shellcheck selector line 6929

const shellOversizeBytes = 32 * 1024 * 1024

var (
	ErrShellInventory   = errors.New("shell scope inventory invalid")
	ErrShellSelector    = errors.New("shell scope selector invalid")
	ErrShellUnsupported = errors.New("shell scope selector unsupported")
)

var ShellDefaultSelector = []byte(`{"op":"anyExtension","extensions":["sh","bash","ksh","dash"]}`)

// ShellScopeLimitations lists what a ShellScope result does not prove.
var ShellScopeLimitations = []string{
	"ShellScopeFor is unbound. Use BoundShellScope with an independent inventory digest",
	"denominator digest not computed, compare only the path count and paths",
	"anyPath, anyDependency, anyPackageScript, sourceFilesAtLeast, securityCandidatesSelected and confirmedSecurityFinding are unsupported",
	"the caller must independently authenticate the plan and its selector",
}

type ShellScope struct {
	RepositoryID    string
	Generation      string
	InventoryDigest string
	Paths           []string
	Oversize        []string
	DigestVerified  bool
}

type shellEntry struct {
	path   string
	digest *string
}

type shellInventory struct {
	oversize map[int]bool
	scope    ShellScope
	entries  []shellEntry
}

// ShellScopeFor derives the expected ShellCheck input paths from frozen inventory
// bytes and a frozen provider selector. Any structural doubt returns an error and
// a zero ShellScope, so a caller never sees partial membership.
func ShellScopeFor(inventory, selector []byte) (ShellScope, error) {
	if !utf8.Valid(inventory) || rejectUnpairedEscapes(inventory) != nil {
		return ShellScope{}, fmt.Errorf("%w: invalid Unicode", ErrShellInventory)
	}
	if !utf8.Valid(selector) || rejectUnpairedEscapes(selector) != nil {
		return ShellScope{}, fmt.Errorf("%w: invalid Unicode", ErrShellSelector)
	}
	inv, err := parseShellInventory(inventory)
	if err != nil {
		return ShellScope{}, err
	}
	var sel any
	if err := json.Unmarshal(selector, &sel); err != nil {
		return ShellScope{}, fmt.Errorf("%w: %v", ErrShellSelector, err)
	}
	picked, err := inv.eval(sel)
	if err != nil {
		return ShellScope{}, err
	}
	out := inv.scope
	out.Paths = make([]string, 0, len(picked))
	for _, i := range picked {
		out.Paths = append(out.Paths, inv.entries[i].path)
	}
	if len(inv.oversize) > 0 {
		for i, e := range inv.entries {
			if inv.oversize[i] {
				out.Oversize = append(out.Oversize, e.path)
			}
		}
	}
	return out, nil
}

func shellStrictObject(raw []byte, allowed map[string]bool) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("not an object")
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := kt.(string)
		if !allowed[key] {
			return nil, fmt.Errorf("unknown field %q", key)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("duplicate field %q", key)
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out[key] = bytes.TrimSpace(v)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data")
	}
	return out, nil
}

func shellString(raw json.RawMessage, name string) (string, error) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", fmt.Errorf("%s must be a string", name)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", fmt.Errorf("%s: %v", name, err)
	}
	return s, nil
}

func shellStringList(raw json.RawMessage, name string) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	if len(raw) == 0 || raw[0] != '[' {
		return nil, fmt.Errorf("%s must be an array", name)
	}
	var items []any
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%s: %v", name, err)
	}
	out := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s must contain strings", name)
		}
		out[i] = s
	}
	for i := 1; i < len(out); i++ {
		if out[i-1] > out[i] {
			return nil, fmt.Errorf("%s must be sorted", name)
		}
	}
	return out, nil
}

func parseShellInventory(data []byte) (*shellInventory, error) {
	fail := func(format string, args ...any) (*shellInventory, error) {
		return nil, fmt.Errorf("%w: %s", ErrShellInventory, fmt.Sprintf(format, args...))
	}
	top, err := shellStrictObject(data, map[string]bool{
		"schemaVersion": true, "repositoryId": true, "generation": true, "entries": true, "digest": true,
	})
	if err != nil {
		return fail("%v", err)
	}
	for _, k := range []string{"schemaVersion", "repositoryId", "generation", "entries", "digest"} {
		if _, ok := top[k]; !ok {
			return fail("missing field %q", k)
		}
	}
	var version uint32
	if err := json.Unmarshal(top["schemaVersion"], &version); err != nil || version != 1 {
		return fail("unsupported inventory schema")
	}
	inv := &shellInventory{}
	if inv.scope.RepositoryID, err = shellString(top["repositoryId"], "repositoryId"); err != nil {
		return fail("%v", err)
	}
	if inv.scope.Generation, err = shellString(top["generation"], "generation"); err != nil {
		return fail("%v", err)
	}
	if inv.scope.InventoryDigest, err = shellString(top["digest"], "digest"); err != nil {
		return fail("%v", err)
	}
	if strings.TrimSpace(inv.scope.RepositoryID) == "" || strings.TrimSpace(inv.scope.Generation) == "" {
		return fail("repository and generation are required")
	}
	raw := top["entries"]
	if len(raw) == 0 || raw[0] != '[' {
		return fail("entries must be an array")
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return fail("entries: %v", err)
	}
	allowed := map[string]bool{
		"path": true, "symbols": true, "dependencies": true, "packageScripts": true, "sourceFile": true, "digest": true,
	}
	for _, item := range items {
		obj, err := shellStrictObject(item, allowed)
		if err != nil {
			return fail("entry: %v", err)
		}
		if _, ok := obj["path"]; !ok {
			return fail("entry missing path")
		}
		path, err := shellString(obj["path"], "path")
		if err != nil {
			return fail("%v", err)
		}
		if err := shellCheckPath(path); err != nil {
			return fail("%v", err)
		}
		for _, k := range []string{"symbols", "dependencies", "packageScripts"} {
			if _, err := shellStringList(obj[k], k); err != nil {
				return fail("%s: %v", path, err)
			}
		}
		if v, ok := obj["sourceFile"]; ok && string(v) != "true" && string(v) != "false" {
			return fail("%s: sourceFile must be a boolean", path)
		}
		e := shellEntry{path: path}
		if v, ok := obj["digest"]; ok && string(v) != "null" {
			d, err := shellString(v, "digest")
			if err != nil {
				return fail("%s: %v", path, err)
			}
			e.digest = &d
		}
		if n := len(inv.entries); n > 0 && inv.entries[n-1].path >= path {
			return fail("inventory paths must be sorted and unique")
		}
		inv.entries = append(inv.entries, e)
	}
	return inv, nil
}

func shellCheckPath(p string) error {
	if strings.TrimSpace(p) == "" {
		return errors.New("inventory paths must be non-empty")
	}
	parts := strings.Split(p, "/")
	if strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") || strings.HasSuffix(parts[0], ":") {
		return fmt.Errorf("inventory path is not canonical: %s", p)
	}
	for _, c := range parts {
		if c == "" || c == "." || c == ".." {
			return fmt.Errorf("inventory path is not canonical: %s", p)
		}
	}
	return nil
}

func shellOversize(digest *string) bool {
	if digest == nil {
		return false
	}
	rest, ok := strings.CutPrefix(*digest, "oversize:")
	if !ok {
		return false
	}
	size, blob, ok := strings.Cut(rest, ":")
	if !ok {
		return false
	}
	size = strings.TrimPrefix(size, "+")
	n, err := strconv.ParseUint(size, 10, 64)
	if err != nil || n <= shellOversizeBytes {
		return false
	}
	format, oid, ok := strings.Cut(blob, ":")
	if !ok {
		return false
	}
	want := map[string]int{"sha1": 40, "sha256": 64}[format]
	if want == 0 || len(oid) != want {
		return false
	}
	for i := 0; i < len(oid); i++ {
		if c := oid[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func shellNormalize(sel any) (string, map[string]any, error) {
	if s, ok := sel.(string); ok {
		switch s {
		case "always":
			return "always", nil, nil
		case "securityCandidatesSelected", "confirmedSecurityFinding":
			return s, nil, fmt.Errorf("%w: %s", ErrShellUnsupported, s)
		}
		return "", nil, fmt.Errorf("%w: compact selector %q", ErrShellSelector, s)
	}
	obj, ok := sel.(map[string]any)
	if !ok {
		return "", nil, fmt.Errorf("%w: selector must be string or object", ErrShellSelector)
	}
	if op, ok := obj["op"].(string); ok {
		if op == "any" || op == "all" {
			if _, ok := obj["selectors"].([]any); !ok {
				return "", nil, fmt.Errorf("%w: %s requires selectors", ErrShellSelector, op)
			}
		}
		return op, obj, nil
	}
	for _, m := range [][3]string{
		{"paths", "anyPath", "patterns"},
		{"ext", "anyExtension", "extensions"},
		{"deps", "anyDependency", "names"},
		{"scripts", "anyPackageScript", "names"},
	} {
		if v, ok := obj[m[0]]; ok {
			return m[1], map[string]any{m[2]: v}, nil
		}
	}
	if _, ok := obj["sourceAtLeast"]; ok {
		return "sourceFilesAtLeast", nil, nil
	}
	for _, op := range []string{"any", "all"} {
		if v, ok := obj[op].([]any); ok {
			return op, map[string]any{"selectors": v}, nil
		}
	}
	return "", nil, fmt.Errorf("%w: no supported operation", ErrShellSelector)
}

func (inv *shellInventory) eval(sel any) ([]int, error) {
	op, obj, err := shellNormalize(sel)
	if err != nil {
		return nil, err
	}
	var picked []int
	switch op {
	case "always":
		for i := range inv.entries {
			picked = append(picked, i)
		}
	case "any", "all":
		nested := obj["selectors"].([]any)
		if len(nested) == 0 {
			return nil, fmt.Errorf("%w: %s requires selectors", ErrShellSelector, op)
		}
		seen := map[int]bool{}
		for _, n := range nested {
			idx, err := inv.eval(n)
			if err != nil {
				return nil, err
			}
			if op == "all" && len(idx) == 0 {
				return nil, nil
			}
			for _, i := range idx {
				seen[i] = true
			}
		}
		for i := range seen {
			picked = append(picked, i)
		}
		sort.Ints(picked)
	case "anyExtension":
		list, ok := obj["extensions"].([]any)
		if !ok {
			return nil, fmt.Errorf("%w: extensions must be an array", ErrShellSelector)
		}
		exts := map[string]bool{}
		for _, item := range list {
			s, ok := item.(string)
			if ok {
				s = shellASCIILower(strings.TrimLeft(s, "."))
			}
			if !ok || s == "" {
				return nil, fmt.Errorf("%w: extensions must contain non-empty strings", ErrShellSelector)
			}
			exts[s] = true
		}
		for i, e := range inv.entries {
			if ext, ok := shellExtension(e.path); ok && exts[shellASCIILower(ext)] {
				picked = append(picked, i)
			}
		}
	default:
		return nil, fmt.Errorf("%w: %s", ErrShellUnsupported, op)
	}
	kept := picked[:0]
	for _, i := range picked {
		if !shellOversize(inv.entries[i].digest) {
			kept = append(kept, i)
		} else {
			if inv.oversize == nil {
				inv.oversize = make(map[int]bool)
			}
			inv.oversize[i] = true
		}
	}
	return kept, nil
}

func shellExtension(p string) (string, bool) {
	name := p[strings.LastIndexByte(p, '/')+1:]
	i := strings.LastIndexByte(name, '.')
	if name == ".." || i <= 0 {
		return "", false
	}
	return name[i+1:], true
}

func shellASCIILower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// BoundShellScope authenticates neither the plan nor its selector. DigestVerified
// records only that the inventory contents match both supplied digests.
func BoundShellScope(inventory, selector []byte, expectedInventoryDigest string) (ShellScope, error) {
	if err := verifyInventoryDigest(inventory, expectedInventoryDigest); err != nil {
		return ShellScope{}, err
	}
	scope, err := ShellScopeFor(inventory, selector)
	if err != nil {
		return ShellScope{}, err
	}
	scope.DigestVerified = true
	return scope, nil
}
