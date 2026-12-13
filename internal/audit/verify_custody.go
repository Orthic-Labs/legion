package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Orthic-Labs/legion/internal/identity"
)

const (
	planKeyDomain = "legion-audit-plan-key-v1\x00"
)

// ResolvePlanKey returns key held by host custody for run & planRaw. Artifact
// fields select custody only; key bytes are never accepted from planRaw.
// No caller-visible error contains paths, key material, or OS diagnostics.
func ResolvePlanKey(run string, planRaw []byte) ([]byte, error) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return nil, errors.New("plan key custody unsupported on this platform")
	}
	if strings.TrimSpace(run) == "" {
		return nil, errors.New("run directory is invalid")
	}
	var plan map[string]json.RawMessage
	if ValidateEvidenceJSON(planRaw) != nil || json.Unmarshal(planRaw, &plan) != nil {
		return nil, errors.New("plan is invalid")
	}
	state, ok := hostStateRoot()
	if !ok {
		return nil, errors.New("host plan key custody unavailable")
	}
	resolvedRun, runErr := filepath.EvalSymlinks(run)
	resolvedState, stateErr := filepath.EvalSymlinks(state)
	if runErr != nil || stateErr != nil || !filepath.IsAbs(resolvedRun) || !filepath.IsAbs(resolvedState) {
		return nil, errors.New("host custody paths unavailable")
	}
	rel, relErr := filepath.Rel(resolvedRun, resolvedState)
	if relErr != nil || filepath.IsLocal(rel) {
		return nil, errors.New("host custody must be outside run")
	}
	state = resolvedState
	pathRel, err := filepath.Rel(resolvedRun, filepath.Join(state, "audit-plan-keys"))
	if err != nil || filepath.IsLocal(pathRel) {
		return nil, errors.New("plan keys must be outside run")
	}
	if binding, present := plan["planKey"]; present && string(binding) != "null" {
		var b struct {
			RunID string `json:"runId"`
			KeyID string `json:"keyId"`
		}
		if json.Unmarshal(binding, &b) != nil || !plainToken(b.RunID) || !keyID(b.KeyID) {
			return nil, errors.New("plan key binding is invalid")
		}
		digest, ok := planDigest(plan)
		if !ok {
			return nil, errors.New("plan digest binding is invalid")
		}
		key, ok := readCustodyKey(filepath.Join(state, "audit-plan-keys", b.RunID+"."+digest[7:]+".key"))
		if !ok || planKeyID(key) != b.KeyID {
			clear(key)
			return nil, errors.New("host plan key is unavailable or mismatched")
		}
		return key, nil
	}

	// An epoch reference selects a key in host state, never a key from the run.
	var epoch struct {
		Digest string `json:"digest"`
	}
	if raw := plan["epoch"]; len(raw) > 0 && json.Unmarshal(raw, &epoch) != nil {
		return nil, errors.New("invalid epoch selector")
	}
	if epoch.Digest == "" {
		raw, e := boundedRead(filepath.Join(run, "epoch.ref"), 16<<10)
		if e != nil || ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &epoch) != nil {
			return nil, errors.New("verified host plan key binding required")
		}
	}
	if !canonicalDigest(epoch.Digest) {
		return nil, errors.New("invalid host epoch digest")
	}
	dir := filepath.Join(state, "audit-lens-epoch-keys")
	if rel, err := filepath.Rel(resolvedRun, dir); err != nil || filepath.IsLocal(rel) {
		return nil, errors.New("epoch custody must be outside run")
	}
	key, ok := readCustodyKey(filepath.Join(dir, epoch.Digest[7:]+".key"))
	if !ok || domainDigest("legion-audit-epoch:v1", key) != epoch.Digest {
		clear(key)
		return nil, errors.New("host epoch key unavailable or mismatched")
	}
	return key, nil
}

func hostStateRoot() (string, bool) {
	cfg := identity.Current()
	root := os.Getenv(cfg.StateEnvVar)
	if root == "" {
		home := os.Getenv("HOME")
		if runtime.GOOS == "windows" {
			base := os.Getenv("LOCALAPPDATA")
			if base == "" && os.Getenv("USERPROFILE") != "" {
				base = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
			}
			if base == "" {
				return "", false
			}
			root = filepath.Join(base, cfg.VendorDir, cfg.AppDir, "state")
		} else if runtime.GOOS == "darwin" {
			if home == "" {
				return "", false
			}
			root = filepath.Join(home, "Library", "Application Support", cfg.VendorDir, cfg.AppDir, "state")
		} else {
			base := os.Getenv("XDG_STATE_HOME")
			if base == "" && home != "" {
				base = filepath.Join(home, ".local", "state")
			}
			if base == "" {
				return "", false
			}
			root = filepath.Join(base, cfg.XDGDir)
		}
	}
	if !filepath.IsAbs(root) || hasParentTraversal(root) {
		return "", false
	}
	return filepath.Clean(root), true
}

func planDigest(plan map[string]json.RawMessage) (string, bool) {
	var seal map[string]json.RawMessage
	if json.Unmarshal(plan["seal"], &seal) != nil {
		return "", false
	}
	var digest string
	if json.Unmarshal(seal["digest"], &digest) != nil || !canonicalDigest(digest) {
		return "", false
	}
	return digest, true
}

func readCustodyKey(path string) ([]byte, bool) {
	dir := filepath.Dir(path)
	parent, err := os.Lstat(dir)
	if err != nil || !parent.IsDir() || (runtime.GOOS != "windows" && parent.Mode().Perm()&0077 != 0) {
		return nil, false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) || info.Size() > 1024 {
		return nil, false
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(st, info) || (runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0) {
		return nil, false
	}
	text, err := io.ReadAll(io.LimitReader(f, 1025))
	defer clear(text)
	if err != nil || len(text) > 1024 {
		return nil, false
	}
	data := bytes.TrimSpace(text)
	key := make([]byte, hex.DecodedLen(len(data)))
	n, err := hex.Decode(key, data)
	if err != nil || n < 16 {
		clear(key)
		return nil, false
	}
	return key[:n], true
}

func planKeyID(key []byte) string { return domainDigest(planKeyDomain, key) }
func domainDigest(domain string, key []byte) string {
	h := sha256.New()
	h.Write([]byte(domain))
	h.Write(key)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}
func canonicalDigest(v string) bool {
	return len(v) == 71 && strings.HasPrefix(v, "sha256:") && lowerHex(v[7:])
}
func keyID(v string) bool { return canonicalDigest(v) }
func lowerHex(v string) bool {
	if len(v) != 64 {
		return false
	}
	for _, c := range v {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
func plainToken(v string) bool {
	if v == "" || len(v) > 96 {
		return false
	}
	for _, c := range v {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
func hasParentTraversal(v string) bool {
	for _, part := range strings.FieldsFunc(filepath.ToSlash(v), func(r rune) bool { return r == '/' }) {
		if part == ".." {
			return true
		}
	}
	return false
}
