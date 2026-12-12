package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrPacketBinding marks a packet that is malformed, ambiguous, or not bound to
// the caller's expected provider and digest. Its messages are fixed strings: they
// never carry packet content, paths, keys or digest values.
var ErrPacketBinding = errors.New("packet binding failed")

// reasoningPacketProviders mirrors REASONING_PROVIDER_IDS
// (engine/crates/legion-audit/src/native_providers/reasoning/mod.rs:84-102).
var reasoningPacketProviders = map[string]bool{
	"reasoning.doc-drift": true, "reasoning.architecture": true,
	"reasoning.correctness": true, "reasoning.ai-slop": true,
	"reasoning.naming": true, "reasoning.dead-file": true,
	"reasoning.schema": true, "reasoning.security": true,
	"reasoning.minimize": true, "reasoning.performance": true,
	"reasoning.a11y": true, "reasoning.data-safety": true,
	"reasoning.resilience": true, "reasoning.platform-parity": true,
	"reasoning.release-readiness": true,
	AdjudicatorProviderID:         true, "legacy.security.variant-analysis": true,
}

// PacketExpectation holds identities the caller obtained independently of the
// packet: the provider the request was issued for and the canonical packet
// digest ("sha256:<64 lowercase hex>") frozen in its own record.
type PacketExpectation struct {
	ProviderID string
	Digest     string
}

// BoundPacket is the result of a successful structural binding.
type BoundPacket struct {
	ProviderID string
	Digest     string
	// Gaps is RequiredPacketGaps for the provider, never nil. Entries are packet
	// data (paths, domains); only errors are value-free.
	Gaps []string
}

func packetBindErr(reason string) error {
	return fmt.Errorf("%w: %s", ErrPacketBinding, reason)
}

// BindPacket checks raw, the JSON of one invocation packet (the Rust
// ReasoningInvocation.packet value), against the expected provider and canonical
// digest, then surfaces the gaps packet construction already established.
//
// It rejects invalid UTF-8, lone surrogates, duplicate object keys at any depth,
// nesting over 128, trailing data, non-object packets, an unknown or blank
// expected provider, a malformed expected digest, and any digest mismatch.
//
// Limits: a nil error proves only that these bytes canonicalise to the digest the
// caller supplied. It does not prove the expectation is trustworthy, that a host
// received or reviewed the packet, or that coverage is authenticated; that needs
// a verified receipt (BindReasoningReceipt plus authentication, other owners).
// The packet carries no provider id, so provider binding is the caller's
// expectation checked against the frozen provider registry, not read from raw.
func BindPacket(raw []byte, expected PacketExpectation) (*BoundPacket, error) {
	if !reasoningPacketProviders[expected.ProviderID] {
		return nil, packetBindErr("expected provider is not a frozen reasoning provider")
	}
	if !validSHA256Digest(expected.Digest) {
		return nil, packetBindErr("expected digest is not sha256:<64 lowercase hex>")
	}
	if err := pwScanDocument(raw); err != nil {
		return nil, packetBindErr("packet JSON is malformed or ambiguous")
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, packetBindErr("packet is not a JSON object")
	}
	digest, err := canonicalResultDigest(raw)
	if err != nil {
		return nil, packetBindErr("packet cannot be canonicalised")
	}
	if digest != expected.Digest {
		return nil, packetBindErr("packet digest does not match expected")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var packet map[string]any
	if err := dec.Decode(&packet); err != nil || packet == nil {
		return nil, packetBindErr("packet JSON is malformed or ambiguous")
	}
	return &BoundPacket{
		ProviderID: expected.ProviderID,
		Digest:     digest,
		Gaps:       RequiredPacketGaps(expected.ProviderID, packet),
	}, nil
}

func validSHA256Digest(s string) bool {
	const prefix = "sha256:"
	if len(s) != len(prefix)+64 || s[:len(prefix)] != prefix {
		return false
	}
	for _, c := range []byte(s[len(prefix):]) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
