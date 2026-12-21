package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ShellRunConfig binds execution to a previously frozen plan and inventory.
// The runner never derives scope from the filesystem.
type ShellRunConfig struct {
	Root         string
	Plan         []byte
	Inventory    []byte
	ShellCheck   string
	ExpectedJSON []byte
	Timeout      time.Duration
}

type ShellRunResult struct {
	Status          string   `json:"status"`
	Reason          string   `json:"reason"`
	ExitCode        int      `json:"exitCode"`
	PlanDigest      string   `json:"planDigest"`
	InventoryDigest string   `json:"inventoryDigest"`
	Selected        []string `json:"selected"`
	Examined        int      `json:"examined"`
	Findings        int      `json:"findings"`
	Unresolved      int      `json:"unresolved"`
	EvidenceDigest  string   `json:"evidenceDigest"`
	ExpectedDigest  string   `json:"expectedDigest,omitempty"`
	ExpectedReport  []byte   `json:"expectedReport,omitempty"`
	SelectionDigest string   `json:"selectionDigest"`
	RawReport       []byte   `json:"rawReport,omitempty"`
}

const (
	ShellRunMatch         = "MATCH"
	ShellRunContradictory = "CONTRADICTORY"
	ShellRunUnknown       = "UNKNOWN"
)
const maxShellReportBytes = 16 << 20

// ShellReasonNoComparison is the reason of a ShellCheck run that was readable and in scope but had no second report to match.
const ShellReasonNoComparison = "missing comparison evidence"

// RunShellCheck executes the exact argv accepted by the native ShellCheck
// provider. Missing, empty, malformed or incomplete evidence never passes.
func RunShellCheck(ctx context.Context, cfg ShellRunConfig) (ShellRunResult, error) {
	plan, err := ParseShellPlanWithInventory(cfg.Plan, cfg.Inventory)
	if err != nil {
		return ShellRunResult{}, err
	}
	return runBoundShellCheck(ctx, cfg, plan)
}

// RunOrdinaryShellCheck binds the selector to the frozen inventory directly.
// Signed-plan parsing remains mandatory on the separate release route.
func RunOrdinaryShellCheck(ctx context.Context, cfg ShellRunConfig, scope *NativePlan) (ShellRunResult, error) {
	if scope == nil || scope.providerInputs == nil || len(cfg.Plan) > 0 || len(cfg.ExpectedJSON) > 0 {
		return ShellRunResult{}, errors.New("ordinary shell check requires an unsigned scope")
	}
	for _, p := range scope.Providers {
		if p.ID != shellPlanProviderID {
			continue
		}
		selector, err := json.Marshal(p.Selector)
		if err != nil {
			return ShellRunResult{}, err
		}
		plan, err := bindShellInventory(ShellPlan{RepositoryID: scope.Repository, InventoryGeneration: scope.Generation, InventoryDigest: scope.InventoryDigest, ProviderID: p.ID, Selector: selector, DenominatorDigest: p.DenominatorDigest, DenominatorCount: uint64(p.DenominatorCount), sourceSides: map[string]any{}}, scope.Inventory)
		if err != nil {
			return ShellRunResult{}, err
		}
		return runBoundShellCheck(ctx, cfg, plan)
	}
	return ShellRunResult{}, errors.New("ShellCheck is outside the frozen scope")
}

