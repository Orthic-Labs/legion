package audit

// Continuation validation mirrors engine/crates/legion-audit/src/continuation.rs.
// A continuation is a linked child ledger, never a fresh budget.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	ContinuationFile       = "continuation.json"
	continuationActiveFile = "continuation-active.json"
	continuationKind       = "legion-audit-continuation"
	continuationStop       = "incomplete:budget-overrun"
)

var ErrContinuation = errors.New("continuation validation failed")

func continuationError(reason string) error { return fmt.Errorf("%w: %s", ErrContinuation, reason) }

func continuationJSON(path string) (map[string]any, error) {
	v, _, err := readContinuation(path)
	return v, err
}

// Hash exactly the manifest bytes used to resolve the parent.
func readContinuation(path string) (map[string]any, string, error) {
	b, err := boundedRead(path, 16<<20)
	if err != nil {
		return nil, "", continuationError("cannot read artifact")
	}
	var v map[string]any
	if ValidateEvidenceJSON(b) != nil || json.Unmarshal(b, &v) != nil || v == nil {
		return nil, "", continuationError("invalid continuation JSON")
	}
	h := sha256.Sum256(b)
	return v, hex.EncodeToString(h[:]), nil
}

// LockRoot resolves the root whose lock must be acquired before validating a run.
func LockRoot(run string) (string, error) {
	run, err := filepath.Abs(run)
	if err != nil {
		return "", continuationError("invalid run path")
	}
	manifestPath := filepath.Join(run, ContinuationFile)
	if _, statErr := os.Lstat(manifestPath); statErr == nil {
		m, err := continuationJSON(manifestPath)
		if err != nil {
			return "", err
		}
		if m["schemaVersion"] != float64(1) || m["kind"] != continuationKind || !samePath(run, stringValue(m["child"])) {
			return "", continuationError("continuation identity/schema mismatch")
		}
		return filepath.Abs(stringValue(m["parent"]))
	}
	if state, e := continuationJSON(filepath.Join(run, "state.json")); e == nil && stringValue(state["continuationDigest"]) != "" {
		return "", continuationError("continuation ancestry missing; budget cannot reset")
	}
	if dispatch, e := continuationJSON(filepath.Join(run, "dispatch.json")); e == nil {
		if _, ok := dispatch["continuationRecipe"]; ok {
			return "", continuationError("continuation recipe has no linked ancestry; fresh budget refused")
		}
	}
	return run, nil
}

func samePath(a, b string) bool {
	x, e1 := filepath.Abs(a)
	y, e2 := filepath.Abs(b)
	return e1 == nil && e2 == nil && filepath.Clean(x) == filepath.Clean(y)
}
func stringValue(v any) string { s, _ := v.(string); return s }

// ValidateContinuationLineage verifies immutable parent, recipe, ownership and inherited accounting.
func ValidateContinuationLineage(run string) (map[string]any, error) {
	manifestPath := filepath.Join(run, ContinuationFile)
	if _, err := os.Lstat(manifestPath); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	m, digest, err := readContinuation(manifestPath)
	if err != nil {
		return nil, err
	}
	if m["schemaVersion"] != float64(1) || m["kind"] != continuationKind || strings.TrimSpace(stringValue(m["operatorInstruction"])) == "" {
		return nil, continuationError("continuation ancestry identity/schema invalid")
	}
	parent, child := stringValue(m["parent"]), stringValue(m["child"])
	if !filepath.IsAbs(parent) || !filepath.IsAbs(child) || !samePath(run, child) || samePath(parent, child) {
		return nil, continuationError("continuation ancestry identity/schema invalid")
	}
	active, err := continuationJSON(filepath.Join(parent, continuationActiveFile))
	if err != nil {
		return nil, err
	}
	if active["schemaVersion"] != float64(1) || active["kind"] != "legion-audit-continuation-owner" || !samePath(stringValue(active["child"]), child) || stringValue(active["manifestDigest"]) != digest {
		return nil, continuationError("continuation ownership binding mismatch or sibling fork")
	}
	state, err := continuationJSON(filepath.Join(run, "state.json"))
	if err != nil {
		return nil, err
	}
	parentState, err := continuationJSON(filepath.Join(parent, "state.json"))
	if err != nil {
		return nil, err
	}
	if stringValue(parentState["terminalStatus"]) != continuationStop || stringValue(state["historicalTerminalStatus"]) != continuationStop || stringValue(state["continuationDigest"]) != digest {
		return nil, continuationError("continuation inherited stop/accounting binding changed")
	}
	return map[string]any{"schemaVersion": 1, "kind": continuationKind, "parent": parent, "child": child, "manifestDigest": digest, "historicalTerminalStatus": continuationStop, "historicalGap": "reasoning-budget-history:" + continuationStop, "operatorInstruction": stringValue(m["operatorInstruction"])}, nil
}

// ContinuationFiles returns deterministic regular-file names below root.
func ContinuationFiles(root string) ([]string, error) {
	var out []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, e error) error {
		if e != nil {
			return e
		}
		if info.Mode().IsRegular() {
			out = append(out, strings.TrimPrefix(filepath.ToSlash(path), filepath.ToSlash(root)+"/"))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
