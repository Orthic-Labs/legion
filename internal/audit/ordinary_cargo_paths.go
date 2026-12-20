package audit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// cargo-outdated builds its comparison manifests in another directory and
// silently drops parent-relative path dependencies. Pin those paths to the
// same verified packages in our private staging tree. Never resolve them
// against the live checkout, or rewrite source targets or feature names.
func bindCargoPaths(stage *os.Root, name string) error {
	raw, err := stage.ReadFile(name)
	if err != nil {
		return err
	}
	var doc map[string]any
	if toml.Unmarshal(raw, &doc) != nil {
		return fmt.Errorf("cannot read frozen manifest %q", name)
	}
	// A relative path inside the lockfile's workspace must stay relative.
	// Otherwise the scanner sees a second identity for its copied member.
	workspace := filepath.Dir(name)
	for dir := workspace; ; dir = filepath.Dir(dir) {
		if info, e := stage.Lstat(filepath.Join(dir, "Cargo.lock")); e == nil && info.Mode().IsRegular() {
			workspace = dir
			break
		}
		if dir == "." {
			break
		}
	}
	changed := false
	bind := func(table map[string]any) error {
		for _, entry := range table {
			d, _ := entry.(map[string]any)
			v, ok := d["path"]
			if !ok {
				continue
			}
			rel, ok := v.(string)
			if !ok || rel == "" || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" || strings.HasPrefix(rel, "\\") {
				return errors.New("Cargo path dependency must be local to the frozen tree")
			}
			rel = filepath.Clean(filepath.FromSlash(rel))
			target := filepath.Join(filepath.Dir(name), rel)
			if !filepath.IsLocal(target) {
				return errors.New("Cargo path dependency outside frozen tree")
			}
			info, err := stage.Lstat(filepath.Join(target, "Cargo.toml"))
			if err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("missing frozen Cargo manifest for %q", target)
			}
			within, err := filepath.Rel(workspace, target)
			if err != nil {
				return err
			}
			if !filepath.IsLocal(within) {
				d["path"] = filepath.ToSlash(filepath.Join(stage.Name(), target))
				changed = true
			}
		}
		return nil
	}
	var groups []map[string]any
	add := func(x any) {
		if table, ok := x.(map[string]any); ok {
			groups = append(groups, table)
		}
	}
	add(doc)
	add(doc["workspace"])
	targets, _ := doc["target"].(map[string]any)
	for _, t := range targets {
		add(t)
	}
	for _, group := range groups {
		for _, field := range []string{"dependencies", "dev-dependencies", "dev_dependencies", "build-dependencies", "build_dependencies", "replace"} {
			deps, _ := group[field].(map[string]any)
			if err := bind(deps); err != nil {
				return err
			}
		}
	}
	patches, _ := doc["patch"].(map[string]any)
	for _, p := range patches {
		deps, _ := p.(map[string]any)
		if err := bind(deps); err != nil {
			return err
		}
	}
	if !changed {
		return nil
	}
	updated, err := toml.Marshal(doc)
	var check map[string]any
	if err != nil || toml.Unmarshal(updated, &check) != nil || !reflect.DeepEqual(doc, check) {
		return fmt.Errorf("cannot preserve frozen Cargo manifest %q", name)
	}
	return stage.WriteFile(name, updated, 0600)
}
