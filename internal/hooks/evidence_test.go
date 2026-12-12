package hooks

import (
	"strings"
	"testing"
)

func TestMessageCitesEvidence(t *testing.T) {
	cases := []struct {
		name    string
		message string
		want    bool
	}{
		{name: "empty", message: "", want: false},
		{name: "whitespace only", message: " \t\n", want: false},
		{name: "plain statement", message: "All done.", want: false},
		{name: "fenced output", message: "Result:\n```\nok\n```", want: true},
		{name: "markdown link", message: "See [the file](docs/a.md)", want: true},
		{name: "not verified", message: "Not verified: no build run.", want: true},
		{name: "not verified double space", message: "not  verified", want: false},
		{name: "not-verified hyphen", message: "not-verified", want: false},
		{name: "https url", message: "ran https://example.com/x", want: true},
		{name: "bare http colon", message: "http: nothing", want: false},
		{name: "test result line", message: "test result: ok", want: true},
		{name: "passed with leading space", message: "all 3 tests passed", want: true},
		{name: "tests pass with leading space", message: "all 3 tests pass", want: true},
		{name: "passed at start without space", message: "Passed.", want: false},
		{name: "tests pass at start without space", message: "tests pass", want: false},
		{name: "exit code", message: "exit code 0", want: true},
		{name: "exit code no space", message: "exitcode 0", want: false},
		{name: "commit in backticks", message: "fixed in `4eb3a3bd`", want: true},
		{name: "commit dot inside backticks", message: "see `4eb3a3bd.`", want: false},
		{name: "commit dot outside backticks", message: "see `4eb3a3bd`.", want: true},
		{name: "short hash", message: "`abcdef`", want: false},
		{name: "hash without digit", message: "`deadbeef`", want: false},
		{name: "hash at 40 bytes", message: "`" + strings.Repeat("a1", 20) + "`", want: true},
		{name: "hash at 41 bytes", message: "`" + strings.Repeat("a1", 20) + "a`", want: false},
		{name: "hash with x", message: "`0x1234567`", want: false},
		{name: "fullwidth digit hash", message: "`１２３４５６７`", want: false},
		{name: "backtick parity miss", message: "1234567`xx`", want: false},
		{name: "backtick parity hit", message: "`xx` `1234567`", want: true},
		{name: "single backtick", message: "a ` b", want: false},
		{name: "file line", message: "see engine/main.rs:42", want: true},
		{name: "file line in parens", message: "(src/lib.rs:7),", want: true},
		{name: "dotted name line", message: "main.rs:42", want: true},
		{name: "no path separator", message: "foo:42", want: false},
		{name: "clock time", message: "at 10:30", want: false},
		{name: "trailing colon", message: "see main.rs:", want: false},
		{name: "non-digit line", message: "main.rs:4a", want: false},
		{name: "multiple colons", message: "a.rs:12:34", want: true},
		{name: "arabic digits line", message: "main.rs:٤٢", want: false},
		{name: "fullwidth colon", message: "main.rs：42", want: false},
		{name: "nbsp separated", message: "see main.rs:9", want: true},
		{name: "ideographic space separated", message: "　src/a.rs:3", want: true},
		{name: "zero width digit", message: "src/a.rs:​3", want: false},
		{name: "uppercase not verified", message: "NOT VERIFIED", want: true},
		{name: "dotted capital I not verified", message: "NOT VERİFIED", want: false},
		{name: "uppercase https", message: "HTTPS://EXAMPLE.COM", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MessageCitesEvidence(tc.message); got != tc.want {
				t.Fatalf("MessageCitesEvidence(%q) = %v, want %v", tc.message, got, tc.want)
			}
		})
	}
}
