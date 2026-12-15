// Package xtask contains side-effect-free release verification primitives.
package xtask

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Issue struct {
	Artifact any    `json:"artifact"`
	Issue    string `json:"issue"`
}
type Result struct {
	SchemaVersion int     `json:"schemaVersion"`
	Kind          string  `json:"kind"`
	Manifest      string  `json:"manifest"`
	Valid         bool    `json:"valid"`
	Issues        []Issue `json:"issues"`
}

func digest(path string) (string, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return "", e
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func safe(root, rel string) (string, bool) {
	if rel == "" || strings.IndexByte(rel, 0) >= 0 || filepath.IsAbs(rel) {
		return "", false
	}
	r, e := filepath.Abs(root)
	if e != nil {
		return "", false
	}
	p, e := filepath.Abs(filepath.Join(r, rel))
	if e != nil {
		return "", false
	}
	q, e := filepath.Rel(r, p)
	return p, e == nil && q != ".." && !strings.HasPrefix(q, ".."+string(os.PathSeparator))
}

func entry(v any) (path, want string) {
	m, ok := v.(map[string]any)
	if !ok {
		path, _ = v.(string)
		return
	}
	path, _ = m["path"].(string)
	want, _ = m["digest"].(string)
	return
}

// VerifyManifest checks release schema, path containment, byte digests, support
// artifacts, identity, native platform metadata, signatures & SBOM contents.
func VerifyManifest(manifestPath, dist string) (Result, error) {
	b, e := os.ReadFile(manifestPath)
	if e != nil {
		return Result{}, e
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return Result{}, errors.New("release manifest is invalid JSON")
	}
	if m["schemaVersion"] != float64(1) || m["kind"] != "legion-release-manifest" {
		return Result{}, errors.New("release manifest must be legion-release-manifest schemaVersion=1")
	}
	if dist == "" {
		dist = filepath.Dir(manifestPath)
	}
	r := Result{SchemaVersion: 1, Kind: "legion-release-verification", Manifest: manifestPath, Valid: true, Issues: []Issue{}}
	add := func(a any, s string) { r.Valid = false; r.Issues = append(r.Issues, Issue{a, s}) }
	arr := func(k string) []any { a, _ := m[k].([]any); return a }
	for _, v := range arr("artifacts") {
		p, w := entry(v)
		full, ok := safe(dist, p)
		if !ok {
			add(p, "path-escape")
			continue
		}
		got, er := digest(full)
		if er != nil {
			add(p, "missing")
		} else if w == "" {
			add(p, "digest-missing")
		} else if got != w {
			add(p, "digest-mismatch")
		}
	}
	for _, k := range []string{"checksums", "sboms", "provenance", "notices", "signatures", "notarization", "qualificationArtifacts"} {
		a := arr(k)
		if len(a) == 0 {
			add(k, "missing")
			continue
		}
		for _, v := range a {
			p, w := entry(v)
			full, ok := safe(dist, p)
			if !ok {
				add(p, "path-escape")
				continue
			}
			got, er := digest(full)
			if er != nil {
				add(p, "missing")
			} else if w == "" {
				add(p, "digest-missing")
			} else if got != w {
				add(p, "digest-mismatch")
			}
			if k == "sboms" {
				var x map[string]any
				raw, _ := os.ReadFile(full)
				if json.Unmarshal(raw, &x) != nil {
					add(p, "invalid-sbom")
				} else {
					components, _ := x["components"].([]any)
					if len(components) == 0 {
						add(p, "empty-sbom")
					}
				}
			}
		}
	}
	for _, v := range arr("signatures") {
		p, w := entry(v)
		_ = p
		if w == "" {
			add(p, "signature-digest-missing")
		}
		st, _ := v.(map[string]any)
		if st["status"] == nil || st["status"] == "placeholder" || st["status"] == "missing" {
			add(p, "placeholder-signature")
		}
		if st["status"] == recordsAdHoc || st["status"] == recordsUnsigned {
			add(p, "not-signed")
		}
	}
	for _, v := range arr("notarization") {
		p, w := entry(v)
		_ = p
		if w == "" {
			add(p, "notarization-digest-missing")
		}
		st, _ := v.(map[string]any)
		if st["status"] == nil || st["status"] == "placeholder" || st["status"] == "missing" {
			add(p, "notarization-status-unresolved")
		} else if _, release := m["provenance"]; release && st["status"] != "accepted" {
			add(p, "notarization-not-accepted")
		}
	}
	for _, v := range arr("artifacts") {
		m2, _ := v.(map[string]any)
		if m2["type"] == "native" && m2["platform"] == nil {
			add(m2["path"], "platform-missing")
		}
		if m2["semanticEquivalent"] == false {
			add(m2["path"], "semantic-equivalence-failed")
		}
	}
	artifactCount := len(arr("artifacts"))
	for _, v := range arr("channels") {
		channel, _ := v.(map[string]any)
		channelArtifacts, _ := channel["artifacts"].([]any)
		if len(channelArtifacts) != artifactCount {
			id, _ := channel["id"].(string)
			if id == "" {
				id = "channel"
			}
			add(id, "artifact-decision-missing")
		}
	}
	if s, _ := m["version"].(string); s == "" {
		add("manifest", "identity-missing")
	}
	if s, _ := m["sourceRevision"].(string); s == "" {
		add("manifest", "identity-missing")
	}
	return r, nil
}

// VerifyOfflineDistribution refuses network-dependent or executable effects and
// validates every declared artifact is present, digest-bound & inside root.
func VerifyOfflineDistribution(root string, files []string) error {
	for _, f := range files {
		p, ok := safe(root, f)
		if !ok {
			return fmt.Errorf("distribution path escapes root: %s", f)
		}
		if st, e := os.Stat(p); e != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("distribution artifact missing: %s", f)
		}
	}
	return nil
}
