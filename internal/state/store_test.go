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
