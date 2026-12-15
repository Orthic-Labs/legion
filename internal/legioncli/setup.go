package legioncli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
	"github.com/Orthic-Labs/legion/internal/host"
)

// runSetup exposes discovery & explicit, ownership-checked Claude repair.
func runSetup(args []string, out, errOut io.Writer, jsonOut bool) int {
	op := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		op, args = args[0], args[1:]
	}
	if op == "check" {
		op = "status"
	}
	if hostOperationRequested(op, args) {
		return runSetupHosts(op, args, out, errOut, jsonOut)
	}
	switch op {
	case "status", "preview", "capabilities", "repair":
	default:
		fmt.Fprintf(errOut, "legion setup %s: unsupported effect; Go runtime supports status, check, capabilities, install, refresh, uninstall, remove, repair and preview only\n", op)
		return 2
	}
	fs := flag.NewFlagSet("legion setup "+op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	clientID := fs.String("client", "", "restrict output to one supported client")
	descriptorPath := fs.String("descriptor", "", "host descriptor JSON for capability negotiation")
	configPath := fs.String("claude-config", "", "explicit Claude config JSON path (repair only)")
	pluginRoot := fs.String("plugin-root", "", "explicit Claude plugin root (repair only)")
	action := fs.String("action", "", "preview action (repair)")
	confirm := fs.Bool("confirm", false, "confirm repair")
	rollback := fs.Bool("rollback", false, "restore the explicit Claude repair backup")
	repairReceipt := fs.String("repair-receipt", "", "explicit Claude repair receipt JSON path (rollback only)")
	homeFlag := fs.String("home", "", "user home to inspect for host registrations (status)")
	currentFlag := fs.String("current", "", "installed payload root (status)")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintf(errOut, "Usage: legion setup %s [--client CLIENT] [--descriptor FILE] [--claude-config FILE] [--plugin-root DIR] [--home DIR] [--current DIR] [--confirm] [--rollback] [--repair-receipt FILE]\n", op)
		return 2
	}
	if *clientID != "" {
		*clientID = canonicalHostID(*clientID)
	}
	if *action != "" && (op != "preview" || *action != "repair") || op == "preview" && (*confirm || *rollback) {
		fmt.Fprintln(errOut, "legion setup: preview accepts only --action repair without --confirm")
		return 2
	}
	if op == "repair" || op == "preview" {
		if *clientID != "claude-code" {
			fmt.Fprintln(errOut, "legion setup repair: unsupported effect; only Claude MCP duplicate repair is supported")
			return 2
		}
		if *configPath == "" || *pluginRoot == "" {
			fmt.Fprintln(errOut, "legion setup repair: explicit --claude-config and --plugin-root are required; refusing implicit user settings")
			return 2
		}
		if *rollback && op != "repair" {
			fmt.Fprintln(errOut, "legion setup rollback: rollback requires repair operation")
			return 2
		}
		if *rollback && !*confirm {
			fmt.Fprintln(errOut, "legion setup rollback: --confirm is required for rollback")
			return 2
		}
		if *repairReceipt != "" && !*rollback {
			fmt.Fprintln(errOut, "legion setup repair: --repair-receipt requires --rollback")
			return 2
		}
		var result map[string]any
		var err error
		if *rollback {
			result, err = rollbackClaudeMCP(*configPath, *pluginRoot, *repairReceipt)
		} else {
			result, err = repairClaudeMCP(*configPath, *pluginRoot, *confirm)
		}
		if err != nil {
			fmt.Fprintf(errOut, "legion setup repair: %v\n", err)
			return 1
		}
		if op == "preview" {
			result["effects"] = "read-only"
			result["request"] = map[string]any{"action": "repair", "selector": *clientID, "dry_run": true, "config": *configPath, "pluginRoot": *pluginRoot}
			result["clients"] = []string{*clientID}
			if result["mutations"] == nil {
				result["mutations"] = []any{}
				result["backups"] = []any{}
				result["rollback"] = nil
			}
			result["external_qualification"] = map[string]any{"status": "external_qualification_blocked", "missing_evidence": []string{"installed release binding"}}
			raw, e := json.Marshal(result)
			if e != nil {
				return 1
			}
			digest, e := audit.CanonicalEvidenceDigest(raw)
			if e != nil {
				return 1
			}
			result["plan_digest"] = digest
			result["plan_id"] = "repair-" + strings.TrimPrefix(digest, "sha256:")
		}
		result["schemaVersion"] = 1
		result["kind"] = "legion-setup-preview"
		if *confirm {
			result["kind"] = "legion-setup-execution"
		}
		if jsonOut {
			return writeJSON(out, result)
		}
		return writeText(out, result)
	}

	clients := host.Discover(host.EnvironmentEvidence())
	if *clientID != "" {
		found := false
		filtered := make([]host.Client, 0, 1)
		for _, client := range clients {
			if client.ID == *clientID {
				found = true
				filtered = append(filtered, client)
			}
		}
		if !found {
			fmt.Fprintf(errOut, "legion setup: unsupported client %q\n", *clientID)
			return 2
		}
		clients = filtered
	}
	result := map[string]any{
		"schemaVersion": 1,
		"kind":          "legion-setup-status",
		"status":        setupStatus(clients),
		"clients":       clients,
		"effects":       "read-only",
	}
	if op == "status" {
		exe, exeErr := os.Executable()
		home, homeErr := os.UserHomeDir()
		if exeErr == nil {
			if root := updateRootOfProgram(exe); root != "" {
				result["availableRelease"] = updateAvailableRelease(root)
				result["updateSettings"] = updateSettingsReport(root)
			}
		}
		result["projectionStatus"] = "unavailable"
		if exeErr == nil && homeErr == nil {
			if inputs, err := host.InstalledProjectionInputs(exe, home, *clientID); err == nil {
				projections := make([]map[string]any, 0, len(inputs))
				current := len(inputs) > 0
				for _, in := range inputs {
					inspection, inspectErr := host.InspectClientProjection(in)
					if inspectErr != nil {
						inspection = map[string]any{"clientId": in.ClientID, "state": "unavailable", "reason": inspectErr.Error()}
					}
					if inspection["state"] != "current" {
						current = false
					}
					projections = append(projections, inspection)
				}
				result["clientProjections"] = projections
				result["projectionStatus"] = "incomplete"
				if current {
					result["projectionStatus"] = "current"
				}
			} else {
				result["projectionReason"] = err.Error()
			}
		}
		for key, value := range setupHostReport(*clientID, *homeFlag, *currentFlag) {
			result[key] = value
		}
	}
	if op == "capabilities" {
		if *descriptorPath == "" {
			fmt.Fprintln(errOut, "legion setup capabilities: --descriptor is required")
			return 2
		}
		descriptor, err := host.LoadDescriptor(*descriptorPath)
		if err != nil {
			fmt.Fprintf(errOut, "legion setup capabilities: %v\n", err)
			return 1
		}
		caps := make([]host.Capability, 0)
		for _, client := range clients {
			if client.ID != descriptor.ID {
				continue
			}
			negotiated, err := host.Negotiate(client, descriptor, nil)
			if err != nil {
				fmt.Fprintf(errOut, "legion setup capabilities: %v\n", err)
				return 1
			}
			caps = append(caps, negotiated...)
		}
		if len(caps) == 0 {
			fmt.Fprintln(errOut, "legion setup capabilities: descriptor does not match selected client")
			return 2
		}
		result["kind"] = "legion-setup-capabilities"
		result["descriptor"] = descriptor
		result["capabilities"] = caps
	}
	if jsonOut {
		return writeJSON(out, result)
	}
	return writeText(out, result)
}

