package council

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBoardSeatsOnePractitionerPerStance(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	got := runCLI(t, deps, "board")
	var board []struct{ Stance, Brain, Name, Lens string }
	if err := json.Unmarshal([]byte(got.out), &board); err != nil || len(board) != 6 {
		t.Fatalf("board: %v %s", err, got.golden())
	}
	if board[3].Lens != "red-team/brain:warren-buffett" || board[3].Name != "Warren Buffett" {
		t.Errorf("red-team seat = %+v", board[3])
	}
	swapped := runCLI(t, deps, "board", "--seat", "minimize=naval-ravikant")
	if !strings.Contains(swapped.out, `"lens": "minimize/brain:naval-ravikant"`) {
		t.Errorf("a seat can be given another practitioner: %s", swapped.golden())
	}
	if twice := runCLI(t, deps, "board", "--seat", "minimize=warren-buffett"); twice.code != 2 || !strings.Contains(twice.err, "seated twice") {
		t.Errorf("one practitioner, one seat: %s", twice.golden())
	}
	var all []struct{ Brain string }
	if err := json.Unmarshal([]byte(runCLI(t, deps, "board", "--list").out), &all); err != nil || len(all) != 12 {
		t.Fatalf("board --list must print the twelve practitioners: %v", err)
	}
	for _, b := range all {
		for _, file := range []string{"_hot.md", "frameworks.md", "principles.md", "positions.md", "voice.md", "stories.md", "books.md", "sources.md"} {
			if _, err := os.Stat(filepath.Join(deps.PluginRoot, "skills", "council", "brains", b.Brain, file)); err != nil {
				t.Errorf("%s lacks %s", b.Brain, file)
			}
		}
	}
}

func TestPractitionerSeatPayload(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	td := testdata(t)
	args := []string{"seat-payload", "--instructions", td + "instructions.txt", "--packet", td + "packet.txt", "--stance", "red-team"}
	got := runCLI(t, deps, append(args, "--brain", "warren-buffett")...)
	if got.code != 0 {
		t.Fatalf("seat-payload --brain: %s", got.golden())
	}
	for _, want := range []string{"LENS: red-team/brain:warren-buffett", "PRACTITIONER SEAT: Warren Buffett", "You are not this person", "Where this lens misfires", "Pillar: Money and capital"} {
		if !strings.Contains(got.out, want) {
			t.Errorf("practitioner payload lacks %q", want)
		}
	}
	other := runCLI(t, deps, append(args[:len(args)-1:len(args)-1], "minimize", "--brain", "elon-musk")...)
	if errs := CheckIsolation([]string{got.out, other.out}); len(errs) != 0 {
		t.Errorf("two practitioner seats must pass the isolation check: %v", errs)
	}
	if bad := runCLI(t, deps, append(args, "--brain", "nobody")...); bad.code != 2 || !strings.Contains(bad.err, "no practitioner nobody") {
		t.Errorf("unknown practitioner: %s", bad.golden())
	}
	if both := runCLI(t, deps, append(args, "--brain", "elon-musk", "--domain", "code")...); both.code != 2 {
		t.Errorf("--brain with --domain must be refused: %s", both.golden())
	}
}

func TestCheckQuotes(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	brains := filepath.Join(deps.PluginRoot, "skills", "council", "brains")
	hots, _ := filepath.Glob(filepath.Join(brains, "*", "_hot.md"))
	if len(hots) != 12 {
		t.Fatalf("want 12 hot sheets, found %d", len(hots))
	}
	if got := runCLI(t, deps, append([]string{"check-quotes"}, hots...)...); got.code != 0 || !strings.HasPrefix(got.out, "PASS: ") || strings.HasPrefix(got.out, "PASS: 0 ") {
		t.Errorf("the brains' own quotes must check: %s", got.golden())
	}
	reply := filepath.Join(t.TempDir(), "reply.md")
	text := `Real: "I never discount but I will change terms." (S046)` + "\n" + `Invented: "Always raise prices on a Tuesday because buyers are sleepy." (S046)` + "\n"
	if err := os.WriteFile(reply, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got := runCLI(t, deps, "check-quotes", reply)
	if got.code != 1 || !strings.Contains(got.out, "Always raise prices on a Tuesday") || strings.Contains(got.out, "I never discount") || !strings.Contains(got.out, "FAIL: 1 of 2") {
		t.Errorf("an invented quote must fail and a real one pass: %s", got.golden())
	}
}
