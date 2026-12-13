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
	switch op {
	case "status", "preview", "capabilities", "repair":
	default:
		fmt.Fprintf(errOut, "legion setup %s: unsupported effect; Go runtime supports status, check, capabilities and explicit Claude repair or preview only\n", op)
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
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintf(errOut, "Usage: legion setup %s [--client CLIENT] [--descriptor FILE] [--claude-config FILE] [--plugin-root DIR] [--confirm]\n", op)
		return 2
	}
	if *action != "" && (op != "preview" || *action != "repair") || op == "preview" && *confirm {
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
		result, err := repairClaudeMCP(*configPath, *pluginRoot, *confirm)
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
	if !confirm {
		return result, nil
	}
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
	if err := os.Rename(tmpPath, configPath); err != nil {
		return nil, fmt.Errorf("cannot atomically replace Claude config: %w", err)
	}
	result["status"], result["mutationApplied"], result["backup"] = "applied", true, backup
	return result, nil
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
