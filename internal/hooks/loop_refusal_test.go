package hooks

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"strings"
	"testing"
)

func refusalWant(normalized string) string {
	sum := sha1.Sum([]byte(normalized))
	return "refusal-" + hex.EncodeToString(sum[:])[:10]
}

func heavyWrite(why string) string {
	return "PreToolUse:Bash hook error: [HOOK:rightkit-heavy-write:block]\nWhy: [undeterminable-destination] " + why + ".\nRequired: use an absolute path."
}

func TestRefusalNoMarkerIsNotARefusal(t *testing.T) {
	for _, text := range []string{
		"",
		"raise ValueError('error: bad input')",
		"PreToolUse hook error: x",
		"say PreToolUse:Bash hook error: mid-line is not a refusal",
		"E   ImportError: cannot import name foo",
	} {
		if sig, ok := RefusalSignature(text); ok || sig != "" {
			t.Errorf("%q: got %q, %v", text, sig, ok)
		}
	}
}

func TestRefusalDifferentReasonsStayDistinctSameReasonGroups(t *testing.T) {
	whys := []string{
		"git status: the repository directory is not known",
		"sed: an argument starts with an unevaluated expansion",
		"the redirect \"> tree.txt\": the destination is relative",
		"git diff: the repository directory is not known",
	}
	seen := map[string]string{}
	for _, w := range whys {
		sig, ok := RefusalSignature(heavyWrite(w))
		if !ok {
			t.Fatalf("%q: no refusal", w)
		}
		if prev, dup := seen[sig]; dup {
			t.Fatalf("%q and %q share %s", w, prev, sig)
		}
		seen[sig] = w
	}
	a, _ := RefusalSignature(heavyWrite(whys[1]))
	b, _ := RefusalSignature("PreToolUse:Bash hook error: [HOOK:rightkit-heavy-write:block]\nWhy: [undeterminable-destination] " + whys[1] + ".\n")
	if a != b {
		t.Errorf("same reason, different trailing lines: %s != %s", a, b)
	}
	if want := refusalWant("why: [undeterminable-destination] " + whys[1] + "."); a != want {
		t.Errorf("got %s want %s", a, want)
	}
}

func TestRefusalSignatureShape(t *testing.T) {
	sig, _ := RefusalSignature("[legion rule] stop")
	if !regexp.MustCompile(`^refusal-[0-9a-f]{10}$`).MatchString(sig) {
		t.Errorf("shape %q", sig)
	}
}

func TestRefusalWithoutWhyUsesFirstLine(t *testing.T) {
	why := "PreToolUse:Agent hook error: Sub-agent model not specified. Re-issue with model set to sonnet or haiku."
	got, ok := RefusalSignature(why)
	if !ok || got != refusalWant(strings.ToLower(why)) {
		t.Errorf("got %q %v", got, ok)
	}
	// Leading blank lines and indentation are skipped; a later line is ignored.
	got2, _ := RefusalSignature("output\n\n   " + why + "\nsecond line differs")
	if got2 != got {
		t.Errorf("leading whitespace changed it: %s != %s", got2, got)
	}
	other, _ := RefusalSignature(why + " Extra detail.")
	if other == got {
		t.Error("distinct first-line text collapsed")
	}
}

func TestRefusalNormalizesCaseWhitespaceAnsiAndCRLF(t *testing.T) {
	base, _ := RefusalSignature("[Legion Rule]\nWhy: The   path\tis  relative")
	for _, text := range []string{
		"[legion rule]\r\nWHY:  the path is relative  \r\n",
		"[legion rule]\n\x1b[31mwhy:\x1b[0m the path is relative",
		"\n\n  [LEGION RULE]\nwhy: the path is relative",
	} {
		got, ok := RefusalSignature(text)
		if !ok || got != base {
			t.Errorf("%q: %s != %s", text, got, base)
		}
	}
	if base != refusalWant("why: the path is relative") {
		t.Errorf("base %s", base)
	}
}

func TestRefusalWhyLineIsFoundAnywhereInWindow(t *testing.T) {
	got, ok := RefusalSignature("noise\nPreToolUse:Bash hook error: blocked\n[HOOK:x]\n  Why: no absolute path\nRequired: y")
	if !ok || got != refusalWant("why: no absolute path") {
		t.Errorf("got %q %v", got, ok)
	}
}

func TestRefusalWindowIsFourThousandCharacters(t *testing.T) {
	head := "PreToolUse:Bash hook error: first line\n"
	pad := strings.Repeat("é", refusalWindow-len([]rune(head))-3)
	inside, _ := RefusalSignature(head + pad + "\nWhy: in")
	// "\nWhy: in" would start inside the window only partially ("\nWh" fits), so no why line.
	if inside != refusalWant("pretooluse:bash hook error: first line") {
		t.Errorf("cut why line should fall back to first line: %s", inside)
	}
	beyond, _ := RefusalSignature(head + strings.Repeat("x\n", refusalWindow) + "Why: late")
	if beyond != refusalWant("pretooluse:bash hook error: first line") {
		t.Errorf("why beyond window must be ignored: %s", beyond)
	}
	fits, _ := RefusalSignature(head + "Why: early\n" + strings.Repeat("x", refusalWindow))
	if fits != refusalWant("why: early") {
		t.Errorf("why inside window: %s", fits)
	}
}

func TestRefusalUsesFirstMarkerOnly(t *testing.T) {
	text := "[legion rule] a\nwhy: one\nPreToolUse:Bash hook error: b\nwhy: two"
	got, _ := RefusalSignature(text)
	if got != refusalWant("why: one") {
		t.Errorf("got %s", got)
	}
}
