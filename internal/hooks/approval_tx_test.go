package hooks

import (
	"strings"
	"testing"
)

func TestApprovalDigestKeyUsesFullSHA256(t *testing.T) {
	what := "shell:git push origin main"
	got := approvalDigestKey(what)
	if len(got.digest) != 64 || len(got.key) != 8 || !strings.HasPrefix(got.digest, got.key) {
		t.Fatalf("got digest/key %q/%q", got.digest, got.key)
	}
}

func TestLimitApprovalText(t *testing.T) {
	value := strings.Repeat("x", 301)
	if got := limitApprovalText(value); len(got) != 300 {
		t.Fatalf("got length %d, want 300", len(got))
	}
}

func TestLimitApprovalTextCountsUnicodeCharacters(t *testing.T) {
	want := strings.Repeat("界", 300)
	if got := limitApprovalText(want + "!"); got != want {
		t.Fatal("approval description split or shortened")
	}
}
