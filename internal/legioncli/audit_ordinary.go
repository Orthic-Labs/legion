package legioncli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/audit"
	"github.com/Orthic-Labs/legion/internal/delivery"
)

// ordinaryGate reads the gate's stored result. Tests replace it.
var ordinaryGate audit.GateRunner = delivery.DefaultRunner().Gate

// Exit statuses of an ordinary audit: 0 PASS, 1 BLOCK, 2 UNKNOWN, 5 a run that does not hold together.
const (
	ordinaryPass      = 0
	ordinaryBlock     = 1
	ordinaryUnknown   = 2
	ordinaryIntegrity = 5
)

func ordinaryExit(verdict string) int {
	switch verdict {
	case audit.VerdictPass:
		return ordinaryPass
	case audit.VerdictBlock:
		return ordinaryBlock
	}
	return ordinaryUnknown
}

// runOrdinaryAudit freezes the folder's files, runs the checks Go can run and writes facts.json and the status table.
func runOrdinaryAudit(root, shellcheck, visualSpec string, timeout time.Duration, assets map[audit.JSLinter]string, out, errOut io.Writer, jsonOut bool) int {
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	if err := checkAuditDir(resolved); err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	git := audit.ObserveGitFacts(ctx, resolved)
	plan, err := audit.CompileOrdinaryScope(ctx, resolved)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}

	files, err := audit.FreezeFiles(ctx, resolved, plan.Inventory)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	tools := &toolLog{}
	var visual map[string]any
	var images map[string][]byte
	if visualSpec != "" {
		visual, images, err = audit.RunOrdinaryVisual(ctx, plan, visualSpec)
		if err != nil {
			fmt.Fprintln(errOut, "legion audit: --visual-spec:", err)
			return 2
		}
	}
	gateFacts, gateRows := audit.ImportGate(ordinaryGate, resolved, git)
	outcomes, extras := executeNativePlanDetailed(ctx, nativeExecEnv{root: resolved, plan: plan, shellcheck: shellcheck, timeout: timeout, assets: assets, tools: tools, ordinary: true, visual: visual, gate: gateFacts})
	records, outputs := tools.records()
	executed, err := audit.ExecutedOutputs(plan, outcomes)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	if outputs == nil {
		outputs = map[string][]byte{}
	}
	for name, raw := range executed {
		outputs[name] = raw
	}
	for name, raw := range images {
		outputs[name] = raw
	}
	evidence := map[string]string{}
	for _, r := range records {
		if r.Output != "" && r.Check != "code.javascript.native" && r.Check != "code.python" {
			evidence[r.Check] = r.Output
		}
	}
	applicable := map[string]bool{}
	for _, p := range plan.Providers {
		applicable[p.ID] = true
	}
	for _, id := range audit.SourceCoverageChecks() {
		applicable[id] = true
	}
	table := audit.RunToolTable(ctx, resolved, files, audit.ToolTableOptions{Applicable: applicable, HasGate: gateFacts.Configured, Gate: gateFacts})
	records = append(records, table.Records...)
	for name, raw := range table.Outputs {
		outputs[name] = raw
	}
	gateByID := map[string]audit.CheckRow{}
	for _, r := range gateRows {
		gateByID[r.ID] = r
	}
	rows, findings, err := audit.BuildCheckRows(audit.OrdinaryCheckInput{Plan: plan, Outcomes: outcomes, Extras: extras, Evidence: evidence, Gate: gateByID, GateOn: gateFacts.Configured, Tools: table.Outcomes})
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	findings = audit.AppendOfflineSignals(resolved, files, rows, findings)
	scopes := audit.BuildLensScopes(plan, files)
	rows = markUnplannableLenses(append(gateRows, rows...), scopes, audit.SampleOnlyLenses(plan, files))
	if err := audit.PrepareObservations(plan, files, rows, outputs); err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	facts := audit.NewOrdinaryFacts(git, files, gateFacts, records, rows, findings)
	facts.Observations = audit.ObservationIndex
	for name := range images {
		facts.Visual = append(facts.Visual, name)
	}
	sort.Strings(facts.Visual)
	runDir, err := newOrdinaryRunDir(resolved, files.Digest)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	if err := writeOrdinaryRun(runDir, files, scopes, facts, outputs, resolved); err != nil {
		fmt.Fprintln(errOut, "legion audit:", err)
		return 1
	}
	verdict := audit.PreReviewVerdict(facts)
	counts := audit.CheckCounts(rows)
	if jsonOut {
		return writeJSONExit(out, map[string]any{
			"schemaVersion": 1, "kind": "legion-audit-ordinary-run", "run": runDir, "folder": resolved, "verdict": verdict,
			"counts": counts, "checks": rows, "artifacts": map[string]string{"facts": filepath.Join(runDir, "facts.json"), "files": filepath.Join(runDir, "files.json"), "status": filepath.Join(runDir, "status.md")},
		}, ordinaryExit(verdict))
	}
	fmt.Fprintf(out, "legion audit %s\nrun: %s\nchecks: %d CHECKED, %d NA, %d GAP\nfiles: %d frozen, %d judged\nverdict before review: %s\n", resolved, runDir, counts[audit.CheckChecked], counts[audit.CheckNA], counts[audit.CheckGap], len(files.Files), len(files.Judged()), verdict)
	for _, why := range audit.PreReviewBlockers(facts) {
		fmt.Fprintf(out, "blocking: %s\n", why)
	}
	fmt.Fprintf(out, "\n%s", audit.RenderStatusTable(rows, resolved, runDir))
	fmt.Fprintf(out, "\nnext: /audit reviews the code in units; or legion audit units %s, then legion audit report %s\n", runDir, runDir)
	return ordinaryExit(verdict)
}

