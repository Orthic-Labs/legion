package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// OwnershipMark binds a generated block to its owner, generation & payload.
type OwnershipMark struct {
	Owner      string `json:"owner"`
	Generation string `json:"generation"`
	Digest     string `json:"digest"`
}

func NewOwnershipMark(owner, generation string, bytes []byte) (OwnershipMark, error) {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(generation) == "" {
		return OwnershipMark{}, fmt.Errorf("ownership: owner and generation must be non-empty")
	}
	return OwnershipMark{Owner: owner, Generation: generation, Digest: DigestBytes(bytes)}, nil
}

func (m OwnershipMark) Owns(bytes []byte) bool { return DigestBytes(bytes) == m.Digest }

func (m OwnershipMark) Marker() string {
	return fmt.Sprintf("<!-- legion-owned owner=%s generation=%s digest=%s -->", m.Owner, m.Generation, m.Digest)
}

func DigestBytes(bytes []byte) string {
	// Rust canonical_digest(&bytes.to_vec()) serializes the byte vector
	// as an array of decimal integers. json.Marshal([]byte) uses base64.
	h := sha256.New()
	buf := make([]byte, 0, 4096)
	buf = append(buf, '[')
	for i, b := range bytes {
		if i != 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendUint(buf, uint64(b), 10)
		if len(buf) > 4090 {
			h.Write(buf)
			buf = buf[:0]
		}
	}
	h.Write(append(buf, ']'))
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func ParseMarker(text string) (OwnershipMark, bool) {
	const prefix = "<!-- legion-owned "
	start := strings.Index(text, prefix)
	if start < 0 {
		return OwnershipMark{}, false
	}
	relEnd := strings.Index(text[start:], " -->")
	if relEnd < 0 {
		return OwnershipMark{}, false
	}
	fields := map[string]string{}
	for _, item := range strings.Fields(text[start+len(prefix) : start+relEnd]) {
		key, value, ok := strings.Cut(item, "=")
		if !ok || value == "" || (key != "owner" && key != "generation" && key != "digest") {
			return OwnershipMark{}, false
		}
		if _, seen := fields[key]; seen {
			return OwnershipMark{}, false
		}
		fields[key] = value
	}
	mark := OwnershipMark{Owner: fields["owner"], Generation: fields["generation"], Digest: fields["digest"]}
	if mark.Owner == "" || mark.Generation == "" || mark.Digest == "" {
		return OwnershipMark{}, false
	}
	return mark, true
}

func VerifyOwnedBlock(existing, owner string) bool {
	mark, ok := ParseMarker(existing)
	payload, payloadOK := markerPayload(existing)
	return ok && mark.Owner == owner && payloadOK && mark.Owns([]byte(payload))
}

func RemoveOwnedBlock(existing, owner string) (string, bool) {
	mark, ok := ParseMarker(existing)
	payload, payloadOK := markerPayload(existing)
	if !ok || !payloadOK || mark.Owner != owner || !mark.Owns([]byte(payload)) {
		return existing, false
	}
	start := strings.Index(existing, "<!-- legion-owned ")
	end := strings.Index(existing[start:], " -->") + start + len(" -->")
	closing := strings.Index(existing[end:], "<!-- /legion-owned -->")
	if closing < 0 {
		return existing, false
	}
	closing += end + len("<!-- /legion-owned -->")
	return existing[:start] + existing[closing:], true
}

func markerPayload(text string) (string, bool) {
	start := strings.Index(text, "<!-- legion-owned ")
	if start < 0 {
		return "", false
	}
	header := strings.Index(text[start:], " -->")
	if header < 0 {
		return "", false
	}
	contentStart := start + header + len(" -->")
	end := strings.Index(text[contentStart:], "<!-- /legion-owned -->")
	if end < 0 {
		return "", false
	}
	return strings.Trim(text[contentStart:contentStart+end], "\n"), true
}
