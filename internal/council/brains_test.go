package council

import (
	"encoding/json"
	"io"
	"net/http"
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
	if err := json.Unmarshal([]byte(runCLI(t, deps, "board", "--list").out), &all); err != nil || len(all) < 16 {
		t.Fatalf("board --list must print every practitioner, the imported twelve and those built here: %v", err)
	}
	for _, b := range all {
		for _, file := range []string{"_hot.md", "frameworks.md", "principles.md", "positions.md", "voice.md", "stories.md", "books.md", "sources.md"} {
			if _, err := os.Stat(filepath.Join(deps.PluginRoot, "skills", "council", "brains", b.Brain, file)); err != nil {
				t.Errorf("%s lacks %s", b.Brain, file)
			}
		}
	}
}

// Every board seats six different practitioners, each with a complete brain, so
// any board can run a debate or an ideas session as shipped.
func TestEveryBoardIsComplete(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	names := strings.Fields(runCLI(t, deps, "board", "--boards").out)
	if len(names) < 6 {
		t.Fatalf("want the founders, engineering, personal-brand, storytelling, copywriting and design boards, got %v", names)
	}
	for _, name := range names {
		got := runCLI(t, deps, "board", name)
		var seats []struct{ Brain, Lens string }
		if err := json.Unmarshal([]byte(got.out), &seats); err != nil || len(seats) != 6 {
			t.Errorf("board %s: %v %s", name, err, got.golden())
			continue
		}
		for _, seat := range seats {
			if payload := runCLI(t, deps, "seat-payload", "--instructions", testdata(t)+"instructions.txt", "--packet", testdata(t)+"packet.txt",
				"--stance", strings.SplitN(seat.Lens, "/", 2)[0], "--brain", seat.Brain); payload.code != 0 || !strings.Contains(strings.ToLower(payload.out), "misfires") {
				t.Errorf("board %s: %s has no usable hot sheet: %.200s", name, seat.Brain, payload.err)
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

func TestBrainsOwnSourcedQuotesAreBoundToThem(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t), Home: t.TempDir()}
	roster, err := deps.brainRoster()
	if err != nil || len(roster) < 16 {
		t.Fatalf("want a practitioner per hot sheet: %d %v", len(roster), err)
	}
	for _, b := range roster {
		seat, lerr := loadBrainMaterial(b)
		if lerr != nil {
			t.Fatal(lerr)
		}
		hot, rerr := readText(filepath.Join(b.Dir, "_hot.md"))
		if rerr != nil {
			t.Fatal(rerr)
		}
		var reply strings.Builder
		want := 0
		for _, m := range quoteCiteRE.FindAllStringSubmatch(hot, -1) {
			if strings.Contains(m[1], "...") || strings.Contains(m[1], "…") || len(normQuote(m[1])) < quoteMinChars {
				continue
			}
			want++
			reply.WriteString("\"" + m[1] + "\" (" + sourceIDRE.FindString(m[2]) + ")\n")
		}
		checked, skipped, defects, unsourced := checkBoundQuotes(reply.String(), seat, nil, nil)
		if len(defects) != 0 || len(unsourced) != 0 || checked != want || skipped != 0 || want < 1 {
			t.Errorf("%s: the hot sheet's own sourced quotes must bind to it: %d of %d checked, %d defects %+v", b.Slug, checked, want, len(defects), defects)
		}
	}
}

const (
	hormoziQuote = "You make more money getting a customer than it costs you to get them within the first 30 days. That's the cheat code."
	grahamQuote  = "Startups are as impersonal as physics. You have to make something people want, and you prosper only to the extent you do."
)

func TestCheckQuotesBindsEachQuoteToTheSeatedPractitioner(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t), Home: t.TempDir()}
	check := func(brain, reply string) run {
		t.Helper()
		path := filepath.Join(t.TempDir(), "reply.md")
		if err := os.WriteFile(path, []byte(reply), 0o600); err != nil {
			t.Fatal(err)
		}
		return runCLI(t, deps, "check-quotes", "--brain", brain, path)
	}
	cases := []struct {
		name, brain, reply string
		code               int
		want               string
	}{
		{"the seat's own quote under its own source id", "paul-graham", `He says "` + grahamQuote + `" (S092)`, 0, "PASS: 1 "},
		{"the same quote for the practitioner who holds it", "alex-hormozi", `"` + hormoziQuote + `" (S020)`, 0, "PASS: 1 "},
		{"another practitioner's quote under an id the seat has", "paul-graham", `"` + hormoziQuote + `" (S020)`, 1, "not paul-graham's"},
		{"another practitioner's quote under a wrong id", "paul-graham", `"` + hormoziQuote + `" (S092)`, 1, "not paul-graham's"},
		{"the seat's own quote under a wrong id", "paul-graham", `"` + grahamQuote + `" (S096)`, 1, "it is cited to S092 in paul-graham's brain; fix the id"},
		{"an id the seat does not have", "paul-graham", `"` + grahamQuote + `" (S999)`, 1, "S999 is not a source of paul-graham"},
		{"the seat's own text with no source id is flagged, not refused", "paul-graham", `"` + grahamQuote + `"`, 0, "text of paul-graham's brain, but with no source id"},
		{"another practitioner's text with no source id is flagged, not refused", "paul-graham", `"` + hormoziQuote + `"`, 0, "with no source id"},
		{"an invented quote under a real id", "alex-hormozi", `"Always raise prices on a Tuesday because buyers are sleepy." (S020)`, 1, "is in no quote of alex-hormozi's brain cited to S020"},
		{"a quotation that is neither cited nor in the packet", "paul-graham", `The packet says "Refund rate on the annual plan was 31 percent in the last two cohorts."`, 0, "UNSOURCED: 1 quotation(s)"},
		{"a quote that starts inside a word", "paul-graham", `"tartups are as impersonal as physics. You have to make something people want" (S092)`, 1, "is in no quote of paul-graham's brain"},
	}
	for _, c := range cases {
		got := check(c.brain, c.reply)
		if got.code != c.code || !strings.Contains(got.out, c.want) {
			t.Errorf("%s: want exit %d with %q: %s", c.name, c.code, c.want, got.golden())
		}
	}
	if unknown := runCLI(t, deps, "check-quotes", "--brain", "nobody", filepath.Join(testdata(t), "packet.txt")); unknown.code != 2 || !strings.Contains(unknown.err, "no practitioner nobody") {
		t.Errorf("an unknown practitioner must be refused: %s", unknown.golden())
	}
	if bare := runCLI(t, deps, "check-quotes", filepath.Join(testdata(t), "packet.txt")); bare.code != 2 {
		t.Errorf("--brain is required: %s", bare.golden())
	}
}

