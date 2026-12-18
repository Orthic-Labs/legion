package council

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

const debatePacketLine = "Refund rate on the annual plan was 31 percent in the last two cohorts."

func debateFixture(scores map[string][2]int) *debate {
	db := &debate{
		SchemaVersion: debateSchemaVersion, Kind: "CouncilDebate", DebateID: "deb_1", RequestID: "req_1", Mode: debateMode,
		SourceRevision: "abc1234",
		Options:        []debateOption{{"A", "Annual plan only"}, {"B", "Monthly plan with an annual upsell"}},
		Integrity:      &debateIntegrity{DigestVerified: true},
	}
	for _, stance := range seatOrder {
		side := "HELPFUL"
		if contains(challengingStances, stance) {
			side = "CHALLENGING"
		}
		lens := stance + "/offer:reviewer"
		db.Seats = append(db.Seats, debateSeat{Lens: lens, Stance: stance, Side: side, Status: "RETURNED"})
		s := scores[stance]
		db.Cards = append(db.Cards, debateCard{
			Lens: lens, Thesis: "thesis of " + stance, CheapestTest: "test of " + stance,
			Options: map[string]optionView{"A": {s[0], "NONE", "TWO_WAY"}, "B": {s[1], "NONE", "TWO_WAY"}},
		})
	}
	return db
}

func spreadScores() map[string][2]int {
	return map[string][2]int{
		"improvement-path": {8, 5}, "scope-alternatives": {7, 6}, "user-outcome": {7, 5},
		"red-team": {3, 7}, "security-ops": {6, 6}, "minimize": {7, 4},
	}
}

func TestCruxesNameTheWidestClash(t *testing.T) {
	db := debateFixture(spreadScores())
	got := ComputeCruxes(db)
	if got.FalseUnanimity || len(got.Cruxes) != 2 {
		t.Fatalf("want two spread cruxes, got %+v", got)
	}
	first := got.Cruxes[0]
	if first.Option != "A" || first.Spread != 5 || first.High != "improvement-path/offer:reviewer" || first.Low != "red-team/offer:reviewer" {
		t.Errorf("widest crux is wrong: %+v", first)
	}
	want := []string{"improvement-path/offer:reviewer", "red-team/offer:reviewer", "minimize/offer:reviewer"}
	if strings.Join(got.Continuing, ",") != strings.Join(want, ",") {
		t.Errorf("continuing = %v, want %v", got.Continuing, want)
	}
}

func TestCruxesFalseUnanimityForcesACounterCase(t *testing.T) {
	scores := map[string][2]int{}
	for _, stance := range seatOrder {
		scores[stance] = [2]int{8, 5}
	}
	scores["user-outcome"] = [2]int{9, 5}
	got := ComputeCruxes(debateFixture(scores))
	if !got.FalseUnanimity || len(got.Cruxes) != 1 || got.Cruxes[0].Kind != "FALSE_UNANIMITY" {
		t.Fatalf("want one false-unanimity crux, got %+v", got)
	}
	if got.Cruxes[0].Low != "red-team/offer:reviewer" || got.Cruxes[0].High != "user-outcome/offer:reviewer" {
		t.Errorf("challenger and defender are wrong: %+v", got.Cruxes[0])
	}
}

func TestCruxesNoneWhenSeatsNearlyAgreeOnDifferentPicks(t *testing.T) {
	scores := map[string][2]int{}
	for _, stance := range seatOrder {
		scores[stance] = [2]int{7, 6}
	}
	scores["red-team"] = [2]int{6, 7}
	got := ComputeCruxes(debateFixture(scores))
	if got.FalseUnanimity || len(got.Cruxes) != 0 || len(got.Continuing) != 0 {
		t.Errorf("want no crux and no exchange, got %+v", got)
	}
}

func parseRequest(t *testing.T, text string) *pyjson.Object {
	t.Helper()
	value, err := pyjson.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return value.(*pyjson.Object)
}