func repairClaudeMCP(configPath, pluginRoot string, confirm bool) (map[string]any, error) {
	configPath, pluginRoot = filepath.Clean(configPath), filepath.Clean(pluginRoot)
	if !filepath.IsAbs(configPath) || !filepath.IsAbs(pluginRoot) {
		return nil, fmt.Errorf("exact scope requires absolute config and plugin paths")
	}
	if filepath.Base(configPath) != ".claude.json" {
		return nil, fmt.Errorf("unsupported effect; Claude config path must end in .claude.json")
	}
	configInfo, err := os.Lstat(configPath)
	if err != nil {
		return nil, fmt.Errorf("cannot inspect explicit Claude config: %w", err)
	}
	if !configInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("unsupported effect; Claude config is not a regular file")
	}
	pluginInfo, err := os.Lstat(pluginRoot)
	if err != nil || !pluginInfo.IsDir() {
		return nil, fmt.Errorf("unsupported effect; plugin root is not a directory")
	}
	config, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read explicit Claude config: %w", err)
	}
	if err := audit.ValidateEvidenceJSON(config); err != nil {
		return nil, fmt.Errorf("invalid Claude config JSON: %w", err)
	}
	var root map[string]any
	dec := json.NewDecoder(bytes.NewReader(config))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("invalid Claude config JSON: %w", err)
	}
	servers, ok := root["mcpServers"].(map[string]any)
	entry, exists := servers["legion"]
	if !ok || !exists {
		return map[string]any{"status": "nothing-to-apply", "mutationApplied": false, "evidence": []string{"user mcpServers.legion absent"}}, nil
	}
	if !claudePluginStartsMCP(pluginRoot) {
		return nil, fmt.Errorf("unsupported effect; plugin MCP evidence absent, refusing mutation")
	}
	obj, ok := entry.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("unsupported effect; mcpServers.legion is not an object")
	}
	mark, ok := obj["_legionOwnership"].(map[string]any)
	if !ok || len(mark) != 3 || mark["owner"] != "claude-code" || strings.TrimSpace(stringValue(mark["generation"])) == "" || strings.TrimSpace(stringValue(mark["digest"])) == "" {
		return nil, fmt.Errorf("unsupported effect; registration is not proven Legion-owned")
	}
	payload, err := claudeOwnedPayload(config)
	if err != nil || host.DigestBytes(payload) != stringValue(mark["digest"]) {
		return nil, fmt.Errorf("unsupported effect; ownership digest does not match registration payload")
	}
	if !legionServer(obj) {
		return nil, fmt.Errorf("registration is not Legion stdio")
	}
	result := map[string]any{"status": "planned", "mutationApplied": false, "scope": []string{"mcpServers.legion"}, "evidence": []string{"explicit Claude config", "explicit plugin MCP manifest", "owner=claude-code"}}
	updated, err := removeClaudeMCPEntry(config, "legion")
	if err != nil {
		return nil, fmt.Errorf("cannot encode scoped repair: %w", err)
	}
	updated = append(updated, '\n')
	backup := configPath + ".legion-backup"
	result["mutations"] = []any{map[string]any{"target": configPath, "operation": "remove-owned-duplicate", "digest": host.DigestBytes(updated)}}
	result["backups"] = []any{map[string]any{"target": configPath, "snapshot": backup, "digest": host.DigestBytes(config)}}
	result["rollback"] = map[string]any{"generation": mark["generation"], "snapshot": backup, "originalDigest": host.DigestBytes(config)}
	receipt := claudeRepairReceipt{SchemaVersion: 1, Kind: "legion-claude-repair", Operation: "remove-owned-duplicate", ConfigPath: configPath, PluginRoot: pluginRoot, BackupPath: backup, Generation: stringValue(mark["generation"]), OriginalDigest: host.DigestBytes(config), UpdatedDigest: host.DigestBytes(updated), SnapshotDigest: host.DigestBytes(config)}
	result["repairReceipt"] = receipt
	if !confirm {
		return result, nil
	}
	lock, err := acquireSetupLifecycleLock(configPath)
	if err != nil {
		return nil, err
	}
	defer lock.release()
	currentInfo, err := os.Lstat(configPath)
	if err != nil || !os.SameFile(configInfo, currentInfo) {
		return nil, fmt.Errorf("config identity changed; refusing mutation")
	}
	current, err := os.ReadFile(configPath)
	if err != nil || !bytes.Equal(current, config) {
		return nil, fmt.Errorf("config bytes changed; refusing mutation")
	}
	if _, err := os.Lstat(backup); err == nil {
		return nil, fmt.Errorf("safe backup already exists: %s", backup)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("cannot inspect safe backup: %w", err)
	}
	backupFile, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, fmt.Errorf("cannot create safe backup: %w", err)
	}
	if _, err := backupFile.Write(config); err != nil {
		backupFile.Close()
		return nil, fmt.Errorf("cannot write safe backup: %w", err)
	}
	if err := backupFile.Sync(); err != nil {
		backupFile.Close()
		return nil, fmt.Errorf("cannot sync safe backup: %w", err)
	}
	if err := backupFile.Close(); err != nil {
		return nil, fmt.Errorf("cannot create safe backup: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(configPath), ".legion-repair-*")
	if err != nil {
		return nil, fmt.Errorf("cannot create atomic replacement: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("cannot secure atomic replacement: %w", err)
	}
	if _, err := tmp.Write(updated); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("cannot write atomic replacement: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("cannot sync atomic replacement: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("cannot close atomic replacement: %w", err)
	}
	currentInfo, err = os.Lstat(configPath)
	if err != nil || !os.SameFile(configInfo, currentInfo) || !currentInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("config identity changed before replacement")
	}
	current, err = os.ReadFile(configPath)
	if err != nil || !bytes.Equal(current, config) || !claudePluginStartsMCP(pluginRoot) {
		return nil, fmt.Errorf("repair inputs changed before replacement")
	}
	if err := lock.verify(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return nil, fmt.Errorf("cannot atomically replace Claude config: %w", err)
	}
	result["status"], result["mutationApplied"], result["backup"] = "applied", true, backup
	return result, nil
}

func rollbackClaudeMCP(configPath, pluginRoot string, receiptPaths ...string) (map[string]any, error) {
	configPath, pluginRoot = filepath.Clean(configPath), filepath.Clean(pluginRoot)
	if !filepath.IsAbs(configPath) || !filepath.IsAbs(pluginRoot) {
		return nil, fmt.Errorf("exact scope requires absolute config and plugin paths")
	}
	if filepath.Base(configPath) != ".claude.json" {
		return nil, fmt.Errorf("unsupported effect; Claude config path must end in .claude.json")
	}
	if len(receiptPaths) != 1 || strings.TrimSpace(receiptPaths[0]) == "" {
		return nil, fmt.Errorf("explicit repair receipt is required for rollback")
	}
	receiptPath := filepath.Clean(receiptPaths[0])
	if !filepath.IsAbs(receiptPath) {
		return nil, fmt.Errorf("repair receipt path must be absolute")
	}
	receipt, err := readClaudeRepairReceipt(receiptPath)
	if err != nil {
		return nil, err
	}
	if receipt.ConfigPath != configPath || receipt.PluginRoot != pluginRoot || receipt.BackupPath != configPath+".legion-backup" {
		return nil, fmt.Errorf("repair receipt scope does not match explicit config and plugin paths")
	}
	configInfo, err := os.Lstat(configPath)
	if err != nil || !configInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("unsupported effect; Claude config is not a regular file")
	}
	pluginInfo, err := os.Lstat(pluginRoot)
	if err != nil || !pluginInfo.IsDir() || !claudePluginStartsMCP(pluginRoot) {
		return nil, fmt.Errorf("unsupported effect; plugin MCP evidence absent, refusing rollback")
	}
	backup := receipt.BackupPath
	backupInfo, err := os.Lstat(backup)
	if err != nil || !backupInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("rollback snapshot is absent or not a regular file")
	}
	snapshot, err := os.ReadFile(backup)
	if err != nil || audit.ValidateEvidenceJSON(snapshot) != nil {
		return nil, fmt.Errorf("rollback snapshot is invalid")
	}
	if host.DigestBytes(snapshot) != receipt.OriginalDigest || host.DigestBytes(snapshot) != receipt.SnapshotDigest {
		return nil, fmt.Errorf("rollback snapshot digest does not match repair receipt")
	}
	if err := validateClaudeRepairOwnership(snapshot, receipt.Generation); err != nil {
		return nil, err
	}
	current, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read explicit Claude config: %w", err)
	}
	if host.DigestBytes(current) != receipt.UpdatedDigest {
		return nil, fmt.Errorf("current config digest does not match repair receipt")
	}
	updated, err := removeClaudeMCPEntry(snapshot, "legion")
	if err != nil {
		return nil, fmt.Errorf("rollback snapshot is not a JSON object: %w", err)
	}
	updated = append(updated, '\n')
	if !bytes.Equal(current, updated) {
		return nil, fmt.Errorf("config drifted since repair; refusing rollback")
	}
	result := map[string]any{
		"status":          "planned",
		"mutationApplied": false,
		"scope":           []string{"mcpServers.legion"},
		"rollback":        map[string]any{"snapshot": backup, "snapshotDigest": host.DigestBytes(snapshot), "currentDigest": host.DigestBytes(current)},
		"evidence":        []string{"explicit Claude config", "explicit rollback snapshot", "explicit plugin MCP manifest"},
	}
	lock, err := acquireSetupLifecycleLock(configPath)
	if err != nil {
		return nil, err
	}
	defer lock.release()
	tmp, err := os.CreateTemp(filepath.Dir(configPath), ".legion-rollback-*")
	if err != nil {
		return nil, fmt.Errorf("cannot create atomic rollback: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("cannot secure atomic rollback: %w", err)
	}
	if _, err := tmp.Write(snapshot); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("cannot write atomic rollback: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return nil, fmt.Errorf("cannot sync atomic rollback: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("cannot close atomic rollback: %w", err)
	}
	currentInfo, err := os.Lstat(configPath)
	if err != nil || !os.SameFile(configInfo, currentInfo) || !currentInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("config identity changed before rollback")
	}
	current, err = os.ReadFile(configPath)
	if err != nil || !bytes.Equal(current, updated) || !claudePluginStartsMCP(pluginRoot) {
		return nil, fmt.Errorf("rollback inputs changed before replacement")
	}
	if err := lock.verify(); err != nil {
		return nil, err
	}
	if checked, err := os.Lstat(backup); err != nil || !os.SameFile(backupInfo, checked) {
		return nil, fmt.Errorf("rollback backup identity changed")
	}
	if checked, err := os.ReadFile(backup); err != nil || !bytes.Equal(checked, snapshot) {
		return nil, fmt.Errorf("rollback backup changed")
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		return nil, fmt.Errorf("cannot atomically restore Claude config: %w", err)
	}
	result["status"], result["mutationApplied"] = "rolled-back", true
	return result, nil
}

