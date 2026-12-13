package audit

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	storedReceiptDir    = "provider-receipts"
	storedReceiptFormat = "audit-provider-receipt/v1"
	storedReceiptDomain = "legion-audit-provider-receipt-v1\x00"
	storedReceiptMax    = 256 << 10
)

// verifyStoredReceipt authenticates one persisted provider receipt and binds
// it to caller-supplied plan and settled-event digests. It returns only its
// authenticated body; no key material or unverified fields are exposed.
func verifyStoredReceipt(run, provider, planDigest, settledDigest string, key []byte) (map[string]any, error) {
	if !filepath.IsAbs(run) || strings.TrimSpace(provider) == "" || !plainStoredProvider(provider) {
		return nil, errors.New("stored receipt identity is invalid")
	}
	if planDigest == "" || settledDigest == "" || len(key) == 0 {
		return nil, errors.New("stored receipt binding is incomplete")
	}
	root, err := regularStoredDir(run)
	if err != nil {
		return nil, err
	}
	receipts := filepath.Join(root, storedReceiptDir)
	if err := regularStoredDirNoAbs(receipts); err != nil {
		return nil, errors.New("stored receipt directory is invalid")
	}
	path := filepath.Join(receipts, provider+".json")
	raw, err := boundedStoredRead(path)
	if err != nil {
		return nil, err
	}
	if _, err := canonicalResultJSON(raw); err != nil {
		return nil, errors.New("stored receipt is malformed")
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil || len(envelope) != 3 || envelope["body"] == nil || envelope["digest"] == nil || envelope["signature"] == nil {
		return nil, errors.New("stored receipt envelope is invalid")
	}
	for name := range envelope {
		if name != "body" && name != "digest" && name != "signature" {
			return nil, errors.New("stored receipt envelope has unknown fields")
		}
	}
	var body map[string]any
	dec := json.NewDecoder(bytes.NewReader(envelope["body"]))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil || body == nil {
		return nil, errors.New("stored receipt body is invalid")
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("stored receipt body has trailing data")
	}
	if !storedBodyShape(body) {
		return nil, errors.New("stored receipt body is invalid")
	}
	var digest, signature string
	if json.Unmarshal(envelope["digest"], &digest) != nil || json.Unmarshal(envelope["signature"], &signature) != nil || !canonicalDigest(digest) {
		return nil, errors.New("stored receipt digest is invalid")
	}
	computed, err := canonicalResultDigest(envelope["body"])
	if err != nil || computed != digest || digest != settledDigest {
		return nil, errors.New("stored receipt digest does not match body or settled event")
	}
	providerValue, _ := body["provider"].(string)
	planValue, _ := body["planDigest"].(string)
	if providerValue != provider || planValue != planDigest {
		return nil, errors.New("stored receipt is bound to a different provider or plan")
	}
	signedRaw, err := json.Marshal(map[string]string{"digest": digest, "planDigest": planDigest, "provider": provider})
	if err != nil {
		return nil, errors.New("stored receipt signature input is invalid")
	}
	signed, err := canonicalResultJSON(signedRaw)
	if err != nil {
		return nil, errors.New("stored receipt signature input is invalid")
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(storedReceiptDomain))
	_, _ = mac.Write(signed)
	want := "hmac-sha256:" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(signature)) {
		return nil, errors.New("stored receipt signature does not verify")
	}
	return body, nil
}

func plainStoredProvider(provider string) bool {
	if len(provider) > 128 || strings.HasPrefix(provider, ".") {
		return false
	}
	for _, b := range []byte(provider) {
		if !(b == '-' || b == '_' || b == '.' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z') {
			return false
		}
	}
	return len(provider) > 0
}

func regularStoredDir(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("stored receipt run must be absolute")
	}
	if err := regularStoredDirNoAbs(path); err != nil {
		return "", errors.New("stored receipt run is invalid")
	}
	return filepath.Clean(path), nil
}

func regularStoredDirNoAbs(path string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("not a regular nonsymlink directory")
	}
	return nil
}

func boundedStoredRead(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > storedReceiptMax {
		return nil, errors.New("stored receipt is absent, unsupported or oversized")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("stored receipt is unreadable")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !os.SameFile(info, st) {
		return nil, errors.New("stored receipt changed")
	}
	b, err := io.ReadAll(io.LimitReader(f, storedReceiptMax+1))
	if err != nil || len(b) > storedReceiptMax {
		return nil, errors.New("stored receipt is unreadable or oversized")
	}
	return b, nil
}

func storedBodyShape(body map[string]any) bool {
	allowed := map[string]bool{"format": true, "provider": true, "planDigest": true, "outcome": true, "attempts": true, "execution": true}
	for key := range body {
		if !allowed[key] {
			return false
		}
	}
	for _, key := range []string{"format", "provider", "planDigest", "outcome", "attempts", "execution"} {
		if body[key] == nil {
			return false
		}
	}
	if body["format"] != storedReceiptFormat {
		return false
	}
	if _, ok := body["provider"].(string); !ok {
		return false
	}
	if _, ok := body["planDigest"].(string); !ok {
		return false
	}
	execution, ok := body["execution"].(map[string]any)
	if !ok || len(execution) != 3 || execution["provider"] != body["provider"] {
		return false
	}
	skipped, ok := execution["skipped"].(bool)
	if !ok {
		return false
	}
	result, err := DecodeProviderResultWire(marshalRuntimeJSON(execution["result"]))
	if err != nil || result.ProviderID != body["provider"] {
		return false
	}
	switch body["outcome"] {
	case "skipped":
		if !skipped {
			return false
		}
	case "not-applicable":
		if result.Applicable {
			return false
		}
	case "finished":
		if skipped || !result.Applicable {
			return false
		}
	case "failed":
	default:
		return false
	}
	n, ok := body["attempts"].(json.Number)
	if !ok {
		return false
	}
	attempts, err := strconv.ParseUint(n.String(), 10, 32)
	return err == nil && (attempts == 0 || (body["outcome"] != "skipped" && body["outcome"] != "not-applicable"))
}
