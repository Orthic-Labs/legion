package legioncli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	report := map[string]any{"schemaVersion": 1, "kind": "legion-audit", "repository": map[string]any{"root": root}, "status": "incomplete", "scope": scope, "coverageGaps": []string{}, "providers": []string{}}
	if planPath == "" || inventoryPath == "" {
		report["coverageGaps"] = []string{"provider-plan-or-inventory-unavailable"}
		report["note"] = "provider execution requires a frozen audit plan and inventory"
		return finishProviderAudit(report, reportPath, out, errOut)
	}
	plan, planErr := verifyRead(planPath)
	inventory, inventoryErr := verifyRead(inventoryPath)
	if planErr != nil || inventoryErr != nil {
		report["coverageGaps"] = []string{"provider-input-unreadable"}
		report["note"] = "frozen provider inputs could not be read"
		return finishProviderAudit(report, reportPath, out, errOut)
	}
	var expected []byte
	if expectedPath != "" {
		expected, err = verifyRead(expectedPath)
		if err != nil {
			report["coverageGaps"] = []string{"provider-comparison-unreadable"}
			return finishProviderAudit(report, reportPath, out, errOut)
		}
	}
	ids, digest, authenticated := frozenAuditProviders(planPath, plan, inventory)
	report["providers"] = ids
	report["planAuthenticated"] = authenticated
	gaps := []string{"full-provider-coverage-unverified"}
	if !authenticated {
		gaps = append(gaps, "native-plan-signature-unverified")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	results := make([]map[string]any, len(ids))
	var workers sync.WaitGroup
	for index, id := range ids {
		row := map[string]any{"provider": id, "complete": false, "status": "unproven", "coverageGaps": []string{"provider-execution-unavailable:" + id}}
		results[index] = row
		switch id {
		case "security.scanner-shellcheck":
			workers.Add(1)
			go func() {
				defer workers.Done()
				cfg := audit.ShellRunConfig{Root: root, Plan: plan, Inventory: inventory, ShellCheck: shellcheck, ExpectedJSON: expected, Timeout: timeout}
				res, runErr := audit.RunShellCheck(ctx, cfg)
				if runErr != nil {
					row["coverageGaps"] = []string{"shellcheck-input-rejected"}
					row["note"] = runErr.Error()
					return
				}
				row["required"], row["applicable"] = true, true
				row["status"], row["complete"] = shellResultStatus(res), res.Status == audit.ShellRunMatch
				row["findings"], row["execution"] = res.Findings, res
				row["coverage"] = map[string]any{"expected": len(res.Selected), "examined": res.Examined}
				row["coverageGaps"] = []string{}
				if res.Status != audit.ShellRunMatch {
					row["coverageGaps"] = []string{res.Reason}
				}
			}()
		case audit.PythonProviderID:
			if !authenticated {
				continue
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				runPythonLint(ctx, root, inventory, digest, row)
			}()
		}
	}
	workers.Wait()
	for _, row := range results {
		if reasons, ok := row["coverageGaps"].([]string); ok {
			gaps = append(gaps, reasons...)
		}
	}
	report["coverageGaps"] = gaps
	report["providerResults"] = results
	return finishProviderAudit(report, reportPath, out, errOut)
}

// Preserve the standalone ShellCheck comparison for legacy plans. Additional
// providers require a signed selection & matching frozen inventory.
func frozenAuditProviders(path string, plan, inventory []byte) ([]string, string, bool) {
	fallback := []string{"security.scanner-shellcheck"}
	key, err := audit.ResolvePlanKey(filepath.Dir(abs(path)), plan)
	defer clear(key)
	if err != nil || audit.VerifySealedPlan(plan, key) != nil {
		return fallback, "", false
	}
	var envelope map[string]json.RawMessage
	var ids []string
	var binding map[string]string
	var repo string
	if json.Unmarshal(plan, &envelope) != nil || json.Unmarshal(envelope["providers"], &ids) != nil || json.Unmarshal(envelope["repository"], &repo) != nil {
		return fallback, "", false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(envelope["binding"], &fields) != nil {
		return fallback, "", false
	}
	binding = map[string]string{}
	for _, field := range []string{"inventoryDigest", "repositoryRevision"} {
		var value string
		if json.Unmarshal(fields[field], &value) != nil || value == "" {
			return fallback, "", false
		}
		binding[field] = value
	}
	scope, err := audit.PythonScopeFor(inventory, binding["inventoryDigest"])
	if err != nil || scope.RepositoryID != repo || scope.Generation != binding["repositoryRevision"] {
		return fallback, "", false
	}
	return ids, binding["inventoryDigest"], true
}

func runPythonLint(ctx context.Context, root string, inventory []byte, digest string, row map[string]any) {
	_, selection, missing, err := audit.PlanPythonFromInventory(inventory, digest, audit.PythonConfigFacts{})
	if err != nil {
		row["coverageGaps"] = []string{"python-inventory-rejected"}
		return
	}
	row["selection"] = selection
	row["missingConfigFacts"] = missing
	gaps := append([]string{"python-provider-coverage-unverified"}, selection.Gaps...)
	row["coverageGaps"] = gaps
	if !selection.Runnable || !selection.Tools["lint"].Planned {
		return
	}
	evidence, err := audit.RunRuff(ctx, root, inventory, digest, "ruff")
	if err != nil {
		row["coverageGaps"] = append(gaps, "python-ruff-execution-unproven")
		row["note"] = err.Error()
		return
	}
	row["execution"] = evidence
	row["findings"] = len(evidence.Findings) + evidence.FindingsTruncated
	row["coverageGaps"] = append(gaps, evidence.Gaps...)
	if len(evidence.Findings) > 0 {
		row["status"] = "candidates"
	}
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
