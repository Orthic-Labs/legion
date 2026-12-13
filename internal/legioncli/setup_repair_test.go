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

func TestClaudeRepairRollbackRejectsDriftAndRestoresSnapshot(t *testing.T) {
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
	write(filepath.Join(plugin, ".mcp.json"), `{"mcpServers":{"legion":{"command":"legion","args":["serve","--stdio"]}}}`)
	const entry = `{"command":"legion","args":["serve","--stdio"],"_legionOwnership":{"owner":"claude-code","generation":"g1","digest":"sha256:3c75cb63aa33922c236d17cd05fe8a4e9a5e4c716d12829f20e0b96711cb220e"}}`
	original := `{"mcpServers":{"legion":` + entry + `}}`
	write(cfg, original)
	repair, err := repairClaudeMCP(cfg, plugin, true)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := json.Marshal(repair["repairReceipt"])
	if err != nil {
		t.Fatal(err)
	}
	receiptPath := filepath.Join(dir, "repair-receipt.json")
	if err := os.WriteFile(receiptPath, receipt, 0600); err != nil {
		t.Fatal(err)
	}
	write(cfg, `{"drift":true}`)
	if _, err := rollbackClaudeMCP(cfg, plugin, receiptPath); err == nil {
		t.Fatal("drifted config accepted")
	}
	if err := os.WriteFile(cfg, []byte(`{"mcpServers":{}}`+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	write(cfg+".legion-backup", original+" ")
	if _, err := rollbackClaudeMCP(cfg, plugin, receiptPath); err == nil {
		t.Fatal("changed backup accepted")
	}
	write(cfg+".legion-backup", original)
	result, err := rollbackClaudeMCP(cfg, plugin, receiptPath)
	if err != nil || result["status"] != "rolled-back" || result["mutationApplied"] != true {
		t.Fatalf("rollback failed: %v %#v", err, result)
	}
	if raw, err := os.ReadFile(cfg); err != nil || string(raw) != original {
		t.Fatalf("snapshot not restored: %s %v", raw, err)
	}
}

func TestRepairLockAllowsRecoveryAfterOwnerExits(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".claude.json")
	lock, err := acquireSetupLifecycleLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := acquireSetupLifecycleLock(path); err == nil {
		other.release()
		t.Fatal("concurrent lock accepted")
	}
	if err := lock.file.Close(); err != nil {
		t.Fatal(err)
	}
	if lock.verify() == nil {
		t.Fatal("closed lock accepted")
	}
	other, err := acquireSetupLifecycleLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.release()
	if err := other.verify(); err != nil {
		t.Fatal(err)
	}
}
