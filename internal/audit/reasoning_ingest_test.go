package audit

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func anchoredResult(t *testing.T, line int, text string) ReasoningLensResult {
	t.Helper()
	quote, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"reasoning.naming","packetDigest":"sha256:p","planDigest":"sha256:q","complete":true,"findings":[{"id":"f","anchor":{"path":"a.go","line":%d,"text":%s},"evidence":["a.go:%d"]}],"withdrawn":[],"verdicts":[]}`, line, quote, line)
	result, err := DecodeReasoningLensResult([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

const anchorSource = "package p\n\treturn compute(1)  \nx  :=   compute(a, b)\nvalue := compute(input)\n}\n"

func TestDecodeReasoningLensResultAndAnchors(t *testing.T) {
	raw := []byte(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"reasoning.naming","packetDigest":"sha256:p","planDigest":"sha256:q","complete":true,"findings":[{"id":"f1","anchor":{"path":"a.go","line":2,"text":"return compute(1)"},"evidence":["a.go:2"]}],"withdrawn":[],"verdicts":[]}`)
	result, err := DecodeReasoningLensResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateReasoningAnchors(result, map[string][]byte{"a.go": []byte(anchorSource)}); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeReasoningLensResultRejectsUnanchoredOrIncomplete(t *testing.T) {
	base := `{"schemaVersion":1,"kind":"legion-lens-result","provider":"reasoning.naming","packetDigest":"sha256:p","planDigest":"sha256:q","complete":true,"findings":[],"withdrawn":[],"verdicts":[]}`
	if _, err := DecodeReasoningLensResult([]byte(base + " {")); err == nil {
		t.Fatal("trailing JSON accepted")
	}
	bad := []byte(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"reasoning.naming","packetDigest":"sha256:p","planDigest":"sha256:q","complete":false,"findings":[],"withdrawn":[],"verdicts":[]}`)
	if _, err := DecodeReasoningLensResult(bad); err == nil {
		t.Fatal("incomplete result accepted")
	}
}

func TestValidateReasoningAnchorsRejectsWrongLineAndSource(t *testing.T) {
	result := anchoredResult(t, 2, "return compute(1)")
	if err := ValidateReasoningAnchors(result, map[string][]byte{"a.go": []byte("package p\nreturn compute(2)\n")}); err == nil {
		t.Fatal("wrong source accepted")
	}
}

func TestValidateReasoningAnchorsRangeMustContainAnchor(t *testing.T) {
	result, err := DecodeReasoningLensResult([]byte(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"p","packetDigest":"d","planDigest":"q","complete":true,"findings":[{"id":"f","anchor":{"path":"a.go","line":2,"text":"return compute(1)"},"evidence":["a.go:1-1"]}],"withdrawn":[],"verdicts":[]}`))
	if err == nil {
		err = ValidateReasoningAnchors(result, map[string][]byte{"a.go": []byte("package p\nreturn compute(1)\n")})
	}
	if err == nil {
		t.Fatal("range ending before anchor accepted")
	}
}

func TestValidateReasoningAnchorsRejectsShortQuote(t *testing.T) {
	source := map[string][]byte{"a.go": []byte("package p\nif err != nil {\n\treturn err\n}\n")}
	for _, quote := range []string{"if", "if err", "}", "return err"} {
		if err := ValidateReasoningAnchors(anchoredResult(t, 2, quote), source); err == nil {
			t.Fatalf("short quote %q accepted", quote)
		}
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 2, "if err != nil {"), source); err != nil {
		t.Fatalf("whole line of enough length rejected: %v", err)
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 2, "if err != nil {\nreturn err"), source); err != nil {
		t.Fatalf("two whole lines rejected: %v", err)
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 3, "}\n}"), map[string][]byte{"a.go": []byte("package p\nfunc f() {\n}\n}\n")}); err == nil {
		t.Fatal("two short lines accepted as a long quote")
	}
}

func TestValidateReasoningAnchorsRejectsQuoteFromAnotherLine(t *testing.T) {
	sources := map[string][]byte{"a.go": []byte(anchorSource)}
	if err := ValidateReasoningAnchors(anchoredResult(t, 2, "value := compute(input)"), sources); err == nil {
		t.Fatal("quote of line 4 accepted at line 2")
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 4, "value := compute(input)"), sources); err != nil {
		t.Fatalf("quote at its own line rejected: %v", err)
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 4, "compute(input)"), sources); err == nil {
		t.Fatal("part of a line accepted")
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 4, "value := compute(input)\nsecond line that is absent"), sources); err == nil {
		t.Fatal("quote running past the file accepted")
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 99, "value := compute(input)"), sources); err == nil {
		t.Fatal("line past the end accepted")
	}
}

func TestValidateReasoningAnchorsRejectsChangedInnerSpaces(t *testing.T) {
	sources := map[string][]byte{"a.go": []byte(anchorSource)}
	if err := ValidateReasoningAnchors(anchoredResult(t, 3, "x := compute(a, b)"), sources); err == nil {
		t.Fatal("quote with collapsed inner spaces accepted")
	}
	if err := ValidateReasoningAnchors(anchoredResult(t, 3, "x  :=   compute(a, b)"), sources); err != nil {
		t.Fatalf("exact inner spaces rejected: %v", err)
	}
}

func TestValidateReasoningAnchorsIgnoresOnlyLeadingAndTrailingSpace(t *testing.T) {
	sources := map[string][]byte{"a.go": []byte(strings.ReplaceAll(anchorSource, "\n", "\r\n"))}
	if err := ValidateReasoningAnchors(anchoredResult(t, 2, "\t\t  return compute(1)\t "), sources); err != nil {
		t.Fatalf("indentation and trailing space changed the verdict: %v", err)
	}
}

func TestValidateReasoningFindingChecksEvidenceAndPath(t *testing.T) {
	finding := anchoredResult(t, 2, "return compute(1)").Findings[0]
	sources := map[string][]byte{"a.go": []byte(anchorSource)}
	if err := ValidateReasoningFinding(finding, sources); err != nil {
		t.Fatal(err)
	}
	finding.Evidence = []string{"a.go:9"}
	if err := ValidateReasoningFinding(finding, sources); err == nil {
		t.Fatal("evidence away from the anchor accepted")
	}
	finding.Evidence = []string{"a.go:2"}
	finding.Anchor.Path = "b.go"
	if err := ValidateReasoningFinding(finding, sources); err == nil {
		t.Fatal("path outside the frozen sources accepted")
	}
}