func runBoundShellCheck(ctx context.Context, cfg ShellRunConfig, plan ShellPlan) (ShellRunResult, error) {
	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}
	if cfg.Root == "" || cfg.ShellCheck == "" {
		return ShellRunResult{}, errors.New("shell run requires root and shellcheck")
	}
	root, err := filepath.Abs(cfg.Root)
	if err != nil {
		return ShellRunResult{}, errors.New("invalid repository root")
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return ShellRunResult{}, errors.New("repository root is not a directory")
	}
	paths := plan.Selected
	if len(cfg.ExpectedJSON) > maxShellReportBytes {
		return ShellRunResult{}, errors.New("expected report exceeds limit")
	}
	if len(paths) == 0 || len(plan.baseDigests) > 0 {
		return ShellRunResult{}, errors.New("shell run needs a nonempty current-source selection")
	}
	// The native provider resolves paths from the repository. Verify selected
	// bytes on both sides of execution and isolate scanner-owned home files.
	if err := verifyShellSources(ctx, root, plan); err != nil {
		return ShellRunResult{}, err
	}
	home, err := os.MkdirTemp("", "legion-shell-")
	if err != nil {
		return ShellRunResult{}, err
	}
	defer os.RemoveAll(home)
	args := []string{"--norc", "-f", "json", "--severity=style", "--"}
	for _, p := range paths {
		args = append(args, "./"+filepath.ToSlash(p))
	}
	size := 0
	for _, arg := range args {
		size += len(arg)
	}
	if size > 32*1024 {
		return ShellRunResult{}, errors.New("shellcheck arguments exceed native limit")
	}
	cmd := exec.CommandContext(ctx, cfg.ShellCheck, args...)
	cmd.Dir = root
	cmd.Env = shellCheckEnv(home)
	var stdout bytes.Buffer
	cmd.Stdout = &boundedBuffer{buf: &stdout, limit: maxShellReportBytes}
	err = cmd.Run()
	if ctx.Err() != nil {
		return ShellRunResult{}, ctx.Err()
	}
	if err := verifyShellSources(ctx, root, plan); err != nil {
		return ShellRunResult{}, err
	}
	res := ShellRunResult{Status: ShellRunUnknown, PlanDigest: plan.PlanDigest, InventoryDigest: plan.InventoryDigest, Selected: paths, RawReport: append([]byte(nil), stdout.Bytes()...), SelectionDigest: digestBytes([]byte(strings.Join(paths, "\x00")))}
	res.EvidenceDigest = digestBytes(stdout.Bytes())
	if len(cfg.ExpectedJSON) > 0 {
		res.ExpectedDigest = digestBytes(cfg.ExpectedJSON)
		res.ExpectedReport = append([]byte(nil), cfg.ExpectedJSON...)
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return ShellRunResult{}, fmt.Errorf("shellcheck execution: %w", err)
		}
		res.ExitCode = exit.ExitCode()
	}
	compareShellReports(&res)
	return res, nil
}

// shellCheckEnv mirrors native scanner execution: only process-discovery and
// platform scratch variables cross the runner boundary. In particular,
// SHELLCHECK_OPTS and project configuration variables must not alter a bound
// run while still producing apparently valid JSON.
func shellCheckEnv(home string) []string {
	allowed := map[string]bool{
		"PATH": true, "PATHEXT": true, "SystemRoot": true, "COMSPEC": true,
		"TEMP": true, "TMP": true,
	}
	var env []string
	for _, entry := range os.Environ() {
		name, _, ok := strings.Cut(entry, "=")
		if !ok || strings.EqualFold(name, "HOME") || strings.EqualFold(name, "USERPROFILE") {
			continue
		}
		keep := false
		for candidate := range allowed {
			if strings.EqualFold(name, candidate) {
				keep = true
				break
			}
		}
		if keep {
			env = append(env, entry)
		}
	}
	return append(env, "HOME="+home, "USERPROFILE="+home)
}

