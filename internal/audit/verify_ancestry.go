package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const runtimeFrozenPlanFile = "frozen-plan.json"

// runtimeFollowupBinding verifies the fixed parent/followup edge, including
// both signed plans and the frozen plan copied into the child.
func runtimeFollowupBinding(parent, child string) error {
	childDir, err := regularDir(child)
	if err != nil {
		return err
	}
	parentDir, err := regularDir(parent)
	if err != nil {
		return err
	}
	parentPlan, err := boundedRuntimeJSON(filepath.Join(parentDir, "plan.json"), 16<<20)
	if err != nil {
		return fmt.Errorf("runtime parent plan unavailable: %w", err)
	}
	childPlan, err := boundedRuntimeJSON(filepath.Join(childDir, "plan.json"), 16<<20)
	if err != nil {
		return fmt.Errorf("runtime follow-up plan unavailable: %w", err)
	}
	frozen, err := boundedRuntimeJSON(filepath.Join(childDir, runtimeFrozenPlanFile), 16<<20)
	if err != nil {
		return fmt.Errorf("runtime follow-up frozen plan invalid: %w", err)
	}

	childKey, _, err := ResolveVerificationKey(childDir, marshalRuntimeJSON(childPlan), true)
	if err != nil {
		return fmt.Errorf("runtime follow-up key unavailable: %w", err)
	}
	defer clear(childKey)
	if err := verifyRuntimeSignedPlan(childPlan, childKey); err != nil {
		return fmt.Errorf("runtime follow-up plan invalid: %w", err)
	}

	parentDigest, _ := nestedString(parentPlan, "seal", "digest")
	parentSignature, _ := nestedString(parentPlan, "seal", "signature")
	if !canonicalDigest(parentDigest) || parentSignature == "" {
		return errors.New("runtime parent plan seal missing")
	}
	_, parentIsFollowup := parentPlan["followupOf"]
	parentKey, _, err := ResolveVerificationKey(parentDir, marshalRuntimeJSON(parentPlan), parentIsFollowup)
	if err != nil {
		return fmt.Errorf("runtime parent key unavailable: %w", err)
	}
	defer clear(parentKey)
	if err := verifyRuntimeSignedPlan(parentPlan, parentKey); err != nil {
		return fmt.Errorf("runtime parent plan invalid: %w", err)
	}

	childEpoch, _ := nestedString(childPlan, "epoch", "digest")
	bindingDigest, _ := nestedString(frozen, "bounds", "followup", "parentPlanDigest")
	childParentDigest, _ := nestedString(childPlan, "followupOf", "parentPlanDigest")
	nativePlan, _ := nestedMap(childPlan, "nativePlan", "plan")
	frozenBounds, _ := nestedMap(frozen, "bounds", "followup")
	if !canonicalDigest(childEpoch) || bindingDigest != parentDigest || childParentDigest != parentDigest || !sameJSON(nativePlan, frozen) || frozenBounds == nil {
		return errors.New("runtime follow-up differs from its frozen parent/epoch binding")
	}
	return nil
}

// runtimeAccountingRoot follows validated continuation and follow-up ancestry.
func runtimeAccountingRoot(run string) (string, error) {
	root, err := regularDir(run)
	if err != nil {
		return "", err
	}
	visited := map[string]bool{}
	for i := 0; i < maxRuntimeDepth; i++ {
		root, err = regularDir(root)
		if err != nil {
			return "", err
		}
		if visited[root] {
			return "", errors.New("runtime accounting ancestry cycle")
		}
		visited[root] = true
		if lineage, e := ValidateContinuationLineage(root); e != nil {
			return "", fmt.Errorf("runtime continuation invalid: %w", e)
		} else if lineage != nil {
			root = stringValue(lineage["parent"])
			continue
		}
		plan, planErr := optionalRuntimePlan(filepath.Join(root, "plan.json"))
		if planErr != nil {
			return "", planErr
		}
		frozen, frozenErr := optionalRuntimePlan(filepath.Join(root, runtimeFrozenPlanFile))
		if frozenErr != nil {
			return "", frozenErr
		}
		hasBinding := (plan != nil && (hasKey(plan, "followupOf") || hasPath(plan, "nativePlan", "plan", "bounds", "followup"))) || (frozen != nil && hasPath(frozen, "bounds", "followup"))
		if !hasBinding {
			return root, nil
		}
		if filepath.Base(root) != "followup" {
			return "", errors.New("runtime follow-up is outside its fixed parent directory")
		}
		parent := filepath.Dir(root)
		if err := runtimeFollowupBinding(parent, root); err != nil {
			return "", err
		}
		root = parent
	}
	return "", errors.New("runtime accounting ancestry exceeds 64-run bound")
}

func optionalRuntimePlan(path string) (map[string]any, error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, errors.New("runtime plan is unreadable")
	}
	return boundedRuntimeJSON(path, 16<<20)
}

func verifyRuntimeSignedPlan(plan map[string]any, key []byte) error {
	native, ok := plan["nativePlan"].(map[string]any)
	if !ok {
		return errors.New("nativePlan is malformed")
	}
	body, ok := native["plan"].(map[string]any)
	if !ok {
		return errors.New("nativePlan.plan is missing")
	}
	digest, _ := nestedString(plan, "seal", "digest")
	signature, _ := nestedString(plan, "seal", "signature")
	if !canonicalDigest(digest) || signature == "" || digest != stringValue(native["digest"]) || signature != stringValue(native["signature"]) {
		return errors.New("plan seal binding is invalid")
	}
	canon, err := canonicalResultJSON(marshalRuntimeJSON(body))
	if err != nil {
		return err
	}
	sum := sha256.Sum256(canon)
	if digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return errors.New("plan digest mismatch")
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(canon)
	want := "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(signature)) {
		return errors.New("plan HMAC verification failed")
	}
	return nil
}

func marshalRuntimeJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func nestedMap(v map[string]any, path ...string) (map[string]any, bool) {
	x := any(v)
	for _, key := range path {
		m, ok := x.(map[string]any)
		if !ok {
			return nil, false
		}
		x, ok = m[key]
		if !ok {
			return nil, false
		}
	}
	m, ok := x.(map[string]any)
	return m, ok
}
func nestedString(v map[string]any, path ...string) (string, bool) {
	x := any(v)
	for _, key := range path {
		m, ok := x.(map[string]any)
		if !ok {
			return "", false
		}
		x, ok = m[key]
		if !ok {
			return "", false
		}
	}
	s, ok := x.(string)
	return s, ok
}
func hasPath(v map[string]any, path ...string) bool { _, ok := nestedMap(v, path...); return ok }
func hasKey(v map[string]any, key string) bool      { _, ok := v[key]; return ok }
