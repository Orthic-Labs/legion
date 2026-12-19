package council

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// IDEATE is the Council mode for generating ideas together. Every seat puts
// one idea on the table blind, then every seat reads all of them and builds on
// one, challenges one and picks the two it would back. A seat never picks its
// own idea. Go counts the support and names the shortlist; the user chooses.
const (
	ideateMode          = "IDEATE"
	ideasSchemaVersion  = "council-ideas-v1"
	ideasShortlist      = 3
	ideasPicksPerSeat   = 2
	ideasMinIdeas       = 4
	ideasDiscussionKind = "DISCUSSION"
)

type idea struct {
	Lens      string `json:"lens"`
	Title     string `json:"title"`
	Pitch     string `json:"pitch"`
	FirstStep string `json:"firstStep"`
	Risk      string `json:"risk"`
}

type ideaBuild struct {
	Lens     string `json:"lens"`
	Addition string `json:"addition"`
}

type ideaChallenge struct {
	Lens     string `json:"lens"`
	Weakness string `json:"weakness"`
}

type ideaMerge struct {
	Lenses   []string `json:"lenses"`
	Combined string   `json:"combined"`
}

type ideaReply struct {
	Lens       string         `json:"lens"`
	BuildsOn   ideaBuild      `json:"buildsOn"`
	Challenges *ideaChallenge `json:"challenges,omitempty"`
	Merges     *ideaMerge     `json:"merges,omitempty"`
	Picks      []string       `json:"picks"`
}

type ideaSynthesis struct {
	Proposal string   `json:"proposal"`
	DrawsOn  []string `json:"drawsOn"`
}

type ideaStanding struct {
	Lens       string   `json:"lens"`
	Title      string   `json:"title"`
	Votes      int      `json:"votes"`
	BackedBy   []string `json:"backedBy"`
	Builds     int      `json:"builds"`
	Challenges int      `json:"challenges"`
}

type ideasResult struct {
	Standings     []ideaStanding `json:"standings"`
	Shortlist     []string       `json:"shortlist"`
	Untouched     []string       `json:"untouched"`
	RejectedPicks []string       `json:"rejectedPicks"`
}

type ideasSession struct {
	SchemaVersion  string           `json:"schemaVersion"`
	Kind           string           `json:"kind"`
	SessionID      string           `json:"sessionId"`
	RequestID      string           `json:"requestId"`
	Mode           string           `json:"mode"`
	PacketDigest   string           `json:"packetDigest"`
	SourceRevision string           `json:"sourceRevision"`
	Seats          []debateSeat     `json:"seats"`
	Ideas          []idea           `json:"ideas"`
	Discussion     []ideaReply      `json:"discussion,omitempty"`
	Chair          []chairNote      `json:"chair,omitempty"`
	Synthesis      *ideaSynthesis   `json:"synthesis,omitempty"`
	Result         *ideasResult     `json:"result,omitempty"`
	Integrity      *debateIntegrity `json:"integrity,omitempty"`
}

func (s *ideasSession) idea(lens string) *idea {
	for i := range s.Ideas {
		if s.Ideas[i].Lens == lens {
			return &s.Ideas[i]
		}
	}
	return nil
}

