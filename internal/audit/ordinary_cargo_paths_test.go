package audit

import (
	"github.com/pelletier/go-toml/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCargoOutdatedKeepsParentDependencies(t *testing.T) {
	root := t.TempDir()
	const manifest = `[package]
name="app"
version="0.1.0"
[lib]
path = "src/lib.rs"
[features]
images=["store/images"]
[dependencies]
store={path="../store", optional=true}
[target.'cfg(windows)'.build-dependencies.helper]
path = '../helper'
[package.metadata]
path = "../unrelated"
`
	writeTree(t, root, map[string]string{"app/Cargo.toml": manifest, "store/Cargo.toml": "[package]\n", "helper/Cargo.toml": "[package]\n"})
	stage, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer stage.Close()
	name := filepath.Join("app", "Cargo.toml")
	if err := bindCargoPaths(stage, name); err != nil {
		t.Fatal(err)
	}
	raw, err := stage.ReadFile(name)
	var doc map[string]any
	if err != nil || toml.Unmarshal(raw, &doc) != nil {
		t.Fatal("invalid projection", err)
	}
	for _, test := range []struct {
		keys []string
		want string
	}{
		{[]string{"dependencies", "store"}, filepath.ToSlash(filepath.Join(root, "store"))},
		{[]string{"target", "cfg(windows)", "build-dependencies", "helper"}, filepath.ToSlash(filepath.Join(root, "helper"))},
		{[]string{"lib"}, "src/lib.rs"}, {[]string{"package", "metadata"}, "../unrelated"},
	} {
		d, ok := nestedMap(doc, test.keys...)
		if !ok || d["path"] != test.want {
			t.Errorf("%v: %v", test.keys, d)
		}
	}
	if !strings.Contains(string(raw), "store/images") || doc["dependencies"].(map[string]any)["store"].(map[string]any)["optional"] != true {
		t.Fatal("lost feature or optional selector")
	}
	for _, bad := range []string{"../../outside", "../absent", filepath.ToSlash(filepath.Join(root, "store"))} {
		if err := stage.WriteFile(name, []byte(strings.Replace(manifest, "../store", bad, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		if err := bindCargoPaths(stage, name); err == nil {
			t.Errorf("accepted unverified path %q", bad)
		}
	}
	writeTree(t, root, map[string]string{"Cargo.lock": "version = 4\n", "app/Cargo.toml": manifest})
	if err := bindCargoPaths(stage, name); err != nil {
		t.Fatal(err)
	}
	after, err := stage.ReadFile(name)
	if err != nil || string(after) != manifest {
		t.Fatal("changed identity of dependency in same workspace", err)
	}
}
