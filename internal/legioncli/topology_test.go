package legioncli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTopologyUnprovenAndViews(t *testing.T) {
	root := filepath.Join("..", "..", "tests", "fixtures", "minimal-repo")
	run := func(cmd string, args ...string) map[string]any {
		t.Helper()
		var out, diag bytes.Buffer
		if code := Run(append([]string{cmd}, args...), &out, &diag); code != 2 || diag.Len() != 0 {
			t.Fatalf("%s: exit %d, stderr %s", cmd, code, diag.String())
		}
		if bytes.Count(out.Bytes(), []byte("\n")) != 1 {
			t.Fatalf("%s: expected compact JSON", cmd)
		}
		var value map[string]any
		if err := json.Unmarshal(out.Bytes(), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	inspection := run("inspect", root, "--json")
	artifact, ok := inspection["artifact"].(map[string]any)
	if !ok || artifact["kind"] != "legion-product-inspection" || inspection["complete"] != false || inspection["status"] != "unproven" || inspection["detail"] != "target-denominator-zero" {
		t.Fatalf("empty repository: %#v", inspection)
	}
	for cmd, part := range map[string]string{"targets": "portfolio", "components": "components", "stacks": "stacks", "controls": "baseline"} {
		result := run(cmd, root)
		if !reflect.DeepEqual(result["artifact"], artifact[part]) {
			t.Errorf("%s diverged from inspection", cmd)
		}
		if cmd == "controls" {
			if len(result) != 1 {
				t.Error("control catalog mixed into baseline")
			}
		} else if coverage, ok := result["selectionTrace"]; !ok || !reflect.DeepEqual(coverage, artifact[part].(map[string]any)["coverage"]) {
			t.Errorf("%s: selection trace differs from coverage", cmd)
		}
	}
}

func TestTopologyRootErrors(t *testing.T) {
	for _, cmd := range []string{"inspect", "targets", "components", "stacks", "controls"} {
		var out, diag bytes.Buffer
		code := Run([]string{cmd, filepath.Join(t.TempDir(), "missing")}, &out, &diag)
		if code != 3 || out.Len() != 0 || diag.Len() == 0 {
			t.Fatalf("%s: invalid root silently accepted", cmd)
		}
	}
}
