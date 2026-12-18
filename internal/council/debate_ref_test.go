package council

import (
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
