package legioncli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
	"github.com/Orthic-Labs/legion/internal/lgtask"
)

// Before the single-binary migration, verify RUN read an audit. The task
// ladder takes no positional arguments. Select by syntax, never by probing
// whether a path exists or by interpreting a task option's value as a run.
func verifyTool(args []string, stdin io.Reader, out, errOut io.Writer) int {
	var rest []string
	jsonOut := false
	for _, arg := range args {
		if arg == "--json" {
			jsonOut = true
		} else {
			rest = append(rest, arg)
		}
	}
	if len(rest) > 0 && (!strings.HasPrefix(rest[0], "-") || rest[0] == "--replay") {
		return runVerify(rest, out, errOut, jsonOut)
	}
	return task(lgtask.RunVerify)(args, stdin, out, errOut)
}

func verifyArgs(args []string) (run, other string, err error) {
	bad := fmt.Errorf("Usage: legion audit verify RUN [--replay OTHER_RUN]")
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--replay" {
			if other != "" || i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "-") {
				return "", "", bad
			}
			i++
			other = abs(args[i])
		} else if run == "" && arg != "" && !strings.HasPrefix(arg, "-") {
			run = arg
		} else {
			return "", "", bad
		}
	}
	if run == "" {
		return "", "", bad
	}
	return run, other, nil
}

func verifyRead(path string) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	const limit = 64 << 20
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, fmt.Errorf("artifact must be a bounded regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(st, opened) || opened.Size() != st.Size() {
		return nil, fmt.Errorf("artifact changed before reading")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != st.Size() {
		return nil, fmt.Errorf("artifact unreadable or changed during read")
	}
	return raw, nil
}