// ComputeIdeasResult counts, for every idea, the seats that picked it, built on
// it and challenged it. A seat's pick of its own idea, of no idea, or a third
// pick is rejected and named. The shortlist is the three ideas with the most
// votes; ties go to the idea more seats built on, then to seat order.
func ComputeIdeasResult(s *ideasSession) ideasResult {
	res := ideasResult{Standings: []ideaStanding{}, Shortlist: []string{}, Untouched: []string{}, RejectedPicks: []string{}}
	index := map[string]int{}
	for _, it := range s.Ideas {
		index[it.Lens] = len(res.Standings)
		res.Standings = append(res.Standings, ideaStanding{Lens: it.Lens, Title: it.Title, BackedBy: []string{}})
	}
	for _, r := range s.Discussion {
		counted := map[string]bool{}
		for _, pick := range r.Picks {
			i, ok := index[pick]
			switch {
			case pick == r.Lens:
				res.RejectedPicks = append(res.RejectedPicks, r.Lens+" picked its own idea")
			case !ok:
				res.RejectedPicks = append(res.RejectedPicks, r.Lens+" picked "+pick+", which put no idea on the table")
			case counted[pick]:
				res.RejectedPicks = append(res.RejectedPicks, r.Lens+" picked "+pick+" twice")
			case len(counted) == ideasPicksPerSeat:
				res.RejectedPicks = append(res.RejectedPicks, fmt.Sprintf("%s gave more than %d picks; %s is not counted", r.Lens, ideasPicksPerSeat, pick))
			default:
				counted[pick] = true
				res.Standings[i].Votes++
				res.Standings[i].BackedBy = append(res.Standings[i].BackedBy, r.Lens)
			}
		}
		if i, ok := index[r.BuildsOn.Lens]; ok && r.BuildsOn.Lens != r.Lens {
			res.Standings[i].Builds++
		}
		if r.Challenges != nil {
			if i, ok := index[r.Challenges.Lens]; ok && r.Challenges.Lens != r.Lens {
				res.Standings[i].Challenges++
			}
		}
	}
	order := make([]int, len(res.Standings))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := res.Standings[order[a]], res.Standings[order[b]]
		if x.Votes != y.Votes {
			return x.Votes > y.Votes
		}
		return x.Builds > y.Builds
	})
	for _, i := range order {
		st := res.Standings[i]
		if len(res.Shortlist) < ideasShortlist && len(s.Discussion) > 0 {
			res.Shortlist = append(res.Shortlist, st.Lens)
		}
		if st.Votes == 0 && st.Builds == 0 && st.Challenges == 0 && len(s.Discussion) > 0 {
			res.Untouched = append(res.Untouched, st.Lens)
		}
	}
	sort.Strings(res.Untouched)
	return res
}

// ValidateIdeas is the defects of an ideas record beyond its schema.
func ValidateIdeas(s *ideasSession, request *pyjson.Object) []string {
	errs := &errList{}
	if request == nil {
		errs.add("$.request is required to verify the packet digest")
	} else {
		computed := RequestDigest(request)
		if strField(request, "mode") != ideateMode {
			errs.add("$.mode of the request must be IDEATE")
		}
		if s.RequestID != strField(request, "requestId") {
			errs.add("$.requestId does not match request")
		}
		if s.SourceRevision != strField(request, "sourceRevision") {
			errs.add("$.sourceRevision does not match request")
		}
		if strField(request, "packetDigest") != computed || s.PacketDigest != computed {
			errs.add("$.packetDigest does not match computed request digest")
		}
	}
	if s.Integrity == nil || !s.Integrity.DigestVerified {
		errs.add("$.integrity.digestVerified must be true")
	}
	if s.Integrity != nil && s.Integrity.MutationDetected {
		errs.add("$.integrity.mutationDetected invalidates the session")
	}
	returned := map[string]bool{}
	for _, seat := range s.Seats {
		if returned[seat.Lens] {
			errs.add("$.seats repeats lens %s", seat.Lens)
		}
		if !strings.HasPrefix(seat.Lens, seat.Stance+"/") || !contains(seatOrder, seat.Stance) {
			errs.add("$.seats lens %s does not start with a known stance", seat.Lens)
		}
		if seat.Status == "RETURNED" {
			returned[seat.Lens] = true
			if s.idea(seat.Lens) == nil {
				errs.add("$.ideas has no idea from returned seat %s", seat.Lens)
			}
		}
	}
	seen := map[string]bool{}
	for _, it := range s.Ideas {
		if !returned[it.Lens] || seen[it.Lens] {
			errs.add("$.ideas %s must be one idea from a returned seat", it.Lens)
		}
		seen[it.Lens] = true
	}
	if len(s.Ideas) < ideasMinIdeas {
		errs.add("$.ideas DEGRADED: fewer than %d seats put an idea on the table; a degraded session writes no record", ideasMinIdeas)
	}
	replied := map[string]bool{}
	for _, r := range s.Discussion {
		if !seen[r.Lens] || replied[r.Lens] {
			errs.add("$.discussion %s must be one reply from a seat that put an idea on the table", r.Lens)
		}
		replied[r.Lens] = true
		if r.BuildsOn.Lens == r.Lens || !seen[r.BuildsOn.Lens] {
			errs.add("$.discussion %s buildsOn must name another seat's idea", r.Lens)
		}
		if r.Challenges != nil && (r.Challenges.Lens == r.Lens || !seen[r.Challenges.Lens]) {
			errs.add("$.discussion %s challenges must name another seat's idea", r.Lens)
		}
		if r.Merges != nil {
			for _, lens := range r.Merges.Lenses {
				if !seen[lens] {
					errs.add("$.discussion %s merges %s, which put no idea on the table", r.Lens, lens)
				}
			}
			if len(r.Merges.Lenses) < 2 {
				errs.add("$.discussion %s merges needs two or more ideas", r.Lens)
			}
		}
	}
	if s.Synthesis != nil {
		for _, lens := range s.Synthesis.DrawsOn {
			if !seen[lens] {
				errs.add("$.synthesis.drawsOn %s put no idea on the table", lens)
			}
		}
	}
	want := ComputeIdeasResult(s)
	if s.Result == nil || !sameJSON(*s.Result, want) {
		errs.add("$.result does not match the result computed from the ideas and the discussion")
	}
	return errs.items
}

