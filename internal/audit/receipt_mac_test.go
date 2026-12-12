package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// Public, deterministic, test-only key. Not a credential.
var macTestKey = []byte("legion-public-test-only-receipt-key")

// Reference literals written by hand, independent of the production
// serializer: the canonical bound-field list and the canonical MAC message
// (sorted keys, compact) for the receipt in macReceipt.
const (
	macBoundList = `["schemaVersion","kind","receiptId","requestId","providerId","contract","planDigest","planSignature","repositoryId","inventoryGeneration","inventoryDigest","denominatorDigest","denominatorCount","resultDigest","status","complete","gaps"]`

	macMessage = `{"alg":"HMAC-SHA256","boundFields":` + macBoundList +
		`,"macDomain":"legion-reasoning-receipt:v1","subject":{` +
		`"complete":false,"contract":"c","denominatorCount":7,"denominatorDigest":"sha256:c",` +
		`"gaps":["x","y"],"inventoryDigest":"sha256:b","inventoryGeneration":"g",` +
		`"kind":"legion-reasoning-receipt","planDigest":"sha256:a","planSignature":"s",` +
		`"providerId":"reasoning.naming","receiptId":"r1","repositoryId":"repo","requestId":"q1",` +
		`"resultDigest":"sha256:d","schemaVersion":1,"status":"complete"}}`
)

func macHex(key []byte, message string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(message))
	return hex.EncodeToString(m.Sum(nil))
}

func macDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func macReceipt(auth string) string {
	return `{"schemaVersion":1,"kind":"legion-reasoning-receipt","receiptId":"r1","requestId":"q1","providerId":"reasoning.naming","contract":"c","planDigest":"sha256:a","planSignature":"s","repositoryId":"repo","inventoryGeneration":"g","inventoryDigest":"sha256:b","denominatorDigest":"sha256:c","denominatorCount":7,"resultDigest":"sha256:d","status":"complete","complete":false,"gaps":["x","y"],"authentication":` + auth + `}`
}

func macAuth(mac, digest, alg, domain string) string {
	return fmt.Sprintf(`{"alg":%q,"macDomain":%q,"boundFieldsDigest":%q,"mac":%q,"host":"h","epochDigest":"e"}`,
		alg, domain, digest, mac)
}

func goodAuth() string {
	return macAuth(macHex(macTestKey, macMessage), macDigest(macBoundList), "HMAC-SHA256", "legion-reasoning-receipt:v1")
}

func TestVerifyReceiptMACAccepts(t *testing.T) {
	if err := VerifyReceiptMAC([]byte(macReceipt(goodAuth())), macTestKey); err != nil {
		t.Fatal(err)
	}
	upper := macAuth(strings.ToUpper(macHex(macTestKey, macMessage)), macDigest(macBoundList), "HMAC-SHA256", "legion-reasoning-receipt:v1")
	if err := VerifyReceiptMAC([]byte(macReceipt(upper)), macTestKey); err != nil {
		t.Fatalf("uppercase hex is accepted by Rust hex::decode: %v", err)
	}
}

func TestVerifyReceiptMACRejectsTamper(t *testing.T) {
	good := macReceipt(goodAuth())
	for name, edit := range map[string][2]string{
		"status":   {`"status":"complete"`, `"status":"partial"`},
		"gap":      {`"x","y"`, `"x","z"`},
		"count":    {`"denominatorCount":7`, `"denominatorCount":8`},
		"complete": {`"complete":false`, `"complete":true`},
		"request":  {`"requestId":"q1"`, `"requestId":"q2"`},
	} {
		if !strings.Contains(good, edit[0]) {
			t.Fatalf("%s: edit target missing", name)
		}
		if VerifyReceiptMAC([]byte(strings.Replace(good, edit[0], edit[1], 1)), macTestKey) == nil {
			t.Errorf("%s: tampered receipt verified", name)
		}
	}
	if VerifyReceiptMAC([]byte(good), []byte("another-public-test-key")) == nil {
		t.Error("wrong key verified")
	}
}

