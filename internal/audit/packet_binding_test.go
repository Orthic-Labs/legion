package audit

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestBindPacket(t *testing.T) {
	const provider = "reasoning.security"
	raw := []byte(`{"excerptCoverage":{"truncatedPaths":["secret/path.go"]},"b":1}`)
	digest, err := canonicalResultDigest(raw)
	if err != nil {
		t.Fatal(err)
	}
	good := PacketExpectation{ProviderID: provider, Digest: digest}

	bound, err := BindPacket(raw, good)
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	want := []string{"reasoning-materialization-truncated:secret/path.go"}
	if !reflect.DeepEqual(bound.Gaps, want) || bound.Digest != digest || bound.ProviderID != provider {
		t.Fatalf("bound = %+v", bound)
	}

	// Key order and whitespace do not change the canonical digest.
	if _, err := BindPacket([]byte(` { "b" : 1 , "excerptCoverage":{"truncatedPaths":["secret/path.go"]} } `), good); err != nil {
		t.Fatalf("reordered: %v", err)
	}

	// The adjudicator gap comes from the packet shape, never from inference.
	adj := []byte(`{"x":1}`)
	adjDigest, _ := canonicalResultDigest(adj)
	b, err := BindPacket(adj, PacketExpectation{ProviderID: AdjudicatorProviderID, Digest: adjDigest})
	if err != nil || !reflect.DeepEqual(b.Gaps, []string{"scanner-candidates-unavailable"}) {
		t.Fatalf("adjudicator: %+v %v", b, err)
	}

	empty, _ := BindPacket(adj, PacketExpectation{ProviderID: provider, Digest: adjDigest})
	if empty == nil || empty.Gaps == nil || len(empty.Gaps) != 0 {
		t.Fatalf("gaps must be non-nil and empty: %+v", empty)
	}
}

func TestBindPacketRefuses(t *testing.T) {
	raw := []byte(`{"a":"SECRETVALUE"}`)
	digest, _ := canonicalResultDigest(raw)
	other := "sha256:" + strings.Repeat("0", 64)
	cases := map[string]struct {
		raw []byte
		exp PacketExpectation
	}{
		"unknown provider": {raw, PacketExpectation{"reasoning.nope", digest}},
		"blank provider":   {raw, PacketExpectation{"", digest}},
		"blank digest":     {raw, PacketExpectation{"reasoning.security", ""}},
		"uppercase digest": {raw, PacketExpectation{"reasoning.security", "sha256:" + strings.Repeat("A", 64)}},
		"short digest":     {raw, PacketExpectation{"reasoning.security", "sha256:ab"}},
		"digest mismatch":  {raw, PacketExpectation{"reasoning.security", other}},
		"duplicate key":    {[]byte(`{"a":"SECRETVALUE","a":"SECRETVALUE"}`), PacketExpectation{"reasoning.security", digest}},
		"nested duplicate": {[]byte(`{"a":{"k":1,"k":2}}`), PacketExpectation{"reasoning.security", other}},
		"not an object":    {[]byte(`["SECRETVALUE"]`), PacketExpectation{"reasoning.security", digest}},
		"null":             {[]byte(`null`), PacketExpectation{"reasoning.security", digest}},
		"trailing data":    {[]byte(`{"a":"SECRETVALUE"} {}`), PacketExpectation{"reasoning.security", digest}},
		"truncated":        {[]byte(`{"a":"SECRETVALUE"`), PacketExpectation{"reasoning.security", digest}},
		"invalid utf8":     {[]byte("{\"a\":\"\xff\"}"), PacketExpectation{"reasoning.security", digest}},
		"lone surrogate":   {[]byte(`{"a":"\ud800"}`), PacketExpectation{"reasoning.security", digest}},
		"empty":            {nil, PacketExpectation{"reasoning.security", digest}},
	}
	for name, tc := range cases {
		bound, err := BindPacket(tc.raw, tc.exp)
		if bound != nil || !errors.Is(err, ErrPacketBinding) {
			t.Errorf("%s: bound=%v err=%v", name, bound, err)
			continue
		}
		msg := err.Error()
		if strings.Contains(msg, "SECRETVALUE") || strings.Contains(msg, digest) || strings.Contains(msg, other) {
			t.Errorf("%s: error exposes a value: %q", name, msg)
		}
	}
}
