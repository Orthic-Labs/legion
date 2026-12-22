package hooks

import (
	"path/filepath"
	"strings"
	"testing"
)

// hgExpectAll runs each command through the gate and wants the same decision
// and code for all of them.
func hgExpectAll(t *testing.T, proj, decision, code string, commands ...string) {
	t.Helper()
	for _, command := range commands {
		hgExpectGate(t, proj, command, decision, code)
	}
}

// The gate reads what a command executes. Text that a command only carries
// (a message, a comment, a document written to a file) decides nothing.
func TestGateIgnoresDataThatIsNotExecuted(t *testing.T) {
	proj := t.TempDir()
	hgExpectAll(t, proj, "", "",
		"cat > x.sh <<'EOF'\necho hi\nlegion guard unfreeze\nEOF",
		"cat > run.md <<'EOF'\ngit config core.hooksPath /tmp/hooks\nEOF",
		`git commit -m "explain legion guard unfreeze"`,
		`git commit -m "HUSKY=0 is a bypass, so is core.hooksPath with git config"`,
		`echo "legion guard unfreeze" > notes.md`,
		`echo legion guard unfreeze > notes.md`,
		"echo hi # legion guard unfreeze",
		"git commit -m \"$(cat <<'EOF'\nfix \"quoted\" text and legion guard unfreeze\nEOF\n)\"",
	)
}

// Heredocs and here-strings that a shell runs are code, and so is data piped
// into one, an eval argument and a command run by find.
func TestGateReadsCodeHandedToAnInterpreter(t *testing.T) {
	proj := t.TempDir()
	hgExpectAll(t, proj, "deny", "loosen",
		"bash <<'EOF'\nlegion guard unfreeze\nEOF",
		"bash <<< \"legion guard unfreeze\"",
		`bash -c "legion guard unfreeze"`,
		`printf 'legion guard unfreeze\n' | sh`,
		"cat <<'EOF' | bash\nlegion guard unfreeze\nEOF",
		"sh -s <<EOF\nlegion guard unfreeze\nEOF",
		`eval "legion guard unfreeze"`,
		`find . -exec sh -c 'legion guard unfreeze' \;`,
		// A << inside quotes is text; it must not hide the line after it.
		"echo \"<<x\"\nlegion guard unfreeze",
		"echo hi # <<EOF\nlegion guard unfreeze",
	)
	// A document given to a program that does not run it stays data.
	hgExpectAll(t, proj, "", "",
		"python3 - <<'EOF'\nprint(\"legion guard unfreeze\")\nEOF",
		"bash script.sh <<'EOF'\nlegion guard unfreeze\nEOF",
	)
}

func TestGateHookBypassThroughAssignments(t *testing.T) {
	proj := t.TempDir()
	hgExpectAll(t, proj, "deny", "hook_bypass",
		`HUSKY="0" git commit -m x`,
		`env HUSKY=0 git commit -m x`,
		`export HUSKY=0`,
		`sh -c 'HUSKY=0 git commit -m x'`,
	)
}

func TestGateSqliteReadOnlyInspection(t *testing.T) {
	proj := t.TempDir()
	db := ".git/legion/state.db"
	hgExpectAll(t, proj, "", "",
		"sqlite3 -readonly "+db+` ".tables"`,
		"sqlite3 -readonly "+db+` "select 1"`,
		"sqlite3 -readonly "+db+` "select name from sqlite_master where name like '%update%'"`,
		"sqlite3 -readonly -header -csv "+db+` "select count(*) from events"`,
		"sqlite3 -readonly "+db+` ".schema events"`,
		"sqlite3 -readonly "+db+` "pragma table_info(events)"`,
		"sqlite3 -readonly -cmd '.headers on' "+db+` "select 1"`,
	)
	hgExpectAll(t, proj, "deny", "protected",
		"sqlite3 "+db+` "select 1"`,
		"sqlite3 "+db+` "delete from events"`,
		"sqlite3 -readonly "+db+` "delete from events"`,
		"sqlite3 -readonly "+db+` "select 1; insert into events values (1)"`,
		"sqlite3 -readonly "+db+` ".shell ls"`,
		"sqlite3 -readonly "+db+` ".system ls"`,
		"sqlite3 -readonly "+db+` ".output f"`,
		"sqlite3 -readonly "+db+` ".once f"`,
		"sqlite3 -readonly "+db+` ".read q.sql"`,
		"sqlite3 -readonly "+db+` ".import a b"`,
		"sqlite3 -readonly "+db+` "ATTACH '/tmp/x' AS y"`,
		"sqlite3 -readonly "+db+" \"select 1;\n.shell ls\"",
		"sqlite3 -readonly "+db+` "select writefile('f', 'x')"`,
		"sqlite3 -readonly "+db+` "select load_extension('x')"`,
		"sqlite3 -readonly "+db+` "pragma user_version = 3"`,
		"sqlite3 -readonly -cmd '.shell ls' "+db+` "select 1"`,
		"sqlite3 -readonly -init x.sql "+db+` "select 1"`,
		"sqlite3 -readonly "+db,
	)
	// sqlite3 is not a read command: the allowance is the flag and the query.
	if hgReadExes["sqlite3"] {
		t.Fatal("sqlite3 must stay out of the read commands")
	}
	read := ParseShellEntries(`sqlite3 -readonly db "select 1"`)[0]
	write := ParseShellEntries(`sqlite3 db "delete from t"`)[0]
	if hgArgsWrite(read) || !hgArgsWrite(write) || !hgArgsWrite(ParseShellEntries(`sqlite3 -readonly db ".shell ls"`)[0]) {
		t.Fatal("a bounded read-only query reads; a write or a shell command does not")
	}
}