// IdeasEvents is the session as an ordered, prefix-stable event list.
func IdeasEvents(s *ideasSession) []map[string]any {
	var events []map[string]any
	emit := func(kind string, body map[string]any) {
		body["seq"] = len(events) + 1
		body["type"] = kind
		body["sessionId"] = s.SessionID
		events = append(events, body)
	}
	seats := []map[string]any{}
	for _, seat := range s.Seats {
		seats = append(seats, map[string]any{"lens": seat.Lens, "stance": seat.Stance, "side": seat.Side, "status": seat.Status})
	}
	emit("ideas.opened", map[string]any{"seats": seats})
	emit("round.started", map[string]any{"round": 1, "kind": "BLIND"})
	for _, it := range s.Ideas {
		emit("seat.idea", map[string]any{"round": 1, "lens": it.Lens, "title": it.Title, "pitch": it.Pitch, "firstStep": it.FirstStep, "risk": it.Risk})
	}
	notes := func(after int) {
		for _, n := range s.Chair {
			if n.AfterRound == after {
				emit("chair.note", map[string]any{"afterRound": after, "text": n.Text})
			}
		}
	}
	notes(1)
	if len(s.Discussion) == 0 {
		return events
	}
	emit("round.started", map[string]any{"round": 2, "kind": ideasDiscussionKind})
	for _, r := range s.Discussion {
		emit("seat.built", map[string]any{"round": 2, "lens": r.Lens, "on": r.BuildsOn.Lens, "addition": r.BuildsOn.Addition})
		if r.Challenges != nil {
			emit("seat.challenged", map[string]any{"round": 2, "lens": r.Lens, "idea": r.Challenges.Lens, "weakness": r.Challenges.Weakness})
		}
		if r.Merges != nil {
			emit("seat.merged", map[string]any{"round": 2, "lens": r.Lens, "ideas": r.Merges.Lenses, "combined": r.Merges.Combined})
		}
		emit("seat.picked", map[string]any{"round": 2, "lens": r.Lens, "picks": r.Picks})
	}
	notes(2)
	if s.Result != nil {
		emit("shortlist.ready", map[string]any{"standings": s.Result.Standings, "shortlist": s.Result.Shortlist, "untouched": s.Result.Untouched, "rejectedPicks": s.Result.RejectedPicks})
	}
	if s.Synthesis != nil {
		emit("synthesis.ready", map[string]any{"proposal": s.Synthesis.Proposal, "drawsOn": s.Synthesis.DrawsOn})
	}
	return events
}

// BuildIdeasPayload is what a seat reads in the discussion round: the packet,
// its own stance, role card and rubric, its own idea and every other idea by lens.
func BuildIdeasPayload(instructions, packetText, seatPayload string, s *ideasSession, lens string) string {
	show := func(v any) string {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b)
	}
	var others []idea
	for _, it := range s.Ideas {
		if it.Lens != lens {
			others = append(others, it)
		}
	}
	sections := payloadSections(seatPayload)
	blocks := []struct{ name, body string }{
		{"SEAT INSTRUCTIONS", strings.TrimSpace(instructions)},
		{"PACKET", strings.TrimSpace(packetText)},
		{"STANCE", firstSection(sections, "STANCE")},
		{"ROLE CARD", firstSection(sections, "ROLE CARD")},
		{"RUBRIC", firstSection(sections, "RUBRIC")},
		{"YOUR IDEA", "LENS: " + lens + "\n\n" + show(s.idea(lens))},
		{"OTHER IDEAS", show(others)},
	}
	if len(s.Chair) > 0 {
		blocks = append(blocks, struct{ name, body string }{"CHAIR", show(s.Chair)})
	}
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = "=== " + b.name + " ===\n" + b.body
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func (d *Deps) readIdeas(path string) (*ideasSession, *pyjson.Object, error) {
	value, err := d.readJSON(path)
	if err != nil {
		return nil, nil, err
	}
	obj, ok := value.(*pyjson.Object)
	if !ok {
		return nil, nil, fmt.Errorf("%s is not a JSON object", path)
	}
	s := &ideasSession{}
	if err := json.Unmarshal([]byte(pyjson.Dumps(obj, pyjson.Options{Indent: -1})), s); err != nil {
		return nil, nil, fmt.Errorf("%s: %s", path, err)
	}
	return s, obj, nil
}