type claudeRepairReceipt struct {
	SchemaVersion  int    `json:"schemaVersion"`
	Kind           string `json:"kind"`
	Operation      string `json:"operation"`
	ConfigPath     string `json:"configPath"`
	PluginRoot     string `json:"pluginRoot"`
	BackupPath     string `json:"backupPath"`
	Generation     string `json:"generation"`
	OriginalDigest string `json:"originalDigest"`
	UpdatedDigest  string `json:"updatedDigest"`
	SnapshotDigest string `json:"snapshotDigest"`
}

func readClaudeRepairReceipt(path string) (claudeRepairReceipt, error) {
	raw, err := verifyRead(path)
	if err != nil {
		return claudeRepairReceipt{}, fmt.Errorf("cannot read repair receipt: %w", err)
	}
	if len(raw) > 1<<20 || audit.ValidateEvidenceJSON(raw) != nil {
		return claudeRepairReceipt{}, fmt.Errorf("invalid repair receipt JSON")
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(raw, &envelope) != nil {
		return claudeRepairReceipt{}, fmt.Errorf("repair receipt must be an object")
	}
	if inner, ok := envelope["repairReceipt"]; ok {
		if string(envelope["status"]) != "\"applied\"" || string(envelope["mutationApplied"]) != "true" {
			return claudeRepairReceipt{}, fmt.Errorf("repair was not applied")
		}
		raw = inner
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var receipt claudeRepairReceipt
	if err := dec.Decode(&receipt); err != nil {
		return claudeRepairReceipt{}, fmt.Errorf("invalid repair receipt: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return claudeRepairReceipt{}, fmt.Errorf("invalid repair receipt: trailing data")
	}
	if receipt.SchemaVersion != 1 || receipt.Kind != "legion-claude-repair" || receipt.Operation != "remove-owned-duplicate" || receipt.Generation == "" || !validRepairDigest(receipt.OriginalDigest) || !validRepairDigest(receipt.UpdatedDigest) || !validRepairDigest(receipt.SnapshotDigest) {
		return claudeRepairReceipt{}, fmt.Errorf("invalid repair receipt fields")
	}
	if !filepath.IsAbs(receipt.ConfigPath) || !filepath.IsAbs(receipt.PluginRoot) || !filepath.IsAbs(receipt.BackupPath) {
		return claudeRepairReceipt{}, fmt.Errorf("invalid repair receipt paths")
	}
	return receipt, nil
}

func validRepairDigest(value string) bool {
	if len(value) != len("sha256:")+64 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	for _, r := range value[len("sha256:"):] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func validateClaudeRepairOwnership(raw []byte, generation string) error {
	var root map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return fmt.Errorf("rollback snapshot is not a JSON object: %w", err)
	}
	servers, ok := root["mcpServers"].(map[string]any)
	if !ok {
		return fmt.Errorf("rollback snapshot lacks mcpServers")
	}
	entry, ok := servers["legion"].(map[string]any)
	if !ok || !legionServer(entry) {
		return fmt.Errorf("rollback snapshot lacks Legion stdio registration")
	}
	mark, ok := entry["_legionOwnership"].(map[string]any)
	if !ok || mark["owner"] != "claude-code" || stringValue(mark["generation"]) != generation {
		return fmt.Errorf("rollback snapshot ownership is not proven")
	}
	payload, err := claudeOwnedPayload(raw)
	if err != nil || host.DigestBytes(payload) != stringValue(mark["digest"]) {
		return fmt.Errorf("rollback snapshot ownership digest is invalid")
	}
	return nil
}

// Keep the file in place. Removing it while contenders have it open could
// create two lock identities. The OS releases the lock even on process death.
type setupLifecycleLock struct {
	file     *os.File
	identity os.FileInfo
}

func (l *setupLifecycleLock) verify() error {
	info, err := os.Lstat(l.file.Name())
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, l.identity) || info.Size() != l.identity.Size() || !info.ModTime().Equal(l.identity.ModTime()) {
		return fmt.Errorf("lifecycle lock changed")
	}
	if _, err := l.file.Stat(); err != nil {
		return fmt.Errorf("lifecycle lock closed")
	}
	return nil
}
func (l *setupLifecycleLock) release() { _ = l.file.Close() }
func acquireSetupLifecycleLock(configPath string) (*setupLifecycleLock, error) {
	return acquireLifecycleFileLock(configPath + ".legion-lock")
}

func acquireLifecycleFileLock(path string) (*setupLifecycleLock, error) {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid lifecycle lock path")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("invalid lifecycle lock file")
	}
	if err := claimSetupLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("cannot acquire lifecycle lock: %w", err)
	}
	lock := &setupLifecycleLock{f, info}
	if err := lock.verify(); err != nil {
		lock.release()
		return nil, err
	}
	return lock, nil
}