// markUnplannableLenses turns the pending-review gap of a lens that cannot be planned into the gap that says so.
func markUnplannableLenses(rows []audit.CheckRow, scopes audit.LensScopes, samplesOnly map[string]bool) []audit.CheckRow {
	for i, row := range rows {
		if row.Kind != "reviewer" || row.Status != audit.CheckGap {
			continue
		}
		if _, ok := scopes.Lenses[row.ID]; ok {
			continue
		}
		if samplesOnly[row.ID] {
			rows[i].Status, rows[i].Gaps, rows[i].Close, rows[i].Rerun = audit.CheckNA, nil, "", ""
			rows[i].Reason = "every file it covers is a test sample, a minified bundle or a dated record"
			continue
		}
		rows[i].Gaps = []string{"reasoning-lens-unplannable:" + row.ID}
		rows[i].Reason = "the lens adjudicates scanner candidates or holds no readable file, so no unit can be planned for it from the frozen file list"
		rows[i].Rerun = "legion audit " + audit.FolderToken
		rows[i].Close = ""
	}
	return rows
}

// checkAuditDir runs before any scanner, so an unusable output folder costs a second and not a whole run.
func checkAuditDir(root string) error {
	info, err := os.Lstat(filepath.Join(root, ".audit"))
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.IsDir() {
		return nil
	}
	return errors.New(".audit must be an actual directory under the audited folder")
}

func newOrdinaryRunDir(root, filesDigest string) (string, error) {
	if err := checkAuditDir(root); err != nil {
		return "", err
	}
	auditDir := filepath.Join(root, ".audit")
	if err := os.MkdirAll(auditDir, 0o755); err != nil {
		return "", err
	}
	if f, err := os.OpenFile(filepath.Join(auditDir, ".gitignore"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644); err == nil {
		_, werr := f.WriteString("*\n")
		if cerr := f.Close(); werr != nil || cerr != nil {
			return "", errors.Join(werr, cerr)
		}
	}
	id := time.Now().UTC().Format("20060102T150405Z") + "-" + strings.TrimPrefix(filesDigest, "sha256:")[:8]
	for n := 1; n <= 100; n++ {
		name := id
		if n > 1 {
			name = id + "-" + strconv.Itoa(n)
		}
		dir := filepath.Join(auditDir, name)
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", errors.New("no free run folder name under .audit")
}

func writeOrdinaryRun(runDir string, files audit.FrozenFiles, scopes audit.LensScopes, facts audit.OrdinaryFacts, outputs map[string][]byte, folder string) error {
	if err := audit.WriteFrozenFiles(runDir, files); err != nil {
		return err
	}
	if err := audit.WriteLensScopes(runDir, scopes); err != nil {
		return err
	}
	if err := audit.WriteOutputIndex(runDir, outputs); err != nil {
		return err
	}
	facts.OutputIndex = audit.OrdinaryEvidenceIndex
	names := make([]string, 0, len(outputs))
	for name := range outputs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(runDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, outputs[name], 0o600); err != nil {
			return err
		}
	}
	if err := audit.WriteOrdinaryFacts(runDir, facts); err != nil {
		return err
	}
	table := "# Status\n\n" + audit.RenderStatusTable(facts.Checks, folder, runDir)
	return os.WriteFile(filepath.Join(runDir, "status.md"), []byte(table), 0o644)
}
