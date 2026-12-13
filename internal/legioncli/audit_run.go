package legioncli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// runAudit reports evidence per provider. Matching one supplied observation
// cannot establish completeness or authenticate the full native provider plan.
func runAudit(args []string, out, errOut io.Writer, jsonOut bool) int {
	root, reportPath, planPath, inventoryPath, expectedPath, shellcheck, timeout, code := providerAuditArgs(args, errOut)
	if code != 0 {
		return code
	}
	root = abs(root)
	paths, err := files(root)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	if len(paths) == 0 {
		fmt.Fprintln(errOut, "legion audit: repository has no files")
		return 1
	}
	scope, err := audit.Classify(paths)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	report := map[string]any{"schemaVersion": 1, "kind": "legion-audit", "repository": map[string]any{"root": root}, "status": "incomplete", "scope": scope, "coverageGaps": []string{}, "providers": []string{"security.scanner-shellcheck"}}
	if planPath == "" || inventoryPath == "" {
		report["coverageGaps"] = []string{"provider-plan-or-inventory-unavailable"}
		report["note"] = "provider execution requires a frozen audit plan and inventory"
		return finishProviderAudit(report, reportPath, out, errOut)
	}
	plan, planErr := os.ReadFile(planPath)
	inventory, inventoryErr := os.ReadFile(inventoryPath)
	if planErr != nil || inventoryErr != nil {
		report["coverageGaps"] = []string{"provider-input-unreadable"}
		report["note"] = "frozen provider inputs could not be read"
		return finishProviderAudit(report, reportPath, out, errOut)
	}
	var expected []byte
	if expectedPath != "" {
		expected, err = os.ReadFile(expectedPath)
		if err != nil {
			report["coverageGaps"] = []string{"provider-comparison-unreadable"}
			return finishProviderAudit(report, reportPath, out, errOut)
		}
	}
	res, runErr := audit.RunShellCheck(context.Background(), audit.ShellRunConfig{Root: root, Plan: plan, Inventory: inventory, ShellCheck: shellcheck, ExpectedJSON: expected, Timeout: timeout})
	if runErr != nil {
		report["coverageGaps"] = []string{"provider-input-rejected"}
		report["note"] = runErr.Error()
		return finishProviderAudit(report, reportPath, out, errOut)
	}
	providerResult := map[string]any{"provider": "security.scanner-shellcheck", "required": true, "applicable": true, "status": shellResultStatus(res), "complete": res.Status == audit.ShellRunMatch, "findings": res.Findings, "coverage": map[string]any{"expected": len(res.Selected), "examined": res.Examined}, "coverageGaps": []string{}, "execution": res}
	gaps := []string{"native-plan-signature-unverified", "full-provider-coverage-unverified"}
	if res.Status != audit.ShellRunMatch {
		providerResult["coverageGaps"] = []string{res.Reason}
		gaps = append(gaps, res.Reason)
	}
	report["coverageGaps"] = gaps
	report["providerResults"] = []any{providerResult}
	return finishProviderAudit(report, reportPath, out, errOut)
}

func shellResultStatus(res audit.ShellRunResult) string {
	switch res.Status {
	case audit.ShellRunMatch:
		if res.Findings > 0 {
			return "candidates"
		}
		return "pass"
	case audit.ShellRunContradictory:
		return "fail"
	default:
		return "unproven"
	}
}

func finishProviderAudit(report map[string]any, reportPath string, out, errOut io.Writer) int {
	if reportPath != "" {
		if err := os.MkdirAll(reportPath, 0o755); err != nil {
			fmt.Fprintln(errOut, "legion audit:", err)
			return 1
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		if err := writeNewReport(filepath.Join(reportPath, "report.json"), append(b, '\n')); err != nil {
			fmt.Fprintln(errOut, "legion audit:", err)
			return 1
		}
		report["out"] = filepath.Join(reportPath, "report.json")
	}
	if writeJSON(out, report) != 0 {
		return 1
	}
	fmt.Fprintln(errOut, "legion audit: incomplete provider coverage")
	return 1
}

func providerAuditArgs(args []string, errOut io.Writer) (root, reportPath, planPath, inventoryPath, expectedPath, shellcheck string, timeout time.Duration, code int) {
	root, shellcheck, timeout = ".", "shellcheck", 5*time.Minute
	seenRoot := false
	seen := make(map[string]bool)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") {
			if seen[arg] {
				fmt.Fprintf(errOut, "legion audit: duplicate option %q\n", arg)
				return "", "", "", "", "", "", 0, 2
			}
			seen[arg] = true
			if i+1 >= len(args) {
				fmt.Fprintf(errOut, "legion audit: %s requires a value\n", arg)
				return "", "", "", "", "", "", 0, 2
			}
			value := args[i+1]
			switch arg {
			case "--out":
				reportPath = value
			case "--plan":
				planPath = value
			case "--inventory":
				inventoryPath = value
			case "--expected":
				expectedPath = value
			case "--shellcheck":
				shellcheck = value
			case "--timeout":
				var e error
				timeout, e = time.ParseDuration(value)
				if e != nil || timeout <= 0 {
					fmt.Fprintln(errOut, "legion audit: invalid --timeout")
					return "", "", "", "", "", "", 0, 2
				}
			default:
				fmt.Fprintf(errOut, "legion audit: unsupported option %q\n", arg)
				return "", "", "", "", "", "", 0, 2
			}
			if value == "" || strings.HasPrefix(value, "-") {
				fmt.Fprintf(errOut, "legion audit: %s requires a value\n", arg)
				return "", "", "", "", "", "", 0, 2
			}
			i++
			continue
		}
		if seenRoot {
			fmt.Fprintln(errOut, "legion audit: expected one repository root")
			return "", "", "", "", "", "", 0, 2
		}
		root, seenRoot = arg, true
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		fmt.Fprintf(errOut, "legion audit: repository root is not a directory: %s\n", root)
		return "", "", "", "", "", "", 0, 1
	}
	return root, reportPath, planPath, inventoryPath, expectedPath, shellcheck, timeout, 0
}
