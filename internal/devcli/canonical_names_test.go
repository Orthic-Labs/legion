package devcli

import "testing"

func TestCanonicalOccurrencesUsesTokenBoundaries(t *testing.T) {
	if got := canonicalOccurrences("seer seerish SEER", "seer"); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestCanonicalSkipped(t *testing.T) {
	if !canonicalSkipped("node_modules/x.js") || canonicalSkipped("src/x.js") {
		t.Fatal("skip classification mismatch")
	}
}
