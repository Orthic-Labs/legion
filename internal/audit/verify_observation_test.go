package audit

import (
	"encoding/json"
	"testing"
)

func observationReceipt(t *testing.T) map[string]any {
	t.Helper()
	var r map[string]any
	err := json.Unmarshal([]byte(`{"callId":"call-1","requestDigest":"sha256:0123456789012345678901234567890123456789012345678901234567890123","snapshotKey":"sha256:0123456789012345678901234567890123456789012345678901234567890123","requestBytes":1,"authorization":{"authorized":true,"callId":"call-1"},"observation":{"physicalRequestDigest":"sha256:0123456789012345678901234567890123456789012345678901234567890123","physicalRequestBytes":1,"usage":null}}`), &r)
	if err != nil {
		t.Fatal(err)
	}
	r["requestBytes"] = json.Number("1")
	r["observation"].(map[string]any)["physicalRequestBytes"] = json.Number("1")
	return r
}

func TestValidateRuntimeObservationAcceptsMinimalObservation(t *testing.T) {
	if err := validateRuntimeObservation(observationReceipt(t)); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRuntimeObservationRejectsMalformedNumbersWithoutPanic(t *testing.T) {
	r := observationReceipt(t)
	r["observation"].(map[string]any)["physicalRequestBytes"] = json.Number("1e3")
	if err := validateRuntimeObservation(r); err == nil {
		t.Fatal("exponent bytes accepted")
	}
}

func TestValidateRuntimeObservationRejectsUnboundedObservationField(t *testing.T) {
	r := observationReceipt(t)
	r["observation"].(map[string]any)["extra"] = true
	if err := validateRuntimeObservation(r); err == nil {
		t.Fatal("unknown observation field accepted")
	}
}

func TestValidateRuntimeObservationAcceptsCanonicalCost(t *testing.T) {
	r := observationReceipt(t)
	r["observation"].(map[string]any)["reportedApiEquivalentCostUsd"] = "0.01"
	if err := validateRuntimeObservation(r); err != nil {
		t.Fatal(err)
	}
}
