package devcli

import "testing"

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
