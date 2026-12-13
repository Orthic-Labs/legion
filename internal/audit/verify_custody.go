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

// ResolvePlanKey is for callers that require host custody.
func ResolvePlanKey(run string, planRaw []byte) ([]byte, error) {
	key, source, err := ResolveVerificationKey(run, planRaw, false)
	if err == nil && source != "host-state" {
		clear(key)
		return nil, errors.New("host custody required")
	}
	return key, err
}

// ResolveVerificationKey selects the plan or lens key. Callers must surface
// legacy custody explicitly. A host-bound plan never admits a run-local key.
func ResolveVerificationKey(run string, planRaw []byte, lens bool) ([]byte, string, error) {
	fail := func(reason string) ([]byte, string, error) { return nil, "unavailable", errors.New(reason) }
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		return fail("plan key custody unsupported on this platform")
	}
	var plan map[string]json.RawMessage
	if ValidateEvidenceJSON(planRaw) != nil || json.Unmarshal(planRaw, &plan) != nil || plan == nil {
		return fail("plan is invalid")
	}
	state, ok := hostStateRoot()
	if !ok {
		return fail("host plan key custody unavailable")
	}
	resolvedRun, runErr := filepath.EvalSymlinks(run)
	if runErr != nil || !filepath.IsAbs(resolvedRun) {
		return fail("run directory is invalid")
	}
	resolvedState, stateErr := filepath.EvalSymlinks(state)
	if stateErr != nil {
		if !os.IsNotExist(stateErr) {
			return fail("host custody paths unavailable")
		}
		resolvedState = state
	}
	if !outsideCustodyRun(resolvedRun, resolvedState) {
		return fail("host custody must be outside run")
	}
	binding, present := plan["planKey"]
	bound := present && string(binding) != "null"
	if bound && !lens {
		var b struct {
			RunID string `json:"runId"`
			KeyID string `json:"keyId"`
		}
		if json.Unmarshal(binding, &b) != nil || !plainToken(b.RunID) || !keyID(b.KeyID) {
			return fail("plan key binding is invalid")
		}
		digest, ok := planDigest(plan)
		if !ok {
			return fail("plan digest binding is invalid")
		}
		dir := filepath.Join(resolvedState, "audit-plan-keys")
		if !outsideCustodyRun(resolvedRun, dir) {
			return fail("plan keys must be outside run")
		}
		key, ok := readCustodyKey(filepath.Join(dir, b.RunID+"."+digest[7:]+".key"))
		if !ok || planKeyID(key) != b.KeyID {
			clear(key)
			return fail("host plan key is unavailable or mismatched")
		}
		return key, "host-state", nil
	}
	var epoch struct {
		Digest string `json:"digest"`
	}
	if raw := plan["epoch"]; len(raw) > 0 && json.Unmarshal(raw, &epoch) != nil {
		return fail("invalid epoch selector")
	}
	if epoch.Digest == "" {
		raw, e := boundedRead(filepath.Join(resolvedRun, "epoch.ref"), 16<<10)
		if e != nil || ValidateEvidenceJSON(raw) != nil || json.Unmarshal(raw, &epoch) != nil {
			return fail("verified epoch digest required")
		}
	}
	if !canonicalDigest(epoch.Digest) {
		return fail("invalid epoch digest")
	}
	dir := filepath.Join(resolvedState, "audit-lens-epoch-keys")
	if !outsideCustodyRun(resolvedRun, dir) {
		return fail("epoch custody must be outside run")
	}
	path := filepath.Join(dir, epoch.Digest[7:]+".key")
	source := "host-state"
	if _, err := os.Lstat(path); os.IsNotExist(err) && !bound {
		// Only absence permits fallback. Unreadable, malformed or mismatched
		// host keys must never be replaced with material supplied by a run.
		if st, e := os.Lstat(dir); (e != nil && !os.IsNotExist(e)) || (e == nil && !st.IsDir()) {
			return fail("invalid host epoch directory")
		}
		path = filepath.Join(resolvedRun, "epoch.key")
		source = "legacy-run-dir"
	}
	key, ok := readPrivateVerificationKey(path, source == "host-state")
	if !ok || domainDigest("legion-audit-epoch:v1", key) != epoch.Digest {
		clear(key)
		return fail("epoch key unavailable or mismatched")
	}
	return key, source, nil
}

func outsideCustodyRun(run, path string) bool {
	if !filepath.IsAbs(run) || !filepath.IsAbs(path) {
		return false
	}
	// Windows commonly keeps user state on C: and run artifacts on D:.
	if !strings.EqualFold(filepath.VolumeName(run), filepath.VolumeName(path)) {
		return true
	}
	rel, err := filepath.Rel(run, path)
	return err == nil && !filepath.IsLocal(rel)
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

func readCustodyKey(path string) ([]byte, bool) { return readPrivateVerificationKey(path, true) }
func readPrivateVerificationKey(path string, privateParent bool) ([]byte, bool) {
	dir := filepath.Dir(path)
	parent, err := os.Lstat(dir)
	if err != nil || !parent.IsDir() || (privateParent && runtime.GOOS != "windows" && parent.Mode().Perm()&0077 != 0) {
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
