package hooks

import (
	"encoding/base64"
	"testing"
	"unicode/utf16"
)

func hgSameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func hgEncodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	raw := make([]byte, 0, 2*len(units))
	for _, u := range units {
		raw = append(raw, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func TestHookRegexesAllCompile(t *testing.T) {
	if len(hgRegexFailures) != 0 {
		t.Fatalf("patterns outside RE2: %v", hgRegexFailures)
	}
}

func TestParseShellEntriesSimpleCommands(t *testing.T) {
	cases := []struct {
		in    string
		text  string
		exe   string
		argv  []string
		redir []string
	}{
		{"ls -la", "ls -la", "ls", []string{"-la"}, nil},
		{"FOO=1 cargo test --release", "cargo test --release", "cargo", []string{"test", "--release"}, nil},
		{`echo "cargo build"`, `echo ""`, "echo", []string{"cargo build"}, nil},
		{"sudo rustright cargo test", "rustright cargo test", "rustright", []string{"cargo", "test"}, nil},
		{"/usr/bin/git.exe status", "git status", "git", []string{"status"}, nil},
		{"echo hi >out.txt", "echo hi >out.txt", "echo", []string{"hi"}, []string{"out.txt"}},
		{"cmd > out.txt", "cmd", "cmd", nil, []string{"out.txt"}},
		{"echo hi # comment", "echo hi", "echo", []string{"hi"}, nil},
	}
	for _, tc := range cases {
		got := ParseShellEntries(tc.in)
		if len(got) == 0 {
			t.Fatalf("%q: no entries", tc.in)
		}
		e := got[0]
		if e.Exe != tc.exe || !hgSameStrings(e.Argv, tc.argv) || !hgSameStrings(e.Redirs, tc.redir) {
			t.Errorf("%q: got exe=%q argv=%q redirs=%q, want exe=%q argv=%q redirs=%q", tc.in, e.Exe, e.Argv, e.Redirs, tc.exe, tc.argv, tc.redir)
		}
		if tc.text != "" && e.Text != tc.text && tc.redir == nil {
			t.Errorf("%q: text %q, want %q", tc.in, e.Text, tc.text)
		}
	}
}

func TestParseShellEntriesSplitsAndNests(t *testing.T) {
	exes := func(text string) []string {
		var out []string
		for _, e := range ParseShellEntries(text) {
			out = append(out, e.Exe)
		}
		return out
	}
	if got := exes("a && b | c; d"); !hgSameStrings(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("separators: %q", got)
	}
	if got := exes("echo $(cargo build)"); !hgSameStrings(got, []string{"echo", "cargo"}) {
		t.Fatalf("command substitution: %q", got)
	}
	if got := exes("echo `cargo build`"); !hgSameStrings(got, []string{"echo", "cargo"}) {
		t.Fatalf("backticks: %q", got)
	}
	if got := exes(`bash -c "cargo build"`); !hgSameStrings(got, []string{"bash", "cargo"}) {
		t.Fatalf("sh -c payload: %q", got)
	}
	if got := exes("cat <<EOF\ncargo build\nEOF"); !hgSameStrings(got, []string{"cat"}) {
		t.Fatalf("heredoc body must be data: %q", got)
	}
	if got := exes("grep x <<< 'cargo build'"); !hgSameStrings(got, []string{"grep"}) {
		t.Fatalf("here-string operand must be data: %q", got)
	}
}

func TestParseShellEntriesDepthLimit(t *testing.T) {
	text := `sh -c "sh -c \"sh -c \\\"sh -c \\\\\\\"cargo build\\\\\\\"\\\"\""`
	for _, e := range ParseShellEntries(text) {
		if e.Exe == "cargo" {
			t.Fatalf("the fourth nesting level must not be parsed: %+v", e)
		}
	}
}

func TestParseShellEntriesEncodedPowerShell(t *testing.T) {
	blob := hgEncodePowerShell("rm -rf build")
	var found bool
	for _, e := range ParseShellEntries("powershell -EncodedCommand " + blob) {
		if e.Exe == "rm" {
			found = true
		}
	}
	if !found {
		t.Fatal("decoded PowerShell payload was not parsed")
	}
	if hgUndecodableEncoded("powershell -EncodedCommand " + blob) {
		t.Fatal("a valid payload reported as undecodable")
	}
	if !hgUndecodableEncoded("powershell -enc AAA") {
		t.Fatal("an invalid payload must be undecodable")
	}
}
