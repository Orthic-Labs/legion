// Package arcane contains the no-model host boundary used by V5 Delivery.
package arcane

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// CodeRightContract is the small, source-independent subset of
// `coderight contract --json` needed to qualify a host before any model run.
// Unknown manifest fields remain forward-compatible.
type CodeRightContract struct {
	Contract        string   `json:"contract"`
	ContractVersion int      `json:"contract_version"`
	Schema          string   `json:"schema"`
	App             string   `json:"app"`
	AppVersion      string   `json:"app_version"`
	BundleID        string   `json:"bundle_id"`
	Platforms       []string `json:"platforms"`
}

// CodeRightHostAdapter only builds and validates typed argv/receipts. It does
// not start CodeRight, a daemon, a provider, or a model.
type CodeRightHostAdapter struct {
	Executable       string
	ExpectedContract int
}

type CodeRightQualification struct {
	Executable     string
	ExecutableHash string
	Authority      string
	Provider       string
	Model          string
	Toolset        string
	MaxTurns       uint32
	MaxSeconds     uint64
	MaxConcurrency uint32
	Lease          string
	BudgetMicros   int64
	SessionID      string
	Workspace      string
	PromptDigest   string
	ContractHash   string
	AppVersion     string
	Target         string
	OrderID        string
	OrderRevision  int
	AttemptID      string
	RequestID      string
	Candidate      string
	Tree           string
}

type CodeRightRun struct {
	Argv          []string
	Qualification CodeRightQualification
}

// CodeRightNativeSpend models the R44 terminal spend object. All fields
// must be present: an omitted field is uncertainty, never a zero.
type CodeRightNativeSpend struct {
	Currency         *string   `json:"currency"`
	LimitMicros      *int64    `json:"limit_micro"`
	ReservedMicros   *int64    `json:"reserved_micro"`
	SpentMicros      *int64    `json:"spent_micro"`
	UnknownCalls     *int64    `json:"unknown_calls"`
	UnknownDelegates *[]string `json:"unknown_delegates"`
}

type CodeRightHostReceipt struct {
	Qualification    CodeRightQualification `json:"qualification"`
	Status           string                 `json:"status"` // pass, fail, cancelled, unknown
	ExitCode         int                    `json:"exit_code"`
	OutputDigest     string                 `json:"output_digest,omitempty"`
	SessionID        string                 `json:"session_id"`
	RequestID        string                 `json:"request_id"`
	SettlementDigest string                 `json:"settlement_digest"`
	SpendMicros      *int64                 `json:"spend_micros"`
	NativeSpend      json.RawMessage        `json:"native_spend"`
}

// ContractArgv is the only host probe required before a model-bearing run.
// Its output is a static manifest and cannot call a provider.
func (a CodeRightHostAdapter) ContractArgv() ([]string, error) {
	exe, err := a.executable()
	if err != nil {
		return nil, err
	}
	return []string{exe, "contract", "--json"}, nil
}

// ParseContract validates the manifest returned by ContractArgv and returns a
// content digest for binding receipts to this exact installed host contract.
func (a CodeRightHostAdapter) ParseContract(raw []byte) (CodeRightContract, string, error) {
	var c CodeRightContract
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, "", fmt.Errorf("coderight contract JSON: %w", err)
	}
	min := a.ExpectedContract
	if min == 0 {
		min = 2
	}
	if c.Contract != "coderight-cli" || c.ContractVersion < min || c.Schema != "rightkit-agent-tools/app-contract/1" || c.App != "coderight" {
		return c, "", fmt.Errorf("unsupported coderight contract %q v%d", c.Contract, c.ContractVersion)
	}
	if strings.TrimSpace(c.AppVersion) == "" || strings.TrimSpace(c.BundleID) == "" {
		return c, "", fmt.Errorf("coderight contract lacks app version or bundle id")
	}
	h := sha256.Sum256(raw)
	return c, "sha256:" + hex.EncodeToString(h[:]), nil
}

