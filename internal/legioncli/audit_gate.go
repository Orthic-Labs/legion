package legioncli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// Gate exit statuses (execution-contract.md, Production assurance profiles).
const (
	gateEligible   = 0
	gateBlocked    = 1
	gateIncomplete = 2
	gateIntegrity  = 5
)

func gateArgs(args []string, errOut io.Writer) (run, profile string, code int) {
	profile = "release"
	seen := map[string]bool{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := strings.Cut(arg, "=")
		switch {
		case name == "--run" || name == "--profile":
			if seen[name] {
				fmt.Fprintf(errOut, "legion audit gate: duplicate option %q\n", name)
				return "", "", 2
			}
			seen[name] = true
			if !hasValue {
				if i+1 >= len(args) {
					fmt.Fprintf(errOut, "legion audit gate: %s requires a value\n", name)
					return "", "", 2
				}
				i++
				value = args[i]
			}
			if value == "" || strings.HasPrefix(value, "-") {
				fmt.Fprintf(errOut, "legion audit gate: %s requires a value\n", name)
				return "", "", 2
			}
			if name == "--run" {
				run = value
			} else if value != "pre-pr" && value != "repository" && value != "release" {
				fmt.Fprintln(errOut, "legion audit gate: --profile must be pre-pr, repository or release")
				return "", "", 2
			} else {
				profile = value
			}
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(errOut, "legion audit gate: unsupported option %q\n", arg)
			return "", "", 2
		case run == "":
			run = arg
		default:
			fmt.Fprintln(errOut, "legion audit gate: expected one run directory")
			return "", "", 2
		}
	}
	if run == "" {
		fmt.Fprintln(errOut, "Usage: legion audit gate --run RUN_DIR [--profile pre-pr|repository|release]")
		return "", "", 2
	}
	return run, profile, 0
}

// runAuditGate rebuilds the verdict from the signed plan, the finalized journal
// and the signed provider receipts through the same verification `legion
// verify` runs. report.json is cross-checked there and never trusted. There is
// no second policy engine: a run is eligible only when verification finds no
// integrity error, no gap, no finding, a full-scope plan and an eligible
// assurance rebuild.
func runAuditGate(args []string, out, errOut io.Writer, jsonOut bool) int {
	run, profile, code := gateArgs(args, errOut)
	if code != 0 {
		return code
	}
	run = abs(run)
	if info, err := os.Lstat(run); err != nil || !info.IsDir() {
		fmt.Fprintln(errOut, "legion audit gate: run must be a directory")
		return gateIntegrity
	}
	if audit.IsOrdinaryRun(run) {
		return gateOrdinary(run, profile, out, errOut)
	}
	var buf bytes.Buffer
	runVerify([]string{run}, &buf, io.Discard, true)
	var verified map[string]any
	if err := json.Unmarshal(buf.Bytes(), &verified); err != nil {
		fmt.Fprintln(errOut, "legion audit gate: verification produced no result")
		return gateIntegrity
	}
	reasons := auditStrings(verified["gaps"])
	verifyErrors := auditStrings(verified["errors"])
	status, _ := verified["status"].(string)
	verdict, exit := "incomplete", gateIncomplete
	if filtered := runFilterReasons(run); len(filtered) > 0 {
		reasons = append(reasons, filtered...)
	}
	findingCount := 0
	if rebuilt, ok := verified["reconstruction"].(map[string]any); ok {
		if n, ok := numberOf(rebuilt["findingCount"]); ok {
			findingCount = n
		}
	}
	assuranceStatus := ""
	if assurance, ok := verified["assurance"].(map[string]any); ok {
		assuranceStatus, _ = assurance["status"].(string)
	}
	switch {
	case len(verifyErrors) > 0 || status == "failed" || status == "unverifiable-signature":
		verdict, exit = "integrity-failure", gateIntegrity
		reasons = append(reasons, verifyErrors...)
	case findingCount > 0 || assuranceStatus == "blocked-findings":
		verdict, exit = "blocked-findings", gateBlocked
	case len(reasons) == 0 && assuranceStatus == "eligible":
		verdict, exit = "eligible", gateEligible
	}
	if verdict != "eligible" && len(reasons) == 0 {
		reasons = append(reasons, "assurance-not-eligible:"+assuranceStatus)
	}
	doc := map[string]any{
		"schemaVersion": 1, "kind": "audit-gate", "run": run, "verdict": verdict,
		"requiredProfile": profile, "reasons": uniqueStrings(reasons), "findingCount": findingCount,
		"verification": map[string]any{"status": status, "errors": verifyErrors, "keyCustody": verified["keyCustody"], "journal": verified["journal"]},
		"assurance":    verified["assurance"],
	}
	if writeJSON(out, doc) != 0 {
		return 1
	}
	return exit
}

