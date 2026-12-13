package legioncli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestClaudeRepairRequiresBoundRegistrationAndExactPlugin(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, ".claude.json")
	plugin := filepath.Join(dir, "plugin")
	if err := os.MkdirAll(filepath.Join(plugin, ".claude-plugin"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(plugin, ".claude-plugin", "plugin.json"), `{"name":"legion","repository":"https://github.com/Orthic-Labs/legion"}`)
	const entry = `{"command":"legion","args":["serve","--stdio"],"_legionOwnership":{"owner":"claude-code","generation":"g1","digest":"sha256:3c75cb63aa33922c236d17cd05fe8a4e9a5e4c716d12829f20e0b96711cb220e"}}`
	const original = `{"theme":"dark","mcpServers":{"legion":` + entry + `,"other":{"command":"keep"}}}`
	write(cfg, original)
	mcp := filepath.Join(plugin, ".mcp.json")
	write(mcp, `{"mcpServers":{"legion":{"command":"other","args":["serve","--stdio"]}}}`)
	if _, err := repairClaudeMCP(cfg, plugin, true); err == nil {
		t.Fatal("foreign command accepted")
	}
	write(mcp, `{"mcpServers":{"legion":{"command":"legion","args":["serve","--stdio"]}}}`)
	write(cfg, string(bytes.Replace([]byte(original), []byte("3c75"), []byte("0000"), 1)))
	if _, err := repairClaudeMCP(cfg, plugin, true); err == nil {
		t.Fatal("stale ownership accepted")
	}
	write(cfg, original)
	args := []string{"fix", "--class", "duplicate-mcp-registration", "--claude-config", cfg, "--plugin-root", plugin}
	var out, diag bytes.Buffer
	if Run(args, &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	if raw, err := os.ReadFile(cfg); err != nil || string(raw) != original {
		t.Fatal("dry run changed config")
	}
	out.Reset()
	if Run(append(args, "--apply"), &out, &diag) != 0 {
		t.Fatal(diag.String())
	}
	var result map[string]any
	if json.Unmarshal(out.Bytes(), &result) != nil || result["status"] != "applied" || result["mutationApplied"] != true {
		t.Fatal(out.String())
	}
	if raw, err := os.ReadFile(cfg + ".legion-backup"); err != nil || string(raw) != original {
		t.Fatal("backup mismatch")
	}
	raw, err := os.ReadFile(cfg)
	if err != nil || string(bytes.TrimSpace(raw)) != `{"theme":"dark","mcpServers":{"other":{"command":"keep"}}}` {
		t.Fatalf("wrong scope: %s %v", raw, err)
	}
	if r, err := repairClaudeMCP(cfg, plugin, true); err != nil || r["mutationApplied"] != false {
		t.Fatal("second invocation mutated config")
	}
}
