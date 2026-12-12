package audit

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Sources mirrored here:
//   engine/crates/legion-audit/src/inventory.rs
//     normal entry digest "sha256:<hex of raw content>" line 352 (plain content hash, no git framing)
//     oversize entry digest "oversize:<bytes>:<format>:<oid>" lines 356-365
//     is_oversize_entry 367-382 (bytes > 32 MiB and a valid blob digest)
//   engine/crates/legion-audit/src/snapshot.rs
//     valid_blob_digest 49-59, worktree_blob_digest 63-120 (git framing "blob <size>\0")
//
// Only the oversize class carries a git blob id. A bare "sha256:" inventory digest
// is the plain content hash, never a git id, so the two are never interchangeable.

// BlobSealMaxBytes is the largest buffer this adapter will hash. It bounds the
// oversize class, whose files the producer only admits above shellOversizeBytes.
const BlobSealMaxBytes = 256 * 1024 * 1024

var (
	ErrBlobSeal          = errors.New("blob seal rejected")
	ErrBlobSealMissing   = fmt.Errorf("%w: identity missing", ErrBlobSeal)
	ErrBlobSealMalformed = fmt.Errorf("%w: identity malformed", ErrBlobSeal)
	ErrBlobSealOversize  = fmt.Errorf("%w: content size out of range", ErrBlobSeal)
	ErrBlobSealUnknown   = fmt.Errorf("%w: identity kind unknown or ambiguous", ErrBlobSeal)
	ErrBlobSealMismatch  = fmt.Errorf("%w: content does not match identity", ErrBlobSeal)
)

// BlobSealKind names how the inventory identity was verified.
type BlobSealKind string

const (
	// BlobSealContentSHA256 means the inventory held a plain content sha256, verified directly.
	BlobSealContentSHA256 BlobSealKind = "content-sha256"
	// BlobSealGitSHA1 means the inventory held an oversize git sha1 blob id, verified with git framing.
	BlobSealGitSHA1 BlobSealKind = "git-blob-sha1"
	// BlobSealGitSHA256 means the inventory held an oversize git sha256 blob id, verified with git framing.
	BlobSealGitSHA256 BlobSealKind = "git-blob-sha256"
)

// BlobSeal is the verified result. ContentSHA256 is always "sha256:<hex>" of the
// supplied bytes with no git framing, and exists only after the identity matched.
type BlobSeal struct {
	Kind          BlobSealKind
	Identity      string
	Size          uint64
	ContentSHA256 string
}

// SealInventoryBlob verifies data against one inventory entry digest, then seals it.
//
//	nil                              -> ErrBlobSealMissing
//	"sha256:<64 lower hex>"          -> content sha256; data must be <= 32 MiB
//	"oversize:<n>:sha1:<40 hex>"     -> git blob sha1 of data; n must equal len(data) and exceed 32 MiB
//	"oversize:<n>:sha256:<64 hex>"   -> git blob sha256 of data, same size rule
//
// Anything else fails: a bare "sha1:" digest is ambiguous (the producer never
// emits one outside oversize), other prefixes are unknown, "+" or zero-padded
// sizes and upper-case hex are malformed. No I/O is performed.
func SealInventoryBlob(digest *string, data []byte) (BlobSeal, error) {
	if digest == nil || *digest == "" {
		return BlobSeal{}, ErrBlobSealMissing
	}
	d := *digest
	switch {
	case strings.HasPrefix(d, "oversize:"):
		return sealOversize(d, data)
	case strings.HasPrefix(d, "sha256:"):
		return sealContent(d, data)
	case strings.HasPrefix(d, "sha1:"):
		return BlobSeal{}, fmt.Errorf("%w: bare sha1 digest", ErrBlobSealUnknown)
	}
	if !strings.Contains(d, ":") {
		return BlobSeal{}, fmt.Errorf("%w: no kind prefix", ErrBlobSealMalformed)
	}
	return BlobSeal{}, ErrBlobSealUnknown
}

