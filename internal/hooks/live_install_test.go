package hooks

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

func installDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err = state.PrepareRepoSchema(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	seedInstallTurn(t, db, "s1", 1)
	return db
}

func seedInstallTurn(t *testing.T, db *sql.DB, session string, turn int) {
	t.Helper()
	if _, err := db.Exec("INSERT INTO turns (session, turn, fp, ts) VALUES (?, ?, 'fp', ?)", session, turn, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
}

func installPost(t *testing.T, db *sql.DB, root, session, command string, code int) {
	t.Helper()
	out := ""
	env := Envelope{Host: HostClaude, Event: "post_tool", Session: session, ProjectRoot: root,
		Tool: &Tool{Name: "Bash", Kind: "shell", Command: &command, Output: &out, ExitCode: &code}}
	if _, err := liveProgressPost(context.Background(), db, env); err != nil {
		t.Fatal(err)
	}
}

func installStop(t *testing.T, db *sql.DB, root, session, message string) StopResult {
	t.Helper()
	env := Envelope{Host: HostClaude, Event: "stop", Session: session, ProjectRoot: root, FinalMessage: &message}
	got, err := liveProgressStop(context.Background(), db, env)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func installKinds(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT kind FROM events ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var kinds []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, k)
	}
	return kinds
}

func TestInstallWithNoReadBackIsNoted(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	installPost(t, db, root, "s1", "cp -R build/App.app /Applications/", 0)
	if got := installKinds(t, db); len(got) != 1 || got[0] != "install_attempt" {
		t.Fatalf("kinds = %v", got)
	}
	got := installStop(t, db, root, "s1", "Working.")
	if got.Reopen || got.Reason != installAttemptReason || got.Kind != "progress" {
		t.Fatalf("stop = %#v", got)
	}
}

func TestReadBackOfTheSameTargetClearsIt(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	installPost(t, db, root, "s1", "cp -R build/App.app /Applications/", 0)
	installPost(t, db, root, "s1", "/Applications/App.app/Contents/MacOS/app --version", 0)
	if got := installKinds(t, db); len(got) != 2 || got[1] != "install_readback" {
		t.Fatalf("kinds = %v", got)
	}
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != "" {
		t.Fatalf("stop = %#v", got)
	}
}

func TestReadBackOfAnotherTargetDoesNotClearIt(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	installPost(t, db, root, "s1", "cp -R build/App.app /Applications/", 0)
	installPost(t, db, root, "s1", "/usr/local/bin/other --version", 0)
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != installAttemptReason {
		t.Fatalf("a read-back of another target cleared the install: %#v", got)
	}
}

func TestReadBackBeforeTheInstallDoesNotCount(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Cargo.toml"), []byte("[package]\nname = \"legion\"\nversion = \"1.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	installPost(t, db, root, "s1", "legion --version", 0)
	installPost(t, db, root, "s1", "cargo install --path .", 0)
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != installAttemptReason {
		t.Fatalf("stop = %#v", got)
	}
	installPost(t, db, root, "s1", "legion --version", 0)
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != "" {
		t.Fatalf("read-back of the cargo target did not clear it: %#v", got)
	}
}

func TestSearchesAndNamesCreateNoEvent(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	for _, command := range []string{
		`grep "cargo install" README.md`,
		`rg installer docs`,
		`cat ~/.claude/plugins/installed_plugins.json`,
		`grep version installed_plugins.json`,
		`echo version /Applications/`,
		`printf 'cargo install x\n'`,
		`ls /Applications/ ~/.local/bin`,
		`sed -n 1,5p installer.md`,
	} {
		installPost(t, db, root, "s1", command, 0)
	}
	if got := installKinds(t, db); len(got) != 0 {
		t.Fatalf("events recorded for searches: %v", got)
	}
}

func TestFailedAndUnrelatedCommandsRecordNothing(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	installPost(t, db, root, "s1", "cp -R build/App.app /Applications/", 1)
	installPost(t, db, root, "s1", "cargo build --release", 0)
	installPost(t, db, root, "s1", "cp a b", 0)
	installPost(t, db, root, "s1", "pnpm install", 0)
	if got := installKinds(t, db); len(got) != 0 {
		t.Fatalf("events recorded: %v", got)
	}
}

func TestAnInstallInAnEarlierTurnIsNotReported(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	installPost(t, db, root, "s1", "cargo install --path .", 0)
	seedInstallTurn(t, db, "s1", 2)
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != "" {
		t.Fatalf("a prior turn's install was noted in this turn: %#v", got)
	}
}