func (d *Deps) cmdIdeasResult(args []string) int {
	if len(args) != 1 {
		return d.usageError("usage: legion council ideas-result <ideas.json>")
	}
	s, _, err := d.readIdeas(args[0])
	if err != nil {
		return d.usageError(err.Error())
	}
	d.printJSON(ComputeIdeasResult(s))
	return 0
}

func (d *Deps) cmdIdeasEvents(args []string) int {
	if len(args) != 1 {
		return d.usageError("usage: legion council ideas-events <ideas.json>")
	}
	s, _, err := d.readIdeas(args[0])
	if err != nil {
		return d.usageError(err.Error())
	}
	for _, event := range IdeasEvents(s) {
		line, _ := json.Marshal(event)
		fmt.Fprintln(d.Stdout, string(line))
	}
	return 0
}

func (d *Deps) cmdValidateIdeas(args []string) int {
	usage := "usage: legion council validate-ideas <ideas.json> --request <req.json>"
	if len(args) != 3 || args[1] != "--request" {
		return d.usageError(usage)
	}
	s, obj, err := d.readIdeas(args[0])
	if err != nil {
		return d.usageError(err.Error())
	}
	value, err := d.readJSON(args[2])
	if err != nil {
		return d.usageError(err.Error())
	}
	request, _ := value.(*pyjson.Object)
	schema, err := d.readJSON(filepath.Join(d.pluginRoot(), "skills", "council", "lib", "schemas", ideasSchemaVersion+".schema.json"))
	if err != nil {
		return d.usageError(err.Error())
	}
	errs := ValidateAgainstSchema(obj, schema)
	if token := findForbiddenToken(obj); token != "" {
		errs = append(errs, "$ contains forbidden authority token "+token)
	}
	if len(errs) == 0 {
		errs = ValidateIdeas(s, request)
	}
	if len(errs) == 0 {
		fmt.Fprintln(d.Stdout, "PASS: Council ideas session is valid")
		return 0
	}
	d.printDefects("ideas", errs)
	return 1
}

func (d *Deps) cmdIdeasPayload(args []string) int {
	specs := []flagSpec{
		{name: "instructions", required: true}, {name: "packet", required: true}, {name: "seat-payload", required: true},
		{name: "ideas", required: true}, {name: "lens", required: true}, {name: "out"},
	}
	usage := "usage: legion council ideas-payload [-h] --instructions INSTRUCTIONS --packet PACKET --seat-payload ROUND1_PAYLOAD --ideas IDEAS --lens LENS [--out OUT]"
	values, code, done := d.parseFlags("legion council ideas-payload", usage, specs, args)
	if done {
		return code
	}
	texts := map[string]string{}
	for _, name := range []string{"instructions", "packet", "seat-payload"} {
		text, err := readText(values[name])
		if err != nil {
			return d.usageError(pyError(err, values[name]))
		}
		texts[name] = text
	}
	if own, _ := payloadLens(payloadSections(texts["seat-payload"])); own != values["lens"] {
		return d.usageError(fmt.Sprintf("--seat-payload is the round-1 payload of %s, not of %s", own, values["lens"]))
	}
	s, _, err := d.readIdeas(values["ideas"])
	if err != nil {
		return d.usageError(err.Error())
	}
	if s.idea(values["lens"]) == nil {
		return d.usageError(values["lens"] + " put no idea on the table, so it has no place in the discussion")
	}
	payload := BuildIdeasPayload(texts["instructions"], texts["packet"], texts["seat-payload"], s, values["lens"])
	if out, has := values["out"]; has {
		if err := writeText(out, payload); err != nil {
			fmt.Fprintf(d.Stderr, "error: %s\n", pyError(err, out))
			return 1
		}
		return 0
	}
	_, _ = io.WriteString(d.Stdout, payload)
	return 0
}
