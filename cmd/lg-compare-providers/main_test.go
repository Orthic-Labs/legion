package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const actualRegistry = "../../src/registry/providers.json"

type comparison struct {
	Before  int
	After   int
	Added   []string
	Removed []string
	Changed []string
}

func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decodeComparison(t *testing.T, stdout string) comparison {
	t.Helper()
	var result comparison
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	return result
}

func changeCount(c comparison) int {
	return len(c.Added) + len(c.Removed) + len(c.Changed)
}

func TestIdenticalRegistryExitsZero(t *testing.T) {
	code, stdout, stderr := runCLI(actualRegistry, actualRegistry)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	result := decodeComparison(t, stdout)
	if result.Before == 0 {
		t.Fatal("Before is zero for the actual registry")
	}
	if result.Before != result.After {
		t.Fatalf("Before %d != After %d for identical inputs", result.Before, result.After)
	}
	if changeCount(result) != 0 {
		t.Fatalf("identical inputs reported changes: %s", stdout)
	}
}

func TestOutputIsStable(t *testing.T) {
	_, first, _ := runCLI(actualRegistry, actualRegistry)
	_, second, _ := runCLI(actualRegistry, actualRegistry)
	if first != second {
		t.Fatal("two runs over the same inputs produced different stdout")
	}
}

func TestChangedRegistryExitsOne(t *testing.T) {
	raw, err := os.ReadFile(actualRegistry)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var providers []json.RawMessage
	if err := json.Unmarshal(doc["providers"], &providers); err != nil {
		t.Fatal(err)
	}
	if len(providers) < 2 {
		t.Fatalf("actual registry has %d providers, need at least 2", len(providers))
	}
	trimmed, err := json.Marshal(map[string]any{
		"schemaVersion": doc["schemaVersion"],
		"kind":          doc["kind"],
		"providers":     providers[:len(providers)-1],
	})
	if err != nil {
		t.Fatal(err)
	}
	after := writeTemp(t, "trimmed.json", trimmed)

	code, stdout, stderr := runCLI(actualRegistry, after)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", code, stderr)
	}
	result := decodeComparison(t, stdout)
	if changeCount(result) == 0 {
		t.Fatalf("changed inputs reported no changes: %s", stdout)
	}
}

func TestMalformedInputExitsTwo(t *testing.T) {
	bad := writeTemp(t, "bad.json", []byte("{not json"))
	code, stdout, stderr := runCLI(actualRegistry, bad)
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if stdout != "" {
		t.Fatalf("stdout %q on invalid input, want empty", stdout)
	}
	if stderr == "" {
		t.Fatal("stderr empty on invalid input")
	}
}

func TestMissingFileExitsTwo(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	if code, _, _ := runCLI(actualRegistry, missing); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestDirectoryInputExitsTwo(t *testing.T) {
	if code, _, _ := runCLI(actualRegistry, t.TempDir()); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestOversizedInputExitsTwo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(maxInputBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := runCLI(actualRegistry, path); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	cases := map[string][]string{
		"no arguments":   {},
		"one file":       {actualRegistry},
		"three files":    {actualRegistry, actualRegistry, actualRegistry},
		"unknown option": {"--bogus", actualRegistry},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runCLI(args...)
			if code != 2 {
				t.Fatalf("exit %d, want 2", code)
			}
			if stdout != "" {
				t.Fatalf("stdout %q on usage error, want empty", stdout)
			}
			if !strings.Contains(stderr, "Usage:") {
				t.Fatalf("stderr lacks usage text: %q", stderr)
			}
		})
	}
}

func TestHelpStatesScope(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		code, stdout, _ := runCLI(flag)
		if code != 0 {
			t.Fatalf("%s: exit %d, want 0", flag, code)
		}
		if !strings.Contains(stdout, "catalog metadata only") {
			t.Fatalf("%s: help lacks scope statement", flag)
		}
		if !strings.Contains(stdout, "no Audit verdict") {
			t.Fatalf("%s: help lacks no-verdict statement", flag)
		}
	}
}
