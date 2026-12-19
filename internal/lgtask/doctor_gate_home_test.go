package lgtask

import "testing"

func TestHomeFromKeepsSpacesInThePath(t *testing.T) {
	out := "ok    tool go\nok    home /Users/a b/Library/Gate home is writable\n"
	if got := homeFrom(out); got != "/Users/a b/Library/Gate home" {
		t.Fatalf("home: %q", got)
	}
	if got := homeFrom("welcome home\nok    home /h is writable\n"); got != "/h" {
		t.Fatalf("a profile line is not the gate's: %q", got)
	}
}
