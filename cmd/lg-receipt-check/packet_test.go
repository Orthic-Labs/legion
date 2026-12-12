package main

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

const packetProvider = "reasoning.security"

// packetFixture writes a receipt, expectation and full provider result whose
// provider is a frozen reasoning provider, so packet binding can accept it.
func packetFixture(t *testing.T, dir string) (r, e, p string) {
	t.Helper()
	stripped := strings.ReplaceAll(fullVecStripped, "prov-full", packetProvider)
	sum := sha256.Sum256([]byte(stripped))
	receipt := strings.Replace(strings.ReplaceAll(fullVecReceipt, "prov-full", packetProvider), "@DIGEST@", "sha256:"+hex.EncodeToString(sum[:]), 1)
	wire := strings.Replace(strings.ReplaceAll(fullVecWire, "prov-full", packetProvider), "@RECEIPT@", receipt, 1)
	expected := strings.Replace(fullVecExpected, "prov-full", packetProvider, 1)
	return writeRaw(t, dir, "r.json", []byte(receipt)),
		writeRaw(t, dir, "e.json", []byte(expected)),
		writeRaw(t, dir, "p.json", []byte(wire))
}

func digestOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestPacketValidBindsStructurally(t *testing.T) {
	dir := t.TempDir()
	r, e, p := packetFixture(t, dir)
	pk := writeRaw(t, dir, "pk.json", []byte(`{}`))
	code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p, "-packet", pk, "-packet-digest", digestOf(`{}`))
	if code != 0 || !strings.Contains(out, "packet binding: structural match, 0 gaps") || !strings.Contains(out, "not proven") {
		t.Fatalf("code %d: %s", code, out)
	}
}

func TestPacketTamperedOrWrongDigestRejected(t *testing.T) {
	dir := t.TempDir()
	r, e, p := packetFixture(t, dir)
	pk := writeRaw(t, dir, "pk.json", []byte(`{"SECRET-TAMPER":1}`))
	for name, digest := range map[string]string{"tampered": digestOf(`{}`), "malformed digest": "sha256:XYZ"} {
		code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p, "-packet", pk, "-packet-digest", digest)
		if code != 1 || !strings.Contains(out, "packet binding: rejected") || strings.Contains(out, "structural match, 0 gaps") {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
		if strings.Contains(out, "SECRET") || strings.Contains(out, dir) {
			t.Fatalf("%s: leak: %s", name, out)
		}
	}
}

func TestPacketMaterialGapsRejectEvenWithCompleteResult(t *testing.T) {
	dir := t.TempDir()
	r, e, p := packetFixture(t, dir)
	raw := `{"excerptCoverage":{"omittedPaths":[{"path":"SECRET/a.go","reason":"big"}],"truncatedPaths":["SECRET/b.go"]}}`
	pk := writeRaw(t, dir, "pk.json", []byte(raw))
	code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p, "-packet", pk, "-packet-digest", digestOf(raw))
	if code != 1 || !strings.Contains(out, "2 gaps") || !strings.Contains(out, "provider result: structural match") {
		t.Fatalf("code %d: %s", code, out)
	}
	if strings.Contains(out, "SECRET") || strings.Contains(out, "structural match, 0 gaps") {
		t.Fatalf("leak or false match: %s", out)
	}
}

func TestPacketFlagsMustBeCompleteSingleAndSeparate(t *testing.T) {
	dir := t.TempDir()
	r, e, p := packetFixture(t, dir)
	pk := writeRaw(t, dir, "pk.json", []byte(`{}`))
	d := digestOf(`{}`)
	alias := dir + string(filepath.Separator) + "." + string(filepath.Separator) + "p.json"
	base := []string{"-receipt", r, "-expected", e}
	cases := map[string][]string{
		"packet only":              {"-provider-result", p, "-packet", pk},
		"digest only":              {"-provider-result", p, "-packet-digest", d},
		"no provider result":       {"-packet", pk, "-packet-digest", d},
		"empty packet":             {"-provider-result", p, "-packet", "", "-packet-digest", d},
		"empty digest":             {"-provider-result", p, "-packet", pk, "-packet-digest", ""},
		"duplicate packet":         {"-provider-result", p, "-packet", pk, "-packet", pk, "-packet-digest", d},
		"duplicate digest":         {"-provider-result", p, "-packet", pk, "-packet-digest", d, "-packet-digest", d},
		"alias of provider":        {"-provider-result", p, "-packet", alias, "-packet-digest", d},
		"same as receipt":          {"-provider-result", p, "-packet", r, "-packet-digest", d},
		"same as expectation":      {"-provider-result", p, "-packet", e, "-packet-digest", d},
		"with result not provider": {"-result", p, "-packet", pk, "-packet-digest", d},
	}
	for name, extra := range cases {
		if code, out := invoke(append(append([]string{}, base...), extra...)...); code != 2 {
			t.Fatalf("%s: code %d: %s", name, code, out)
		}
	}
}

func TestPacketOversizedRejected(t *testing.T) {
	dir := t.TempDir()
	r, e, p := packetFixture(t, dir)
	big := writeRaw(t, dir, "big.json", []byte("{"+strings.Repeat(" ", maxInputBytes+1)+"}"))
	code, out := invoke("-receipt", r, "-expected", e, "-provider-result", p, "-packet", big, "-packet-digest", digestOf(`{}`))
	if code != 1 || !strings.Contains(out, "packet binding: input rejected") || strings.Contains(out, dir) {
		t.Fatalf("code %d: %s", code, out)
	}
}
