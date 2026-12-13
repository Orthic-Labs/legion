package host

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	ProjectionLedgerSchemaVersion uint32 = 1
	ProjectionLedgerOwner                = "legion-client-projection-v1"
)

// ProjectionLedger is the JSON wire-compatible record written by the host
// setup registry. Files maps slash-separated relative paths to sha256 digests.
type ProjectionLedger struct {
	SchemaVersion uint32            `json:"schemaVersion"`
	Owner         string            `json:"owner"`
	ClientID      string            `json:"clientId"`
	Projection    string            `json:"projection"`
	Origin        string            `json:"origin"`
	Executable    *string           `json:"executable,omitempty"`
	InstallRoot   *string           `json:"installRoot,omitempty"`
	Generation    string            `json:"generation"`
	TargetRoot    string            `json:"targetRoot"`
	CreatedRoot   bool              `json:"createdRoot"`
	Files         map[string]string `json:"files"`
}

// ProjectionLedgerMetadata is the identity supplied by caller, never read by
// this package from disk.
type ProjectionLedgerMetadata struct {
	ClientID    string
	Projection  string
	Origin      string
	Executable  *string
	InstallRoot *string
	Generation  string
	TargetRoot  string
}

// ProjectionLedgerComparison separates provably-owned files from all other
// supplied files. Paths are sorted lexically for stable wire/API output.
type ProjectionLedgerComparison struct {
	Owned   []string
	Unowned []string
	Drift   []string
	Missing []string
}

// DecodeProjectionLedger strictly decodes Rust's camelCase ledger format.
// Unknown fields, malformed JSON, invalid identity and unsafe paths fail closed.
func DecodeProjectionLedger(raw []byte) (ProjectionLedger, error) {
	ledger := ProjectionLedger{Origin: ProjectionOriginInstalled}
	if err := checkLedgerKeys(raw); err != nil {
		return ledger, err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ledger); err != nil {
		return ProjectionLedger{}, fmt.Errorf("projection ledger: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return ProjectionLedger{}, errors.New("projection ledger: multiple JSON values")
		}
		return ProjectionLedger{}, fmt.Errorf("projection ledger: trailing data: %w", err)
	}
	if err := ledger.validate(); err != nil {
		return ProjectionLedger{}, err
	}
	return ledger, nil
}

func (l ProjectionLedger) validate() error {
	if l.SchemaVersion != ProjectionLedgerSchemaVersion || l.Owner != ProjectionLedgerOwner {
		return errors.New("projection ledger: unsupported schema or owner")
	}
	if strings.TrimSpace(l.ClientID) == "" || strings.TrimSpace(l.Projection) == "" ||
		(l.Origin != ProjectionOriginInstalled && l.Origin != ProjectionOriginDevelopment) || strings.TrimSpace(l.Generation) == "" ||
		strings.TrimSpace(l.TargetRoot) == "" || l.Files == nil {
		return errors.New("projection ledger: required field missing")
	}
	for path, digest := range l.Files {
		if !safeProjectionPath(path) || !validProjectionDigest(digest) {
			return fmt.Errorf("projection ledger: invalid file entry %q", path)
		}
	}
	return nil
}

// ValidateClaim proves ledger identity against caller-supplied metadata.
func (l ProjectionLedger) ValidateClaim(m ProjectionLedgerMetadata) error {
	if err := l.validate(); err != nil {
		return err
	}
	if l.ClientID != m.ClientID || l.Projection != m.Projection || l.Origin != m.Origin ||
		l.Generation != m.Generation || !projectionPathsEqual(l.TargetRoot, m.TargetRoot) ||
		!projectionBindingEqual(l.Executable, m.Executable, m.InstallRoot) || !projectionBindingEqual(l.InstallRoot, m.InstallRoot, m.InstallRoot) {
		return errors.New("projection ledger: claim metadata conflict")
	}
	return nil
}

// ClaimMatches is a boolean form of ValidateClaim for read-only callers.
func (l ProjectionLedger) ClaimMatches(m ProjectionLedgerMetadata) bool {
	return l.ValidateClaim(m) == nil
}

