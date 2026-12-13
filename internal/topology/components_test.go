package topology

import "testing"

func TestExtractComponentsBuildAndUIOrdering(t *testing.T) {
	p := M{"targets": []any{M{"id": "z"}, M{"id": "a"}}}
	r := extractComponents(p, M{
		"files":        []any{"src/components/App.tsx", "vite.config.ts"},
		"buildOutputs": []any{M{"path": `./dist\\app`}},
		"entrypoints":  []any{"x"},
	})
	cs := arr(r["components"])
	if len(cs) != 3 {
		t.Fatalf("components=%d", len(cs))
	}
	if obj(cs[0])["kind"] != "build-sign-release" || obj(cs[0])["evidencePaths"].([]string)[0] != "dist/app" {
		t.Fatalf("build component=%#v", cs[0])
	}
	if obj(r["coverage"])["coveredTargets"] != 2 {
		t.Fatalf("coverage=%#v", r["coverage"])
	}
}

func TestStackAndExternalGraphsPreserveIDs(t *testing.T) {
	p := M{"targets": []any{M{"id": "t"}}}
	c := M{"components": []any{M{"id": "component:x"}}}
	s := buildStackGraph(p, c, M{"dependencies": M{"z": "2", "a": "1"}})
	if len(arr(s["stacks"])) != 2 || str(obj(arr(s["stacks"])[0])["name"]) != "a" {
		t.Fatalf("stacks=%#v", s["stacks"])
	}
	e := discoverExternalSystems(c)
	if len(arr(e["systems"])) != 0 || len(arr(e["componentIds"])) != 1 {
		t.Fatalf("external=%#v", e)
	}
}
