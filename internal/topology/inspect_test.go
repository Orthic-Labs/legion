package topology

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSourceIdentityVectors(t *testing.T) {
	if got := digest(M{"z": []any{}, "c": "<>&", "a": "a\\b"}); got != "sha256:55fbad199bbb419a7590fe2263cb6c6eaa1a1a9f6f7b9b8c3e56f34468f38b75" {
		t.Fatalf("canonical digest %q", got)
	}
	if got := targetID("website", "public", []string{"././public\\index.html"}); got != "target:c269f78e4475da8170d2" {
		t.Fatalf("target %s", got)
	}
	c := component("ui", []string{"z", "a"}, []string{"src/components/App.tsx"})
	if c["id"] != "component:8e14b387868c704911e8" {
		t.Fatalf("component %v", c["id"])
	}
}

func TestProjectionOrderingAndCoverage(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		"package.json":     "{\"bin\":{\"z\":\"z.js\",\"a\":\"a.js\"},\"dependencies\":{\"z\":\"1\",\"a\":\"2\"},\"devDependencies\":{\"z\":\"3\",\"b\":\"4\"}}",
		".audit/ignore.js": "", "node_modules/hidden.js": "", ".git/config": "",
		"public/index.html": "", "src/components/App.js": "",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := project(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p["files"], []any{"package.json", "public/index.html", "src/components/App.js"}) ||
		!reflect.DeepEqual(p["entrypoints"], []any{"z.js", "a.js"}) ||
		!reflect.DeepEqual(dependencyNames(p), []string{"z", "a", "b"}) {
		t.Fatalf("projection %#v", p)
	}
	view, err := Inspect(root, "inspect")
	if err != nil {
		t.Fatal(err)
	}
	if view["detail"] != "unknown-stack" || view["complete"] != false {
		t.Fatalf("incorrect precedence: %v", view["detail"])
	}
	artifact := obj(view["artifact"])
	stacks := arr(nested(artifact, "stacks", "stacks"))
	if len(stacks) != 3 || obj(stacks[0])["id"] != "stack:9c924154e8d0c1c92851" || obj(stacks[0])["declaredVersion"] != "3" {
		t.Fatalf("stacks %#v", stacks)
	}
	skeleton := obj(artifact["reportSkeleton"])
	if len(arr(skeleton["targetIds"])) == 0 || len(arr(skeleton["componentIds"])) != 1 || len(arr(skeleton["gaps"])) != 4 {
		t.Fatalf("skeleton %#v", skeleton)
	}
	for _, target := range arr(nested(artifact, "portfolio", "targets")) {
		row := obj(target)
		if !reflect.DeepEqual(row["componentIds"], skeleton["componentIds"]) || !reflect.DeepEqual(row["stackIds"], skeleton["stackIds"]) {
			t.Errorf("unlinked target %#v", row)
		}
		want := row["digest"]
		delete(row, "digest")
		if digest(row) != want {
			t.Errorf("stale target digest for %v", row["id"])
		}
	}
}
