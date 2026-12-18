package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

var libraryVisibilities = []string{"unconfirmed", "public", "private"}

// validateLibraryPackage checks only the package identity metadata of a full
// library manifest (schema, package and compat). Skills are not inspected.
func validateLibraryPackage(raw []byte) error {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}
	top, dups, err := identityObject(raw)
	if err != nil {
		return &LibraryError{Problems: []string{"manifest: " + err.Error()}}
	}
	for _, k := range dups {
		add("manifest: duplicate key %q", k)
	}
	identityInt(top, "manifest", "schema", libraryManifestSchema, add)

	pkg, ok := identitySection(top, "package", add)
	if ok {
		if kind, ok := identityString(pkg, "package", "kind", add); ok && kind != libraryPackageKind {
			add("package: kind %q, want %q", kind, libraryPackageKind)
		}
		if s, ok := identityString(pkg, "package", "name", add); ok && s != "legion-skills" {
			add("package: name %q, want legion-skills", s)
		}
		if v, ok := identityString(pkg, "package", "version", add); ok && !libraryPackageVersionRE.MatchString(v) {
			add("package: version %q is not MAJOR.MINOR.PATCH with an optional -pre-release", v)
		}
		if v, ok := identityString(pkg, "package", "visibility", add); ok && !slices.Contains(libraryVisibilities, v) {
			add("package: visibility %q, want one of %s", v, strings.Join(libraryVisibilities, ", "))
		}
		if s, ok := identityString(pkg, "package", "stand_in", add); ok && s != "membrane-library-format" {
			add("package: stand_in %q, want membrane-library-format", s)
		}
		identityNullableString(pkg, "package", "source_commit", add)
	}

	compat, ok := identitySection(top, "compat", add)
	if ok {
		identityInt(compat, "compat", "manifest_schema", libraryManifestSchema, add)
		identityNullableHostSchema(compat, add)
	}

	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return &LibraryError{Problems: slices.Compact(problems)}
}

func identityObject(data []byte) (map[string]json.RawMessage, []string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, nil, fmt.Errorf("is invalid JSON: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, nil, errors.New("is not a JSON object")
	}
	out := make(map[string]json.RawMessage)
	var dups []string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, fmt.Errorf("is invalid JSON: %w", err)
		}
		key, _ := keyTok.(string)
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, nil, fmt.Errorf("is invalid JSON: %w", err)
		}
		if _, seen := out[key]; seen {
			dups = append(dups, key)
			continue
		}
		out[key] = val
	}
	if _, err := dec.Token(); err != nil {
		return nil, nil, fmt.Errorf("is invalid JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("has data after the top-level object")
	}
	return out, dups, nil
}

func identityIsNull(v json.RawMessage) bool {
	return string(bytes.TrimSpace(v)) == "null"
}

func identitySection(parent map[string]json.RawMessage, key string, add func(string, ...any)) (map[string]json.RawMessage, bool) {
	raw, ok := parent[key]
	if !ok {
		add("manifest: %s is missing", key)
		return nil, false
	}
	if identityIsNull(raw) {
		add("manifest: %s is null", key)
		return nil, false
	}
	obj, dups, err := identityObject(raw)
	if err != nil {
		add("manifest: %s %s", key, err.Error())
		return nil, false
	}
	for _, d := range dups {
		add("%s: duplicate key %q", key, d)
	}
	return obj, true
}

func identityString(obj map[string]json.RawMessage, section, key string, add func(string, ...any)) (string, bool) {
	raw, ok := obj[key]
	if !ok {
		add("%s: %s is missing", section, key)
		return "", false
	}
	if identityIsNull(raw) {
		add("%s: %s is null", section, key)
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		add("%s: %s is not a string", section, key)
		return "", false
	}
	if strings.TrimSpace(s) == "" || s != strings.TrimSpace(s) {
		add("%s: %s is empty or padded", section, key)
		return "", false
	}
	return s, true
}

func identityNullableString(obj map[string]json.RawMessage, section, key string, add func(string, ...any)) {
	raw, ok := obj[key]
	if !ok {
		add("%s: %s is missing", section, key)
		return
	}
	if identityIsNull(raw) {
		return
	}
	identityString(obj, section, key, add)
}

func identityInt(obj map[string]json.RawMessage, section, key string, want int, add func(string, ...any)) {
	raw, ok := obj[key]
	if !ok {
		add("%s: %s is missing", section, key)
		return
	}
	if identityIsNull(raw) {
		add("%s: %s is null", section, key)
		return
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		add("%s: %s is not an integer", section, key)
		return
	}
	if n != want {
		add("%s: %s %d, want %d", section, key, n, want)
	}
}

func identityNullableHostSchema(compat map[string]json.RawMessage, add func(string, ...any)) {
	raw, ok := compat["min_host_schema"]
	if !ok {
		add("compat: min_host_schema is missing")
		return
	}
	if identityIsNull(raw) {
		return
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil || n < 1 {
		add("compat: min_host_schema is not null or a positive integer")
	}
}
