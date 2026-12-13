package audit

import (
	"encoding/hex"
	"github.com/Orthic-Labs/legion/internal/identity"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolvePlanKeyRejectsMalformedPlanWithoutSecretDetails(t *testing.T) {
	_, err := ResolvePlanKey("run-1", []byte(`{"planKey":{"runId":"run-1","keyId":"sha256:bad"}}`))
	if err == nil {
		t.Fatalf("error = %v", err)
	}
	if strings.Contains(err.Error(), "sha256:bad") || strings.Contains(err.Error(), "run-1") {
		t.Fatalf("error disclosed artifact detail: %v", err)
	}
}

func TestCustodyValidatorsRejectTraversalAndUpperHex(t *testing.T) {
	if plainToken("../run") || !canonicalDigest("sha256:"+strings.Repeat("a", 64)) || canonicalDigest("sha256:"+strings.Repeat("A", 64)) {
		t.Fatal("custody validators accepted unsupported token")
	}
}

func TestEpochKeyCustodyPrecedence(t *testing.T) {
	state, run := t.TempDir(), t.TempDir()
	t.Setenv(identity.Current().StateEnvVar, state)
	k := []byte("1234567890abcdef")
	encoded := []byte(hex.EncodeToString(k))
	digest := domainDigest("legion-audit-epoch:v1", k)
	plan := []byte(`{"epoch":{"digest":"` + digest + `"}}`)
	if err := os.WriteFile(filepath.Join(run, "epoch.key"), encoded, 0600); err != nil {
		t.Fatal(err)
	}
	for _, lens := range []bool{false, true} {
		if _, source, err := ResolveVerificationKey(run, plan, lens); err != nil || source != "legacy-run-dir" {
			t.Fatalf("legacy custody %s: %v", source, err)
		}
		bound := []byte(`{"planKey":{},"epoch":{"digest":"` + digest + `"}}`)
		if _, _, err := ResolveVerificationKey(run, bound, lens); err == nil {
			t.Fatal("host-bound run accepted local key")
		}
	}
	if _, err := ResolvePlanKey(run, plan); err == nil {
		t.Fatal("legacy key cannot prove host custody")
	}
	dir := filepath.Join(state, "audit-lens-epoch-keys")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, digest[7:]+".key")
	if err := os.WriteFile(path, []byte(strings.Repeat("0", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveVerificationKey(run, plan, true); err == nil {
		t.Fatal("run-local fallback overrode host mismatch")
	}
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	if _, source, err := ResolveVerificationKey(run, plan, true); err != nil || source != "host-state" {
		t.Fatalf("expected host custody %s: %v", source, err)
	}
}