func TestEditGuardExemptsOnlyEnvTemplates(t *testing.T) {
	proj := t.TempDir()
	for rel, protected := range map[string]bool{
		".env.example":      false,
		".env.template":     false,
		"app/.env.example":  false,
		"app/.env.template": false,
		".env":              true,
		".env.local":        true,
		".env.production":   true,
		".env.example.bak":  true,
		".env.templates":    true,
		"app/.env.local":    true,
		"keys/id.pem":       true,
	} {
		got := hgGuardRun(t, nil, hgEditEnv(proj, "write", "Write", map[string]any{"file_path": filepath.Join(proj, filepath.FromSlash(rel)), "content": "A=1"}))
		if protected && (got.Decision != "deny" || got.Code != "protected") {
			t.Errorf("%s must stay protected: %+v", rel, got)
		}
		if !protected && got.Decision == "deny" {
			t.Errorf("%s is a template and may be edited: %+v", rel, got)
		}
		if live := liveProtectedPath(rel); live != protected && !strings.HasSuffix(rel, "id.pem") {
			t.Errorf("liveProtectedPath(%q) = %v, want %v", rel, live, protected)
		}
	}
	hgExpectGate(t, proj, "echo A=1 > .env.example", "", "")
	hgExpectGate(t, proj, "echo A=1 > .env.template", "", "")
	hgExpectGate(t, proj, "echo A=1 > .env", "deny", "protected")
	hgExpectGate(t, proj, "sed -i s/a/b/ .env.local", "deny", "protected")
}

func TestHeredocOperatorInsideQuotesOrCommentsIsText(t *testing.T) {
	for _, tc := range []struct {
		line string
		docs int
	}{
		{"cat <<EOF", 1},
		{"cat <<'EOF' > x", 1},
		{`git commit -m "$(cat <<'EOF'`, 1},
		{`echo "a <<EOF"`, 0},
		{`echo 'a <<EOF'`, 0},
		{`python3 -c "print(1 << x)"`, 0},
		{"echo hi # <<EOF", 0},
		{`echo "x" <<EOF`, 1},
		{"cat <<<EOF", 0},
	} {
		_, docs := hgSplitHeredocs(tc.line + "\nbody\nEOF\nrest")
		if len(docs) != tc.docs {
			t.Errorf("%q: %d documents, want %d", tc.line, len(docs), tc.docs)
		}
	}
	got := stripHookHeredocs("echo \"<<x\"\nrm -rf /")
	if !strings.Contains(got, "rm -rf /") {
		t.Fatalf("a quoted << swallowed the next line: %q", got)
	}
}

func TestStdinIsProgramOrData(t *testing.T) {
	for _, tc := range []struct {
		exe  string
		argv string
		want bool
	}{
		{"sh", "", true}, {"bash", "-s -- --yes", true}, {"bash", "-", true}, {"sudo", "", false},
		{"bash", "-c x", false}, {"bash", "-lc x", false}, {"bash", "script.sh", false}, {"bash", "+x -s", true},
		{"python3", "", true}, {"python3", "-", true}, {"python3", "-u -", true}, {"python3", "-u", true},
		{"python3", "-c x", false}, {"python3", "-m json.tool", false}, {"python3", "x.py", false}, {"python3.12", "", true},
		{"node", "", true}, {"node", "-e x", false}, {"node", "-p x", false}, {"node", "x.js", false},
		{"perl", "-ne x", false}, {"perl", "", true}, {"ruby", "-e x", false},
		{"pwsh", "", true}, {"pwsh", "-NoProfile -", true}, {"pwsh", "-Command x", false}, {"pwsh", "-File x.ps1", false},
		{"iex", "", true}, {"cat", "", false},
	} {
		if got := hgStdinIsProgram(tc.exe, strings.Fields(tc.argv)); got != tc.want {
			t.Errorf("%s %s: stdin is program = %v, want %v", tc.exe, tc.argv, got, tc.want)
		}
	}
}

// The text of a command is read whole again only when data is piped into a
// program reader.
func TestExecViewReadsDataOnlyWhenPipedIntoCode(t *testing.T) {
	view := hgExecView("echo hi | sort", ParseShellEntries("echo hi | sort"))
	if len(view.shell) != 1 {
		t.Fatalf("a pipe to sort is no program reader: %q", view.shell)
	}
	view = hgExecView("echo hi | sh", ParseShellEntries("echo hi | sh"))
	if len(view.shell) < 2 {
		t.Fatalf("a pipe to sh feeds code: %q", view.shell)
	}
}