func stringValue(value any) string { text, _ := value.(string); return text }

type orderedJSONMember struct {
	key   string
	value json.RawMessage
}

func removeClaudeMCPEntry(raw []byte, wanted string) ([]byte, error) {
	root, err := orderedJSONObject(raw)
	if err != nil {
		return nil, err
	}
	for i := range root {
		if root[i].key != "mcpServers" {
			continue
		}
		servers, err := orderedJSONObject(root[i].value)
		if err != nil {
			return nil, err
		}
		kept := servers[:0]
		for _, member := range servers {
			if member.key != wanted {
				kept = append(kept, member)
			}
		}
		root[i].value = encodeOrderedJSONObject(kept)
	}
	return encodeOrderedJSONObject(root), nil
}

func orderedJSONObject(raw []byte) ([]orderedJSONMember, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("expected JSON object")
	}
	var members []orderedJSONMember
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, err
		}
		name, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("object key is not string")
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, orderedJSONMember{key: name, value: value})
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing data")
	}
	return members, nil
}

func encodeOrderedJSONObject(members []orderedJSONMember) []byte {
	var out []byte
	out = append(out, '{')
	for i, member := range members {
		if i > 0 {
			out = append(out, ',')
		}
		key, _ := json.Marshal(member.key)
		out = append(out, key...)
		out = append(out, ':')
		out = append(out, member.value...)
	}
	return append(out, '}')
}

