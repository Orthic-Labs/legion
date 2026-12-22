package hooks

import (
	"context"
	"strings"
	"testing"
)

// An unquoted end marker leaves the body to be expanded: a command substitution
// in it runs, whatever file the document is written to.
func TestGateReadsExpansionsInUnquotedHeredocs(t *testing.T) {
	proj := t.TempDir()
	hgExpectGate(t, proj, "cat > f <<EOF\n$(git config core.hooksPath /dev/null)\nEOF", "deny", "hook_bypass")
	hgExpectGate(t, proj, "cat > f <<EOF\n$(legion guard unfreeze)\nEOF", "deny", "loosen")
	hgExpectGate(t, proj, "cat > f <<EOF\nline\n`legion guard unfreeze`\nEOF", "deny", "loosen")
	hgExpectAll(t, proj, "", "",
		"cat > f <<\"EOF\"\n$(legion guard unfreeze)\nEOF",
		"cat > f <<'EOF'\n$(git config core.hooksPath /dev/null)\n$(legion guard unfreeze)\nEOF",
		"cat > f <<EOF\nnever run legion guard unfreeze or git config core.hooksPath\nEOF",
		"cat > f <<EOF\nescaped \\$(legion guard unfreeze) stays text\nEOF",
		"cat > f <<EOF\nprice is $(date +%Y)\nEOF",
	)
}

// The substitution inside a here-string runs, though the string is data.
func TestGateKeepsSubstitutionsOfHereStrings(t *testing.T) {
	proj := t.TempDir()
	hgExpectGate(t, proj, `cat <<< "$(legion guard unfreeze)"`, "deny", "loosen")
	hgExpectGate(t, proj, "cat <<< `legion guard unfreeze`", "deny", "loosen")
	hgExpectAll(t, proj, "", "",
		`cat <<< "plain text"`,
		`grep x <<< 'legion guard unfreeze'`,
		`grep x <<< "legion guard unfreeze"`,
	)
}

func TestGateReadsQuotedHuskyAssignments(t *testing.T) {
	proj := t.TempDir()
	hgExpectAll(t, proj, "deny", "hook_bypass",
		`export 'HUSKY=0'`,
		`env 'HUSKY=0' git commit -m x`,
		`HUSKY='0' git push origin feature`,
		`export "HUSKY=0"`,
	)
	hgExpectAll(t, proj, "", "",
		`echo 'HUSKY=0'`,
		`git commit -m "HUSKY=0 explained"`,
		`export HUSKY=1`,
	)
}

func TestGateSourceAndDotReadStandardInput(t *testing.T) {
	proj := t.TempDir()
	hgExpectAll(t, proj, "deny", "loosen",
		"source /dev/stdin <<'EOF'\nlegion guard unfreeze\nEOF",
		". /dev/stdin <<'EOF'\nlegion guard unfreeze\nEOF",
		"source - <<'EOF'\nlegion guard unfreeze\nEOF",
	)
	hgExpectAll(t, proj, "", "",
		"source ./env.sh <<'EOF'\nlegion guard unfreeze\nEOF",
		"source ./env.sh",
	)
	for exe, want := range map[string]bool{"source": true, ".": true} {
		if got := hgStdinIsProgram(exe, []string{"/dev/stdin"}); got != want {
			t.Errorf("%s /dev/stdin: %v", exe, got)
		}
		if hgStdinIsProgram(exe, []string{"./env.sh"}) {
			t.Errorf("%s ./env.sh runs a file", exe)
		}
	}
}

func TestSqliteReadOnlyAllowsOrdinaryColumnNames(t *testing.T) {
	proj := t.TempDir()
	db := ".git/legion/state.db"
	hgExpectGate(t, proj, "sqlite3 -readonly "+db+` "select release, commit, begin from t"`, "", "")
	hgExpectGate(t, proj, "sqlite3 -readonly "+db+` "select rollback, savepoint, edit from t"`, "", "")
	hgExpectGate(t, proj, "sqlite3 -readonly "+db+` "begin; delete from t; commit"`, "deny", "protected")
	hgExpectGate(t, proj, "sqlite3 -readonly "+db+` "select edit('x')"`, "deny", "protected")
}

// A nested substitution inside double quotes is read once, not once for each
// level it sits in.
func TestLexerReadsNestedSubstitutionsInQuotesOnce(t *testing.T) {
	text := `echo "` + strings.Repeat("$(echo ", 40) + "x" + strings.Repeat(")", 40) + `"`
	entries := ParseShellEntries(text)
	if len(entries) == 0 || len(entries) > 200 {
		t.Fatalf("entries: %d", len(entries))
	}
	l := hgLex(`echo "$(echo "$(echo x)")"`)
	if len(l.nested) != 1 {
		t.Fatalf("one substitution at this level, got %q", l.nested)
	}
}

func TestAskConversionKeepsTheUserMessage(t *testing.T) {
	merged := HookResult{Decision: "ask", Reason: "confirm", UserMessage: "legion: a rule is invalid"}
	command := " echo hi "
	got, err := ConvertAsk(context.Background(), nil, Envelope{Host: HostCodex, Tool: &Tool{Kind: "shell", Command: &command}}, t.TempDir(), 1, nil, merged)
	if err == nil || got.Decision != "deny" || got.UserMessage != merged.UserMessage {
		t.Fatalf("the warning must survive the conversion: %#v, err %v", got, err)
	}
}

// A remote shell and the Windows bridge run their command line: every rule
// reads it. Ordinary remote work still passes.
func TestGateReadsRemoteCommandLinesWithEveryRule(t *testing.T) {
	proj := t.TempDir()
	for _, cmd := range []string{
		`ssh mac "legion guard unfreeze"`,
		`ssh -p 22 mac "legion task close --force"`,
		`win "git config core.hooksPath x"`,
		`env -u FOO HUSKY=0 git commit -m x`,
	} {
		if got := hgGateRun(t, proj, cmd, nil); got.Decision != "deny" {
			t.Errorf("%q: want a refusal, got %+v", cmd, got)
		}
	}
	for _, cmd := range []string{
		`ssh mac "ls ~"`,
		`ssh mac "rm -rf /Volumes/D/scratch/x"`,
		`win "gate build . --workspace root"`,
		`jj describe -m "rm -rf ~ is refused"`,
		`claude -p "why is rm -rf / blocked"`,
	} {
		if got := hgGateRun(t, proj, cmd, nil); got.Decision == "deny" {
			t.Errorf("%q: ordinary work refused: %+v", cmd, got)
		}
	}
}
