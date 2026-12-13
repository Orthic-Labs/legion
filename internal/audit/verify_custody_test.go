package audit

import (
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