func TestVerifyReceiptMACUnboundFieldsDoNotAffectMAC(t *testing.T) {
	auth := strings.Replace(goodAuth(), `"host":"h"`, `"host":"other"`, 1)
	if err := VerifyReceiptMAC([]byte(macReceipt(auth)), macTestKey); err != nil {
		t.Fatalf("host is not MAC-bound: %v", err)
	}
}

func TestVerifyReceiptMACRejectsMalformed(t *testing.T) {
	d, dom := macDigest(macBoundList), "legion-reasoning-receipt:v1"
	mac := macHex(macTestKey, macMessage)
	cases := map[string]string{
		"null auth":       macReceipt(`null`),
		"array auth":      macReceipt(`[]`),
		"empty object":    macReceipt(`{}`),
		"bad alg":         macReceipt(macAuth(mac, d, "HMAC-SHA512", dom)),
		"bad domain":      macReceipt(macAuth(mac, d, "HMAC-SHA256", "other")),
		"bad digest":      macReceipt(macAuth(mac, macDigest("[]"), "HMAC-SHA256", dom)),
		"non-hex mac":     macReceipt(macAuth("zz"+mac[2:], d, "HMAC-SHA256", dom)),
		"short mac":       macReceipt(macAuth(mac[:62], d, "HMAC-SHA256", dom)),
		"long mac":        macReceipt(macAuth(mac+"00", d, "HMAC-SHA256", dom)),
		"numeric mac":     macReceipt(`{"alg":"HMAC-SHA256","macDomain":"` + dom + `","boundFieldsDigest":"` + d + `","mac":1}`),
		"duplicate auth":  macReceipt(`{"alg":"HMAC-SHA256","alg":"HMAC-SHA256","macDomain":"` + dom + `","boundFieldsDigest":"` + d + `","mac":"` + mac + `"}`),
		"case-variant":    macReceipt(`{"alg":"HMAC-SHA256","macDomain":"` + dom + `","boundFieldsDigest":"` + d + `","MAC":"` + mac + `"}`),
		"duplicate field": strings.Replace(macReceipt(goodAuth()), `"kind":"legion-reasoning-receipt",`, `"kind":"legion-reasoning-receipt","kind":"x",`, 1),
		"unknown field":   strings.Replace(macReceipt(goodAuth()), `"gaps"`, `"extra":1,"gaps"`, 1),
		"lone surrogate":  strings.Replace(macReceipt(goodAuth()), `"contract":"c"`, `"contract":"\ud800"`, 1),
		"trailing data":   macReceipt(goodAuth()) + ` {}`,
		"not json":        `nope`,
		"empty input":     ``,
	}
	for name, input := range cases {
		if VerifyReceiptMAC([]byte(input), macTestKey) == nil {
			t.Errorf("%s: verified", name)
		}
	}
}

func TestVerifyReceiptMACRejectsEmptyKey(t *testing.T) {
	good := []byte(macReceipt(goodAuth()))
	if VerifyReceiptMAC(good, nil) == nil || VerifyReceiptMAC(good, []byte{}) == nil {
		t.Fatal("empty key verified")
	}
}

func TestVerifyReceiptMACErrorsLeakNothing(t *testing.T) {
	key := []byte("secret-marker-key-value")
	mac := macHex(key, macMessage)
	input := macReceipt(macAuth(mac, macDigest(macBoundList), "HMAC-SHA256", "legion-reasoning-receipt:v1"))
	input = strings.Replace(input, `"status":"complete"`, `"status":"partial"`, 1)
	err := VerifyReceiptMAC([]byte(input), key)
	if err == nil {
		t.Fatal("tampered receipt verified")
	}
	for _, secret := range []string{string(key), mac, "reasoning.naming", "repo"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaks %q", secret)
		}
	}
}