func claudeOwnedPayload(raw []byte) ([]byte, error) {
	for _, key := range []string{"mcpServers", "legion"} {
		members, err := orderedJSONObject(raw)
		if err != nil {
			return nil, err
		}
		raw = nil
		for _, m := range members {
			if m.key == key {
				raw = m.value
				break
			}
		}
	}
	members, err := orderedJSONObject(raw)
	if err != nil {
		return nil, err
	}
	kept := members[:0]
	for _, m := range members {
		if m.key != "_legionOwnership" {
			kept = append(kept, m)
		}
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, encodeOrderedJSONObject(kept)); err != nil {
		return nil, err
	}
	return compact.Bytes(), nil
}

func legionServer(entry map[string]any) bool {
	command, _ := entry["command"].(string)
	args, ok := entry["args"].([]any)
	return (command == "legion" || command == "legion.exe") && ok && len(args) == 2 && args[0] == "serve" && args[1] == "--stdio"
}

func claudePluginStartsMCP(root string) bool {
	dir, err := os.Lstat(filepath.Join(root, ".claude-plugin"))
	if err != nil || !dir.IsDir() {
		return false
	}
	read := func(name string) map[string]any {
		path := filepath.Join(root, name)
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() {
			return nil
		}
		raw, err := os.ReadFile(path)
		var obj map[string]any
		if err != nil || audit.ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &obj) != nil {
			return nil
		}
		return obj
	}
	manifest := read(filepath.Join(".claude-plugin", "plugin.json"))
	if manifest["name"] != "legion" || manifest["repository"] != "https://github.com/Orthic-Labs/legion" {
		return false
	}
	for _, v := range []map[string]any{manifest, read(".mcp.json")} {
		servers, _ := v["mcpServers"].(map[string]any)
		entry, _ := servers["legion"].(map[string]any)
		if legionServer(entry) {
			return true
		}
	}
	return false
}

func setupStatus(clients []host.Client) string {
	for _, client := range clients {
		if client.Detected {
			return "detected"
		}
	}
	return "unavailable"
}
