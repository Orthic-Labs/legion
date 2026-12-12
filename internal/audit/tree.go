package audit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type Tree struct {
	Paths      []string
	Links      []string
	Submodules []string
	Digest     string
	OIDWidth   int
}

func ParseTree(data []byte) (Tree, error) {
	sum := sha256.Sum256(data)
	tree := Tree{Digest: hex.EncodeToString(sum[:])}
	var all []string
	seen := make(map[string]bool)
	oidLen := 0
	for rest := data; len(rest) > 0; {
		end := bytes.IndexByte(rest, 0)
		if end < 0 {
			return Tree{}, errors.New("ls-tree: truncated record")
		}
		record := rest[:end]
		rest = rest[end+1:]
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			return Tree{}, errors.New("ls-tree: record without tab")
		}
		header := strings.Split(string(record[:tab]), " ")
		if len(header) != 3 {
			return Tree{}, errors.New("ls-tree: malformed header")
		}
		mode, kind, oid := header[0], header[1], header[2]
		path := string(record[tab+1:])
		if !validOID(oid) {
			return Tree{}, fmt.Errorf("ls-tree: invalid object id for %q", path)
		}
		if oidLen == 0 {
			oidLen = len(oid)
		} else if len(oid) != oidLen {
			return Tree{}, errors.New("ls-tree: mixed object id schemes")
		}
		var bucket *[]string
		switch {
		case (mode == "100644" || mode == "100755") && kind == "blob":
			bucket = &tree.Paths
		case mode == "120000" && kind == "blob":
			bucket = &tree.Links
		case mode == "160000" && kind == "commit":
			bucket = &tree.Submodules
		default:
			return Tree{}, fmt.Errorf("ls-tree: malformed mode %q kind %q", mode, kind)
		}
		if !validPath(path) {
			return Tree{}, fmt.Errorf("ls-tree: noncanonical or invalid path %q", path)
		}
		if seen[path] {
			return Tree{}, fmt.Errorf("ls-tree: duplicate path %q", path)
		}
		seen[path] = true
		all = append(all, path)
		*bucket = append(*bucket, path)
	}
	for _, p := range all {
		for i := 0; i < len(p); i++ {
			if p[i] == '/' && seen[p[:i]] {
				return Tree{}, fmt.Errorf("ls-tree: path %q conflicts with %q", p, p[:i])
			}
		}
	}
	tree.OIDWidth = oidLen
	return tree, nil
}

func validOID(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	for i := 0; i < len(oid); i++ {
		c := oid[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func validPath(p string) bool {
	if p == "" || !utf8.ValidString(p) {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
