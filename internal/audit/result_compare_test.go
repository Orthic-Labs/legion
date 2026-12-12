package audit

import (
	"fmt"
	"strings"
	"testing"
)

const pcmpDetails = `"details":{"x":1}`

func pcmpResult(status string, complete bool, coverage string) string {
	return fmt.Sprintf(`{"schema_version":1,"provider":"p1","applicable":true,"required":true,`+
		`"status":%q,"complete":%t,"coverage":%s,"findings":[],"coverage_gaps":[],`+
		`"degradation":[],%s}`, status, complete, coverage, pcmpDetails)
}

const pcmpCoverage = `{"denominator_digest":"den","expected":3,"examined":3,"gaps":[]}`

func pcmpReceipt(t *testing.T, result string) string {
	t.Helper()
	digest, err := canonicalResultDigest([]byte(result))
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"schemaVersion":1,"kind":"legion-reasoning-receipt","receiptId":"rc","requestId":"req",`+
		`"providerId":"p1","contract":"c","planDigest":"pd","planSignature":"ps","repositoryId":"repo",`+
		`"inventoryGeneration":"g","inventoryDigest":"id","denominatorDigest":"den","denominatorCount":3,`+
		`"resultDigest":%q,"status":"complete","complete":true,"gaps":[],"authentication":{"kind":"none"}}`, digest)
}

func pcmpExpected() ReceiptExpectation {
	return ReceiptExpectation{
		RequestID: "req", ProviderID: "p1", RepositoryID: "repo", Contract: "c",
		PlanDigest: "pd", PlanSignature: "ps", InventoryGeneration: "g",
		InventoryDigest: "id", DenominatorDigest: "den", DenominatorCount: 3,
	}
}

func pcmpEmbed(result, receipt string) string {
	return strings.Replace(result, pcmpDetails, `"details":{"x":1,"executionReceipt":`+receipt+`}`, 1)
}

func pcmpExpectError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("accepted; want error containing %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err, want)
	}
}

func TestCompareProviderResultAccepts(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt := pcmpReceipt(t, base)
	if err := CompareProviderResult([]byte(base), []byte(receipt), pcmpExpected()); err != nil {
		t.Fatalf("plain result rejected: %v", err)
	}
	// Embedded copy with different spacing is canonically equal.
	spaced := strings.ReplaceAll(receipt, `":`, `": `)
	embedded := pcmpEmbed(base, spaced)
	if err := CompareProviderResult([]byte(embedded), []byte(receipt), pcmpExpected()); err != nil {
		t.Fatalf("result with matching embedded receipt rejected: %v", err)
	}
}

func TestCompareProviderResultRejectsForgedResult(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt := pcmpReceipt(t, base)
	forged := strings.Replace(base, `"x":1`, `"x":2`, 1)
	pcmpExpectError(t, CompareProviderResult([]byte(forged), []byte(receipt), pcmpExpected()),
		"result digest does not match")

	wrongProvider := pcmpExpected()
	wrongProvider.ProviderID = "other"
	pcmpExpectError(t, CompareProviderResult([]byte(base), []byte(receipt), wrongProvider), "provider")

	partial := pcmpResult("partial", false, pcmpCoverage)
	pcmpExpectError(t, CompareProviderResult([]byte(partial), []byte(receipt), pcmpExpected()), "status")
}

func TestCompareProviderResultRejectsInvalidCoverage(t *testing.T) {
	missing := pcmpResult("complete", true, "null")
	pcmpExpectError(t, CompareProviderResult([]byte(missing), []byte(pcmpReceipt(t, missing)), pcmpExpected()),
		"no coverage")

	short := pcmpResult("complete", true, `{"denominator_digest":"den","expected":3,"examined":2,"gaps":[]}`)
	pcmpExpectError(t, CompareProviderResult([]byte(short), []byte(pcmpReceipt(t, short)), pcmpExpected()),
		"proven coverage")

	other := pcmpResult("complete", true, `{"denominator_digest":"zzz","expected":3,"examined":3,"gaps":[]}`)
	pcmpExpectError(t, CompareProviderResult([]byte(other), []byte(pcmpReceipt(t, other)), pcmpExpected()),
		"denominator digest")

	unknown := strings.Replace(pcmpResult("complete", true, pcmpCoverage), `"required":true,`, `"required":true,"extra":1,`, 1)
	pcmpExpectError(t, CompareProviderResult([]byte(unknown), []byte(pcmpReceipt(t, unknown)), pcmpExpected()),
		"unknown field")
}

func TestCompareProviderResultRejectsEmbeddedConflict(t *testing.T) {
	base := pcmpResult("complete", true, pcmpCoverage)
	receipt := pcmpReceipt(t, base)
	conflicting := strings.Replace(receipt, `"receiptId":"rc"`, `"receiptId":"other"`, 1)
	embedded := pcmpEmbed(base, conflicting)
	pcmpExpectError(t, CompareProviderResult([]byte(embedded), []byte(receipt), pcmpExpected()),
		"embedded executionReceipt conflicts")

	null := pcmpEmbed(base, "null")
	pcmpExpectError(t, CompareProviderResult([]byte(null), []byte(receipt), pcmpExpected()),
		"embedded executionReceipt conflicts")
}