type fakePages map[string]string

func (f fakePages) Do(req *http.Request) (*http.Response, error) {
	body, ok := f[req.URL.String()]
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// TestBrainBuildEndToEnd fetches a page, checks a brain against it and seats it.
func TestBrainBuildEndToEnd(t *testing.T) {
	build := t.TempDir()
	essay := "Simple things should be simple and complex things should be possible. " + strings.Repeat("Types are a tool for thinking about programs. ", 60)
	page := "<html><head><title>On Types</title><meta property=\"article:published_time\" content=\"2025-03-04T10:00:00Z\"><script>var x = \"ignore me\";</script></head><body><nav>Home About</nav><article><h1>On Types</h1><p>" + essay + "</p></article></body></html>"
	deps := Deps{HTTP: fakePages{"https://example.test/on-types": page}}
	got := runCLI(t, deps, "brain-fetch", build, "https://example.test/on-types", "https://example.test/missing")
	if got.code != 1 || !strings.Contains(got.out, "S001") || !strings.Contains(got.out, "On Types") || !strings.Contains(got.out, "FAIL  https://example.test/missing") {
		t.Fatalf("brain-fetch: %s", got.golden())
	}
	corpus, _ := os.ReadFile(filepath.Join(build, "corpus", "001-on-types.md"))
	if strings.Contains(string(corpus), "ignore me") || strings.Contains(string(corpus), "Home About") || !strings.Contains(string(corpus), "Simple things should be simple") {
		t.Errorf("the corpus must hold the article text only:\n%.300s", corpus)
	}
	if again := runCLI(t, deps, "brain-fetch", build, "https://example.test/on-types"); !strings.Contains(again.out, "skip  already fetched") {
		t.Errorf("a fetched URL is skipped: %s", again.golden())
	}
	if err := os.WriteFile(filepath.Join(build, "sources.json"), []byte(`[{"id":"S007","title":"On Types","url":"https://example.test/on-types","date":"2025-03-04","words":500,"file":"corpus/001-on-types.md"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	notes := filepath.Join(build, "notes.txt")
	if err := os.WriteFile(notes, []byte("my own notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if added := runCLI(t, deps, "brain-fetch", build, "--add", notes, "--title", "Notes"); !strings.HasPrefix(added.out, "S008 ") {
		t.Errorf("a new source takes the id after the highest in use, never a reused one: %s", added.golden())
	}
	if err := os.WriteFile(filepath.Join(build, "sources.json"), []byte(`[{"id":"S001","title":"On Types","url":"https://example.test/on-types","date":"2025-03-04","words":500,"file":"corpus/001-on-types.md"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if md := runCLI(t, deps, "brain-sources", build, "Test Person"); !strings.Contains(md.out, "| S001 | On Types | https://example.test/on-types | 2025-03-04 |") {
		t.Errorf("brain-sources: %s", md.golden())
	}

	root, home := t.TempDir(), t.TempDir()
	brains := filepath.Join(root, "skills", "council", "brains")
	brain := filepath.Join(home, ".legion", "council", "brains", "test-person")
	for _, dir := range []string{brains, brain} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range brainFiles {
		write(filepath.Join(brain, name), "# "+name+"\n")
	}
	write(filepath.Join(brain, "_hot.md"), "# Hot\n1. \"Simple things should be simple and complex things should be possible.\" (S001)\n2. \"Types are a tool... thinking about programs.\" (S001)\n## Where this lens misfires\nSmall scripts.\n")
	write(filepath.Join(brains, "roster.json"), `{"seats": []}`)
	write(filepath.Join(brains, "boards.json"), `{}`)
	deps.PluginRoot, deps.Home = root, home
	if ok := runCLI(t, deps, "brain-check", build, brain); ok.code != 0 || !strings.HasPrefix(ok.out, "PASS: 2 quote(s)") {
		t.Fatalf("brain-check on a true brain: %s", ok.golden())
	}
	write(filepath.Join(brain, "principles.md"), "# P\n- \"Complex things should always be made simple first.\" (S001)\n")
	bad := runCLI(t, deps, "brain-check", build, brain)
	if bad.code != 1 || !strings.Contains(bad.out, "found in no source") || !strings.Contains(bad.out, "Complex things should always") {
		t.Errorf("an altered quote must fail: %s", bad.golden())
	}
	seat := []string{"brain-add", "--slug", "test-person", "--name", "Test Person", "--pillar", "Types", "--question", "Is it typed?", "--dimension", "Type safety", "--board", "engineering", "--stance", "red-team"}
	if added := runCLI(t, deps, seat...); added.code != 0 {
		t.Fatalf("brain-add: %s", added.golden())
	}
	if list := runCLI(t, deps, "board", "--list"); !strings.Contains(list.out, `"brain": "test-person"`) {
		t.Errorf("the new practitioner must be on the roster: %s", list.golden())
	}
	partial := runCLI(t, deps, "board", "engineering")
	if partial.code != 2 || !strings.Contains(partial.err, "board engineering has no practitioner at improvement-path") {
		t.Errorf("a board with empty stances must say which: %s", partial.golden())
	}
}