func TestAnotherSessionOrRepoIsNotReported(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	seedInstallTurn(t, db, "other", 1)
	installPost(t, db, root, "other", "cargo install --path .", 0)
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != "" {
		t.Fatalf("another session was noted in this one: %#v", got)
	}
	installPost(t, db, root, "s1", "cargo install --path .", 0)
	if got := installStop(t, db, t.TempDir(), "s1", "Working."); got.Reason != "" {
		t.Fatalf("another repository was noted in this one: %#v", got)
	}
	if got := installStop(t, db, root, "s1", "Working."); got.Reason != installAttemptReason {
		t.Fatalf("the install in this repository was lost: %#v", got)
	}
}

func TestWordsAloneNeverReopenAndHedgesDoNotWarn(t *testing.T) {
	db, root := installDB(t), t.TempDir()
	for _, m := range []string{"Installed and ready for you.", "ready", "Done."} {
		if got := installStop(t, db, root, "s1", m); got.Reopen {
			t.Fatalf("%q reopened", m)
		}
	}
	if got := installStop(t, db, root, "s1", "The build is installed on this machine."); got.Reason != installWarning || got.Reopen {
		t.Fatalf("stop = %#v", got)
	}
	for _, m := range []string{"I will install it once the check passes.", "```\ninstalled\n```", "It isn't installed yet."} {
		if got := installStop(t, db, root, "s1", m); got.Reason != "" {
			t.Fatalf("%q warned: %#v", m, got)
		}
	}
	installPost(t, db, root, "s1", "/Applications/App.app/Contents/MacOS/app --version", 0)
	if got := installStop(t, db, root, "s1", "The build is installed on this machine."); got.Reason != "" {
		t.Fatalf("a read-back this turn still warned: %#v", got)
	}
}

func TestInstallTargets(t *testing.T) {
	root := t.TempDir()
	for command, want := range map[string]string{
		"cargo install legion-tools":                "legion-tools",
		"cargo install --path . --bin lg":           "lg",
		"adb -s emulator-5554 install -r app.apk":   "app",
		"xcrun simctl install booted build/My.app":  "my",
		"installer -pkg /tmp/Tool.pkg -target /":    "tool",
		"msiexec /i C:/dl/Setup.msi /qn":            "setup",
		"right-ctl install demo":                    "demo",
		"ditto build/Thing.app /Applications/":      "thing",
		"rsync -a out/bin/tool ~/.local/bin/tool":   "tool",
		"mv ./legion /usr/local/bin/":               "legion",
		"sh -c 'cargo install --git https://x/y z'": "z",
		"cargo +nightly install legion-tools":       "legion-tools",
	} {
		var tokens []string
		for _, e := range ParseShellEntries(command) {
			if got, ok := installAttempt(e, root); ok {
				tokens = append(tokens, got...)
			}
		}
		if !strings.Contains(" "+strings.Join(tokens, " ")+" ", " "+want+" ") {
			t.Errorf("%q: tokens %v, want %q", command, tokens, want)
		}
	}
}

func TestInstallDetectionEdgeCases(t *testing.T) {
	root := t.TempDir()
	for _, command := range []string{
		"installer -pkginfo -pkg /tmp/Tool.pkg",
		"installer -dominfo -pkg /tmp/Tool.pkg",
	} {
		for _, e := range ParseShellEntries(command) {
			if got, ok := installAttempt(e, root); ok {
				t.Errorf("%q made an attempt: %v", command, got)
			}
		}
	}
	for _, command := range []string{"curl -v https://x/y", "rm -v demo", "right-ctl status"} {
		for _, e := range ParseShellEntries(command) {
			if got, ok := installReadback(e); ok && !strings.HasPrefix(command, "right-ctl") {
				t.Errorf("%q counted as a read-back: %q", command, got)
			}
		}
	}
	db := installDB(t)
	installPost(t, db, root, "s1", "right-ctl install demo", 0)
	installPost(t, db, root, "s1", "right-ctl status", 0)
	if got := installStop(t, db, root, "s1", "The demo is installed."); got.Reason == "" {
		t.Fatalf("a bare right-ctl status cleared an install of demo: %#v", got)
	}
	installPost(t, db, root, "s1", "demo --version", 0)
	if got := installStop(t, db, root, "s1", "The demo is installed."); got.Reason != "" {
		t.Fatalf("a read-back naming demo still reopened: %#v", got)
	}
}