func TestResultCountsOnlyEvidencedMoves(t *testing.T) {
	db := debateFixture(spreadScores())
	red := "red-team/offer:reviewer"
	packetRef := &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence/0"}
	db.Exchanges = []debateExchange{{Round: 2, Replies: []debateReply{
		{Lens: red, DisagreesMostWith: "improvement-path/offer:reviewer", Rebuttal: "r", Moves: []debateMove{
			{Option: "A", From: 3, To: 5, Ref: packetRef, Evidence: "the others are confident"},
		}},
		{Lens: "improvement-path/offer:reviewer", DisagreesMostWith: red, Rebuttal: "r", Moves: []debateMove{
			{Option: "A", From: 8, To: 5, Ref: packetRef, Evidence: "Refund rate on the annual plan   was 31 percent"},
			{Option: "B", From: 9, To: 6, Ref: packetRef, Evidence: debatePacketLine},
		}},
	}}}
	db.Adjudication = &debateAdjudication{Verdict: "GO", Resolution: "x"}
	res := ComputeResult(db, parseRequest(t, `{"embeddedEvidence": ["`+debatePacketLine+`"]}`))
	if len(res.UnevidencedMove) != 2 {
		t.Fatalf("want two rejected moves (no quote, wrong from), got %+v", res.UnevidencedMove)
	}
	// A: 8+7+7+3+6+7 = 38, less the one counted move of 3 = 35; B stays 33.
	if res.Means["A"] != 5.83 || res.Means["B"] != 5.5 || res.Leader != "A" {
		t.Errorf("means %v leader %s", res.Means, res.Leader)
	}
	if res.Outcome != "GO" || res.Cap != "GO" {
		t.Errorf("outcome %s cap %s", res.Outcome, res.Cap)
	}
	if len(res.Dissents) != 1 || res.Dissents[0].Lens != red || res.Dissents[0].Thesis != "thesis of red-team" {
		t.Errorf("dissent must keep the seat's own words: %+v", res.Dissents)
	}
}

func TestResultCaps(t *testing.T) {
	red := "red-team/offer:reviewer"
	flag := func(db *debate, ruin, door string) {
		c := db.card(red)
		c.Options["A"] = optionView{c.Options["A"].Score, ruin, door}
	}
	cases := []struct {
		name          string
		prepare       func(*debate)
		verdict       string
		cap, outcome  string
		preconditions int
	}{
		{"no cap keeps the verdict", func(*debate) {}, "GO_WITH_CONDITIONS", "GO", "GO_WITH_CONDITIONS", 0},
		{"unmitigated ruin caps at RESHAPE", func(db *debate) { flag(db, "LIKELY", "TWO_WAY") }, "GO", "RESHAPE", "RESHAPE", 0},
		{"mitigated ruin caps at GO_WITH_CONDITIONS", func(db *debate) {
			flag(db, "LIKELY", "TWO_WAY")
			db.Adjudication.Mitigations = []debateMitigation{{"A", red, "Keep the monthly plan live for 60 days"}}
		}, "GO", "GO_WITH_CONDITIONS", "GO_WITH_CONDITIONS", 1},
		{"one-way door with a wide spread adds the cheapest test", func(db *debate) { flag(db, "NONE", "ONE_WAY") }, "GO", "GO_WITH_CONDITIONS", "GO_WITH_CONDITIONS", 1},
		{"a cap never raises a lower verdict", func(db *debate) { flag(db, "NONE", "ONE_WAY") }, "RESHAPE", "GO_WITH_CONDITIONS", "RESHAPE", 1},
		{"a failed challenging seat is UNRESOLVED", func(db *debate) { db.seat("minimize/offer:reviewer").Status = "FAILED" }, "GO", "UNRESOLVED", "UNRESOLVED", 0},
		{"a tie for the lead is UNRESOLVED", func(db *debate) {
			for i := range db.Cards {
				db.Cards[i].Options["A"] = optionView{6, "NONE", "TWO_WAY"}
				db.Cards[i].Options["B"] = optionView{6, "NONE", "TWO_WAY"}
			}
		}, "GO", "UNRESOLVED", "UNRESOLVED", 0},
	}
	for _, c := range cases {
		db := debateFixture(spreadScores())
		db.Adjudication = &debateAdjudication{Verdict: c.verdict, Resolution: "x"}
		c.prepare(db)
		res := ComputeResult(db, nil)
		if res.Cap != c.cap || res.Outcome != c.outcome || len(res.Preconditions) != c.preconditions {
			t.Errorf("%s: cap %s outcome %s preconditions %v", c.name, res.Cap, res.Outcome, res.Preconditions)
		}
	}
	db := debateFixture(spreadScores())
	if res := ComputeResult(db, nil); res.Outcome != "UNRESOLVED" {
		t.Errorf("no adjudication must be UNRESOLVED, got %s", res.Outcome)
	}
}

