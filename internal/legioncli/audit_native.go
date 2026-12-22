package legioncli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
)

// nativeAuditOptions are the planner flags. They are extracted before the
// signed-plan argument parser runs, so that parser keeps its exact behavior.
type nativeAuditOptions struct {
	visualSpec        string
	coverage, profile string
	only, skip        []string
	planOnly          bool
	set               bool
}

func extractNativeAuditOptions(args []string, errOut io.Writer) (nativeAuditOptions, []string, int) {
	var opts nativeAuditOptions
	rest := make([]string, 0, len(args))
	fail := func(format string, a ...any) (nativeAuditOptions, []string, int) {
		fmt.Fprintf(errOut, "legion audit: "+format+"\n", a...)
		return nativeAuditOptions{}, nil, 2
	}
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case "--plan-only":
			if hasValue {
				return fail("--plan-only takes no value")
			}
			if opts.planOnly {
				return fail("duplicate option %q", name)
			}
			opts.planOnly, opts.set = true, true
		case "--coverage", "--profile", "--only", "--skip", "--visual-spec":
			if !hasValue {
				if i+1 >= len(args) {
					return fail("%s requires a value", name)
				}
				i++
				value = args[i]
			}
			if value == "" || strings.HasPrefix(value, "-") {
				return fail("%s requires a value", name)
			}
			if name == "--visual-spec" {
				if opts.visualSpec != "" {
					return fail("duplicate option %q", name)
				}
				opts.visualSpec = value
				continue
			}
			opts.set = true
			switch name {
			case "--coverage":
				if opts.coverage != "" {
					return fail("duplicate option %q", name)
				}
				if !audit.ValidCoverageMode(value) {
					return fail("--coverage must be one of %s", strings.Join(audit.CoverageModes, ", "))
				}
				opts.coverage = value
			case "--profile":
				if opts.profile != "" {
					return fail("duplicate option %q", name)
				}
				if !audit.ValidAuditProfile(value) {
					return fail("--profile must be one of %s", strings.Join(audit.AuditProfiles, ", "))
				}
				opts.profile = value
			case "--only":
				opts.only = append(opts.only, splitProviderList(value)...)
			case "--skip":
				opts.skip = append(opts.skip, splitProviderList(value)...)
			}
		default:
			rest = append(rest, args[i])
		}
	}
	return opts, rest, 0
}

func splitProviderList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (o nativeAuditOptions) validateRoute(planPath, reportPath string, errOut io.Writer) int {
	switch {
	case o.planOnly && reportPath == "":
		fmt.Fprintln(errOut, "--plan-only needs --out <dir>: the plan is signed with a per-run key kept in host state")
		return 2
	case planPath != "" && o.set:
		fmt.Fprintln(errOut, "legion audit: --coverage, --profile, --only, --skip and --plan-only plan a native run and cannot be combined with --plan")
		return 2
	case planPath == "" && reportPath == "" && o.set:
		fmt.Fprintln(errOut, "legion audit: --coverage, --profile, --only and --skip need --out <run-dir>")
		return 2
	}
	return 0
}

// nativeRunDir resolves the run directory and enforces that a run inside the
// repository lives under ROOT/.audit/, so later inventories never see it.
func nativeRunDir(root, arg string) (string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	run := resolveNewPath(abs(arg))
	if rel, err := filepath.Rel(resolvedRoot, run); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if rel == "." || len(parts) < 2 || parts[0] != ".audit" {
			return "", fmt.Errorf("--out %s is inside the repository; a run directory there must sit under %s", arg, filepath.Join(resolvedRoot, ".audit"))
		}
	}
	return run, nil
}

