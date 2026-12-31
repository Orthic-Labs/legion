// Package arcane contains the no-model host boundary used by V5 Delivery.
package arcane

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	Executable    string
	ContractHash  string
	AppVersion    string
	Target        string
	OrderID       string
	OrderRevision int
	AttemptID     string
	RequestID     string
	Candidate     string
	Tree          string
}

type CodeRightRun struct {
	Argv          []string
	Qualification CodeRightQualification
}

type CodeRightHostReceipt struct {
	Qualification CodeRightQualification `json:"qualification"`
	Status        string                 `json:"status"` // pass, fail, cancelled, unknown
	ExitCode      int                    `json:"exit_code"`
	OutputDigest  string                 `json:"output_digest,omitempty"`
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
	q.Executable = exe
	return CodeRightRun{Argv: []string{exe, "run", "--workspace", workspace, "--print", "--output-format", "json", "--request-id", q.RequestID, "--permission-mode", "auto-safe", prompt}, Qualification: q}, nil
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

func ValidateCodeRightReceipt(r CodeRightHostReceipt, q CodeRightQualification) error {
	if r.Qualification.Executable != q.Executable || r.Qualification.ContractHash != q.ContractHash || r.Qualification.AppVersion != q.AppVersion || r.Qualification.Target != q.Target || r.Qualification.OrderID != q.OrderID || r.Qualification.OrderRevision != q.OrderRevision || r.Qualification.AttemptID != q.AttemptID || r.Qualification.RequestID != q.RequestID || r.Qualification.Candidate != q.Candidate || r.Qualification.Tree != q.Tree {
		return fmt.Errorf("CodeRight receipt qualification mismatch")
	}
	if r.Status != "pass" && r.Status != "fail" && r.Status != "cancelled" && r.Status != "unknown" {
		return fmt.Errorf("invalid CodeRight receipt status %q", r.Status)
	}
	return nil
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
