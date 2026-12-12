package audit

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func authenticatedReceipt(t *testing.T, result string) (string, string) {
	t.Helper()
	digest, err := canonicalResultDigest([]byte(result))
	if err != nil {
		t.Fatal(err)
	}
	message := fmt.Sprintf(`{"alg":"HMAC-SHA256","boundFields":`+macBoundList+
		`,"macDomain":"legion-reasoning-receipt:v1","subject":{`+
		`"complete":true,"contract":"c","denominatorCount":3,"denominatorDigest":"den",`+
		`"gaps":[],"inventoryDigest":"id","inventoryGeneration":"g","kind":"legion-reasoning-receipt",`+
		`"planDigest":"pd","planSignature":"ps","providerId":"p1","receiptId":"rc",`+
		`"repositoryId":"repo","requestId":"req","resultDigest":%q,"schemaVersion":1,"status":"complete"}}`, digest)
	auth := macAuth(macHex(macTestKey, message), macDigest(macBoundList), "HMAC-SHA256", "legion-reasoning-receipt:v1")
	receipt := fmt.Sprintf(`{"schemaVersion":1,"kind":"legion-reasoning-receipt","receiptId":"rc","requestId":"req",`+
		`"providerId":"p1","contract":"c","planDigest":"pd","planSignature":"ps","repositoryId":"repo",`+
		`"inventoryGeneration":"g","inventoryDigest":"id","denominatorDigest":"den","denominatorCount":3,`+
		`"resultDigest":%q,"status":"complete","complete":true,"gaps":[],"authentication":%s}`, digest, auth)
	return receipt, message
}

func TestVerifyAuthenticatedResultAcceptsFullResultWithValidMAC(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt, _ := authenticatedReceipt(t, base)
	if err := VerifyAuthenticatedResult([]byte(receipt), pcmpExpected(), []byte(base), macTestKey); err != nil {
		t.Fatalf("authenticated full result rejected: %v", err)
	}
}

func TestVerifyAuthenticatedResultRejectsAuthenticationOnly(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt, message := authenticatedReceipt(t, base)
	receipt = strings.Replace(receipt, macHex(macTestKey, message), macHex([]byte("different-public-test-key"), message), 1)
	err := VerifyAuthenticatedResult([]byte(receipt), pcmpExpected(), []byte(base), macTestKey)
	if !errors.Is(err, ErrAuthenticatedResultMAC) || errors.Is(err, ErrAuthenticatedResultComparison) {
		t.Fatalf("want authentication-only failure, got %v", err)
	}
}

func TestVerifyAuthenticatedResultRejectsBindingOnly(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt, _ := authenticatedReceipt(t, base)
	forged := strings.Replace(base, `"x":1`, `"x":2`, 1)
	err := VerifyAuthenticatedResult([]byte(receipt), pcmpExpected(), []byte(forged), macTestKey)
	if !errors.Is(err, ErrAuthenticatedResultComparison) || errors.Is(err, ErrAuthenticatedResultMAC) {
		t.Fatalf("want binding-only failure, got %v", err)
	}
}

func TestVerifyAuthenticatedResultUsesSameReceiptForBothChecks(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt := pcmpReceipt(t, base)
	base = strings.Replace(base, `"x":1`, `"x":2`, 1)
	if err := VerifyAuthenticatedResult([]byte(receipt), pcmpExpected(), []byte(base), macTestKey); err == nil {
		t.Fatal("receipt without valid MAC accepted")
	} else if !errors.Is(err, ErrAuthenticatedResultMAC) {
		t.Fatalf("missing MAC category: %v", err)
	} else if !errors.Is(err, ErrAuthenticatedResultComparison) {
		t.Fatalf("missing comparison category: %v", err)
	}
}

func TestVerifyAuthenticatedResultRejectsReceiptMismatchWithoutDisclosure(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt, _ := authenticatedReceipt(t, base)
	other := strings.Replace(receipt, `"receiptId":"rc"`, `"receiptId":"different-secret-receipt"`, 1)
	err := VerifyAuthenticatedResult([]byte(other), pcmpExpected(), []byte(pcmpEmbed(base, receipt)), macTestKey)
	if err == nil {
		t.Fatal("mismatched receipt accepted")
	}
	if strings.Contains(err.Error(), "different-secret-receipt") || strings.Contains(err.Error(), "p1") {
		t.Fatalf("error disclosed input: %v", err)
	}
}