// QualifyContract adds the target binding to manifest validation without
// starting CodeRight or contacting a provider.
func (a CodeRightHostAdapter) QualifyContract(raw []byte, target string) (CodeRightContract, string, error) {
	c, digest, err := a.ParseContract(raw)
	if err != nil {
		return c, "", err
	}
	for _, platform := range c.Platforms {
		if platform == target {
			return c, digest, nil
		}
	}
	return c, "", fmt.Errorf("coderight contract does not declare target %q", target)
}

// BindRun creates a deferred, exact argv packet. It requires a request ID and
// candidate identity, and deliberately omits --ephemeral: CodeRight's CLI
// rejects request-id together with ephemeral/no-session. The caller may pass
// this argv to an authorized host executor later; this adapter never runs it.
func (a CodeRightHostAdapter) BindRun(workspace, prompt string, q CodeRightQualification) (CodeRightRun, error) {
	exe, err := a.executable()
	if err != nil {
		return CodeRightRun{}, err
	}
	if strings.TrimSpace(workspace) == "" || strings.TrimSpace(prompt) == "" || strings.TrimSpace(q.AppVersion) == "" || strings.TrimSpace(q.Target) == "" || strings.TrimSpace(q.OrderID) == "" || q.OrderRevision < 1 || strings.TrimSpace(q.AttemptID) == "" || !safeToken(q.RequestID) || !digest(q.ContractHash) || !treeID(q.Tree) || !objectID(q.Candidate) {
		return CodeRightRun{}, fmt.Errorf("incomplete CodeRight host qualification binding")
	}
	if !safeToken(q.Authority) || !safeToken(q.Provider) || !safeToken(q.Model) || !safeToken(q.Toolset) || q.MaxTurns == 0 || q.MaxSeconds == 0 || q.MaxConcurrency != 1 || !safeToken(q.Lease) || q.BudgetMicros <= 0 || len(q.RequestID) > 256 {
		return CodeRightRun{}, fmt.Errorf("direct CodeRight CLI requires explicit authority, lease, route, toolset, time, single-session concurrency and spend limits")
	}
	workspace, err = filepath.Abs(workspace)
	if err != nil {
		return CodeRightRun{}, err
	}
	file, err := os.Open(exe)
	if err != nil {
		return CodeRightRun{}, err
	}
	defer file.Close()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return CodeRightRun{}, err
	}
	actual := "sha256:" + hex.EncodeToString(h.Sum(nil))
	if q.ExecutableHash != actual {
		return CodeRightRun{}, fmt.Errorf("CodeRight executable digest changed or absent")
	}
	sessionID := coderightRequestSessionID(q.RequestID)
	if (q.SessionID != "" && q.SessionID != sessionID) || (q.Workspace != "" && q.Workspace != workspace) || (q.PromptDigest != "" && q.PromptDigest != Digest([]byte(prompt))) {
		return CodeRightRun{}, fmt.Errorf("CodeRight run identity changed")
	}
	q.Executable, q.Workspace, q.PromptDigest, q.SessionID = exe, workspace, Digest([]byte(prompt)), sessionID
	budget := fmt.Sprintf("%d.%06d", q.BudgetMicros/1000000, q.BudgetMicros%1000000)
	// This packet is for an explicitly authorized disposable direct invocation,
	// not Prana delegation. It does not confer actual trust or execute anything.
	return CodeRightRun{Argv: []string{exe, "run", "--workspace", workspace, "--print", "--output-format", "json", "--request-id", q.RequestID, "--permission-mode", "auto-safe", "--provider", q.Provider, "--model", q.Model, "--toolset", q.Toolset, "--no-mcp", "--max-turns", strconv.FormatUint(uint64(q.MaxTurns), 10), "--max-budget-usd", budget, "--", prompt}, Qualification: q}, nil
}

