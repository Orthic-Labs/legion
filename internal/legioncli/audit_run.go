package legioncli

import (
	"context"
	"encoding/json"
	"errors"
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
	if len(args) > 0 {
		switch args[0] {
		case "continue":
			return runAuditContinue(args[1:], out, errOut, jsonOut)
		case "run-reasoning":
			return runAuditReasoning(args[1:], out, errOut, jsonOut)
		case "verify":
			return runVerify(args[1:], out, errOut, jsonOut)
		case "--help", "-h", "help":
			fmt.Fprint(out, auditUsage)
			return 0
		}
	}
	if len(args) > 1 && args[0] == "visual" {
		switch args[1] {
		case "capture", "fetch", "--help", "-h", "help":
			return runAuditVisual(args[1:], out, errOut, jsonOut)
		}
	}
	if len(args) > 0 {
		switch args[0] {
		case "gate":
			return runAuditGate(args[1:], out, errOut, jsonOut)
		case "ingest":
			return runAuditIngest(args[1:], out, errOut, jsonOut)
		case "findings":
			return runAuditFindings(args[1:], out, errOut, jsonOut)
		case "tools":
			if len(args) > 1 {
				return runAuditToolsFetch(args[1:], out, errOut)
			}
			return runAuditTools(out)
		case "units":
			return runAuditUnits(args[1:], out, errOut)
		case "candidates", "adjudicate":
			return runAuditCandidates(args[0], args[1:], out, errOut)
		case "groups":
			return runAuditGroups(args[1:], out, errOut)
		case "challenge":
			return runAuditChallenge(args[1:], out, errOut)
		case "causes":
			return runAuditCauses(args[1:], out, errOut)
		case "report":
			return runAuditReport(args[1:], out, errOut, jsonOut)
		}
	}
	native, args, code := extractNativeAuditOptions(args, errOut)
	if code != 0 {
		return code
	}
	assets := map[audit.JSLinter]string{}
	root, reportPath, planPath, inventoryPath, expectedPath, shellcheck, timeout, code := providerAuditArgsWithAssets(args, errOut, assets)
	if code != 0 {
		return code
	}
	root = abs(root)
	if native.visualSpec != "" && (native.set || planPath != "" || reportPath != "" || expectedPath != "" || inventoryPath != "") {
		fmt.Fprintln(errOut, "legion audit: --visual-spec is only available for an ordinary audit")
		return 2
	}
	if code := native.validateRoute(planPath, reportPath, errOut); code != 0 {
		return code
	}
	if planPath == "" && reportPath != "" {
		return runNativeAudit(root, reportPath, expectedPath, shellcheck, timeout, assets, native, out, errOut)
	}
	if planPath == "" && inventoryPath == "" && expectedPath == "" {
		return runOrdinaryAudit(root, shellcheck, native.visualSpec, timeout, assets, out, errOut, jsonOut)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var providerSelection map[string]any
	var paths []string
	var err error
	var observed struct {
		Generation, Digest string
		Entries            []struct{ Path string }
	}
	if planPath == "" {
		raw, selection, e := audit.ObserveProviderScope(ctx, root, nil, nil)
		if e != nil {
			fmt.Fprintln(errOut, "legion audit: cannot establish provider scope:", e)
			return 1
		}
		if e := json.Unmarshal(raw, &observed); e != nil {
			fmt.Fprintf(errOut, "legion audit: cannot establish filesystem inventory: %v (inventory observation %d bytes)\n", e, len(raw))
			return 1
		}
		providerSelection = selection
		for _, entry := range observed.Entries {
			paths = append(paths, entry.Path)
		}
	} else {
		paths, err = files(root)
	}
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	if len(paths) == 0 {
		fmt.Fprintln(errOut, "legion audit: repository has no files")
		return 1
	}
	scope, err := audit.ClassifyAudit(paths)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	report := map[string]any{"schemaVersion": 1, "kind": "legion-audit", "repository": map[string]any{"root": root}, "status": "incomplete", "scope": scope, "coverageGaps": []string{}, "providers": []string{}}
	if planPath == "" {
		report["providerSelection"] = providerSelection
		report["inventorySource"] = "filesystem"
		report["inventoryGeneration"] = observed.Generation
		report["inventoryDigest"] = observed.Digest
		report["inventoryCount"] = len(observed.Entries)
		report["planAuthenticated"] = false
		report["coverageGaps"] = []string{"provider-plan-unavailable"}
		report["note"] = "provider execution requires a signed audit plan bound to this inventory; pass --out <run-dir> to plan, sign and execute, or --plan with --inventory to execute a signed plan"
		return finishProviderAudit(report, reportPath, out, errOut)
	}
	plan, planErr := verifyRead(planPath)
	var inventory []byte
	var inventoryErr error
	if inventoryPath == "" && planErr == nil {
		inventory, inventoryErr = inventoryForSignedPlan(ctx, root, planPath, plan)
		if inventoryErr != nil {
			report["coverageGaps"] = []string{"frozen-inventory-reconstruction-unverified"}
			report["note"] = inventoryErr.Error()
			return finishProviderAudit(report, reportPath, out, errOut)
		}
		report["inventorySource"] = "reconstructed"
	} else {
		inventory, inventoryErr = verifyRead(inventoryPath)
	}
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
		case "legacy.visual.core", "governance.policy", "governance.capability-ownership", "legacy.infrastructure.internal-suite", "legacy.data.internal-suite", "legacy.accessibility.internal-suite", "legacy.framework.major-suite":
			if !authenticated {
				continue
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				var observed map[string]any
				var e error
				switch id {
				case "legacy.visual.core", "governance.policy", "governance.capability-ownership":
					observed, e = audit.RunArtifactProvider(root, id, plan, inventory, digest)
				default:
					observed, e = audit.RunCandidateSuite(root, id, plan, inventory, digest)
				}
				if e != nil {
					row["coverageGaps"] = []string{id + "-input-rejected"}
					row["note"] = e.Error()
					return
				}
				for k, v := range observed {
					row[k] = v
				}
			}()
		case "docs.contract", "imported.sarif":
			if !authenticated {
				continue
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				analyze := audit.RunDocsContract
				if id == "imported.sarif" {
					analyze = audit.RunImportedSARIF
				}
				observed, e := analyze(root, inventory, digest)
				if e != nil {
					row["coverageGaps"] = []string{id + "-input-rejected"}
					return
				}
				for k, v := range observed {
					row[k] = v
				}
			}()
		case "code.javascript.native":
			if !authenticated {
				continue
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				runJavaScriptLint(ctx, root, inventory, digest, assets, row)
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

// Never downgrade failed authentication to a runnable provider selection.
func frozenAuditProviders(path string, plan, inventory []byte) ([]string, string, bool) {
	fallback := []string{}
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
	runPythonLintWithFacts(ctx, root, inventory, digest, row, audit.PythonConfigFacts{})
}

func runOrdinaryPython(ctx context.Context, env nativeExecEnv, row map[string]any) {
	inventory, digest := env.plan.Inventory, env.plan.InventoryDigest
	runPythonLintWithFacts(ctx, env.root, inventory, digest, row, audit.ReadPythonConfigFacts(env.root, inventory, digest))
	selection, ok := row["selection"].(audit.PythonPlan)
	if !ok || !selection.Runnable {
		return
	}
	targets := audit.ImportPythonTargets(env.gate, inventory, digest, selection)
	row["targetEvidence"] = targets
	gaps := auditStrings(row["coverageGaps"])
	if !selection.Tools["lint"].Planned {
		gaps = selection.Gaps
	}
	var retained []string
	for _, g := range gaps {
		switch g {
		case "python-compile-result-required", "python-type-result-required", "python-test-result-required", "python-package-result-required":
			// Recomputed for each phase from verified gate inputs.
		default:
			retained = append(retained, g)
		}
	}
	row["coverageGaps"] = append(retained, targets.Gaps...)
	attempts, _ := row["attempts"].(int)
	row["attempts"] = attempts + targets.Accepted
	records, _ := row["findingRecords"].([]audit.ResultFinding)
	row["findingRecords"] = append(records, targets.Findings...)
}

func runPythonLintWithFacts(ctx context.Context, root string, inventory []byte, digest string, row map[string]any, facts audit.PythonConfigFacts) {
	_, selection, missing, err := audit.PlanPythonFromInventory(inventory, digest, facts)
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
		gaps = append(gaps, "python-ruff-execution-unproven")
		if errors.Is(err, audit.ErrRuffTool) {
			gaps = append(gaps, "ruff-tool-unavailable")
		}
		row["coverageGaps"] = gaps
		row["note"] = err.Error()
		return
	}
	row["execution"] = evidence
	row["attempts"] = 1
	records := make([]audit.ResultFinding, 0, len(evidence.Findings))
	for _, f := range evidence.Findings {
		records = append(records, toolFinding(audit.PythonProviderID, "ruff", f.Rule, f.Severity, f.Path, f.Message, f.Line))
	}
	row["findingRecords"] = records
	row["findings"] = len(evidence.Findings) + evidence.FindingsTruncated
	if evidence.LintScopeProven {
		gaps = nil
		for _, g := range selection.Gaps {
			if g != "code.python:lint-scope-unproven" {
				gaps = append(gaps, g)
			}
		}
		// Lint proves no compilation, type checking, package or test result.
		for _, id := range []string{"compile", "type", "test", "package"} {
			if selection.Tools[id].Planned {
				gaps = append(gaps, "python-"+id+"-result-required")
			}
		}
	}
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
	return providerAuditArgsWithAssets(args, errOut, map[audit.JSLinter]string{})
}

func providerAuditArgsWithAssets(args []string, errOut io.Writer, assets map[audit.JSLinter]string) (root, reportPath, planPath, inventoryPath, expectedPath, shellcheck string, timeout time.Duration, code int) {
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
			case "--biome-asset", "--oxlint-asset":
				if !filepath.IsAbs(value) {
					fmt.Fprintf(errOut, "legion audit: %s requires an absolute distribution path\n", arg)
					return "", "", "", "", "", "", 0, 2
				}
				assets[audit.JSLinter(strings.TrimSuffix(strings.TrimPrefix(arg, "--"), "-asset"))] = value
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

// Each linter gets a private staging tree. Record results in fixed tool order
// even when the two workers complete out of order.
type jsObservations struct {
	Units    []audit.JSEvidenceResult
	Gaps     []string
	Findings int
	Tool     audit.JSLinter
}

func runJavaScriptLint(ctx context.Context, root string, inventory []byte, digest string, assets map[audit.JSLinter]string, row map[string]any) {
	selection, err := audit.SelectJSNativeFromInventory(inventory, digest)
	if err != nil || !selection.DigestVerified {
		row["coverageGaps"] = []string{"javascript-inventory-rejected"}
		return
	}
	row["selection"] = selection
	gaps := append([]string{"javascript-provider-coverage-unverified"}, selection.Gaps...)
	tools := []audit.JSLinter{audit.JSLinterBiome, audit.JSLinterOxlint}
	results := make([]jsObservations, len(tools))
	var workers sync.WaitGroup
	for i, linter := range tools {
		obs := &results[i]
		obs.Tool = linter
		asset := assets[linter]
		if asset == "" {
			asset = audit.CachedJSDistribution(linter)
		}
		if asset == "" {
			obs.Gaps = []string{string(linter) + "-asset-unavailable"}
			continue
		}
		workers.Add(1)
		go func() {
			defer workers.Done()
			distribution, cleanup, e := audit.ResolveJSDistribution(linter, asset)
			if e != nil {
				obs.Gaps = []string{string(linter) + "-distribution-rejected"}
				return
			}
			defer cleanup()
			cfg := audit.JSRunConfig{Root: root, Inventory: string(inventory), ExpectedInventoryDigest: digest, Linter: linter, Distribution: distribution, ConfigDigest: audit.JSOwnedConfigDigest(linter), MaxFindings: 1000}
			for _, unit := range selection.Units {
				if ctx.Err() != nil {
					obs.Gaps = append(obs.Gaps, string(linter)+"-timeout")
					return
				}
				label := unit.Dir
				if label == "" {
					label = "."
				}
				if unit.ZeroFiles || unit.OverCap || len(unit.Gaps) > 0 {
					obs.Gaps = append(obs.Gaps, string(linter)+"-unit-unavailable:"+label)
					continue
				}
				cfg.PackageDir = unit.Dir
				evidence, runErr := audit.RunJSNative(ctx, cfg)
				obs.Gaps = append(obs.Gaps, evidence.Gaps...)
				if runErr != nil {
					if evidence.ExitCode != nil {
						obs.Units = append(obs.Units, evidence)
					}
					obs.Gaps = append(obs.Gaps, string(linter)+"-execution-unproven:"+label)
					continue
				}
				obs.Units = append(obs.Units, evidence)
				obs.Findings += len(evidence.Findings) + evidence.FindingsTruncated
			}
		}()
	}
	workers.Wait()
	count, attempts := 0, 0
	complete := len(selection.Units) > 0 && len(selection.Unowned) == 0
	records := []audit.ResultFinding{}
	for _, obs := range results {
		count += obs.Findings
		complete = complete && len(obs.Units) == len(selection.Units)
		gaps = append(gaps, obs.Gaps...)
		for _, unit := range obs.Units {
			complete = complete && unit.CoverageProven
			attempts++
			for _, f := range unit.Findings {
				records = append(records, toolFinding("code.javascript.native", string(obs.Tool), f.Rule, f.Severity, f.Path, f.Message, f.Line))
			}
		}
	}
	if complete && len(gaps) == 1 && gaps[0] == "javascript-provider-coverage-unverified" {
		gaps = nil
		row["status"] = "pass"
	}
	row["findingRecords"], row["attempts"] = records, attempts
	if count > 0 {
		row["status"] = "candidates"
	}
	row["execution"], row["findings"], row["coverageGaps"] = results, count, gaps
}

// Inventory reconstruction may only reproduce the exact signed denominator.
func inventoryForSignedPlan(ctx context.Context, root, path string, plan []byte) ([]byte, error) {
	key, err := audit.ResolvePlanKey(filepath.Dir(abs(path)), plan)
	defer clear(key)
	if err != nil || audit.VerifySealedPlan(plan, key) != nil {
		return nil, fmt.Errorf("inventory requires a verified plan")
	}
	var signed struct {
		Repository string
		Binding    struct{ InventoryDigest, RepositoryRevision string }
	}
	if json.Unmarshal(plan, &signed) != nil {
		return nil, fmt.Errorf("invalid plan scope")
	}
	data, err := audit.CollectPlanInventory(ctx, root, plan)
	if err != nil {
		return nil, fmt.Errorf("cannot reconstruct frozen inventory")
	}
	scope, err := audit.PythonScopeFor(data, signed.Binding.InventoryDigest)
	if err != nil || scope.RepositoryID != signed.Repository || scope.Generation != signed.Binding.RepositoryRevision {
		return nil, fmt.Errorf("repository differs from signed inventory")
	}
	return data, nil
}
