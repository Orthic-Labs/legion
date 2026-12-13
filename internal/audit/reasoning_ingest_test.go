package audit

import "testing"

func TestDecodeReasoningLensResultAndAnchors(t *testing.T) {
	raw := []byte(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"reasoning.naming","packetDigest":"sha256:p","planDigest":"sha256:q","complete":true,"findings":[{"id":"f1","anchor":{"path":"a.go","line":2,"text":"return 1"},"evidence":["a.go:2"]}],"withdrawn":[],"verdicts":[]}`)
	result, err := DecodeReasoningLensResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateReasoningAnchors(result, map[string][]byte{"a.go": []byte("package p\nreturn 1\n")}); err != nil {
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
	result, err := DecodeReasoningLensResult([]byte(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"p","packetDigest":"d","planDigest":"q","complete":true,"findings":[{"id":"f","anchor":{"path":"a.go","line":2,"text":"return 1"},"evidence":["a.go:2"]}],"withdrawn":[],"verdicts":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateReasoningAnchors(result, map[string][]byte{"a.go": []byte("package p\nreturn 2\n")}); err == nil {
		t.Fatal("wrong source accepted")
	}
}

func TestValidateReasoningAnchorsRangeMustContainAnchor(t *testing.T) {
	result, err := DecodeReasoningLensResult([]byte(`{"schemaVersion":1,"kind":"legion-lens-result","provider":"p","packetDigest":"d","planDigest":"q","complete":true,"findings":[{"id":"f","anchor":{"path":"a.go","line":2,"text":"return 1"},"evidence":["a.go:1-1"]}],"withdrawn":[],"verdicts":[]}`))
	if err == nil {
		err = ValidateReasoningAnchors(result, map[string][]byte{"a.go": []byte("package p\nreturn 1\n")})
	}
	if err == nil {
		t.Fatal("range ending before anchor accepted")
	}
}
