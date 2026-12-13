package audit

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const planKeyDirName = "audit-plan-keys"

// NewPlanKey returns a fresh per-run signing key and run identifier. The key
// is returned only so the caller can sign and persist it in host custody; it
// is never written into a run directory.
func NewPlanKey() (key []byte, runID string, err error) {
	key = make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return nil, "", fmt.Errorf("plan key generation failed: %w", err)
	}
	id := make([]byte, 12)
	if _, err = rand.Read(id); err != nil {
		clear(key)
		return nil, "", fmt.Errorf("plan key generation failed: %w", err)
	}
	return key, "run-" + hex.EncodeToString(id), nil
}

// PersistPlanKey stores key in the host-state plan key directory under the
// exact name ResolveVerificationKey reads: <runID>.<plan digest hex>.key. The
// file is created exclusively with mode 0600 and never overwritten.
func PersistPlanKey(key []byte, runID, digest string) (string, error) {
	if len(key) < 16 || !plainToken(runID) || !canonicalDigest(digest) {
		return "", errors.New("plan key identity is invalid")
	}
	state, ok := hostStateRoot()
	if !ok {
		return "", errors.New("host state root is unavailable; plan key custody requires it")
	}
	dir := filepath.Join(state, planKeyDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("cannot create plan key directory: %w", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", fmt.Errorf("cannot restrict plan key directory: %w", err)
		}
	}
	path := filepath.Join(dir, runID+"."+digest[7:]+".key")
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("cannot create plan key: %w", err)
	}
	text := []byte(hex.EncodeToString(key) + "\n")
	_, werr := f.Write(text)
	clear(text)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(path)
		return "", errors.New("cannot write plan key")
	}
	return path, nil
}

// SealedPlanInput carries everything the native plan freezes.
type SealedPlanInput struct {
	Repository      string
	Generation      string
	InventoryDigest string
	Providers       []map[string]any
	Bounds          map[string]any
	Key             []byte
	RunID           string
}

// SealedPlan is the authenticated plan envelope and its seal fields.
type SealedPlan struct {
	Raw       []byte
	Digest    string
	Signature string
	KeyID     string
}

// SealNativePlan builds the audit-provider-plan envelope exactly as
// VerifySealedPlan reads it: the digest is sha256 over the canonical
// nativePlan.plan, the signature an HMAC-SHA-256 over the same bytes, and every
// duplicated seal field carries the same values. The result is verified before
// it is returned, so an envelope that would not authenticate is never emitted.
func SealNativePlan(in SealedPlanInput) (SealedPlan, error) {
	if len(in.Key) < 16 || len(in.Providers) == 0 || in.Repository == "" || in.Generation == "" || !verifyPlanSHA256(in.InventoryDigest) || !plainToken(in.RunID) {
		return SealedPlan{}, errors.New("sealed plan input is incomplete")
	}
	ids := make([]string, 0, len(in.Providers))
	seen := map[string]bool{}
	for _, slot := range in.Providers {
		id, _ := slot["id"].(string)
		if id == "" || seen[id] {
			return SealedPlan{}, errors.New("plan providers need unique non-empty ids")
		}
		seen[id] = true
		ids = append(ids, id)
	}
	bounds := in.Bounds
	if bounds == nil {
		bounds = map[string]any{}
	}
	body := map[string]any{"schemaVersion": 1, "repositoryId": in.Repository, "inventoryGeneration": in.Generation, "inventoryDigest": in.InventoryDigest, "providers": in.Providers, "bounds": bounds}
	bodyRaw, err := json.Marshal(body)
	if err != nil {
		return SealedPlan{}, fmt.Errorf("plan body is not encodable: %w", err)
	}
	canon, err := canonicalResultJSON(bodyRaw)
	if err != nil {
		return SealedPlan{}, fmt.Errorf("plan body is not canonical: %w", err)
	}
	sum := sha256.Sum256(canon)
	digest := "sha256:" + hex.EncodeToString(sum[:])
	mac := hmac.New(sha256.New, in.Key)
	_, _ = mac.Write(canon)
	signature := "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))
	keyID := planKeyID(in.Key)
	envelope := map[string]any{
		"kind": "audit-provider-plan", "schemaVersion": 1,
		"repository": in.Repository, "providers": ids,
		"binding":       map[string]any{"repositoryRevision": in.Generation, "inventoryDigest": in.InventoryDigest},
		"seal":          map[string]any{"authenticity": "hmac-sha256", "digest": digest, "signature": signature},
		"planDigest":    digest,
		"planSignature": signature,
		"planKey":       map[string]any{"custody": "host-state", "runId": in.RunID, "keyId": keyID},
		"nativePlan":    map[string]any{"schemaVersion": 1, "plan": json.RawMessage(bodyRaw), "digest": digest, "signature": signature},
	}
	raw, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return SealedPlan{}, fmt.Errorf("plan envelope is not encodable: %w", err)
	}
	raw = append(raw, '\n')
	if err := VerifySealedPlan(raw, in.Key); err != nil {
		return SealedPlan{}, fmt.Errorf("sealed plan failed self-verification: %w", err)
	}
	return SealedPlan{Raw: raw, Digest: digest, Signature: signature, KeyID: keyID}, nil
}
