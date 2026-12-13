package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/audit"
	"io"
	"os"
	"strings"
)

// runFix only applies explicitly scoped, ownership-verified Claude repairs.
func runFix(args []string, out, errOut io.Writer, jsonOut bool) int {
	_ = jsonOut // fix output is always JSON, matching the Rust command.
	opts, err := parseFixArgs(args)
	if err != nil {
		fmt.Fprintln(errOut, "legion fix:", err)
		return 2
	}
	if opts.help {
		_, err := io.WriteString(out, "Usage: legion fix [--apply] [--class <id>] [--client <id>] [--claude-config FILE --plugin-root DIR]\n       legion fix --plan <sealed-remediation-plan> [--apply]\nDry-run by default. Claude duplicate repair requires explicit paths; --apply creates a safe backup and removes only Legion-owned mcpServers.legion.\n--json is accepted for compatibility; output is always JSON.\n")
		if err != nil {
			return 1
		}
		return 0
	}
	if opts.plan != "" {
		plan, err := os.ReadFile(opts.plan)
		if err != nil {
			fmt.Fprintln(errOut, "legion fix: cannot read remediation plan:", err)
			return 1
		}
		var value any
		if err := audit.ValidateEvidenceJSON(plan); err != nil {
			fmt.Fprintln(errOut, "legion fix: invalid remediation plan:", err)
			return 2
		}
		dec := json.NewDecoder(bytes.NewReader(plan))
		dec.UseNumber()
		if err := dec.Decode(&value); err != nil {
			fmt.Fprintln(errOut, "legion fix: invalid remediation plan:", err)
			return 1
		}
		obj, ok := value.(map[string]any)
		if !ok {
			fmt.Fprintln(errOut, "legion fix: invalid remediation plan contract")
			return 2
		}
		digest, err := validateRemediationPlan(obj)
		if err != nil {
			fmt.Fprintln(errOut, "legion fix:", err)
			return 2
		}
		actions, _ := obj["actions"].([]any)
		result := map[string]any{"status": "validated", "plan": opts.plan, "planDigest": digest, "actionCount": len(actions), "mutationApplied": false}
		if opts.apply {
			result["status"] = "manual"
			result["manual"] = "sealed remediation plans are applied by the Alchemist, never by this command; run /audit-fix against the frozen report"
		}
		return writeJSON(out, result)
	}
	classes := fixClasses(opts.client)
	if opts.claudeConfig != "" || opts.pluginRoot != "" {
		if opts.claudeConfig == "" || opts.pluginRoot == "" {
			fmt.Fprintln(errOut, "legion fix: --claude-config and --plugin-root must be supplied together")
			return 2
		}
		if opts.client != "" && opts.client != "claude-code" || opts.class != "" && opts.class != "duplicate-mcp-registration" {
			fmt.Fprintln(errOut, "legion fix: Claude paths require the Claude duplicate registration class")
			return 2
		}
		if opts.apply && opts.class == "" {
			fmt.Fprintln(errOut, "legion fix: select --class duplicate-mcp-registration for scoped repair")
			return 2
		}
		probe, err := repairClaudeMCP(opts.claudeConfig, opts.pluginRoot, false)
		if err != nil {
			fmt.Fprintln(errOut, "legion fix:", err)
			return 1
		}
		for i := range classes {
			if classes[i].ID == "duplicate-mcp-registration" {
				classes[i].Detected = boolPtr(probe["status"] == "planned")
				classes[i].Evidence = probe["evidence"]
			}
		}
	}
	if opts.class != "" {
		known := false
		for _, class := range classes {
			if class.ID == opts.class {
				known = true
				break
			}
		}
		if !known {
			ids := make([]string, 0, len(classes))
			for _, class := range classes {
				ids = append(ids, class.ID)
			}
			fmt.Fprintf(errOut, "legion fix: unknown fix class %s; known: %s\n", opts.class, strings.Join(ids, ", "))
			return 2
		}
	}
	failed := false
	mutationApplied := false
	rows := make([]map[string]any, 0, len(classes))
	for _, class := range classes {
		var outcome map[string]any
		status := "manual"
		if opts.apply && class.ID == "projection-repair" && (opts.class == "" || opts.class == class.ID) {
			status, failed = "failed", true
		}
		if class.Applier {
			status = "planned"
			if class.Detected != nil && !*class.Detected {
				status = "not-detected"
			}
			if opts.apply && (opts.class == "" || opts.class == class.ID) && (class.Detected == nil || *class.Detected) {
				if class.ID == "duplicate-mcp-registration" && opts.claudeConfig != "" {
					outcome, err = repairClaudeMCP(opts.claudeConfig, opts.pluginRoot, true)
					if err != nil {
						status, failed = "failed", true
						outcome = map[string]any{"status": "failed", "error": err.Error()}
					} else if outcome["mutationApplied"] == true && outcome["status"] == "applied" {
						status, mutationApplied = "applied", true
					} else {
						status = "nothing-to-apply"
					}
				} else {
					status, failed = "failed", true
				}
			}
		}
		row := map[string]any{"id": class.ID, "description": class.Description, "detected": class.Detected, "evidence": class.Evidence, "status": status, "applier": class.ApplierText, "coveredBy": class.CoveredBy, "manual": class.Manual}
		if outcome != nil {
			row["outcome"] = outcome
		} else if status == "failed" {
			row["outcome"] = map[string]any{"status": "failed", "error": "setup repair applier unavailable; refusing mutation"}
		}
		rows = append(rows, row)
	}
	status := "dry-run"
	if opts.apply {
		status = "nothing-to-apply"
		if mutationApplied {
			status = "applied"
		}
		if failed {
			status = "failed"
		}
	}
	code := writeJSON(out, map[string]any{"schemaVersion": 1, "kind": "legion-fix", "dryRun": !opts.apply, "status": status, "mutationApplied": mutationApplied, "classes": rows})
	if failed {
		return 1
	}
	return code
}

