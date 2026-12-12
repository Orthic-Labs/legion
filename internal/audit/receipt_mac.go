package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// receiptMACDomain mirrors REASONING_MAC_DOMAIN in
// native_providers/reasoning/mod.rs.
const receiptMACDomain = "legion-reasoning-receipt:v1"

// receiptBoundFields mirrors REASONING_RECEIPT_BOUND_FIELDS (mod.rs 106-124).
// The order is part of the protocol.
var receiptBoundFields = [17]string{
	"schemaVersion", "kind", "receiptId", "requestId", "providerId", "contract",
	"planDigest", "planSignature", "repositoryId", "inventoryGeneration",
	"inventoryDigest", "denominatorDigest", "denominatorCount", "resultDigest",
	"status", "complete", "gaps",
}

// Fixed errors: none carries key material, MAC bytes or receipt content.
var (
	errReceiptMACKey       = errors.New("reasoning receipt verification key is empty")
	errReceiptMACMalformed = errors.New("reasoning receipt is malformed")
	errReceiptMACAuth      = errors.New("reasoning receipt authentication is missing or invalid")
	errReceiptMACBound     = errors.New("reasoning receipt bound-field list does not match")
	errReceiptMACFailed    = errors.New("reasoning receipt MAC verification failed")
)

// VerifyReceiptMAC checks the HMAC-SHA256 in a reasoning receipt's
// authentication object against key, matching Rust verify_authenticated_receipt
// (mod.rs 2654-2736). It is pure: it reads nothing and signs nothing. A nil
// result proves only that the bound fields were MACed under key; it does not
// authenticate the host or epochDigest fields, which are not part of the MAC,
// nor the provenance of the request.
func VerifyReceiptMAC(raw []byte, key []byte) error {
	if len(key) == 0 {
		return errReceiptMACKey
	}
	// Reject lone-surrogate escapes and duplicate keys anywhere in the
	// document; the strict decoder does not see inside "authentication".
	if rejectUnpairedEscapes(raw) != nil {
		return errReceiptMACMalformed
	}
	receipt, err := DecodeReasoningReceipt(raw)
	if err != nil {
		return errReceiptMACMalformed
	}
	if _, err := canonicalResultJSON(raw); err != nil {
		return errReceiptMACMalformed
	}
	// A map keeps key matching exact; a struct would match case-insensitively.
	var auth map[string]json.RawMessage
	if len(receipt.Authentication) == 0 || receipt.Authentication[0] != '{' ||
		json.Unmarshal(receipt.Authentication, &auth) != nil {
		return errReceiptMACAuth
	}
	alg, algErr := receiptString(auth["alg"])
	domain, domainErr := receiptString(auth["macDomain"])
	if algErr != nil || domainErr != nil || alg != "HMAC-SHA256" || domain != receiptMACDomain {
		return errReceiptMACAuth
	}
	presented, err := receiptString(auth["mac"])
	if err != nil {
		return errReceiptMACAuth
	}
	listJSON, err := json.Marshal(receiptBoundFields[:])
	if err != nil {
		return errReceiptMACMalformed
	}
	wantDigest, err := canonicalResultDigest(listJSON)
	if err != nil {
		return errReceiptMACMalformed
	}
	if gotDigest, err := receiptString(auth["boundFieldsDigest"]); err != nil || gotDigest != wantDigest {
		return errReceiptMACBound
	}
	message, err := receiptMACMessage(receipt, listJSON)
	if err != nil {
		return errReceiptMACMalformed
	}
	got, err := hex.DecodeString(presented)
	if err != nil || len(got) != sha256.Size {
		return errReceiptMACFailed
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	if !hmac.Equal(mac.Sum(nil), got) {
		return errReceiptMACFailed
	}
	return nil
}

// receiptMACMessage builds the canonical bytes the MAC covers: alg,
// boundFields, macDomain and a subject of the 17 bound receipt fields.
func receiptMACMessage(receipt ReasoningReceipt, listJSON []byte) ([]byte, error) {
	gaps := receipt.Gaps
	if gaps == nil {
		gaps = []string{}
	}
	subject := map[string]any{
		"schemaVersion":       receipt.SchemaVersion,
		"kind":                receipt.Kind,
		"receiptId":           receipt.ReceiptID,
		"requestId":           receipt.RequestID,
		"providerId":          receipt.ProviderID,
		"contract":            receipt.Contract,
		"planDigest":          receipt.PlanDigest,
		"planSignature":       receipt.PlanSignature,
		"repositoryId":        receipt.RepositoryID,
		"inventoryGeneration": receipt.InventoryGeneration,
		"inventoryDigest":     receipt.InventoryDigest,
		"denominatorDigest":   receipt.DenominatorDigest,
		"denominatorCount":    receipt.DenominatorCount,
		"resultDigest":        receipt.ResultDigest,
		"status":              receipt.Status,
		"complete":            receipt.Complete,
		"gaps":                gaps,
	}
	if len(subject) != len(receiptBoundFields) {
		return nil, errReceiptMACMalformed
	}
	for _, name := range receiptBoundFields {
		if _, ok := subject[name]; !ok {
			return nil, errReceiptMACMalformed
		}
	}
	doc, err := json.Marshal(map[string]any{
		"alg":         "HMAC-SHA256",
		"boundFields": json.RawMessage(listJSON),
		"macDomain":   receiptMACDomain,
		"subject":     subject,
	})
	if err != nil {
		return nil, err
	}
	return canonicalResultJSON(doc)
}
