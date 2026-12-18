package council

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestMovesNeedATypedReferenceThatExists(t *testing.T) {
	request := parseRequest(t, `{"question": "Which plan do we launch with?", "embeddedEvidence": ["`+debatePacketLine+`"], "a/b": {"c~d": "Support tickets doubled in the same two cohorts."}}`)
	const chairText = "We cannot refund more than 20 percent of annual revenue."
	cases := []struct {
		name     string
		ref      *evidenceRef
		evidence string
		reason   string
	}{
		{"packet item", &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence/0"}, debatePacketLine, ""},
		{"packet item with an escaped pointer", &evidenceRef{Kind: refPacket, Pointer: "/a~1b/c~0d"}, "Support tickets doubled in the same", ""},
		{"chair note of an earlier round", &evidenceRef{Kind: refChair, ID: "C1"}, "cannot refund more than 20 percent", ""},
		{"no reference", nil, debatePacketLine, "no typed reference"},
		{"reference without a kind", &evidenceRef{Pointer: "/embeddedEvidence/0"}, debatePacketLine, "no typed reference"},
		{"dangling packet pointer", &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence/1"}, debatePacketLine, "is not an item of the request"},
		{"packet pointer to the root", &evidenceRef{Kind: refPacket, Pointer: ""}, debatePacketLine, "is not an item of the request"},
		{"packet pointer with a leading zero", &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence/00"}, debatePacketLine, "is not an item of the request"},
		{"packet pointer to an array", &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence"}, debatePacketLine, "not a single string"},
		{"packet pointer to an object", &evidenceRef{Kind: refPacket, Pointer: "/a~1b"}, "Support tickets doubled in the same", "not a single string"},
		{"quote from another packet item", &evidenceRef{Kind: refPacket, Pointer: "/question"}, debatePacketLine, "not a quote of the item"},
		{"dangling chair id", &evidenceRef{Kind: refChair, ID: "C9"}, "cannot refund more than 20 percent", "does not exist"},
		{"chair reference without an id", &evidenceRef{Kind: refChair}, "cannot refund more than 20 percent", "does not exist"},
		{"chair note of a later round", &evidenceRef{Kind: refChair, ID: "C2"}, "a note the seat could not have seen", "written after this round"},
		{"packet quote under a chair reference", &evidenceRef{Kind: refChair, ID: "C1"}, debatePacketLine, "not a quote of the item"},
		{"unknown kind", &evidenceRef{Kind: "WEB", Pointer: "/question"}, "Which plan do we launch", "neither PACKET nor CHAIR"},
	}
	for _, c := range cases {
		db := debateFixture(spreadScores())
		db.Chair = []chairNote{{ID: "C1", AfterRound: 1, Text: chairText}, {ID: "C2", AfterRound: 2, Text: "a note the seat could not have seen"}, {AfterRound: 1, Text: "a note without an id"}}
		db.Exchanges = []debateExchange{{Round: 2, Replies: []debateReply{
			{Lens: "improvement-path/offer:reviewer", DisagreesMostWith: "red-team/offer:reviewer", Rebuttal: "r", Moves: []debateMove{{Option: "A", From: 8, To: 5, Ref: c.ref, Evidence: c.evidence}}},
		}}}
		res := ComputeResult(db, request)
		switch {
		case c.reason == "" && (len(res.UnevidencedMove) != 0 || res.Means["A"] != 5.83):
			t.Errorf("%s: the move must count: %+v means %v", c.name, res.UnevidencedMove, res.Means)
		case c.reason != "" && (len(res.UnevidencedMove) != 1 || !strings.Contains(res.UnevidencedMove[0].Reason, c.reason) || res.Means["A"] != 6.33):
			t.Errorf("%s: the move must be recorded and not counted (%q): %+v means %v", c.name, c.reason, res.UnevidencedMove, res.Means)
		}
	}
	db := debateFixture(spreadScores())
	db.Exchanges = []debateExchange{{Round: 2, Replies: []debateReply{
		{Lens: "improvement-path/offer:reviewer", DisagreesMostWith: "red-team/offer:reviewer", Rebuttal: "r", Moves: []debateMove{{Option: "A", From: 8, To: 5, Ref: &evidenceRef{Kind: refPacket, Pointer: "/embeddedEvidence/0"}, Evidence: debatePacketLine}}},
	}}}
	if res := ComputeResult(db, nil); len(res.UnevidencedMove) != 1 {
		t.Errorf("without a request no packet reference resolves: %+v", res.UnevidencedMove)
	}
}

func TestValidateDebateRefusesRepeatedAndMalformedChairIDs(t *testing.T) {
	db := debateFixture(spreadScores())
	db.Chair = []chairNote{{ID: "C1", AfterRound: 1, Text: "one"}, {ID: "C1", AfterRound: 1, Text: "two"}, {ID: "note", AfterRound: 1, Text: "three"}}
	repeated, malformed := false, false
	for _, e := range ValidateDebate(db, nil) {
		repeated = repeated || strings.Contains(e, "$.chair repeats id C1")
		malformed = malformed || strings.Contains(e, "$.chair id note must look like C1")
	}
	if !repeated || !malformed {
		t.Errorf("want a repeated and a malformed chair id reported, repeated=%v malformed=%v", repeated, malformed)
	}
}

func writeDebateRecord(t *testing.T, version string, chair []chairNote, moves []debateMove) (debatePath, requestPath string, db *debate) {
	t.Helper()
	dir := t.TempDir()
	request := map[string]any{
		"requestId": "req_1", "mode": "DEBATE", "round": 1, "sourceRevision": "abc1234",
		"question":         "Which plan do we launch with?",
		"options":          []debateOption{{"A", "Annual plan only"}, {"B", "Monthly plan with an annual upsell"}},
		"embeddedEvidence": []string{debatePacketLine},
	}
	raw, _ := json.Marshal(request)
	digest := RequestDigest(parseRequest(t, string(raw)))
	request["packetDigest"] = digest
	raw, _ = json.Marshal(request)
	requestPath = filepath.Join(dir, "request.json")
	writeFile(t, requestPath, string(raw))

	db = debateFixture(spreadScores())
	db.SchemaVersion, db.PacketDigest, db.Chair = version, digest, chair
	cruxes := ComputeCruxes(db)
	db.Cruxes = &cruxes
	db.Exchanges = []debateExchange{{Round: 2, Replies: []debateReply{
		{Lens: "improvement-path/offer:reviewer", DisagreesMostWith: "red-team/offer:reviewer", Rebuttal: "Refunds are a pricing-page fix.", Moves: moves},
	}}}
	db.Adjudication = &debateAdjudication{Verdict: "GO", Resolution: "Launch A with a refund guard."}
	result := ComputeResult(db, parseRequest(t, string(raw)))
	db.Result, db.Outcome = &result, result.Outcome
	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	debatePath = filepath.Join(dir, "debate.json")
	writeFile(t, debatePath, string(data))
	return debatePath, requestPath, db
}

func TestVersionOneRecordsKeepTheOldCounting(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	chair := []chairNote{{AfterRound: 1, Text: "We cannot refund more than 20 percent of annual revenue."}}
	moves := []debateMove{
		{Option: "A", From: 8, To: 6, Evidence: "cannot refund more than 20 percent"},
		{Option: "B", From: 5, To: 7, Evidence: "Refund rate on the annual plan was 31 percent"},
	}
	debatePath, requestPath, db := writeDebateRecord(t, debateSchemaV1, chair, moves)
	if len(db.Result.UnevidencedMove) != 0 || db.Result.Means["A"] != 6 {
		t.Fatalf("a version 1 record counts a move that quotes the packet or a chair note with no reference: %+v", db.Result)
	}
	if got := runCLI(t, deps, "validate-debate", debatePath, "--request", requestPath); got.code != 0 || got.out != "legacy record: untyped moves counted under the v1 rule\nPASS: Council debate is valid\n" {
		t.Errorf("an old-shape record must still validate: %s", got.golden())
	}
	_, _, current := writeDebateRecord(t, debateSchemaVersion, chair, moves)
	if len(current.Result.UnevidencedMove) != 2 || current.Result.UnevidencedMove[0].Reason == "" {
		t.Errorf("the same moves in a version 2 record carry no reference and must not count: %+v", current.Result.UnevidencedMove)
	}
	if got := runCLI(t, deps, "debate-events", debatePath, "--request", requestPath); got.code != 0 || strings.Contains(got.out, `"counted":false`) {
		t.Errorf("a version 1 record's events must count its moves: %s", got.golden())
	}
}

func TestVersionTwoSchemaRequiresTheMatchingKindAndTarget(t *testing.T) {
	deps := Deps{PluginRoot: repoRoot(t)}
	chair := []chairNote{{ID: "C1", AfterRound: 1, Text: "We cannot refund more than 20 percent of annual revenue."}}
	good := []debateMove{{Option: "A", From: 8, To: 6, Ref: &evidenceRef{Kind: refChair, ID: "C1"}, Evidence: "cannot refund more than 20 percent"}}
	debatePath, requestPath, _ := writeDebateRecord(t, debateSchemaVersion, chair, good)
	if got := runCLI(t, deps, "validate-debate", debatePath, "--request", requestPath); got.code != 0 {
		t.Fatalf("a typed move must validate: %s", got.golden())
	}
	for name, ref := range map[string]*evidenceRef{
		"a packet reference with no pointer": {Kind: refPacket},
		"a chair reference with a pointer":   {Kind: refChair, Pointer: "/question"},
		"a chair reference with no id":       {Kind: refChair},
		"a reference with no kind":           {ID: "C1"},
		"a pointer that is not a pointer":    {Kind: refPacket, Pointer: "question"},
	} {
		bad := []debateMove{{Option: "A", From: 8, To: 6, Ref: ref, Evidence: "cannot refund more than 20 percent"}}
		path, request, _ := writeDebateRecord(t, debateSchemaVersion, chair, bad)
		if got := runCLI(t, deps, "validate-debate", path, "--request", request); got.code != 1 || !strings.Contains(got.out, "exactly one of its allowed shapes") {
			t.Errorf("%s must fail the schema: %s", name, got.golden())
		}
	}
	oldShape := []debateMove{{Option: "A", From: 8, To: 6, Evidence: "cannot refund more than 20 percent"}}
	path, request, _ := writeDebateRecord(t, debateSchemaVersion, chair, oldShape)
	if got := runCLI(t, deps, "validate-debate", path, "--request", request); got.code != 0 {
		t.Errorf("a move with no reference is recorded, not refused: %s", got.golden())
	}
}
