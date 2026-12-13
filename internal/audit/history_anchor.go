package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"
)

const historyAnchorMaxCommits = 50000

// verifyHistoryAnchor validates an already reported historical finding. It
// never executes values supplied by evidence or proof; Git is queried only
// for validated Git objects under the bound repository.
func verifyHistoryAnchor(root string, evidence, proof map[string]any) bool {
	if evidence == nil || proof == nil || strings.TrimSpace(root) == "" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() || !filepath.IsAbs(resolved) {
		return false
	}
	manifest, ok := proof["manifest"].(map[string]any)
	if !ok || !validHistoryManifest(manifest) {
		return false
	}
	if proof["digest"] != historyManifestDigest(manifest) {
		return false
	}
	if stringValue(manifest["executionRoot"]) != resolved {
		return false
	}
	if !historyFindingBinding(evidence, manifest) {
		return false
	}
	return historyRootBinding(resolved, manifest, evidence)
}

func historyManifestDigest(manifest map[string]any) string {
	raw, err := canonicalResultJSON(marshalRuntimeJSON(manifest))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func validHistoryManifest(m map[string]any) bool {
	if objectFields(m, "history manifest", "schemaVersion", "repositoryId", "inventoryDigest", "executionRoot", "sourceRoot", "objectRoot", "commonRoot", "repositoryIdentity", "objectIdentity", "shallow", "refs", "head", "headRef", "tips", "historySelection", "selectedOid", "snapshotDigest", "scopeDigest", "current", "commits") != nil {
		return false
	}
	for _, k := range []string{"headRef", "selectedOid", "snapshotDigest", "scopeDigest"} {
		if _, ok := m[k].(string); !ok && m[k] != nil {
			return false
		}
	}
	shallow, shallowOK := m["shallow"].(bool)
	if historyNumber(m["schemaVersion"]) != 1 || !shallowOK || shallow || stringValue(m["repositoryId"]) == "" || stringValue(m["inventoryDigest"]) == "" {
		return false
	}
	for _, key := range []string{"executionRoot", "sourceRoot", "objectRoot", "commonRoot", "repositoryIdentity", "objectIdentity", "head"} {
		if stringValue(m[key]) == "" {
			return false
		}
	}
	if !validHistoryOID(stringValue(m["head"])) || !validSHA256Digest(stringValue(m["inventoryDigest"])) {
		return false
	}
	tips, ok := m["tips"].([]any)
	if !ok || len(tips) == 0 {
		return false
	}
	for _, tip := range tips {
		if !validHistoryOID(stringValue(tip)) {
			return false
		}
	}
	commits, ok := m["commits"].(map[string]any)
	if !ok || len(commits) == 0 || len(commits) > historyAnchorMaxCommits {
		return false
	}
	for oid, raw := range commits {
		if !validHistoryOID(oid) {
			return false
		}
		commit, ok := raw.(map[string]any)
		if !ok {
			return false
		}
		parents, ok := commit["parents"].([]any)
		if !ok || len(commit) != 2 {
			return false
		}
		for _, parent := range parents {
			if !validHistoryOID(stringValue(parent)) {
				return false
			}
		}
		files, ok := commit["files"].(map[string]any)
		if !ok {
			return false
		}
		for path, rawBlob := range files {
			if !safeHistoryPath(path) || !validHistoryBlob(rawBlob) {
				return false
			}
		}
	}
	selection := stringValue(m["historySelection"])
	if selection == "repository" {
		if !contains(stringSlice(tips), stringValue(m["head"])) {
			return false
		}
	} else if selection == "snapshot-scope" {
		if m["snapshotDigest"] == nil || m["scopeDigest"] == nil || !contains(stringSlice(tips), stringValue(m["selectedOid"])) {
			return false
		}
	} else {
		return false
	}
	refs, ok := nestedMap(m, "refs")
	if !ok {
		return false
	}
	for _, oid := range refs {
		if !validHistoryOID(stringValue(oid)) {
			return false
		}
	}
	current, ok := nestedMap(m, "current")
	if !ok {
		return false
	}
	for path, hash := range current {
		if !safeHistoryPath(path) || !canonicalDigest(stringValue(hash)) {
			return false
		}
	}
	seen := map[string]bool{}
	pending := stringSlice(tips)
	for len(pending) > 0 {
		oid := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen[oid] {
			continue
		}
		seen[oid] = true
		node, ok := nestedMap(commits, oid)
		if !ok || !sameJSON(node["parents"], stringSlice(node["parents"])) {
			return false
		}
		pending = append(pending, stringSlice(node["parents"])...)
	}
	return len(seen) == len(commits)
}

func validHistoryBlob(raw any) bool {
	blob, ok := raw.(map[string]any)
	if !ok || len(blob) != 4 || !validHistoryOID(stringValue(blob["oid"])) || !validSHA256Digest(stringValue(blob["digest"])) {
		return false
	}
	mode := stringValue(blob["mode"])
	lines, ok := historyNumberOK(blob["lines"])
	return (mode == "100644" || mode == "100755") && ok && lines >= 1 && lines == float64(int64(lines))
}

func historyFindingBinding(finding, manifest map[string]any) bool {
	if stringValue(finding["mode"]) != "history" || stringValue(finding["historyManifestDigest"]) != historyManifestDigest(manifest) {
		return false
	}
	commit := stringValue(finding["commit"])
	path, ok := historyFindingPath(finding)
	if !ok || !safeHistoryPath(path) {
		return false
	}
	commits, _ := manifest["commits"].(map[string]any)
	c, _ := commits[commit].(map[string]any)
	files, _ := c["files"].(map[string]any)
	blob, _ := files[path].(map[string]any)
	if blob == nil || stringValue(finding["blobOid"]) != stringValue(blob["oid"]) || stringValue(finding["blobDigest"]) != stringValue(blob["digest"]) {
		return false
	}
	line, ok := historyNumberOK(finding["line"])
	blines, _ := historyNumberOK(blob["lines"])
	return ok && line >= 1 && line == float64(int64(line)) && line <= blines
}

// Rust gives path precedence over file, even when path is malformed. Do not
// silently fall back to file: that would bind a different anchor.
func historyFindingPath(finding map[string]any) (string, bool) {
	value, exists := finding["path"]
	if !exists {
		value, exists = finding["file"]
	}
	path, ok := value.(string)
	return path, exists && ok
}

func historyNumber(value any) float64 {
	n, _ := historyNumberOK(value)
	return n
}

func historyNumberOK(value any) (float64, bool) {
	n, ok := numberAny(value)
	return float64(n), ok && n < 1<<53
}

// Rust binds Unix captures to directory device and inode. Other systems
// cannot substitute path spelling for a filesystem identity.
func historyDirectoryIdentity(path string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || info.Sys() == nil {
		return ""
	}
	st := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if st.Kind() != reflect.Struct {
		return ""
	}
	field := func(name string) (uint64, bool) {
		v := st.FieldByName(name)
		if v.CanUint() {
			return v.Uint(), true
		}
		if v.CanInt() && v.Int() >= 0 {
			return uint64(v.Int()), true
		}
		return 0, false
	}
	dev, dok := field("Dev")
	ino, iok := field("Ino")
	if !dok || !iok {
		return ""
	}
	digest, err := canonicalResultDigest(marshalRuntimeJSON([]any{path, dev, ino}))
	if err != nil {
		return ""
	}
	return digest
}

func historyRootBinding(root string, manifest, finding map[string]any) bool {
	if manifest["sourceRoot"] != root || manifest["objectRoot"] != root || manifest["repositoryIdentity"] != historyDirectoryIdentity(root) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	read := func(args ...string) string {
		b, err := runInventoryGit(ctx, root, args...)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(b))
	}
	if read("rev-parse", "--is-shallow-repository") != "false" || filepath.Clean(read("rev-parse", "--show-toplevel")) != root {
		return false
	}
	common := read("rev-parse", "--git-common-dir")
	if common == "" {
		return false
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(root, common)
	}
	common, err := filepath.EvalSymlinks(common)
	if err != nil || common != manifest["commonRoot"] || manifest["objectIdentity"] != historyDirectoryIdentity(common) {
		return false
	}
	for _, relative := range []string{"info/grafts", "shallow", "objects/info/alternates"} {
		if _, err := os.Lstat(filepath.Join(common, filepath.FromSlash(relative))); err == nil {
			return false
		} else if !os.IsNotExist(err) {
			return false
		}
	}
	referenceBytes, err := runInventoryGit(ctx, root, "for-each-ref", "--format=%(refname)")
	if err != nil {
		return false
	}
	for _, ref := range strings.Split(strings.TrimSuffix(string(referenceBytes), "\n"), "\n") {
		if strings.HasPrefix(ref, "refs/replace/") {
			return false
		}
	}
	commit := stringValue(finding["commit"])
	path, ok := historyFindingPath(finding)
	if !ok {
		return false
	}
	blob, ok := nestedMap(manifest, "commits", commit, "files", path)
	if !ok || !validHistoryOID(commit) || !safeHistoryPath(path) {
		return false
	}
	reachable := false
	for _, tip := range stringSlice(manifest["tips"]) {
		if read("merge-base", commit, tip) == commit {
			reachable = true
			break
		}
	}
	if !reachable {
		return false
	}
	tree, err := runInventoryGit(ctx, root, "--literal-pathspecs", "ls-tree", "-r", "-z", "--full-tree", commit, "--", path)
	if err != nil || string(tree) != fmt.Sprintf("%s blob %s\t%s\x00", blob["mode"], blob["oid"], path) {
		return false
	}
	data, err := runInventoryGit(ctx, root, "cat-file", "blob", stringValue(blob["oid"]))
	if err != nil {
		return false
	}
	defer clear(data)
	return blobContentDigest(data) == blob["digest"] && sameJSON(bytes.Count(data, []byte{'\n'})+1, blob["lines"])
}
func validHistoryOID(value string) bool {
	return (len(value) == 40 || len(value) == 64) && historyLowerHex(value)
}

func safeHistoryPath(value string) bool {
	return filepath.IsLocal(value) && !strings.ContainsAny(value, "\\:\x00") && filepath.ToSlash(filepath.Clean(value)) == value && value != "."
}

func historyLowerHex(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
