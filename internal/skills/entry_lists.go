package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// compareEntryLists checks the remaining derived fields of a library entry against the source
// SKILL.md, as library_entry in skill-library/tools/manifest.py derives them: id, version, domain,
// paths, triggers, roles, disable_model_invocation, effects and host_requirements. The fields
// compareEntryMetadata covers, and path, digest and files, are not read here.
func compareEntryLists(entry json.RawMessage, source []byte) error {
	fm, legion, err := entryListsTree(source)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil || fields == nil {
		return errors.New("entry is not a JSON object")
	}
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	for _, f := range []struct {
		key  string
		node map[string]any
		path string
	}{{"id", fm, "name"}, {"version", legion, "metadata.legion.version"}, {"domain", legion, "metadata.legion.domain"}} {
		want, ok := f.node[strings.TrimPrefix(f.path, "metadata.legion.")].(string)
		if !ok {
			add(fmt.Errorf("source %s is not a string", f.path))
			continue
		}
		var got string
		if err := entryListsField(fields, f.key, "a string", &got); err != nil {
			add(err)
		} else if got != want {
			add(fmt.Errorf("%s %q differs from source %q", f.key, got, want))
		}
	}
	want, err := entryListsBool(fm, "disable-model-invocation")
	add(err)
	if err == nil {
		var got bool
		if err := entryListsField(fields, "disable_model_invocation", "a boolean", &got); err != nil {
			add(err)
		} else if got != want {
			add(fmt.Errorf("disable_model_invocation %t differs from source %t", got, want))
		}
	}
	for _, f := range []struct {
		key, name string
		node      map[string]any
		required  bool
	}{
		{"paths", "paths", fm, false},
		{"triggers", "metadata.legion.triggers", legion, false},
		{"roles", "metadata.legion.roles", legion, false},
		{"effects", "metadata.legion.effects", legion, true},
		{"host_requirements", "metadata.legion.host_requirements", legion, true},
	} {
		src := strings.TrimPrefix(f.name, "metadata.legion.")
		want, err := entryListsStrings(f.node, src, f.name, f.required)
		if err != nil {
			add(err)
			continue
		}
		got, valid := stringArray(fields[f.key])
		if _, present := fields[f.key]; !present {
			add(fmt.Errorf("entry %s is missing", f.key))
		} else if !valid {
			add(fmt.Errorf("entry %s is not a list of strings", f.key))
		} else if !slices.Equal(got, want) {
			add(fmt.Errorf("%s %q differs from source %q", f.key, got, want))
		}
	}
	return errors.Join(errs...)
}

func entryListsTree(source []byte) (fm, legion map[string]any, err error) {
	if !utf8.Valid(source) {
		return nil, nil, errors.New("source is not valid UTF-8")
	}
	text := strings.ReplaceAll(string(source), "\r\n", "\n")
	if !strings.HasPrefix(text, "---") {
		return nil, nil, errors.New("source has no frontmatter")
	}
	end := strings.Index(text[3:], "\n---")
	if end < 0 {
		return nil, nil, errors.New("source frontmatter is unterminated")
	}
	tree, perr := aliasYAML(text[3 : end+3])
	if perr != nil {
		return nil, nil, fmt.Errorf("source frontmatter: %w", perr)
	}
	meta, _ := tree["metadata"].(map[string]any)
	legion, ok := meta["legion"].(map[string]any)
	if !ok {
		return nil, nil, errors.New("source has no metadata.legion")
	}
	return tree, legion, nil
}

func entryListsBool(node map[string]any, key string) (bool, error) {
	v, ok := node[key]
	if !ok {
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("source %s is not a boolean", key)
	}
	return b, nil
}

func entryListsStrings(node map[string]any, key, name string, required bool) ([]string, error) {
	v, ok := node[key]
	if !ok {
		if required {
			return nil, fmt.Errorf("source %s is missing", name)
		}
		return []string{}, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("source %s is not a list of strings", name)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("source %s is not a list of strings", name)
		}
		out = append(out, s)
	}
	return out, nil
}

func entryListsField(fields map[string]json.RawMessage, key, kind string, dst any) error {
	raw, ok := fields[key]
	if !ok {
		return fmt.Errorf("entry %s is missing", key)
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		return fmt.Errorf("entry %s is not %s", key, kind)
	}
	return nil
}