func verifyShellSources(ctx context.Context, root string, plan ShellPlan) error {
	source, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer source.Close()
	for _, p := range plan.Selected {
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Localize(p)
		if err != nil {
			return errors.New("invalid selected path")
		}
		info, err := source.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("selected source is missing or irregular")
		}
		file, err := source.Open(rel)
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, readErr := io.Copy(hash, io.LimitReader(file, info.Size()+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || n != info.Size() || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != plan.sourceDigests[p] {
			return errors.New("selected source differs from frozen inventory")
		}
	}
	return nil
}

func compareShellReports(res *ShellRunResult) {
	res.Status, res.Reason = ShellRunUnknown, "shellcheck execution failed"
	res.Examined, res.Findings, res.Unresolved = 0, 0, 0
	if res.ExitCode != 0 && res.ExitCode != 1 {
		return
	}
	parity, err := TranslateShellCheckReport(res.RawReport, res.Selected)
	if err != nil || len(bytes.TrimSpace(res.RawReport)) == 0 || bytes.TrimSpace(res.RawReport)[0] != '[' {
		res.Reason = "invalid ShellCheck evidence"
		return
	}
	res.Findings, res.Unresolved = len(parity.Findings), len(parity.Gaps)
	if res.Unresolved != 0 || (res.ExitCode == 0) != (res.Findings == 0) {
		res.Reason = "ShellCheck findings conflict with execution or scope"
		return
	}
	res.Examined = len(res.Selected)
	expected := bytes.TrimSpace(res.ExpectedReport)
	if len(expected) == 0 || expected[0] != '[' {
		res.Reason = ShellReasonNoComparison
		return
	}
	want, err := TranslateShellCheckReport(expected, res.Selected)
	if err != nil || len(want.Gaps) > 0 {
		res.Reason = "comparison evidence is incomplete"
		return
	}
	if parityEquivalent(parity, want) {
		res.Status, res.Reason = ShellRunMatch, "ShellCheck evidence matches expected report"
	} else {
		res.Status, res.Reason = ShellRunContradictory, "ShellCheck evidence contradicts expected report"
	}
}

func parityEquivalent(a, b ShellParityResult) bool {
	if len(a.Findings) != len(b.Findings) {
		return false
	}
	for i := range a.Findings {
		x, y := a.Findings[i], b.Findings[i]
		if x.Ordinal != y.Ordinal || x.Rule != y.Rule || x.Severity != y.Severity || x.Path != y.Path || x.Line != y.Line || x.Message != y.Message || x.RawFindingDigest != y.RawFindingDigest {
			return false
		}
	}
	return true
}

// VerifyShellRunReport reads back runner output and refuses a false pass.
func VerifyShellRunReport(raw []byte) (ShellRunResult, error) {
	var out ShellRunResult
	if err := ValidateEvidenceJSON(raw); err != nil {
		return out, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return out, err
	}
	if out.PlanDigest == "" || out.InventoryDigest == "" || len(out.Selected) == 0 || !slices.IsSorted(out.Selected) {
		return out, errors.New("missing shell selection or plan identity")
	}
	for i, p := range out.Selected {
		if shellCheckPath(p) != nil || (i > 0 && p == out.Selected[i-1]) {
			return out, errors.New("invalid shell selection")
		}
	}
	if len(out.RawReport) > maxShellReportBytes || len(out.ExpectedReport) > maxShellReportBytes ||
		digestBytes(out.RawReport) != out.EvidenceDigest ||
		digestBytes([]byte(strings.Join(out.Selected, "\x00"))) != out.SelectionDigest {
		return out, errors.New("shell evidence or selection digest mismatch")
	}
	expectedDigest := ""
	if len(out.ExpectedReport) > 0 {
		expectedDigest = digestBytes(out.ExpectedReport)
	}
	if out.ExpectedDigest != expectedDigest {
		return out, errors.New("expected report digest mismatch")
	}
	check := out
	compareShellReports(&check)
	if out.Status != check.Status || out.Reason != check.Reason || out.Findings != check.Findings ||
		out.Unresolved != check.Unresolved || out.Examined != check.Examined {
		return out, errors.New("shell verdict does not follow from supplied evidence")
	}
	return out, nil
}

type boundedBuffer struct {
	buf   *bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buf.Len() {
		return 0, errors.New("shellcheck output exceeds limit")
	}
	return b.buf.Write(p)
}

func digestBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}
