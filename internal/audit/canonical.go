package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"
)

var ErrInventoryDigest = errors.New("inventory digest mismatch")

type inventoryEntryDoc struct {
	Path           string   `json:"path"`
	Symbols        []string `json:"symbols"`
	Dependencies   []string `json:"dependencies"`
	PackageScripts []string `json:"packageScripts"`
	SourceFile     bool     `json:"sourceFile"`
	Digest         *string  `json:"digest"`
}

type inventoryDoc struct {
	RepositoryID string              `json:"repositoryId"`
	Generation   string              `json:"generation"`
	Entries      []inventoryEntryDoc `json:"entries"`
	Digest       string              `json:"digest"`
}

// verifyInventoryDigest checks a schema 1 inventory envelope against both its
// own digest field and an independently supplied digest. The hashed bytes match
// Rust's canonical JSON of (schema_version, repository_id, generation, entries).
func verifyInventoryDigest(data []byte, expected string) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("%w: invalid UTF-8", ErrShellInventory)
	}
	if err := rejectUnpairedEscapes(data); err != nil {
		return fmt.Errorf("%w: %v", ErrShellInventory, err)
	}
	if _, err := parseShellInventory(data); err != nil {
		return err
	}
	var doc inventoryDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%w: %v", ErrShellInventory, err)
	}
	sum := sha256.Sum256(canonicalInventoryTuple(&doc))
	computed := "sha256:" + hex.EncodeToString(sum[:])
	if doc.Digest != computed {
		return fmt.Errorf("%w: envelope digest does not match contents", ErrInventoryDigest)
	}
	if expected != computed {
		return fmt.Errorf("%w: expected digest does not match contents", ErrInventoryDigest)
	}
	return nil
}

func rejectUnpairedEscapes(data []byte) error {
	for i := 0; i < len(data); {
		if data[i] != '\\' {
			i++
			continue
		}
		if i+1 >= len(data) || data[i+1] != 'u' {
			i += 2
			continue
		}
		r, ok := escapeRune(data[i+2:])
		if !ok {
			i += 2
			continue
		}
		i += 6
		switch {
		case r >= 0xdc00 && r <= 0xdfff:
			return errors.New("unpaired low surrogate escape")
		case utf16.IsSurrogate(r):
			if !bytes.HasPrefix(data[i:], []byte(`\u`)) {
				return errors.New("unpaired high surrogate escape")
			}
			low, ok := escapeRune(data[i+2:])
			if !ok || low < 0xdc00 || low > 0xdfff {
				return errors.New("unpaired high surrogate escape")
			}
			i += 6
		}
	}
	return nil
}

func escapeRune(b []byte) (rune, bool) {
	if len(b) < 4 {
		return 0, false
	}
	n, err := strconv.ParseUint(string(b[:4]), 16, 16)
	return rune(n), err == nil
}

func canonicalInventoryTuple(doc *inventoryDoc) []byte {
	out := append([]byte(nil), `[1,`...)
	out = appendCanonString(out, doc.RepositoryID)
	out = append(out, ',')
	out = appendCanonString(out, doc.Generation)
	out = append(out, `,[`...)
	for i, e := range doc.Entries {
		if i > 0 {
			out = append(out, ',')
		}
		out = append(out, `{"dependencies":`...)
		out = appendCanonList(out, e.Dependencies)
		out = append(out, `,"digest":`...)
		if e.Digest == nil {
			out = append(out, "null"...)
		} else {
			out = appendCanonString(out, *e.Digest)
		}
		out = append(out, `,"packageScripts":`...)
		out = appendCanonList(out, e.PackageScripts)
		out = append(out, `,"path":`...)
		out = appendCanonString(out, e.Path)
		out = append(out, `,"sourceFile":`...)
		out = strconv.AppendBool(out, e.SourceFile)
		out = append(out, `,"symbols":`...)
		out = appendCanonList(out, e.Symbols)
		out = append(out, '}')
	}
	return append(out, `]]`...)
}

func appendCanonList(out []byte, items []string) []byte {
	out = append(out, '[')
	for i, s := range items {
		if i > 0 {
			out = append(out, ',')
		}
		out = appendCanonString(out, s)
	}
	return append(out, ']')
}

func appendCanonString(out []byte, s string) []byte {
	const hexDigits = "0123456789abcdef"
	out = append(out, '"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"' || c == '\\':
			out = append(out, '\\', c)
		case c == '\b':
			out = append(out, '\\', 'b')
		case c == '\f':
			out = append(out, '\\', 'f')
		case c == '\n':
			out = append(out, '\\', 'n')
		case c == '\r':
			out = append(out, '\\', 'r')
		case c == '\t':
			out = append(out, '\\', 't')
		case c < 0x20:
			out = append(out, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0xf])
		default:
			out = append(out, c)
		}
	}
	return append(out, '"')
}
