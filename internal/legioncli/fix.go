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

// runFix classifies repair work and validates sealed remediation plans. Go has
// no setup applier, so --apply fails closed without changing host state.
func runFix(args []string, out, errOut io.Writer, jsonOut bool) int {
	_ = jsonOut // fix output is always JSON, matching the Rust command.
	opts, err := parseFixArgs(args)
	if err != nil {
		fmt.Fprintln(errOut, "legion fix:", err)
		return 2
	}
	if opts.help {
		return writeJSON(out, map[string]any{"__raw": "Usage: legion fix [--apply] [--class <id>] [--client <id>]\n       legion fix --plan <sealed-remediation-plan> [--apply]\nDry-run by default: lists fix classes and their appliers. --apply refuses mutation when setup applier is unavailable. --plan validates a sealed remediation plan; applying it is manual (Alchemist).\n--json is accepted for compatibility; output is always JSON.\n"})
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
	rows := make([]map[string]any, 0, len(classes))
	for _, class := range classes {
		status := "manual"
		if class.Applier {
			status = "planned"
			if class.Detected != nil && !*class.Detected {
				status = "not-detected"
			}
			if opts.apply && (opts.class == "" || opts.class == class.ID) && (class.Detected == nil || *class.Detected) {
				status, failed = "failed", true
			}
		}
		row := map[string]any{"id": class.ID, "description": class.Description, "detected": class.Detected, "evidence": class.Evidence, "status": status, "applier": class.ApplierText, "coveredBy": class.CoveredBy, "manual": class.Manual}
		if status == "failed" {
			row["outcome"] = map[string]any{"status": "failed", "error": "setup repair applier unavailable; refusing mutation"}
		}
		rows = append(rows, row)
	}
	status := "dry-run"
	if opts.apply {
		status = "nothing-to-apply"
		if failed {
			status = "failed"
		}
	}
	code := writeJSON(out, map[string]any{"schemaVersion": 1, "kind": "legion-fix", "dryRun": !opts.apply, "status": status, "mutationApplied": false, "classes": rows})
	if failed {
		return 1
	}
	return code
}

type fixOptions struct {
	apply, help         bool
	class, client, plan string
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
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h":
			o.help = true
		case "--apply":
			o.apply = true
		case "--json":
		case "--class", "--client", "--plan":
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
			}
		default:
			return o, fmt.Errorf("unknown fix argument: %s", args[i])
		}
	}
	if o.plan != "" && (o.class != "" || o.client != "") {
		return o, fmt.Errorf("fix --plan cannot be combined with --class or --client")
	}
	return o, nil
}

func fixClasses(client string) []fixClass {
	applier := "legion setup repair --confirm"
	if client != "" {
		applier = "legion setup repair --client " + client + " --confirm"
	}

	return []fixClass{
		{ID: "projection-repair", Description: "Stale or degraded host projections, MCP registrations and hooks (skills, plugin files, host config entries)", Evidence: "probe with `legion setup status`; repair is idempotent", Applier: true, ApplierText: applier},
		{ID: "duplicate-mcp-registration", Description: "Legion MCP server registered at user scope while the Claude Code plugin already starts it (every tool listed twice)", Evidence: "duplicate registration check unavailable", Applier: true, ApplierText: "legion setup repair --client claude-code --confirm", CoveredBy: nil},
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
