package audit

import "errors"

// ErrAuthenticatedResultMAC identifies failure of receipt authentication.
// It deliberately carries no receipt, key, MAC, or decoder detail.
var ErrAuthenticatedResultMAC = errors.New("authenticated result MAC verification failed")

// ErrAuthenticatedResultComparison identifies failure of result/receipt
// binding, semantics, identity, or coverage comparison. It deliberately
// carries no input detail.
var ErrAuthenticatedResultComparison = errors.New("authenticated result comparison failed")

// VerifyAuthenticatedResult authenticates receiptRaw with epochKey and
// compares that same receipt, without substituting another one,
// against resultRaw and expected. All inputs remain in memory. Errors are
// category-only so untrusted receipt/result content and key material are not
// disclosed.
//
// A successful MAC check proves only possession of epochKey for the receipt's
// MAC-bound fields. It does not establish host or epoch provenance: those
// authentication fields are intentionally outside VerifyReceiptMAC's MAC
// subject. The comparison separately establishes structural result identity,
// receipt binding, semantics, and coverage according to expected.
func VerifyAuthenticatedResult(receiptRaw []byte, expected ReceiptExpectation, resultRaw, epochKey []byte) error {
	var problems []error
	if VerifyReceiptMAC(receiptRaw, epochKey) != nil {
		problems = append(problems, ErrAuthenticatedResultMAC)
	}
	if CompareProviderResult(resultRaw, receiptRaw, expected) != nil {
		problems = append(problems, ErrAuthenticatedResultComparison)
	}
	return errors.Join(problems...)
}
