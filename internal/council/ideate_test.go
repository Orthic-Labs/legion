package council

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

func ideasFixture() *ideasSession {
	s := &ideasSession{
		SchemaVersion: ideasSchemaVersion, Kind: "CouncilIdeas", SessionID: "ide_1", RequestID: "req_1", Mode: ideateMode,
		SourceRevision: "abc1234", Integrity: &debateIntegrity{DigestVerified: true},
	}
	for _, stance := range seatOrder {
		side := "HELPFUL"
		if contains(challengingStances, stance) {
			side = "CHALLENGING"
		}
		lens := stance + "/idea:reviewer"
		s.Seats = append(s.Seats, debateSeat{Lens: lens, Stance: stance, Side: side, Status: "RETURNED"})
		s.Ideas = append(s.Ideas, idea{Lens: lens, Title: "Idea of " + stance, Pitch: "pitch", FirstStep: "step", Risk: "risk"})
	}
	return s
}

func lensOf(stance string) string { return stance + "/idea:reviewer" }

func TestIdeasResultCountsBackingAndRejectsSelfPicks(t *testing.T) {
	s := ideasFixture()
	a, b, c, d, e, f := lensOf("improvement-path"), lensOf("scope-alternatives"), lensOf("user-outcome"), lensOf("red-team"), lensOf("security-ops"), lensOf("minimize")
	s.Discussion = []ideaReply{
		{Lens: a, BuildsOn: ideaBuild{c, "add"}, Picks: []string{c, a}},
		{Lens: b, BuildsOn: ideaBuild{c, "add"}, Picks: []string{c, d}},
		{Lens: c, BuildsOn: ideaBuild{d, "add"}, Challenges: &ideaChallenge{a, "weak"}, Picks: []string{d, b}},
		{Lens: d, BuildsOn: ideaBuild{c, "add"}, Picks: []string{c, b, a}},
		{Lens: e, BuildsOn: ideaBuild{b, "add"}, Picks: []string{d, d}},
		{Lens: f, BuildsOn: ideaBuild{d, "add"}, Merges: &ideaMerge{[]string{c, d}, "both"}, Picks: []string{"nobody/idea:x", c}},
	}
	res := ComputeIdeasResult(s)
	// c: a, b, d, f = 4 votes; d: b, c, e = 3; b: c, d = 2.
	if strings.Join(res.Shortlist, ",") != strings.Join([]string{c, d, b}, ",") {
		t.Errorf("shortlist = %v", res.Shortlist)
	}
	if res.Standings[2].Votes != 4 || res.Standings[2].Builds != 3 || res.Standings[0].Challenges != 1 {
		t.Errorf("standings = %+v", res.Standings)
	}
	if len(res.RejectedPicks) != 4 {
		t.Errorf("want four rejected picks (own idea, a third pick, a repeat, an unknown seat), got %v", res.RejectedPicks)
	}
	if strings.Join(res.Untouched, ",") != strings.Join([]string{f, e}, ",") {
		t.Errorf("untouched = %v", res.Untouched)
	}
}

// TestIdeasEndToEnd drives the commands in the order the skill gives them.
func TestIdeasEndToEnd(t *testing.T) {
	root := repoRoot(t)
	dir := t.TempDir()
	write := func(name string, v any) string {
		t.Helper()
		data, _ := json.MarshalIndent(v, "", "  ")
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	request := map[string]any{"requestId": "req_1", "mode": "IDEATE", "round": 1, "sourceRevision": "abc1234", "question": "How do we launch?"}
	raw, _ := json.Marshal(request)
	parsed, err := pyjson.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	request["packetDigest"] = RequestDigest(parsed)
	requestPath := write("request.json", request)
	s := ideasFixture()
	s.PacketDigest = request["packetDigest"].(string)
	path := write("ideas.json", s)
	deps := Deps{PluginRoot: root}

	a, b := lensOf("improvement-path"), lensOf("scope-alternatives")
	seatPayload := filepath.Join(dir, "a.payload")
	if err := os.WriteFile(seatPayload, []byte(BuildSeatPayload("i", a, "p", "STANCE TEXT", "ROLE CARD TEXT", "RUBRIC TEXT")), 0o600); err != nil {
		t.Fatal(err)
	}
	instructions := filepath.Join(root, "skills", "council", "references", "ideate", "discuss.md")
	payload := runCLI(t, deps, "ideas-payload", "--instructions", instructions, "--packet", requestPath, "--seat-payload", seatPayload, "--ideas", path, "--lens", a)
	for _, want := range []string{"=== YOUR IDEA ===", "=== OTHER IDEAS ===", "ROLE CARD TEXT", "Idea of red-team"} {
		if payload.code != 0 || !strings.Contains(payload.out, want) {
			t.Fatalf("ideas-payload lacks %q: %s", want, payload.golden())
		}
	}
	if strings.Count(payload.out, "Idea of improvement-path") != 1 {
		t.Error("a seat's own idea appears once, under YOUR IDEA, not among the others")
	}

	s.Chair = []chairNote{{AfterRound: 1, Text: "Budget is 500 dollars."}}
	for _, seat := range s.Seats {
		target := a
		if seat.Lens == a {
			target = b
		}
		s.Discussion = append(s.Discussion, ideaReply{Lens: seat.Lens, BuildsOn: ideaBuild{target, "add"}, Picks: []string{target}})
	}
	write("ideas.json", s)
	step := runCLI(t, deps, "ideas-result", path)
	s.Result = &ideasResult{}
	if err := json.Unmarshal([]byte(step.out), s.Result); err != nil || s.Result.Shortlist[0] != a {
		t.Fatalf("ideas-result: %v %s", err, step.golden())
	}
	s.Synthesis = &ideaSynthesis{Proposal: "Do A with B's twist.", DrawsOn: []string{a, b}}
	write("ideas.json", s)
	if step = runCLI(t, deps, "validate-ideas", path, "--request", requestPath); step.code != 0 || step.out != "PASS: Council ideas session is valid\n" {
		t.Fatalf("validate-ideas: %s", step.golden())
	}
	s.Result.Shortlist[0] = b
	bad := write("bad.json", s)
	if step = runCLI(t, deps, "validate-ideas", bad, "--request", requestPath); step.code != 1 || !strings.Contains(step.out, "$.result does not match") {
		t.Errorf("a shortlist the tool did not compute must fail: %s", step.golden())
	}
	events := runCLI(t, deps, "ideas-events", path)
	var kinds []string
	for _, line := range strings.Split(strings.TrimSpace(events.out), "\n") {
		var e struct{ Type string }
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, e.Type)
	}
	got := strings.Join(kinds, " ")
	if !strings.HasPrefix(got, "ideas.opened round.started seat.idea") || !strings.Contains(got, "chair.note round.started seat.built seat.picked") || !strings.HasSuffix(got, "shortlist.ready synthesis.ready") {
		t.Errorf("events: %s", got)
	}
}