func boolPtr(v bool) *bool { return &v }

type fixOptions struct {
	apply, help                                   bool
	class, client, plan, claudeConfig, pluginRoot string
}
type fixClass struct {
	ID, Description                string
	Detected                       *bool
	Evidence                       any
	Applier                        bool
	ApplierText, CoveredBy, Manual any
}

func parseFixArgs(args []string) (fixOptions, error) {
	var o fixOptions
	seen := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		if seen[args[i]] {
			return o, fmt.Errorf("duplicate option %q", args[i])
		}
		seen[args[i]] = true
		switch args[i] {
		case "--help", "-h":
			o.help = true
		case "--apply":
			o.apply = true
		case "--json":
		case "--class", "--client", "--plan", "--claude-config", "--plugin-root":
			if i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				return o, fmt.Errorf("%s requires a value", args[i])
			}
			i++
			switch args[i-1] {
			case "--class":
				o.class = args[i]
			case "--client":
				o.client = args[i]
			case "--plan":
				o.plan = args[i]
			case "--claude-config":
				o.claudeConfig = args[i]
			case "--plugin-root":
				o.pluginRoot = args[i]
			}
		default:
			return o, fmt.Errorf("unknown fix argument: %s", args[i])
		}
	}
	if o.plan != "" && (o.class != "" || o.client != "" || o.claudeConfig != "" || o.pluginRoot != "") {
		return o, fmt.Errorf("fix --plan cannot be combined with a repair scope")
	}
	return o, nil
}

func fixClasses(client string) []fixClass {
	return []fixClass{
		{ID: "projection-repair", Description: "Stale or degraded host projections, MCP registrations and hooks (skills, plugin files, host config entries)", Evidence: "probe with `legion setup status`; repair is idempotent", Applier: false, Manual: "projection repair unavailable in Go"},
		{ID: "duplicate-mcp-registration", Description: "Legion MCP server registered at user scope while the Claude Code plugin already starts it (every tool listed twice)", Evidence: "explicit --claude-config and --plugin-root are required for detection", Applier: true, ApplierText: "legion setup repair --client claude-code --claude-config FILE --plugin-root DIR --confirm", CoveredBy: nil},
		{ID: "legacy-mcp-binding", Description: "Legacy or conflicting MCP bindings reported by `legion doctor`", Evidence: "see `legion doctor` mcp naming findings", Manual: "legion bind --write (review the preview first)"},
		{ID: "remediation-plan", Description: "Findings from a frozen audit report", Evidence: nil, Manual: "legion fix --plan <sealed-remediation-plan> validates; /audit-fix applies"},
	}
}

func validateRemediationPlan(plan map[string]any) (string, error) {
	version, _ := plan["schemaVersion"].(json.Number)
	kind, _ := plan["kind"].(string)
	if version != "1" || (kind != "legion-remediation-plan" && kind != "legion-sealed-remediation-plan") {
		return "", fmt.Errorf("invalid remediation plan contract")
	}
	if _, ok := plan["actions"].([]any); !ok || plan["binding"] == nil || plan["planDigest"] == nil {
		return "", fmt.Errorf("remediation plan requires binding actions and digest")
	}
	digest, ok := plan["planDigest"].(string)
	if !ok {
		return "", fmt.Errorf("remediation plan requires digest")
	}
	delete(plan, "planDigest")
	b, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	expected, err := audit.CanonicalEvidenceDigest(b)
	if err != nil {
		return "", err
	}
	if digest != expected {
		return "", fmt.Errorf("remediation plan digest mismatch")
	}
	return digest, nil
}
