package audit

// Distribution-digest half of the JS native validate_pin, combined with the
// version half in JSPinVersionGaps.
//
// Ported from engine/crates/legion-audit/src/native_providers/code/
// javascript_native.rs (is_sha256_digest, validate_pin). Pure: the caller
// supplies digest evidence it already computed; nothing here reads a file or
// hashes anything. Missing or malformed evidence is always a gap.

import "fmt"

const jsSha256Prefix = "sha256:"

// jsIsSha256Digest mirrors Rust is_sha256_digest: "sha256:" plus exactly 64
// lowercase hex digits (71 bytes total). Uppercase hex is rejected.
func jsIsSha256Digest(value string) bool {
	if len(value) != 71 || value[:len(jsSha256Prefix)] != jsSha256Prefix {
		return false
	}
	for i := len(jsSha256Prefix); i < len(value); i++ {
		c := value[i]
		if !(c >= '0' && c <= '9') && !(c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// JSDistributionDigestGaps checks the pinned distribution digest and, when
// observed evidence is supplied, compares it.
//
//   - pinDigest not a valid sha256 digest -> "<tool>-distribution-digest-missing"
//     (the Rust gap name; covers empty and malformed). Nothing is compared.
//   - observed empty -> "<tool>-distribution-digest-unproven" (Go-only)
//   - observed malformed -> "<tool>-distribution-digest-malformed" (Go-only)
//   - observed differs from pin -> "<tool>-distribution-digest-mismatch:<observed>" (Go-only)
//   - equal valid digests -> no gaps.
//
// Rust validate_pin only checks the pin's own shape; the comparison against
// observed evidence is a Go addition and is not claimed to exist in Rust.
func JSDistributionDigestGaps(linter JSLinter, pinDigest, observedDigest string) []string {
	if !linter.Known() {
		return []string{jsGap("linter-unknown")}
	}
	tool := string(linter)
	if !jsIsSha256Digest(pinDigest) {
		return []string{jsGap(tool + "-distribution-digest-missing")}
	}
	switch {
	case observedDigest == "":
		return []string{jsGap(tool + "-distribution-digest-unproven")}
	case !jsIsSha256Digest(observedDigest):
		return []string{jsGap(tool + "-distribution-digest-malformed")}
	case observedDigest != pinDigest:
		return []string{jsGap(fmt.Sprintf("%s-distribution-digest-mismatch:%s", tool, observedDigest))}
	}
	return nil
}

// JSValidatePin is the full pin check: version gaps first, then digest gaps,
// as in Rust validate_pin. Empty result means the pin is admissible and the
// observed digest equals it. An unknown linter yields one "linter-unknown".
func JSValidatePin(linter JSLinter, pinVersion, pinDigest, observedDigest string) []string {
	if !linter.Known() {
		return []string{jsGap("linter-unknown")}
	}
	gaps := JSPinVersionGaps(linter, pinVersion)
	return append(gaps, JSDistributionDigestGaps(linter, pinDigest, observedDigest)...)
}
