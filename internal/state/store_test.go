package state

import (
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenExistingRejectsMissingDependencies(t *testing.T) {
	if _, err := OpenExisting(context.Background(), nil, "missing", "repo", nil); err == nil {
		t.Fatal("OpenExisting accepted nil connector")
	}
}

func TestExistingDSNRestrictsSQLiteToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state #50%.db")
	dsn, err := existingDSN(path)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme != "file" || u.RawQuery != "mode=rw" || u.Fragment != "" || !strings.HasSuffix(u.Path, "/state #50%.db") {
		t.Fatalf("URI %q error %v", dsn, err)
	}
}

func TestConnectionPragmasPreserveReadOnlyAcrossReconnects(t *testing.T) {
	const base = "PRAGMA busy_timeout=5000|PRAGMA synchronous=NORMAL|PRAGMA foreign_keys=ON"
	for _, tc := range []struct {
		readOnly, wal bool
		want          string
	}{
		{false, false, base},
		{false, true, base + "|PRAGMA journal_mode=WAL"},
		{true, false, base + "|PRAGMA query_only=ON"},
		{true, true, base + "|PRAGMA query_only=ON"},
	} {
		if got := strings.Join(connectionPragmas(tc.readOnly, tc.wal), "|"); got != tc.want {
			t.Fatalf("readOnly=%v wal=%v got %q, want %q", tc.readOnly, tc.wal, got, tc.want)
		}
	}
}
