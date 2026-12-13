package audit

import (
	"encoding/json"
	"errors"
	"fmt"
)

// ValidateReasoningInvocation applies envelope checks without requiring callers
// to retain the decoded request.
func ValidateReasoningInvocation(raw []byte) error {
	_, err := DecodeReasoningInvocation(raw)
	return err
}

// ChallengeReasoningResult performs the independent receipt/result challenge.
// It never treats a receipt as proof of execution: authentication, delivery,
// lens schemas and candidate adjudication remain explicit owners.
func ChallengeReasoningResult(resultRaw, receiptRaw []byte, expected ReceiptExpectation) error {
	if len(resultRaw) == 0 || len(receiptRaw) == 0 {
		return errors.New("reasoning challenge requires result and receipt")
	}
	if err := CompareProviderResult(resultRaw, receiptRaw, expected); err != nil {
		return err
	}
	wire, err := DecodeProviderResultWire(resultRaw)
	if err != nil {
		return err
	}
	statusComplete := wire.Status == "ok" || wire.Status == "complete"
	if wire.Complete != statusComplete {
		return fmt.Errorf("reasoning result complete flag contradicts status %q", wire.Status)
	}
	return nil
}

// ReasoningPacketIsObject is a small boundary predicate for packet consumers.
// Arrays and scalars are valid JSON but are not reasoning packet envelopes.
func ReasoningPacketIsObject(raw json.RawMessage) bool {
	var object map[string]json.RawMessage
	return len(raw) > 0 && json.Unmarshal(raw, &object) == nil && object != nil
}
