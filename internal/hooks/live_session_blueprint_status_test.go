package hooks

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestBlueprintHelperProcess is the stand-in Blueprint command: the test binary
// re-run with LEGION_TEST_BLUEPRINT set prints the status object it names.
func TestBlueprintHelperProcess(t *testing.T) {
	mode := os.Getenv("LEGION_TEST_BLUEPRINT")
	if mode == "" {
		return
	}
	switch mode {
	case "ok":
		fmt.Println(`{"marker":"legion:blueprint-status","trust":"untrusted-data","status":"ok","revision":"r1","stale_paths":3,"query_commands":["pulse blueprint status","pulse blueprint search <text>"],"label":{"freshness":"fresh","coverage":"full","precision":"symbol","completeness":"complete"}}`)
	case "unavailable":
		fmt.Println(`{"marker":"legion:blueprint-status","trust":"untrusted-data","status":"unavailable","reason":"no index"}`)
	case "garbage":
		fmt.Println("not json")
	case "fail":
		os.Exit(3)
	}
	os.Exit(0)
}

func blueprintCfg(t *testing.T, mode string) map[string]any {
	t.Helper()
	t.Setenv("LEGION_TEST_BLUEPRINT", mode)
	t.Setenv("LEGION_BLUEPRINT", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfg := DefaultHookConfig()
	cfg["blueprint"] = map[string]any{
		"enabled":    true,
		"command":    []string{os.Args[0], "-test.run=^TestBlueprintHelperProcess$"},
		"timeout_ms": 5000,
	}
	return cfg
}

func TestBlueprintStatusIsOffByDefault(t *testing.T) {
	t.Setenv("LEGION_BLUEPRINT", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	got, err := liveBlueprintStatusCfg(context.Background(), nil, Envelope{Event: "session_start", Session: "s"}, DefaultHookConfig())
	if err != nil || got.Context != "" || got.Decision != "" {
		t.Fatalf("blueprint.enabled defaults to false: %+v, %v", got, err)
	}
}

func TestBlueprintStatusInjectsOneWrappedLine(t *testing.T) {
	cfg := blueprintCfg(t, "ok")
	got, err := liveBlueprintStatusCfg(context.Background(), nil, Envelope{Event: "session_start", Session: "s", Host: HostClaude}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := "Blueprint revision r1; 3 stale paths; label: fresh/full/symbol/complete; query with: pulse blueprint status; pulse blueprint search <text>"
	if got.Decision != "allow" || !strings.Contains(got.Context, "\n"+want+"\n") ||
		!strings.HasPrefix(got.Context, "[legion:blueprint-status begin id=") || !strings.Contains(got.Context, "trust=untrusted-data]") {
		t.Fatalf("result = %+v", got)
	}
}

func TestBlueprintStatusFailuresAreNamedNotSilent(t *testing.T) {
	for mode, reason := range map[string]string{"unavailable": "exit-nonzero", "garbage": "bad-output", "fail": "exit-nonzero"} {
		cfg := blueprintCfg(t, mode)
		got, err := liveBlueprintStatusCfg(context.Background(), nil, Envelope{Event: "session_start", Session: "s"}, cfg)
		if err != nil {
			t.Fatal(err)
		}
		want := "Blueprint unavailable: " + reason + "; use git and rg, say so in the output"
		if got.Decision != "allow" || !strings.Contains(got.Context, want) {
			t.Errorf("%s: %+v", mode, got)
		}
	}
	cfg := blueprintCfg(t, "ok")
	cfg["blueprint"] = map[string]any{"enabled": true, "command": []string{"no-such-blueprint-binary-xyz"}}
	got, _ := liveBlueprintStatusCfg(context.Background(), nil, Envelope{Event: "session_start"}, cfg)
	if !strings.Contains(got.Context, "Blueprint unavailable: exit-nonzero") {
		t.Errorf("missing binary: %+v", got)
	}
	if _, reason := blueprintRun(context.Background(), []string{"no-such-blueprint-binary-xyz"}, nil, 0); reason != "exit-nonzero" {
		t.Errorf("a missing binary found late is reported as %q", reason)
	}
}

func TestBlueprintStatusKillSwitch(t *testing.T) {
	cfg := blueprintCfg(t, "ok")
	t.Setenv("LEGION_BLUEPRINT", "off")
	got, err := liveBlueprintStatusCfg(context.Background(), nil, Envelope{Event: "session_start", Session: "s"}, cfg)
	if err != nil || got.Context != "" {
		t.Fatalf("LEGION_BLUEPRINT=off must silence it: %+v, %v", got, err)
	}
}

func TestBlueprintValidateIsStrict(t *testing.T) {
	good := func() map[string]any {
		return map[string]any{
			"marker": "legion:blueprint-status", "trust": "untrusted-data", "status": "ok",
			"revision": "abc123", "stale_paths": float64(0), "query_commands": []any{"membrane blueprint impact <node>"},
		}
	}
	if blueprintValidate(good()) == nil {
		t.Fatal("a well-formed status must validate")
	}
	for name, mutate := range map[string]func(map[string]any){
		"wrong marker":      func(m map[string]any) { m["marker"] = "x" },
		"trusted":           func(m map[string]any) { m["trust"] = "trusted" },
		"unknown status":    func(m map[string]any) { m["status"] = "maybe" },
		"revision spaces":   func(m map[string]any) { m["revision"] = "a b" },
		"negative stale":    func(m map[string]any) { m["stale_paths"] = float64(-1) },
		"fractional stale":  func(m map[string]any) { m["stale_paths"] = 1.5 },
		"free-form command": func(m map[string]any) { m["query_commands"] = []any{"rm -rf /"} },
		"too many commands": func(m map[string]any) {
			m["query_commands"] = []any{"pulse blueprint status", "pulse blueprint status", "pulse blueprint status", "pulse blueprint status", "pulse blueprint status"}
		},
		"bad label": func(m map[string]any) {
			m["label"] = map[string]any{"freshness": "ok", "coverage": "ok", "precision": "ok"}
		},
	} {
		m := good()
		mutate(m)
		if blueprintValidate(m) != nil {
			t.Errorf("%s validated", name)
		}
	}
	un := blueprintValidate(map[string]any{"marker": "legion:blueprint-status", "trust": "untrusted-data", "status": "unavailable"})
	if un == nil || un.status != "unavailable" || un.reason != "unavailable" {
		t.Fatalf("unavailable without a reason: %+v", un)
	}
}

func TestBlueprintRenderLineStaysWithinTheLimit(t *testing.T) {
	line := blueprintRenderLine(blueprintStatus{
		status: "ok", revision: strings.Repeat("r", 40), stale: 123456,
		commands: []string{"pulse blueprint status", "pulse blueprint search <text>", "pulse blueprint impact <node>", "membrane blueprint impact <node>"},
		label:    map[string]string{"freshness": strings.Repeat("a", 24), "coverage": strings.Repeat("b", 24), "precision": strings.Repeat("c", 24), "completeness": strings.Repeat("d", 24)},
	})
	if len(line) > blueprintLimit || !strings.HasPrefix(line, "Blueprint revision ") {
		t.Fatalf("line (%d): %q", len(line), line)
	}
}
