package pattern

import "testing"

func TestRegexMatchesLiteral(t *testing.T) {
	r := Regex(`^[a-z]+$`)
	if !r.MatchString("legion") || r.MatchString("Legion1") {
		t.Fatal("literal regex behavior changed")
	}
}