func runVerify(args []string, out, errOut io.Writer, jsonOut bool) int {
	run, replay, err := verifyArgs(args)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	run = abs(run)
	info, err := os.Lstat(run)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit verify:", err)
		return 1
	}
	factsPath := filepath.Join(run, "facts.json")
	if !info.IsDir() {
		factsPath = run
		run = filepath.Dir(run)
	}
	if audit.IsOrdinaryRun(run) {
		if replay != "" {
			fmt.Fprintln(errOut, "legion audit verify: --replay compares signed runs; an ordinary run has no signed receipts to replay")
			return 2
		}
		return verifyOrdinary(run, out, errOut)
	}
	factsRaw, factsErr := verifyRead(factsPath)
	planRaw, planErr := verifyRead(filepath.Join(run, "plan.json"))
	result := map[string]any{"schemaVersion": 1, "kind": "legion-verify", "run": abs(run), "status": "incomplete", "errors": []string{}}
	errorsOut := []string{}
	var facts, plan map[string]any
	if factsErr != nil {
		errorsOut = append(errorsOut, "facts artifact missing")
	} else if audit.ValidateEvidenceJSON(factsRaw) != nil || json.Unmarshal(factsRaw, &facts) != nil || facts == nil {
		errorsOut = append(errorsOut, "facts artifact is invalid JSON")
	}
	if !info.IsDir() && os.IsNotExist(planErr) && facts["plan"] != nil {
		var embedded map[string]json.RawMessage
		if json.Unmarshal(factsRaw, &embedded) == nil {
			planRaw, planErr = embedded["plan"], nil
		}
	}
	planDecoder := json.NewDecoder(bytes.NewReader(planRaw))
	planDecoder.UseNumber()
	if planErr != nil {
		errorsOut = append(errorsOut, "plan artifact missing")
	} else if audit.ValidateEvidenceJSON(planRaw) != nil || planDecoder.Decode(&plan) != nil || plan == nil {
		errorsOut = append(errorsOut, "plan artifact is invalid JSON")
	}
	if facts != nil {
		if facts["kind"] != "audit-facts" {
			errorsOut = append(errorsOut, "facts.kind must be audit-facts")
		}
		if _, ok := facts["checks"].([]any); !ok {
			errorsOut = append(errorsOut, "facts.checks must be an array")
		}
		reconciliation, _ := facts["provider_reconciliation"].(map[string]any)
		if _, ok := reconciliation["providerResults"].([]any); !ok {
			errorsOut = append(errorsOut, "facts.provider_reconciliation.providerResults must be an array")
		}
	}
	if plan != nil {
		if plan["schemaVersion"] != json.Number("1") {
			errorsOut = append(errorsOut, "plan.schemaVersion must be 1")
		}
		seal, _ := plan["seal"].(map[string]any)
		digest, _ := seal["digest"].(string)
		if !strings.HasPrefix(digest, "sha256:") || len(digest) != 71 || strings.Trim(digest[7:], "0123456789abcdef") != "" {
			errorsOut = append(errorsOut, "plan.seal.digest must use canonical sha256 form")
		}
		binding, _ := plan["binding"].(map[string]any)
		rev, _ := binding["repositoryRevision"].(string)
		if strings.TrimSpace(rev) == "" {
			errorsOut = append(errorsOut, "plan.binding.repositoryRevision is required")
		}
		embedded, _ := facts["plan"].(map[string]any)
		factsSeal, _ := embedded["seal"].(map[string]any)
		factsBinding, _ := embedded["binding"].(map[string]any)
		if fd, exists := factsSeal["digest"]; exists && fd != digest {
			errorsOut = append(errorsOut, "facts.plan seal differs from plan seal")
		}
		if factsBinding["repositoryRevision"] != rev {
			errorsOut = append(errorsOut, "facts.plan binding differs from plan binding")
		}
		if plan["kind"] != "audit-provider-plan" {
			errorsOut = append(errorsOut, "plan.kind must be audit-provider-plan")
		}
		if _, ok := plan["providers"].([]any); !ok {
			errorsOut = append(errorsOut, "plan.providers must be an array")
		}

	}
	result["signingAuthority"] = "same-user"
	warnings := []string{}
	result["complete"] = false
	result["valid"] = false
	result["verdict"] = nil
	result["replay"] = nil
	result["keyCustody"] = "none"
	result["lensKeyCustody"] = "none"
	result["journal"] = nil
	result["runtimeCalls"] = nil
	repository, _ := facts["workspace"].(string)
	if repository == "" {
		repository, _ = plan["repository"].(string)
	}
	if repository == "" {
		repository = run
	}
	result["repository"] = repository
	for field, raw := range map[string][]byte{"factsDigest": factsRaw, "planContentDigest": planRaw} {
		if digest, e := audit.CanonicalEvidenceDigest(raw); e == nil {
			result[field] = strings.TrimPrefix(digest, "sha256:")
		} else if len(errorsOut) == 0 {
			errorsOut = append(errorsOut, field+" cannot be calculated")
		}
	}
	if replay != "" {
		result["replay"] = replayComparison(run, replay)
	}
	gaps := []string{}
	unverifiable := false
	var receipts map[string]map[string]any
	if len(errorsOut) == 0 {
		key, source, keyErr := audit.ResolveVerificationKey(run, planRaw, false)
		defer clear(key)
		if keyErr != nil {
			unverifiable = true
			errorsOut = append(errorsOut, "unverifiable-signature: host plan key unavailable or binding invalid")
		} else {
			result["keyCustody"] = source
			if source == "legacy-run-dir" {
				warnings = append(warnings, "weak-custody: plan key resides beside signed artifacts. Rerun audit to use host custody.")
			}
			if e := audit.VerifySealedPlan(planRaw, key); e != nil {
				errorsOut = append(errorsOut, "plan authentication failed: "+e.Error())
			} else {
				journal, e := audit.VerifyRunJournal(run, planRaw, key)
				result["journal"] = journal
				if e != nil {
					errorsOut = append(errorsOut, "journal verification: "+e.Error())
				} else if journal["status"] != "verified" {
					errorsOut = append(errorsOut, "journal authentication failed")
				} else {
					var missing []string
					receipts, missing = audit.VerifyProviderSettlements(run, plan, journal, key)
					gaps = append(gaps, missing...)
					result["verifiedProviderCount"] = len(receipts)
				}
				if e := audit.VerifyProviderFacts(factsRaw, planRaw); e != nil {
					errorsOut = append(errorsOut, "provider reconciliation: "+e.Error())
				}
				runtimeCalls, e := audit.VerifyRuntimeCalls(run)
				result["runtimeCalls"] = runtimeCalls
				if e != nil {
					errorsOut = append(errorsOut, "runtime accounting: "+e.Error())
				} else if runtimeCalls["status"] != "verified" && runtimeCalls["status"] != "not-run" {
					errorsOut = append(errorsOut, "runtime receipts unverified")
				}
			}
		}
	}
	var execution, stored map[string]any
	replacements := map[string]map[string]any{}
	verifiedJournal, _ := result["journal"].(map[string]any)
	hasEvidence, e := checkExecutionBinding(run, plan, verifiedJournal, &execution, &stored)
	if e != nil {
		errorsOut = append(errorsOut, e.Error())
	}
	if !hasEvidence {
		gaps = append(gaps, "no audit verdict: the directory has no execution.json and report.json")
	} else if len(errorsOut) == 0 {
		if _, statErr := os.Lstat(filepath.Join(run, "lens-receipts")); statErr == nil {
			key, source, keyErr := audit.ResolveVerificationKey(run, planRaw, true)
			defer clear(key)
			result["lensKeyCustody"] = source
			if keyErr != nil {
				unverifiable = true
				errorsOut = append(errorsOut, "unverifiable-signature: lens epoch key unavailable")
			} else {
				if source == "legacy-run-dir" {
					warnings = append(warnings, "weak-custody: lens key resides beside signed receipts. Rerun audit to use host custody.")
				}
				projection, err := audit.VerifyLensResults(run, key, planRaw, replacements)
				if err != nil {
					errorsOut = append(errorsOut, "lens receipt verification: "+err.Error())
				} else {
					result["lensReceipts"] = projection
				}
			}
		} else if !os.IsNotExist(statErr) {
			errorsOut = append(errorsOut, "lens receipts unavailable")
		}
		if len(errorsOut) == 0 {
			journal, _ := result["journal"].(map[string]any)
			inventory, _ := verifyRead(filepath.Join(run, "inventory.json"))
			rebuilt, rebuildErr := audit.ReconstructVerdict(audit.VerdictReconstructionInput{Receipts: receipts, Inventory: inventory, Plan: plan, Execution: execution, StoredReport: stored, Journal: journal, Replacements: replacements})
			if rebuildErr != nil {
				errorsOut = append(errorsOut, "verdict reconstruction: "+rebuildErr.Error())
			} else {
				result["reconstruction"] = rebuilt
				assurance, err := audit.RebuildAuditAssurance(plan, stored, receipts, "release")
				if err != nil {
					errorsOut = append(errorsOut, "assurance: "+err.Error())
				} else {
					if result["keyCustody"] == "host-state" {
						history := audit.VerifyHostFindingHistory(planRaw, stored)
						result["findingHistory"] = map[string]any{"custodyProven": history.CustodyProven, "consistent": history.Consistent, "open": len(history.OpenFindingIDs), "known": len(history.KnownFindingIDs), "gaps": history.Gaps}
						remaining, _ := assurance["gaps"].([]string)
						merged := []string{}
						for _, gap := range remaining {
							if gap != "finding-history-custody-unverified" || !history.CustodyProven {
								merged = append(merged, gap)
							}
						}
						assurance["gaps"] = append(merged, history.Gaps...)
					}
					result["assurance"] = assurance
					if remaining, ok := assurance["gaps"].([]string); ok {
						gaps = append(gaps, remaining...)
					}
				}
				if remaining, ok := rebuilt["gaps"].([]string); ok {
					gaps = append(gaps, remaining...)
				}
			}
		}
	}
	switch {
	case unverifiable:
		result["status"] = "unverifiable-signature"
	case len(errorsOut) > 0:
		result["status"] = "failed"
	default:
		// Plan integrity alone cannot establish a completed audit.
		result["status"] = "incomplete"
		result["valid"] = !hasEvidence
	}
	result["gaps"] = gaps
	result["warnings"] = warnings
	result["errors"] = errorsOut
	result["contentErrors"] = errorsOut
	// A partial verification must not provide a successful process exit.
	writeJSON(out, result)
	return 1
}