// runFilterReasons reads the frozen selection scope from plan.json. A filtered
// (--only/--skip) run is incomplete for every profile.
func runFilterReasons(run string) []string {
	raw, err := verifyRead(filepath.Join(run, "plan.json"))
	if err != nil {
		return nil
	}
	var plan struct {
		NativePlan struct {
			Plan struct {
				Bounds map[string]json.RawMessage `json:"bounds"`
			} `json:"plan"`
		} `json:"nativePlan"`
	}
	if json.Unmarshal(raw, &plan) != nil {
		return nil
	}
	var scope struct {
		Only     []string `json:"only"`
		Skip     []string `json:"skip"`
		Selected []string `json:"selectedProviderIds"`
		Universe []string `json:"universeProviderIds"`
	}
	if json.Unmarshal(plan.NativePlan.Plan.Bounds["auditSelectionScopeV1"], &scope) != nil {
		return []string{"selection-scope-not-frozen"}
	}
	var reasons []string
	if len(scope.Only) > 0 {
		reasons = append(reasons, "filtered-run:only="+strings.Join(scope.Only, ","))
	}
	if len(scope.Skip) > 0 {
		reasons = append(reasons, "filtered-run:skip="+strings.Join(scope.Skip, ","))
	}
	selected := map[string]bool{}
	for _, id := range scope.Selected {
		selected[id] = true
	}
	var omitted []string
	for _, id := range scope.Universe {
		if !selected[id] {
			omitted = append(omitted, id)
		}
	}
	if len(omitted) > 0 {
		reasons = append(reasons, "filtered-run:providers-omitted="+strings.Join(omitted, ","))
	}
	return reasons
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ingestArgs validates `legion audit ingest` arguments.
func ingestArgs(args []string, errOut io.Writer) (run, provider string, results []string, followup bool, code int) {
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case "--followup":
			followup = true
		case "--run", "--provider", "--result":
			if !hasValue {
				if i+1 >= len(args) {
					fmt.Fprintf(errOut, "legion audit ingest: %s requires a value\n", name)
					return "", "", nil, false, 2
				}
				i++
				value = args[i]
			}
			if value == "" || strings.HasPrefix(value, "-") {
				fmt.Fprintf(errOut, "legion audit ingest: %s requires a value\n", name)
				return "", "", nil, false, 2
			}
			switch name {
			case "--run":
				run = value
			case "--provider":
				provider = value
			default:
				results = append(results, value)
			}
		default:
			fmt.Fprintf(errOut, "legion audit ingest: unsupported argument %q\n", args[i])
			return "", "", nil, false, 2
		}
	}
	if run == "" {
		fmt.Fprintln(errOut, "legion audit ingest requires --run <dir>")
		return "", "", nil, false, 2
	}
	if len(results) == 0 && !followup {
		fmt.Fprintln(errOut, "legion audit ingest requires --result <file>")
		return "", "", nil, false, 2
	}
	return run, provider, results, followup, 0
}

// runAuditIngest takes a reviewer result into an ordinary run, or fails closed for a signed run. Signed ingest
// would mint a receipt under the run's epoch key; the Go build plans no lens packet and holds no epoch key, so
// there is nothing a result could be bound to, and it never fabricates a receipt.
func runAuditIngest(args []string, out, errOut io.Writer, jsonOut bool) int {
	run, provider, results, _, code := ingestArgs(args, errOut)
	if code != 0 {
		return code
	}
	run = abs(run)
	if info, err := os.Lstat(run); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		fmt.Fprintln(errOut, "legion audit ingest: run must be a regular nonsymlink directory")
		return 1
	}
	if audit.IsOrdinaryRun(run) {
		if len(results) == 0 {
			fmt.Fprintln(errOut, "legion audit ingest requires --result <file>")
			return 2
		}
		return runOrdinaryIngest(run, provider, results, out, errOut)
	}
	for _, path := range results {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintln(errOut, "legion audit ingest:", err)
			return 1
		}
		if _, err := audit.DecodeReasoningLensResult(raw); err != nil {
			fmt.Fprintf(errOut, "legion audit ingest: %s is not a valid lens result: %v\n", path, err)
			return 2
		}
	}
	if provider != "" {
		if _, err := os.Lstat(filepath.Join(run, "lens-packets", provider+".json")); err != nil {
			fmt.Fprintf(errOut, "legion audit ingest: run has no lens packet for %s; the Go audit leaves reasoning lenses pending-host and plans no packet to bind a result to\n", provider)
			return 2
		}
	}
	fmt.Fprintln(errOut, "legion audit ingest: receipt minting under an epoch key is not ported to the Go build; nothing was ingested")
	return 2
}
