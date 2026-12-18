package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const providersActualRegistry = "../../src/registry/providers.json"

type providersComparison struct {
	Before  int
	After   int
	Added   []string
	Removed []string
	Changed []string
}

func providersCompareCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runProvidersCompare(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func providersWriteTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func providersDecode(t *testing.T, stdout string) providersComparison {
	t.Helper()
	var result providersComparison
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	return result
}

func providersChangeCount(c providersComparison) int {
	return len(c.Added) + len(c.Removed) + len(c.Changed)
}

func TestProvidersCompareIdenticalRegistryExitsZero(t *testing.T) {
	code, stdout, stderr := providersCompareCLI(providersActualRegistry, providersActualRegistry)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	result := providersDecode(t, stdout)
	if result.Before == 0 {
		t.Fatal("Before is zero for the actual registry")
	}
	if result.Before != result.After {
		t.Fatalf("Before %d != After %d for identical inputs", result.Before, result.After)
	}
	if providersChangeCount(result) != 0 {
		t.Fatalf("identical inputs reported changes: %s", stdout)
	}
}

func TestProvidersCompareOutputIsStable(t *testing.T) {
	_, first, _ := providersCompareCLI(providersActualRegistry, providersActualRegistry)
	_, second, _ := providersCompareCLI(providersActualRegistry, providersActualRegistry)
	if first != second {
		t.Fatal("two runs over the same inputs produced different stdout")
	}
}

func TestProvidersCompareChangedRegistryExitsOne(t *testing.T) {
	raw, err := os.ReadFile(providersActualRegistry)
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
	after := providersWriteTemp(t, "trimmed.json", trimmed)

	code, stdout, stderr := providersCompareCLI(providersActualRegistry, after)
	if code != 1 {
		t.Fatalf("exit %d, want 1; stderr %q", code, stderr)
	}
	result := providersDecode(t, stdout)
	if providersChangeCount(result) == 0 {
		t.Fatalf("changed inputs reported no changes: %s", stdout)
	}
}

func TestProvidersCompareMalformedInputExitsTwo(t *testing.T) {
	bad := providersWriteTemp(t, "bad.json", []byte("{not json"))
	code, stdout, stderr := providersCompareCLI(providersActualRegistry, bad)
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

func TestProvidersCompareMissingFileExitsTwo(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	if code, _, _ := providersCompareCLI(providersActualRegistry, missing); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestProvidersCompareDirectoryInputExitsTwo(t *testing.T) {
	if code, _, _ := providersCompareCLI(providersActualRegistry, t.TempDir()); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestProvidersCompareOversizedInputExitsTwo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(providersCompareMaxBytes + 1); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := providersCompareCLI(providersActualRegistry, path); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

func TestProvidersCompareUsageErrorsExitTwo(t *testing.T) {
	cases := map[string][]string{
		"no arguments":   {},
		"one file":       {providersActualRegistry},
		"three files":    {providersActualRegistry, providersActualRegistry, providersActualRegistry},
		"unknown option": {"--bogus", providersActualRegistry},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := providersCompareCLI(args...)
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

func TestProvidersCompareHelpStatesScope(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		code, stdout, _ := providersCompareCLI(flag)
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
