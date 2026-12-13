package audit

// Continuation validation mirrors engine/crates/legion-audit/src/continuation.rs.
// A continuation is a linked child ledger, never a fresh budget.
import (
	"bytes"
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
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if ValidateEvidenceJSON(b) != nil || dec.Decode(&v) != nil || v == nil {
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
		if m["schemaVersion"] != json.Number("1") || m["kind"] != continuationKind || !samePath(run, stringValue(m["child"])) || !filepath.IsAbs(stringValue(m["parent"])) {
			return "", continuationError("continuation identity/schema mismatch")
		}
		return filepath.Abs(stringValue(m["parent"]))
	}
	// A damaged ledger must never look like a fresh root.
	for _, name := range []string{"next-state.json", "lens-dispatch.json"} {
		path := filepath.Join(run, name)
		if _, e := os.Lstat(path); errors.Is(e, os.ErrNotExist) {
			continue
		}
		doc, e := continuationJSON(path)
		if e != nil {
			return "", e
		}
		if name == "next-state.json" {
			if _, linked := doc["continuationDigest"].(string); linked {
				return "", continuationError("continuation ancestry missing; budget cannot reset")
			}
		} else if _, linked := doc["continuationRecipe"]; linked {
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
		_, err := LockRoot(run)
		return nil, err
	}
	m, digest, err := readContinuation(manifestPath)
	if err != nil {
		return nil, err
	}
	if m["schemaVersion"] != json.Number("1") || m["kind"] != continuationKind || strings.TrimSpace(stringValue(m["operatorInstruction"])) == "" {
		return nil, continuationError("continuation ancestry identity/schema invalid")
	}
	parent, child := stringValue(m["parent"]), stringValue(m["child"])
	if !filepath.IsAbs(parent) || !filepath.IsAbs(child) || !samePath(run, child) || samePath(parent, child) {
		return nil, continuationError("continuation ancestry identity/schema invalid")
	}
	for key := range m {
		switch key {
		case "schemaVersion", "kind", "parent", "child", "operatorInstruction", "parentFiles", "childRecipe", "inheritedState", "planGeneration":
		default:
			return nil, continuationError("unexpected continuation field")
		}
	}
	for _, dir := range []string{parent, child} {
		canonical, e := filepath.EvalSymlinks(dir)
		if e != nil || !samePath(canonical, dir) {
			return nil, continuationError("continuation path is not canonical")
		}
	}
	if _, e := os.Lstat(filepath.Join(parent, ContinuationFile)); !errors.Is(e, os.ErrNotExist) {
		return nil, continuationError("continuation parent must be original root")
	}
	active, err := continuationJSON(filepath.Join(parent, continuationActiveFile))
	if err != nil {
		return nil, err
	}
	if active["schemaVersion"] != json.Number("1") || active["kind"] != "legion-audit-continuation-owner" || !samePath(stringValue(active["child"]), child) || stringValue(active["manifestDigest"]) != digest {
		return nil, continuationError("continuation ownership binding mismatch or sibling fork")
	}
	if err := checkContinuationFiles(parent, false, m["parentFiles"]); err != nil {
		return nil, err
	}
	if err := checkContinuationFiles(child, true, m["childRecipe"]); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(child, "plan-amendments.json")); !errors.Is(err, os.ErrNotExist) || m["planGeneration"] != nil {
		return nil, continuationError("signed continuation plan generation requires verification")
	}
	state, err := continuationJSON(filepath.Join(run, "next-state.json"))
	if err != nil {
		return nil, err
	}
	parentState, err := continuationJSON(filepath.Join(parent, "next-state.json"))
	if err != nil {
		return nil, err
	}
	if stringValue(parentState["terminalStatus"]) != continuationStop || stringValue(state["historicalTerminalStatus"]) != continuationStop || stringValue(state["continuationDigest"]) != digest {
		return nil, continuationError("continuation inherited stop/accounting binding changed")
	}
	recipe, _ := m["childRecipe"].(map[string]any)
	if !sameJSON(parentState, m["inheritedState"]) || stringValue(recipe["lens-dispatch.json"]) == "" || state["dispatchDigest"] != recipe["lens-dispatch.json"] {
		return nil, continuationError("inherited state or dispatch changed")
	}
	if err := checkInheritedAccounting(parentState, state); err != nil {
		return nil, err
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

func checkInheritedAccounting(before, after map[string]any) error {
	atLeast := func(original, current any) bool {
		old, ok := uintValue(original)
		now, valid := uintValue(current)
		return ok && valid && now >= old
	}
	for _, key := range []string{"issuances", "adjudicationRound"} {
		if !atLeast(before[key], after[key]) {
			return continuationError("continuation reset inherited " + key)
		}
	}
	for _, key := range []string{"spent", "reservations", "leases"} {
		old, ok := before[key].(map[string]any)
		now, valid := after[key].(map[string]any)
		if !ok || !valid {
			return continuationError("missing inherited " + key)
		}
		for id, original := range old {
			current, exists := now[id]
			if !exists || (key == "spent" && !atLeast(original, current)) ||
				(key != "spent" && !sameJSON(original, current)) {
				return continuationError("continuation changed inherited " + key)
			}
		}
	}
	return nil
}