// TestDebateEndToEnd drives the commands in the order the skill gives them:
// cruxes, the exchange payload, the result, validation and the event stream.
func TestDebateEndToEnd(t *testing.T) {
	root := repoRoot(t)
	dir := t.TempDir()
	write := func(name string, v any) string {
		t.Helper()
		data, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	request := map[string]any{
		"requestId": "req_1", "mode": "DEBATE", "round": 1, "sourceRevision": "abc1234",
		"question":         "Which plan do we launch with?",
		"options":          []debateOption{{"A", "Annual plan only"}, {"B", "Monthly plan with an annual upsell"}},
		"embeddedEvidence": []string{debatePacketLine},
	}
	raw, _ := json.Marshal(request)
	parsed, err := pyjson.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	digest := RequestDigest(parsed)
	request["packetDigest"] = digest
	requestPath := write("request.json", request)

	db := debateFixture(spreadScores())
	db.PacketDigest = digest
	debatePath := write("debate.json", db)
	deps := Deps{PluginRoot: root}

	step := runCLI(t, deps, "cruxes", debatePath)
	if step.code != 0 {
		t.Fatalf("cruxes: %s", step.golden())
	}
	db.Cruxes = &cruxSet{}
	if err := json.Unmarshal([]byte(step.out), db.Cruxes); err != nil {
		t.Fatal(err)
	}
	write("debate.json", db)

	instructions := filepath.Join(root, "skills", "council", "references", "debate", "exchange.md")
	packetPath := filepath.Join(dir, "packet.txt")
	if err := os.WriteFile(packetPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	red := "red-team/offer:reviewer"
	seatPayload := func(lens string) string {
		path := filepath.Join(dir, strings.ReplaceAll(lens, "/", "_")+".payload")
		if err := os.WriteFile(path, []byte(BuildSeatPayload("i", lens, "p", "Attack the weakest assumption.", "ROLE CARD TEXT", "RUBRIC TEXT")), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	payload := runCLI(t, deps, "debate-payload", "--instructions", instructions, "--packet", packetPath, "--seat-payload", seatPayload(red), "--debate", debatePath, "--lens", red, "--round", "2")
	if payload.code != 0 {
		t.Fatalf("debate-payload: %s", payload.golden())
	}
	for _, want := range []string{"Attack the weakest assumption.", "ROLE CARD TEXT", "RUBRIC TEXT", "=== YOUR CARD ===", "=== CRUXES ===", "=== OTHER CARDS ===", "thesis of improvement-path"} {
		if !strings.Contains(payload.out, want) {
			t.Errorf("exchange payload lacks %q", want)
		}
	}
	if strings.Contains(payload.out, `"model"`) || strings.Contains(payload.out, `"transport"`) {
		t.Error("exchange payload names a model or transport; seats are shown by lens only")
	}
	withRefs := runCLI(t, deps, "debate-payload", "--instructions", instructions, "--packet", packetPath, "--seat-payload", seatPayload(red), "--debate", debatePath, "--lens", red, "--round", "2", "--request", requestPath)
	if withRefs.code != 0 || !strings.Contains(withRefs.out, "=== PACKET REFERENCES ===") || !strings.Contains(withRefs.out, `/embeddedEvidence/0  "Refund rate on the annual plan was 31 percent in the last tw…"`) {
		t.Errorf("debate-payload --request must list the packet pointers: %s", withRefs.golden())
	}
	if strings.Contains(payload.out, "=== PACKET REFERENCES ===") {
		t.Error("without --request there is no reference list")
	}
	outsider := runCLI(t, deps, "debate-payload", "--instructions", instructions, "--packet", packetPath, "--seat-payload", seatPayload("security-ops/offer:reviewer"), "--debate", debatePath, "--lens", "security-ops/offer:reviewer", "--round", "2")
	wrong := runCLI(t, deps, "debate-payload", "--instructions", instructions, "--packet", packetPath, "--seat-payload", seatPayload("minimize/offer:reviewer"), "--debate", debatePath, "--lens", red, "--round", "2")
	if wrong.code != 2 || !strings.Contains(wrong.err, "is the round-1 payload of minimize/offer:reviewer") {
		t.Errorf("another seat's payload must be refused: %s", wrong.golden())
	}
	if outsider.code != 2 || !strings.Contains(outsider.err, "not a continuing seat") {
		t.Errorf("a seat outside the cruxes must be refused: %s", outsider.golden())
	}

	db.Chair = []chairNote{{ID: "C1", AfterRound: 1, Text: "We cannot refund more than 20 percent of annual revenue."}}
	db.Exchanges = []debateExchange{{Round: 2, Replies: []debateReply{
		{Lens: red, DisagreesMostWith: "improvement-path/offer:reviewer", Rebuttal: "The refund rate sinks A.",
			Concedes: &debateConcession{"minimize/offer:reviewer", "B adds a second checkout path"}},
		{Lens: "improvement-path/offer:reviewer", DisagreesMostWith: red, Rebuttal: "Refunds are a pricing-page fix.",
			Moves: []debateMove{
				{Option: "A", From: 8, To: 6, Ref: &evidenceRef{Kind: refChair, ID: "C1"}, Evidence: "cannot refund more than 20 percent"},
				{Option: "B", From: 5, To: 7, Ref: &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence/0"}, Evidence: "everyone else likes it"},
			}},
	}}}
	db.Adjudication = &debateAdjudication{Verdict: "GO", Resolution: "Launch A with a refund guard."}
	write("debate.json", db)

	step = runCLI(t, deps, "debate-result", debatePath, "--request", requestPath)
	if step.code != 0 {
		t.Fatalf("debate-result: %s", step.golden())
	}
	db.Result = &debateResult{}
	if err := json.Unmarshal([]byte(step.out), db.Result); err != nil {
		t.Fatal(err)
	}
	if db.Result.Leader != "A" || len(db.Result.UnevidencedMove) != 1 || db.Result.Means["A"] != 6 {
		t.Errorf("result: %+v", db.Result)
	}
	db.Outcome = db.Result.Outcome
	write("debate.json", db)

	if step = runCLI(t, deps, "validate-debate", debatePath, "--request", requestPath); step.code != 0 || step.out != "PASS: Council debate is valid\n" {
		t.Fatalf("validate-debate: %s", step.golden())
	}
	if step = runCLI(t, deps, "validate-debate", debatePath); step.code != 1 {
		t.Errorf("validation without the request must fail: %s", step.golden())
	}

	db.Outcome = "GO_WITH_CONDITIONS"
	db.Cruxes.Continuing = db.Cruxes.Continuing[:1]
	bad := write("bad.json", db)
	step = runCLI(t, deps, "validate-debate", bad, "--request", requestPath)
	for _, want := range []string{"$.cruxes does not match", "$.outcome GO_WITH_CONDITIONS does not follow the caps (expected GO)"} {
		if step.code != 1 || !strings.Contains(step.out, want) {
			t.Errorf("tampered record must fail with %q: %s", want, step.golden())
		}
	}

	events := runCLI(t, deps, "debate-events", debatePath, "--request", requestPath)
	var kinds []string
	for i, line := range strings.Split(strings.TrimSpace(events.out), "\n") {
		var e struct {
			Seq     int    `json:"seq"`
			Type    string `json:"type"`
			Counted *bool  `json:"counted"`
			Lens    string `json:"lens"`
			Option  string `json:"option"`
		}
		if err := json.Unmarshal([]byte(line), &e); err != nil || e.Seq != i+1 {
			t.Fatalf("event line %d: %v %s", i+1, err, line)
		}
		if e.Type == "seat.moved" && (e.Counted == nil || *e.Counted != (e.Option == "A")) {
			t.Errorf("only the quoted move counts: %s", line)
		}
		kinds = append(kinds, e.Type)
	}
	want := "debate.opened round.started seat.card seat.card seat.card seat.card seat.card seat.card crux.opened crux.opened chair.note " +
		"round.started seat.rebuttal seat.conceded seat.rebuttal seat.moved seat.moved verdict.ready"
	if strings.Join(kinds, " ") != want {
		t.Errorf("events:\n got %s\nwant %s", strings.Join(kinds, " "), want)
	}

	// A viewer follows a growing record: the events of an earlier state are a prefix.
	early := debateFixture(spreadScores())
	early.PacketDigest = digest
	earlyPath := write("early.json", early)
	prefix := runCLI(t, deps, "debate-events", earlyPath)
	if !strings.HasPrefix(events.out, prefix.out) || prefix.out == "" {
		t.Errorf("events of the blind round are not a prefix of the full stream:\n%s", prefix.out)
	}
}

func TestValidateDebateDegraded(t *testing.T) {
	db := debateFixture(spreadScores())
	for _, stance := range []string{"improvement-path", "scope-alternatives", "user-outcome"} {
		db.seat(stance + "/offer:reviewer").Status = "FAILED"
	}
	db.Cards = db.Cards[3:]
	found := false
	for _, e := range ValidateDebate(db, nil) {
		if strings.Contains(e, "DEGRADED") {
			found = true
		}
	}
	if !found {
		t.Error("three cards must be DEGRADED")
	}
}
