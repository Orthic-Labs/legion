package devcli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRetirementGlobEscapesRegexMetacharacters(t *testing.T) {
	for _, pattern := range []string{"docs/[old].md", "docs/(old).md", "docs/old+.md"} {
		if !retirementGlob(pattern, pattern) {
			t.Errorf("retirementGlob(%q, %q) = false, want true", pattern, pattern)
		}
	}
}

func TestRetirementGlobKeepsSingleStarSegmentBounded(t *testing.T) {
	if retirementGlob("skills/*/old.md", "skills/a/b/old.md") {
		t.Fatal("single-star glob crossed a path segment")
	}
}

// The gate forbids compiling in a Class A check, so the ledger check runs here.
func TestRepositoryRetirementsHaveLedgerRows(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := CheckRetirements("../..", &out, &errOut); code != 0 {
		t.Fatalf("check-retirements exit %d:\n%s%s", code, out.String(), errOut.String())
	}
	t.Log(strings.TrimSpace(out.String()))
}
