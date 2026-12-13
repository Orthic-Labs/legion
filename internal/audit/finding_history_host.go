package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// VerifyHostFindingHistory is read-only. A stale host ledger needs a trusted
// refresh by the producer; verification must never advance it from run data.
func VerifyHostFindingHistory(planRaw []byte, report map[string]any) FindingHistoryResult {
	gap := func(reason string) FindingHistoryResult { return FindingHistoryResult{Gaps: []string{reason}} }
	state, ok := hostStateRoot()
	if !ok {
		return gap("finding-history-ledger-unavailable")
	}
	plan, err := parseSnapshotPlan(planRaw)
	if err != nil {
		return gap("finding-history-source-unbound")
	}
	repo := plan.RepositoryID
	if plan.SnapshotKey != "" || plan.SnapshotManifest != "" {
		// Unsigned outer reviewContext is insufficient for source selection.
		envelope, err := decodeVerifyDocument(planRaw)
		if err != nil {
			return gap("finding-history-source-unbound")
		}
		delete(envelope, "reviewContext")
		signed := marshalRuntimeJSON(envelope)
		inner, err := parseSnapshotPlan(signed)
		if err != nil || inner.SnapshotKey == "" || inner.SnapshotKey != plan.SnapshotKey || inner.SnapshotManifest != plan.SnapshotManifest {
			return gap("finding-history-source-unbound")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		source, err := snapshotHistorySource(ctx, repo, signed)
		if err != nil {
			return gap("finding-history-source-unbound")
		}
		repo = source
	}
	if !filepath.IsAbs(repo) || hasParentTraversal(repo) {
		return gap("finding-history-source-unbound")
	}
	if plan.SnapshotKey == "" && plan.SnapshotManifest == "" {
		if _, err := os.Lstat(filepath.Join(repo, ".legion-audit-snapshot")); !os.IsNotExist(err) {
			return gap("finding-history-source-unbound")
		}
	}
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return gap("finding-history-source-unavailable")
	}
	state, err = filepath.EvalSymlinks(state)
	if err != nil {
		return gap("finding-history-ledger-unavailable")
	}
	if rel, e := filepath.Rel(root, state); e == nil && (rel == "." || filepath.IsLocal(rel)) {
		return gap("finding-history-ledger-inside-repository")
	}
	canonical := root
	if runtime.GOOS == "windows" {
		canonical = windowsHistoryRoot(root)
	}
	id := strings.TrimPrefix(bytesDigest([]byte(canonical)), "sha256:")
	ledger, err := historyBoundedRead(state, []string{"audit-finding-history", id + ".json"}, 1<<20, true)
	if err != nil {
		return gap("finding-history-ledger-unavailable")
	}
	doc, err := decodeVerifyDocument(ledger)
	if err != nil || doc["repoDigest"] != id || doc["schemaVersion"] != json.Number("1") {
		return gap("finding-history-ledger-unbound")
	}
	generation, ok := numberAny(doc["generation"])
	if !ok || generation == 0 {
		return gap("finding-history-ledger-generation-invalid")
	}
	store, err := historyBoundedRead(root, []string{".audit", "audit", "findings.jsonl"}, 64<<20, false)
	if err != nil {
		return gap("finding-history-store-missing-or-rolled-back")
	}
	if doc["storeDigest"] != bytesDigest(store) {
		return gap("finding-history-store-digest-mismatch")
	}
	result, err := CheckFindingHistoryEvidence(FindingHistoryEvidence{Report: marshalRuntimeJSON(report), Ledger: ledger, Store: store})
	if err != nil {
		return gap("finding-history-evidence-invalid")
	}
	if !result.Consistent {
		return result
	}
	current, err := historyBoundedRead(state, []string{"audit-finding-history", id + ".json"}, 1<<20, true)
	if err != nil || !bytes.Equal(current, ledger) {
		return gap("finding-history-ledger-changed")
	}
	result.CustodyProven = true
	result.Gaps = []string{}
	if len(result.OpenFindingIDs) > 0 {
		result.Gaps = []string{"finding-history-open-findings"}
	}
	return result
}

func historyBoundedRead(base string, parts []string, limit int64, private bool) ([]byte, error) {
	fail := errors.New("invalid history evidence path")
	if len(parts) < 2 {
		return nil, fail
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var parent os.FileInfo
	for _, part := range parts[:len(parts)-1] {
		st, err := root.Lstat(part)
		if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, fail
		}
		next, err := root.OpenRoot(part)
		if err != nil {
			return nil, err
		}
		defer next.Close()
		opened, err := next.Stat(".")
		if err != nil || !os.SameFile(st, opened) {
			return nil, fail
		}
		parent, root = opened, next
	}
	name := parts[len(parts)-1]
	st, err := root.Lstat(name)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit || private && !historyPrivateFile(parent, st) {
		return nil, fail
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(st, actual) || private && !historyPrivateFile(parent, actual) {
		return nil, fail
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != st.Size() || int64(len(b)) > limit {
		return nil, fail
	}
	after, err := root.Lstat(name)
	if err != nil || !os.SameFile(after, actual) || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
		return nil, fail
	}
	return b, nil
}

func windowsHistoryRoot(root string) string {
	if strings.HasPrefix(root, `\\?\`) {
		return root
	}
	if strings.HasPrefix(root, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(root, `\\`)
	}
	return `\\?\` + root
}