// BindQualifiedRun performs manifest/target qualification and argv binding in
// one no-model operation. This is the preferred host entry point.
func (a CodeRightHostAdapter) BindQualifiedRun(raw []byte, workspace, prompt string, q CodeRightQualification) (CodeRightRun, error) {
	c, contractHash, err := a.QualifyContract(raw, q.Target)
	if err != nil {
		return CodeRightRun{}, err
	}
	if q.ContractHash != contractHash {
		return CodeRightRun{}, fmt.Errorf("CodeRight contract digest changed")
	}
	q.AppVersion = c.AppVersion
	return a.BindRun(workspace, prompt, q)
}

// ValidateCodeRightReceipt checks the binding and shape of a trusted host receipt.
// The external host still must authenticate and read back actual output and spend;
// this function cannot turn caller-supplied digests into authoritative evidence.
func ValidateCodeRightReceipt(r CodeRightHostReceipt, q CodeRightQualification) error {
	if r.Qualification != q || r.RequestID != q.RequestID || r.SessionID != q.SessionID || q.SessionID != coderightRequestSessionID(q.RequestID) || q.OrderRevision < 1 || !safeToken(q.Lease) || q.MaxSeconds == 0 || q.MaxConcurrency != 1 {
		return fmt.Errorf("CodeRight receipt qualification mismatch")
	}
	if !digest(r.OutputDigest) || !digest(r.SettlementDigest) || r.SpendMicros == nil || *r.SpendMicros < 0 || *r.SpendMicros > q.BudgetMicros {
		return fmt.Errorf("CodeRight receipt lacks terminal output or bounded settlement")
	}
	// The native R44 accounting result must account for every call and
	// delegate, with nothing still reserved. A wrapper's spend claim alone
	// cannot establish a terminal settlement.
	var spend CodeRightNativeSpend
	if Digest(r.NativeSpend) != r.SettlementDigest || json.Unmarshal(r.NativeSpend, &spend) != nil ||
		spend.Currency == nil || *spend.Currency != "USD" || spend.LimitMicros == nil || *spend.LimitMicros != q.BudgetMicros ||
		spend.ReservedMicros == nil || *spend.ReservedMicros != 0 || spend.SpentMicros == nil || *spend.SpentMicros != *r.SpendMicros ||
		spend.UnknownCalls == nil || *spend.UnknownCalls != 0 || spend.UnknownDelegates == nil || len(*spend.UnknownDelegates) != 0 {
		return fmt.Errorf("CodeRight native spend missing, unsettled or unpriced")
	}
	switch r.Status {
	case "pass":
		if r.ExitCode != 0 {
			return fmt.Errorf("CodeRight pass has nonzero exit")
		}
	case "fail", "cancelled":
		if r.ExitCode == 0 {
			return fmt.Errorf("CodeRight non-pass has successful exit")
		}
	default:
		return fmt.Errorf("unsettled CodeRight receipt status %q", r.Status)
	}
	return nil
}

// The supported direct CLI derives its durable session from the request ID.
func coderightRequestSessionID(requestID string) string {
	h := sha256.Sum256([]byte("coderight-run-request\n" + requestID))
	return "req-" + hex.EncodeToString(h[:])[:32]
}

func (a CodeRightHostAdapter) executable() (string, error) {
	if strings.TrimSpace(a.Executable) == "" {
		return "", fmt.Errorf("missing CodeRight executable")
	}
	exe, err := filepath.Abs(a.Executable)
	if err != nil {
		return "", fmt.Errorf("CodeRight executable: %w", err)
	}
	info, err := os.Stat(exe)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("CodeRight executable is not a file")
	}
	return filepath.Clean(exe), nil
}

func digest(s string) bool {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "sha256:")
	if len(s) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func treeID(s string) bool {
	return digest(s) || objectID(strings.TrimPrefix(strings.TrimSpace(s), "git-tree:"))
}

func objectID(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func safeToken(s string) bool {
	return strings.TrimSpace(s) == s && s != "" && !strings.ContainsAny(s, "\x00\r\n \t")
}
