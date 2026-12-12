package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	SchemaVersion  = 2
	Kind           = "legion-provider-registry"
	TopLevelChange = "@registry"
)

type Result struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
	Before  int      `json:"before"`
	After   int      `json:"after"`
}

type snapshot struct {
	top       string
	providers map[string]string
}

func Compare(before, after []byte) (Result, error) {
	prior, err := parse(before)
	if err != nil {
		return Result{}, fmt.Errorf("before: %w", err)
	}
	next, err := parse(after)
	if err != nil {
		return Result{}, fmt.Errorf("after: %w", err)
	}
	result := Result{
		Added:   []string{},
		Removed: []string{},
		Changed: []string{},
		Before:  len(prior.providers),
		After:   len(next.providers),
	}
	for id, canonical := range prior.providers {
		other, ok := next.providers[id]
		if !ok {
			result.Removed = append(result.Removed, id)
		} else if other != canonical {
			result.Changed = append(result.Changed, id)
		}
	}
	for id := range next.providers {
		if _, ok := prior.providers[id]; !ok {
			result.Added = append(result.Added, id)
		}
	}
	if prior.top != next.top {
		result.Changed = append(result.Changed, TopLevelChange)
	}
	sort.Strings(result.Added)
	sort.Strings(result.Removed)
	sort.Strings(result.Changed)
	return result, nil
}

func parse(data []byte) (snapshot, error) {
	if !utf8.Valid(data) {
		return snapshot{}, errors.New("registry is not UTF-8")
	}
	if err := checkSyntax(data); err != nil {
		return snapshot{}, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return snapshot{}, fmt.Errorf("registry must be an object: %w", err)
	}
	if err := requireSchema(top, "registry"); err != nil {
		return snapshot{}, err
	}
	var kind string
	if err := json.Unmarshal(top["kind"], &kind); err != nil || kind != Kind {
		return snapshot{}, fmt.Errorf("kind must be %q", Kind)
	}
	rawProviders, ok := top["providers"]
	if !ok {
		return snapshot{}, errors.New("providers missing")
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(rawProviders, &entries); err != nil {
		return snapshot{}, fmt.Errorf("providers must be an array: %w", err)
	}
	if len(entries) == 0 {
		return snapshot{}, errors.New("providers must contain at least one entry")
	}
	rest := make(map[string]json.RawMessage, len(top))
	for key, value := range top {
		if key != "providers" {
			rest[key] = value
		}
	}
	topCanonical, err := canonical(rest)
	if err != nil {
		return snapshot{}, err
	}
	providers := make(map[string]string, len(entries))
	dependencies := make(map[string][]string, len(entries))
	for index, entry := range entries {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(entry, &fields); err != nil || fields == nil {
			return snapshot{}, fmt.Errorf("provider %d must be an object", index)
		}
		if err := requireSchema(fields, fmt.Sprintf("provider %d", index)); err != nil {
			return snapshot{}, err
		}
		var id string
		if err := json.Unmarshal(fields["id"], &id); err != nil || id == "" || id == TopLevelChange || id != strings.TrimSpace(id) {
			return snapshot{}, fmt.Errorf("provider %d has a missing or invalid id", index)
		}
		if _, dup := providers[id]; dup {
			return snapshot{}, fmt.Errorf("duplicate provider id %q", id)
		}
		var depends []string
		if raw, present := fields["dependsOn"]; present {
			if err := json.Unmarshal(raw, &depends); err != nil || depends == nil {
				return snapshot{}, fmt.Errorf("provider %q dependsOn must be an array of ids", id)
			}
		}
		text, err := canonical(fields)
		if err != nil {
			return snapshot{}, err
		}
		providers[id] = text
		dependencies[id] = depends
	}
	if err := checkDependencies(dependencies); err != nil {
		return snapshot{}, err
	}
	return snapshot{top: topCanonical, providers: providers}, nil
}

func requireSchema(fields map[string]json.RawMessage, label string) error {
	raw, ok := fields["schemaVersion"]
	if !ok {
		return fmt.Errorf("%s schemaVersion missing", label)
	}
	var version int
	if err := json.Unmarshal(raw, &version); err != nil || version != SchemaVersion {
		return fmt.Errorf("%s schemaVersion must be %d", label, SchemaVersion)
	}
	return nil
}

func canonical(fields map[string]json.RawMessage) (string, error) {
	decoded := make(map[string]any, len(fields))
	for key, raw := range fields {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return "", err
		}
		decoded[key] = value
	}
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func checkDependencies(dependencies map[string][]string) error {
	ids := make([]string, 0, len(dependencies))
	for id := range dependencies {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		depends := dependencies[id]
		seen := map[string]bool{}
		for _, dependency := range depends {
			if seen[dependency] {
				return fmt.Errorf("provider %q repeats dependency %q", id, dependency)
			}
			seen[dependency] = true
			if dependency == id {
				return fmt.Errorf("provider %q depends on itself", id)
			}
			if _, ok := dependencies[dependency]; !ok {
				return fmt.Errorf("provider %q depends on unknown provider %q", id, dependency)
			}
		}
	}
	state := make(map[string]int, len(dependencies))
	var visit func(id string) error
	visit = func(id string) error {
		switch state[id] {
		case 1:
			return fmt.Errorf("dependency cycle through %q", id)
		case 2:
			return nil
		}
		state[id] = 1
		for _, dependency := range dependencies[id] {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}

	for _, id := range ids {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

func checkSyntax(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := walk(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("trailing data after registry")
	}
	return nil
}

func walk(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, _ := keyToken.(string)
			if seen[key] {
				return fmt.Errorf("duplicate key %q", key)
			}
			seen[key] = true
			if err := walk(decoder); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := walk(decoder); err != nil {
				return err
			}
		}
	}
	_, err = decoder.Token()
	return err
}