// CompareFiles compares ledger entries with supplied path-to-bytes content.
// It performs no filesystem reads. Invalid ledger state yields a fail-closed
// comparison with every supplied path unowned and no owned result.
func (l ProjectionLedger) CompareFiles(actual map[string][]byte) ProjectionLedgerComparison {
	c := ProjectionLedgerComparison{}
	if l.validate() != nil {
		for path := range actual {
			c.Unowned = append(c.Unowned, path)
		}
		sort.Strings(c.Unowned)
		return c
	}
	for path, digest := range l.Files {
		bytes, ok := actual[path]
		if !ok {
			c.Missing = append(c.Missing, path)
		} else if DigestBytes(bytes) != digest {
			c.Drift = append(c.Drift, path)
		} else {
			c.Owned = append(c.Owned, path)
		}
	}
	for path := range actual {
		if _, ok := l.Files[path]; !ok {
			c.Unowned = append(c.Unowned, path)
		}
	}
	sort.Strings(c.Owned)
	sort.Strings(c.Unowned)
	sort.Strings(c.Drift)
	sort.Strings(c.Missing)
	return c
}

func projectionPathKey(value string) string {
	if runtime.GOOS != "windows" {
		return value
	}
	normalized := strings.TrimPrefix(filepath.ToSlash(value), "//?/")
	if strings.HasPrefix(strings.ToLower(normalized), "unc/") {
		normalized = "//" + normalized[4:]
	}
	return strings.ToLower(strings.TrimSuffix(normalized, "/"))
}

func projectionPathsEqual(a, b string) bool { return projectionPathKey(a) == projectionPathKey(b) }

func projectionBindingEqual(a, b, install *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if projectionPathsEqual(*a, *b) {
		return true
	}
	if runtime.GOOS != "windows" || install == nil || hasTraversal(*a) || hasTraversal(*b) {
		return false
	}
	local := projectionPathKey(filepath.Dir(filepath.Dir(*install))) + "/"
	left, right := projectionPathKey(*a), projectionPathKey(*b)
	if !strings.HasPrefix(left, local) || !strings.HasPrefix(right, local) {
		return false
	}
	parts := strings.SplitN(strings.TrimPrefix(right, local), "/", 5)
	return len(parts) == 5 && parts[0] == "packages" && parts[1] != "" && parts[2] == "localcache" && parts[3] == "local" && parts[4] != "" && parts[4] == strings.TrimPrefix(left, local)
}

func validProjectionDigest(value string) bool {
	if strings.ToLower(value) != value || len(value) != len("sha256:")+64 || !strings.HasPrefix(value, "sha256:") {
		return false
	}
	_, err := hex.DecodeString(value[len("sha256:"):])
	return err == nil
}

// encoding/json accepts case-folded or repeated struct keys. A ledger
// establishes ownership, so require the exact native keys once each.
func checkLedgerKeys(raw []byte) error {
	if !utf8.Valid(raw) {
		return errors.New("projection ledger: invalid UTF-8")
	}
	fields := map[string]bool{"schemaVersion": true, "owner": true, "clientId": true, "projection": true, "origin": false, "executable": false, "installRoot": false, "generation": true, "targetRoot": true, "createdRoot": true, "files": true}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return errors.New("projection ledger: expected object")
	}
	for dec.More() {
		token, err = dec.Token()
		key, _ := token.(string)
		if _, ok := fields[key]; err != nil || !ok {
			return errors.New("projection ledger: unexpected or repeated field")
		}
		delete(fields, key)
		if key != "files" {
			var value json.RawMessage
			if err := dec.Decode(&value); err != nil {
				return err
			}
			if string(value) == "null" && key != "executable" && key != "installRoot" {
				return errors.New("projection ledger: null field")
			}
			continue
		}
		if token, err = dec.Token(); err != nil || token != json.Delim('{') {
			return errors.New("projection ledger: invalid file table")
		}
		seen := map[string]bool{}
		for dec.More() {
			token, err = dec.Token()
			path, _ := token.(string)
			if err != nil || seen[path] || !safeProjectionPath(path) {
				return errors.New("projection ledger: unsafe or duplicate file")
			}
			seen[path] = true
			var value string
			if err := dec.Decode(&value); err != nil {
				return err
			}
		}
		if _, err = dec.Token(); err != nil {
			return err
		}
	}
	for field, required := range fields {
		if required {
			return fmt.Errorf("projection ledger: missing %s", field)
		}
	}
	_, err = dec.Token()
	return err
}