func checkExecutionBinding(run string, plan, journal map[string]any, exOut, reportOut *map[string]any) (bool, error) {
	execRaw, execErr := verifyRead(filepath.Join(run, "execution.json"))
	reportRaw, reportErr := verifyRead(filepath.Join(run, "report.json"))
	if os.IsNotExist(execErr) && os.IsNotExist(reportErr) {
		return false, nil
	}
	if execErr != nil || reportErr != nil {
		return true, fmt.Errorf("incomplete or unreadable execution/report pair")
	}
	if journal["status"] == "verified" && journal["finalReportDigest"] != fmt.Sprintf("sha256:%x", sha256.Sum256(reportRaw)) {
		return true, fmt.Errorf("report bytes differ from finalized journal")
	}
	if audit.ValidateEvidenceJSON(execRaw) != nil || audit.ValidateEvidenceJSON(reportRaw) != nil {
		return true, fmt.Errorf("invalid execution or report JSON")
	}
	var execution struct {
		PlanDigest       string
		PlanSignature    string
		Generation       string
		InventoryDigest  string
		PlannedProviders []string
		Results          []struct {
			Provider string
			Result   map[string]any
		}
	}
	if json.Unmarshal(execRaw, &execution) != nil {
		return true, fmt.Errorf("invalid execution schema")
	}
	seal, _ := plan["seal"].(map[string]any)
	binding, _ := plan["binding"].(map[string]any)
	if execution.PlanDigest == "" || execution.PlanDigest != seal["digest"] || execution.Generation != binding["repositoryRevision"] || execution.InventoryDigest != binding["inventoryDigest"] {
		return true, fmt.Errorf("execution identity differs from plan")
	}
	if sig, ok := seal["signature"].(string); !ok || sig == "" || sig != execution.PlanSignature {
		return true, fmt.Errorf("execution signature differs from plan")
	}
	ids, _ := plan["providers"].([]any)
	if len(ids) == 0 || len(ids) != len(execution.PlannedProviders) || len(ids) != len(execution.Results) {
		return true, fmt.Errorf("execution provider coverage differs from plan")
	}
	seen := map[string]bool{}
	for i, provider := range execution.PlannedProviders {
		if provider == "" || seen[provider] || ids[i] != provider || execution.Results[i].Provider != provider || execution.Results[i].Result == nil {
			return true, fmt.Errorf("execution provider result differs from frozen order")
		}
		seen[provider] = true
	}
	var report map[string]any
	dec := json.NewDecoder(bytes.NewReader(reportRaw))
	dec.UseNumber()
	if dec.Decode(&report) != nil {
		return true, fmt.Errorf("invalid report")
	}
	dec = json.NewDecoder(bytes.NewReader(execRaw))
	dec.UseNumber()
	if dec.Decode(exOut) != nil {
		return true, fmt.Errorf("invalid execution")
	}
	*reportOut = report
	_, err := reportSchema(reportRaw, report)
	return true, err
}