func sealContent(d string, data []byte) (BlobSeal, error) {
	if !blobLowerHex(d[len("sha256:"):], 64) {
		return BlobSeal{}, fmt.Errorf("%w: sha256 digest", ErrBlobSealMalformed)
	}
	if len(data) > shellOversizeBytes {
		return BlobSeal{}, fmt.Errorf("%w: plain digest cannot cover %d bytes", ErrBlobSealOversize, len(data))
	}
	sum := blobContentDigest(data)
	if sum != d {
		return BlobSeal{}, ErrBlobSealMismatch
	}
	return BlobSeal{Kind: BlobSealContentSHA256, Identity: d, Size: uint64(len(data)), ContentSHA256: sum}, nil
}

func sealOversize(d string, data []byte) (BlobSeal, error) {
	rest := d[len("oversize:"):]
	sizeText, blob, ok := strings.Cut(rest, ":")
	if !ok {
		return BlobSeal{}, fmt.Errorf("%w: oversize layout", ErrBlobSealMalformed)
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(sizeText, "+"), 10, 64)
	if err != nil {
		return BlobSeal{}, fmt.Errorf("%w: oversize byte count", ErrBlobSealMalformed)
	}
	if n <= shellOversizeBytes {
		return BlobSeal{}, fmt.Errorf("%w: %d is not above the oversize threshold", ErrBlobSealMalformed, n)
	}
	format, oid, ok := strings.Cut(blob, ":")
	if !ok {
		return BlobSeal{}, fmt.Errorf("%w: oversize blob id", ErrBlobSealMalformed)
	}
	if err := checkGitOID(format, oid); err != nil {
		return BlobSeal{}, err
	}
	if n > BlobSealMaxBytes {
		return BlobSeal{}, fmt.Errorf("%w: %d exceeds %d", ErrBlobSealOversize, n, BlobSealMaxBytes)
	}
	if uint64(len(data)) != n {
		return BlobSeal{}, fmt.Errorf("%w: %d bytes supplied, identity says %d", ErrBlobSealMismatch, len(data), n)
	}
	if err := VerifyGitBlobOID(format, oid, data); err != nil {
		return BlobSeal{}, err
	}
	kind := BlobSealGitSHA1
	if format == "sha256" {
		kind = BlobSealGitSHA256
	}
	return BlobSeal{Kind: kind, Identity: d, Size: n, ContentSHA256: blobContentDigest(data)}, nil
}

// VerifyGitBlobOID checks data against a git blob id: hash of "blob <len>\0" + data
// in the named object format ("sha1" or "sha256"), lower-case hex.
func VerifyGitBlobOID(format, oid string, data []byte) error {
	if err := checkGitOID(format, oid); err != nil {
		return err
	}
	if len(data) > BlobSealMaxBytes {
		return fmt.Errorf("%w: %d exceeds %d", ErrBlobSealOversize, len(data), BlobSealMaxBytes)
	}
	header := []byte("blob " + strconv.Itoa(len(data)) + "\x00")
	var got string
	if format == "sha1" {
		h := sha1.New()
		h.Write(header)
		h.Write(data)
		got = hex.EncodeToString(h.Sum(nil))
	} else {
		h := sha256.New()
		h.Write(header)
		h.Write(data)
		got = hex.EncodeToString(h.Sum(nil))
	}
	if got != oid {
		return ErrBlobSealMismatch
	}
	return nil
}

func checkGitOID(format, oid string) error {
	var want int
	switch format {
	case "sha1":
		want = 40
	case "sha256":
		want = 64
	default:
		return fmt.Errorf("%w: object format", ErrBlobSealUnknown)
	}
	if !blobLowerHex(oid, want) {
		return fmt.Errorf("%w: %s blob id", ErrBlobSealMalformed, format)
	}
	return nil
}

func blobContentDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func blobLowerHex(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