func resolveNewPath(p string) string {
	cur, rest := p, ""
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

func runNativeAudit(root, runArg, expectedPath, shellcheck string, timeout time.Duration, assets map[audit.JSLinter]string, opts nativeAuditOptions, out, errOut io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	runDir, err := nativeRunDir(root, runArg)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 2
	}
	var expected []byte
	if expectedPath != "" {
		if expected, err = verifyRead(expectedPath); err != nil {
			fmt.Fprintln(errOut, "legion audit: --expected is unreadable:", err)
			return 1
		}
	}
	plan, err := audit.CompileNativePlan(ctx, audit.NativePlanRequest{Root: root, Only: opts.only, Skip: opts.skip, Coverage: opts.coverage, Profile: opts.profile})
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		if errors.Is(err, audit.ErrProviderSelection) {
			return 2
		}
		return 1
	}
	defer clear(plan.Key)
	seal := map[string]any{"digest": plan.Sealed.Digest, "signature": plan.Sealed.Signature, "authenticity": "hmac-sha256"}
	if opts.planOnly {
		keyPath, err := audit.PlanOnlyArtifacts(runDir, plan)
		if err != nil {
			fmt.Fprintln(errOut, "legion audit:", err)
			return 1
		}
		return finishNative(out, errOut, map[string]any{
			"schemaVersion": 1, "kind": "legion-audit-plan", "run": runDir, "planOnly": true,
			"planDigest": plan.Sealed.Digest, "planSignature": plan.Sealed.Signature, "seal": seal,
			"planKey":             map[string]any{"custody": "host-state", "runId": plan.RunID, "keyId": plan.Sealed.KeyID, "file": keyPath},
			"applicableProviders": plan.Applicable, "selectedProviders": plan.Selected,
			"artifacts": map[string]string{"plan": filepath.Join(runDir, "plan.json"), "inventory": filepath.Join(runDir, "inventory.json")},
		}, 0)
	}
	var inventory struct {
		Entries []struct {
			Path string `json:"path"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(plan.Inventory, &inventory); err != nil {
		fmt.Fprintln(errOut, "legion audit: cannot read frozen inventory:", err)
		return 1
	}
	paths := make([]string, 0, len(inventory.Entries))
	for _, e := range inventory.Entries {
		paths = append(paths, e.Path)
	}
	scope, err := audit.ClassifyAudit(paths)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	outcomes, extra := executeNativePlan(ctx, nativeExecEnv{root: root, plan: plan, shellcheck: shellcheck, expected: expected, timeout: timeout, assets: assets})
	if len(scope.InventoryOnly) > 0 {
		extra = append(extra, "language-inventory-only:"+strings.Join(scope.InventoryOnly, ","))
	}
	if len(scope.Unclassified) > 0 {
		extra = append(extra, fmt.Sprintf("files-unclassified:%d", len(scope.Unclassified)))
	}
	if plan.Request.Profile != "standard" {
		extra = append(extra, "assurance-profile-not-frozen:"+plan.Request.Profile)
	}
	// The Go build plans no per-lens path selection: every reasoning lens is
	// pending-host whatever --coverage asked for, and that is stated as a gap.
	extra = append(extra, "lens-coverage-selection-unplanned:"+plan.Request.Coverage)
	summary, err := audit.WriteNativeRun(runDir, plan, outcomes, audit.RunOptions{ExtraGaps: extra, Scope: scope})
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	code := 2
	switch summary.Status {
	case "clean":
		code = 0
	case "findings":
		code = 1
	}
	doc := map[string]any{
		"schemaVersion": 1, "kind": "legion-audit-run", "run": runDir, "repository": plan.Repository,
		"status": summary.Status, "auditStatus": summary.Status, "qualityGate": summary.QualityGate, "coverageMode": summary.CoverageMode,
		"findingCount": summary.FindingCount, "gaps": summary.Gaps,
		"planDigest": summary.PlanDigest, "planSignature": summary.PlanSignature, "seal": seal,
		"planKey":   map[string]any{"custody": "host-state", "runId": plan.RunID, "keyId": plan.Sealed.KeyID},
		"artifacts": summary.ArtifactPaths, "journalSealedAt": summary.JournalSealed,
		"providers": map[string]any{
			"planned": summary.ProviderCount, "complete": summary.CompleteCount,
			"executed": summary.Executed, "unavailable": summary.Unavailable, "pendingHost": summary.PendingHost,
		},
		"applicableProviders": summary.ApplicableIDs, "selectedApplicableProviders": summary.SelectedIDs,
		"excludedApplicableProviders": summary.ExcludedIDs, "fullScope": !summary.FilteredRun,
		"scope": map[string]any{"total": scope.Total, "classified": scope.Classified, "unclassified": len(scope.Unclassified), "languages": scope.Languages, "inventoryOnlyLanguages": scope.InventoryOnly},
		"next":  []string{"legion audit verify " + runDir, "legion report " + filepath.Join(runDir, "report.json") + " --format md"},
	}
	return finishNative(out, errOut, doc, code)
}

func finishNative(out, errOut io.Writer, doc map[string]any, code int) int {
	if writeJSON(out, doc) != 0 {
		return 1
	}
	if code == 2 {
		fmt.Fprintln(errOut, "legion audit: incomplete provider coverage")
	}
	return code
}

type nativeExecEnv struct {
	visual     map[string]any
	gate       audit.GateFacts
	root       string
	plan       *audit.NativePlan
	shellcheck string
	expected   []byte
	timeout    time.Duration
	assets     map[audit.JSLinter]string
	tools      *toolLog
	ordinary   bool
}

// executeNativePlan settles every planned provider in frozen order. Providers
// with a Go executor run concurrently; the rest are explicit gaps.
func executeNativePlan(ctx context.Context, env nativeExecEnv) ([]audit.ProviderOutcome, []string) {
	outcomes, extras := executeNativePlanDetailed(ctx, env)
	var gaps []string
	for _, list := range extras {
		gaps = append(gaps, list...)
	}
	return outcomes, gaps
}

// executeNativePlanDetailed is executeNativePlan with the extra gaps kept per provider.
func executeNativePlanDetailed(ctx context.Context, env nativeExecEnv) ([]audit.ProviderOutcome, [][]string) {
	outcomes := make([]audit.ProviderOutcome, len(env.plan.Providers))
	extras := make([][]string, len(env.plan.Providers))
	var workers sync.WaitGroup
	for i, p := range env.plan.Providers {
		switch {
		case p.PendingHost:
			outcomes[i] = audit.PendingHostProviderResult(p)
		case !p.Executable:
			outcomes[i] = audit.UnavailableProviderResult(p)
		default:
			workers.Add(1)
			go func() {
				defer workers.Done()
				outcomes[i], extras[i] = runPlannedProvider(ctx, env, p)
			}()
		}
	}
	workers.Wait()
	return outcomes, extras
}

func providerOutcome(p audit.PlannedProvider, outcome string, attempts int, status string, complete bool, gaps []string, cov, details map[string]any) audit.ProviderOutcome {
	return audit.ProviderOutcome{ID: p.ID, Outcome: outcome, Attempts: attempts, Result: audit.NewProviderResult(p.ID, p.Required, status, complete, gaps, cov, details)}
}

func providerCoverage(p audit.PlannedProvider, examined int) map[string]any {
	return map[string]any{"denominator_digest": p.DenominatorDigest, "expected": p.DenominatorCount, "examined": examined, "gaps": []string{}}
}

func rejectedProvider(p audit.PlannedProvider, err error) audit.ProviderOutcome {
	return providerOutcome(p, "failed", 1, "failed", false, []string{p.ID + "-input-rejected"}, nil, map[string]any{"note": err.Error()})
}

func runPlannedProvider(ctx context.Context, env nativeExecEnv, p audit.PlannedProvider) (audit.ProviderOutcome, []string) {
	plan := env.plan
	if env.ordinary {
		if result, supplied := audit.ImportOwnerEvidence(env.root, plan, p, env.gate); supplied {
			return result, nil
		}
	}
	switch p.ID {
	case "security.scanner-shellcheck":
		probe := env.tools.probe(ctx, p.ID, "shellcheck", env.shellcheck, []string{"shellcheck", "--norc", "-f", "json", "--severity=style", "--", fmt.Sprintf("<%d files>", p.DenominatorCount)})
		cfg := audit.ShellRunConfig{Root: env.root, Inventory: plan.Inventory, ShellCheck: env.shellcheck, ExpectedJSON: env.expected, Timeout: env.timeout}
		var res audit.ShellRunResult
		var err error
		if env.ordinary {
			res, err = audit.RunOrdinaryShellCheck(ctx, cfg, plan)
		} else {
			cfg.Plan = plan.Sealed.Raw
			res, err = audit.RunShellCheck(ctx, cfg)
		}
		if err == nil {
			probe.ran(&res.ExitCode, "tools/shellcheck.json", res.RawReport)
		}
		if err != nil {
			if toolMissing(err) {
				return providerOutcome(p, "finished", 0, "partial", false, []string{"shellcheck-tool-unavailable"}, nil, map[string]any{"note": err.Error()}), nil
			}
			return providerOutcome(p, "failed", 1, "failed", false, []string{"shellcheck-input-rejected"}, nil, map[string]any{"note": err.Error()}), nil
		}
		details := map[string]any{"candidateCount": res.Findings, "selected": len(res.Selected), "examined": res.Examined, "unresolved": res.Unresolved, "shellcheckStatus": res.Status, "reason": res.Reason, "evidenceDigest": res.EvidenceDigest}
		denominator, derr := plan.DenominatorPaths(p.ID)
		scannerAlone := env.ordinary && len(env.expected) == 0 && res.Status == audit.ShellRunUnknown && res.Reason == audit.ShellReasonNoComparison
		if derr == nil && (res.Status == audit.ShellRunMatch || scannerAlone) && res.Unresolved == 0 && res.Examined == len(res.Selected) && sameStringSet(res.Selected, denominator) {
			outcome := providerOutcome(p, "finished", 1, "complete", true, nil, providerCoverage(p, res.Examined), details)
			if !env.ordinary {
				return outcome, candidateGap(p.ID, res.Findings)
			}
			if parity, perr := audit.TranslateShellCheckReport(res.RawReport, res.Selected); perr == nil && len(parity.Findings) == res.Findings {
				records := make([]audit.ResultFinding, 0, len(parity.Findings))
				for _, f := range parity.Findings {
					records = append(records, toolFinding(p.ID, "shellcheck", f.Rule, f.Severity, f.Path, f.Message, int(f.Line)))
				}
				kept, dropped := frozenFindings(plan, p.ID, records)
				if dropped == 0 {
					if len(kept) > 0 {
						audit.AttachFindings(outcome.Result, kept)
					}
					return outcome, nil
				}
			}
		}
		reason := res.Reason
		if reason == "" {
			reason = "shellcheck-evidence-unproven"
		}
		return providerOutcome(p, "finished", 1, "partial", false, []string{reason}, nil, details), candidateGap(p.ID, res.Findings)
	case "docs.contract", "imported.sarif":
		analyze := audit.RunDocsContract
		if p.ID == "imported.sarif" {
			analyze = audit.RunImportedSARIF
		} else if env.ordinary {
			analyze = audit.RunOrdinaryDocsContract
		}
		observed, err := analyze(env.root, plan.Inventory, plan.InventoryDigest)
		if err != nil {
			return rejectedProvider(p, err), nil
		}
		count := listLen(observed["findings"])
		if p.ID == "docs.contract" && env.ordinary {
			return audit.DocsOutcome(p, observed["findings"], auditStrings(observed["coverageGaps"]), observed["expected"], observed["examined"]), nil
		}
		details := map[string]any{"candidates": observed["findings"], "candidateCount": count, "expected": observed["expected"], "examined": observed["examined"]}
		if p.ID == "imported.sarif" && env.ordinary {
			details["denominator"] = observed["denominator"]
			details["executionProvenance"] = false
		}
		gaps := auditStrings(observed["coverageGaps"])
		return providerOutcome(p, "finished", 1, "partial", false, gaps, nil, details), candidateGap(p.ID, count)
	case "code.python", "code.javascript.native":
		row := map[string]any{}
		if p.ID == "code.python" {
			if env.ordinary {
				runOrdinaryPython(ctx, env, row)
			} else {
				runPythonLint(ctx, env.root, plan.Inventory, plan.InventoryDigest, row)
			}
		} else {
			runJavaScriptLint(ctx, env.root, plan.Inventory, plan.InventoryDigest, env.assets, row)
		}
		gaps := auditStrings(row["coverageGaps"])
		if p.ID == "code.python" {
			recordRuff(ctx, env, p.ID, row, gaps)
		} else {
			recordJS(env.tools, p.ID, row)
		}
		attempts, _ := row["attempts"].(int)
		details := map[string]any{"selection": row["selection"], "attempts": attempts}
		if env.ordinary {
			details["execution"] = row["execution"]
			if targets, ok := row["targetEvidence"]; ok {
				details["targetEvidence"] = targets
			}
		}
		status, complete := "partial", false
		if env.ordinary && len(gaps) == 0 && attempts > 0 {
			status, complete = "complete", true
		}
		result := providerOutcome(p, "finished", attempts, status, complete, gaps, nil, details)
		records, _ := row["findingRecords"].([]audit.ResultFinding)
		kept, dropped := frozenFindings(plan, p.ID, records)
		if len(kept) > 0 {
			audit.AttachFindings(result.Result, kept)
		}
		if dropped > 0 {
			result.Result["coverage_gaps"] = append(gaps, fmt.Sprintf("findings-outside-denominator:%d", dropped))
		}
		return result, nil
	case "legacy.visual.core", "governance.policy", "governance.capability-ownership":
		observed := env.visual
		if !env.ordinary || p.ID != "legacy.visual.core" || observed == nil {
			var err error
			observed, err = audit.RunArtifactProvider(env.root, p.ID, plan.ProviderInputs(), plan.Inventory, plan.InventoryDigest)
			if err != nil {
				return rejectedProvider(p, err), nil
			}
		}
		result, ok := observed["result"].(map[string]any)
		if !ok {
			return rejectedProvider(p, errors.New("provider returned no native result")), nil
		}
		return audit.ProviderOutcome{ID: p.ID, Outcome: "finished", Attempts: 1, Result: result}, nil
	case "legacy.infrastructure.internal-suite", "legacy.data.internal-suite", "legacy.accessibility.internal-suite", "legacy.framework.major-suite":
		observed, err := audit.RunCandidateSuite(env.root, p.ID, plan.ProviderInputs(), plan.Inventory, plan.InventoryDigest)
		if err != nil {
			return rejectedProvider(p, err), nil
		}
		count := listLen(observed["candidates"]) + listLen(observed["findings"])
		details := map[string]any{"candidateCount": count, "inspectedFiles": observed["inspectedFiles"], "suiteStatus": observed["status"]}
		if env.ordinary && count > 0 {
			details["candidates"] = observed["candidates"]
			details["findings"] = observed["findings"]
		}
		cov, _ := observed["coverage"].(map[string]any)
		expected, _ := numberOf(cov["expected"])
		examined, _ := numberOf(cov["examined"])
		if observed["complete"] == true && expected == p.DenominatorCount && examined == expected {
			return providerOutcome(p, "finished", 1, "complete", true, nil, providerCoverage(p, examined), details), candidateGap(p.ID, count)
		}
		return providerOutcome(p, "finished", 1, "partial", false, auditStrings(observed["coverageGaps"]), nil, details), candidateGap(p.ID, count)
	}
	return audit.UnavailableProviderResult(p), nil
}

// frozenFindings drops tool findings whose path is outside the provider's
// frozen denominator and gives each remaining one a unique finding id.
func frozenFindings(plan *audit.NativePlan, id string, records []audit.ResultFinding) ([]audit.ResultFinding, int) {
	if len(records) == 0 {
		return nil, 0
	}
	denominator, err := plan.DenominatorPaths(id)
	if err != nil {
		return nil, len(records)
	}
	kept := make([]audit.ResultFinding, 0, len(records))
	dropped := 0
	for _, f := range records {
		path := f.Location
		if pos := strings.LastIndexByte(path, ':'); pos > 0 {
			path = path[:pos]
		}
		if !denominator[path] {
			dropped++
			continue
		}
		kept = append(kept, f)
	}
	orderNativeFindings(kept)
	return kept, dropped
}

// Linters may emit several diagnostics for the same rule and line in
// different orders. Assign suffixes only after the diagnostic text is stable.
func orderNativeFindings(records []audit.ResultFinding) {
	sort.SliceStable(records, func(i, j int) bool {
		a, b := records[i], records[j]
		return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.Location, b.Location),
			cmp.Compare(a.Severity, b.Severity), cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.Message, b.Message)) < 0
	})
	seen := map[string]int{}
	for i, f := range records {
		seen[f.ID]++
		if n := seen[f.ID]; n > 1 {
			records[i].ID = fmt.Sprintf("%s#%d", f.ID, n)
		}
	}
}

func toolFinding(provider, tool, rule, severity, path, message string, line int) audit.ResultFinding {
	if severity == "" {
		severity = "warning"
	}
	if line < 1 {
		line = 1
	}
	location := fmt.Sprintf("%s:%d", path, line)
	severity = audit.CapSeverity(audit.NormalizeSeverity(severity), "medium")
	return audit.ResultFinding{
		ID: fmt.Sprintf("%s:%s:%s", provider, rule, location), Severity: severity, Title: rule, Message: message, Location: location,
		Evidence: map[string]any{"tool": tool, "ruleId": rule, "message": message, "path": path, "line": line},
	}
}

func candidateGap(id string, count int) []string {
	if count > 0 {
		return []string{fmt.Sprintf("candidates-unadjudicated:%s:%d", id, count)}
	}
	return nil
}

func toolMissing(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "executable file not found")
}

func sameStringSet(list []string, set map[string]bool) bool {
	if len(list) != len(set) {
		return false
	}
	for _, item := range list {
		if !set[item] {
			return false
		}
	}
	return true
}

func listLen(v any) int {
	raw, err := json.Marshal(v)
	if err != nil {
		return 0
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return 0
	}
	return len(list)
}

func auditStrings(v any) []string {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var list []string
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	sort.Strings(list)
	return list
}

func numberOf(v any) (int, bool) {
	raw, err := json.Marshal(v)
	if err != nil {
		return 0, false
	}
	var n int
	dec := json.NewDecoder(bytes.NewReader(raw))
	if dec.Decode(&n) != nil {
		return 0, false
	}
	return n, true
}

// toolLog collects how each external tool ran, for facts.json. A nil log records nothing.
type toolLog struct {
	mu   sync.Mutex
	runs []toolRun
}

type toolRun struct {
	record audit.ToolRecord
	output []byte
}

type toolHandle struct {
	log   *toolLog
	index int
}

// probe asks the tool for its version and records the command the audit is about to run.
func (l *toolLog) probe(ctx context.Context, check, name, executable string, command []string) *toolHandle {
	if l == nil {
		return nil
	}
	qualified := audit.QualifyTool(ctx, name, executable, []string{"--version"}, 5*time.Second)
	record := audit.ToolRecord{Check: check, Name: name, Status: string(qualified.Status), Command: command}
	if qualified.Version != nil {
		record.Version = *qualified.Version
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.runs = append(l.runs, toolRun{record: record})
	return &toolHandle{log: l, index: len(l.runs) - 1}
}

// ran marks the tool as run and keeps its exit status and raw output.
func (h *toolHandle) ran(exit *int, output string, raw []byte) {
	if h == nil {
		return
	}
	h.log.mu.Lock()
	defer h.log.mu.Unlock()
	run := &h.log.runs[h.index]
	run.record.Status, run.record.Output, run.output = "ran", output, append([]byte(nil), raw...)
	if exit != nil {
		code := *exit
		run.record.ExitCode = &code
	}
}

// records returns the tool records and the output files to write, in a fixed order.
func (l *toolLog) records() ([]audit.ToolRecord, map[string][]byte) {
	if l == nil {
		return nil, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	records := make([]audit.ToolRecord, 0, len(l.runs))
	outputs := map[string][]byte{}
	for _, run := range l.runs {
		records = append(records, run.record)
		if run.record.Output != "" {
			outputs[run.record.Output] = run.output
		}
	}
	return records, outputs
}

func recordRuff(ctx context.Context, env nativeExecEnv, check string, row map[string]any, gaps []string) {
	evidence, ran := row["execution"].(audit.PythonEvidenceResult)
	attempted := ran
	for _, g := range gaps {
		if g == "ruff-tool-unavailable" || g == "python-ruff-execution-unproven" {
			attempted = true
		}
	}
	if !attempted {
		return
	}
	command := []string{"ruff", "check", "--isolated", "--no-cache", "--output-format", "json", "--", "<files>"}
	if ran && len(evidence.Command) > 0 {
		command = evidence.Command
	}
	handle := env.tools.probe(ctx, check, "ruff", "ruff", command)
	if ran {
		handle.ran(evidence.ExitCode, "tools/ruff.json", evidence.RawReport)
		if len(evidence.ListCommand) > 0 {
			list := env.tools.probe(ctx, check, "ruff", "ruff", evidence.ListCommand)
			list.ran(evidence.ListExit, "tools/ruff-files.txt", evidence.FileList)
		}
	}
}

func recordJS(log *toolLog, check string, row map[string]any) {
	if log == nil {
		return
	}
	results, _ := row["execution"].([]jsObservations)
	log.mu.Lock()
	defer log.mu.Unlock()
	for _, obs := range results {
		name := string(obs.Tool)
		if len(obs.Units) == 0 {
			log.runs = append(log.runs, toolRun{record: audit.ToolRecord{Check: check, Name: name, Status: "unavailable", Command: []string{name}}})
		}
		for i, unit := range obs.Units {
			rec := audit.ToolRecord{Check: check, Name: name, Directory: unit.PackageDir, Version: unit.Version, Command: unit.Command, ExitCode: unit.ExitCode, Status: "ran", Output: fmt.Sprintf("tools/%s-%d.json", name, i)}
			log.runs = append(log.runs, toolRun{record: rec, output: unit.RawReport})
		}
	}
}
