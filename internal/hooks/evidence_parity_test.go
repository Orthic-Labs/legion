package hooks

import "testing"

func TestMessageCitesEvidenceParityCorners(t *testing.T) {
	cases := []struct {
		name    string
		message string
		want    bool
	}{
		{name: "next line separator", message: "see\u0085src/a.rs:3", want: true},
		{name: "nbsp inside not verified", message: "not\u00a0verified", want: false},
		{name: "tab before passed", message: "all\tpassed", want: false},
		{name: "uppercase passed", message: "All PASSED", want: true},
		{name: "uppercase test result", message: "TEST RESULT: ok", want: true},
		{name: "uppercase exit code", message: "EXIT CODE 1", want: true},
		{name: "dot before colon", message: "a.:3", want: true},
		{name: "localhost port", message: "localhost:8080", want: false},
		{name: "dotted host port", message: "127.0.0.1:8080", want: true},
		{name: "windows path line", message: `C:\src\a.rs:3`, want: true},
		{name: "windows directory number", message: `C:\src\dir:3`, want: false},
		{name: "trailing dot after line", message: "see main.rs:42.", want: true},
		{name: "double quoted line", message: `"src/a.rs:9"`, want: true},
		{name: "square bracket line", message: "[main.rs:42]", want: true},
		{name: "backtick wrapped line", message: "`src/a.rs:3`", want: true},
		{name: "line range", message: "src/a.rs:3-4", want: false},
		{name: "signed line", message: "src/a.rs:+3", want: false},
		{name: "uppercase hash", message: "`ABCDEF12`", want: true},
		{name: "unclosed backtick hash", message: "`4eb3a3bd", want: true},
		{name: "hash with inner space", message: "`4eb3 a3bd`", want: false},
		{name: "empty code span", message: "empty code span `` here", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MessageCitesEvidence(tc.message); got != tc.want {
				t.Fatalf("MessageCitesEvidence(%q) = %v, want %v", tc.message, got, tc.want)
			}
		})
	}
}
