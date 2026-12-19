package council

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// DEBATE is the Council mode in which seats that still disagree after the
// blind round answer each other. Go owns everything a model must not decide:
// which seats clash, which moves count, the leading option, the caps on the
// outcome and the dissents. The seats and the adjudicator run in other tools.
const (
	debateMode          = "DEBATE"
	debateSchemaV1      = "council-debate-v1"
	debateSchemaVersion = "council-debate-v2"
	cruxSpread          = 3
	cruxMax             = 2
	doorSpread          = 4
	evidenceMinRunes    = 12
	debateMinCards      = 4
)

var chairIDRE = regexp.MustCompile(`^C[0-9]+$`)

// debateOutcomes are ranked: a cap or a verdict can only lower the outcome.
var debateOutcomes = []string{"UNRESOLVED", "RESHAPE", "GO_WITH_CONDITIONS", "GO"}

type debateOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type debateSeat struct {
	Lens      string `json:"lens"`
	Stance    string `json:"stance"`
	Side      string `json:"side"`
	Model     string `json:"model,omitempty"`
	Transport string `json:"transport,omitempty"`
	Status    string `json:"status"`
}

type optionView struct {
	Score    int    `json:"score"`
	RuinRisk string `json:"ruinRisk"`
	Door     string `json:"door"`
}

type debateCard struct {
	Lens         string                `json:"lens"`
	Thesis       string                `json:"thesis"`
	CheapestTest string                `json:"cheapestTest"`
	Options      map[string]optionView `json:"options"`
}

type debateCrux struct {
	Kind     string `json:"kind"`
	Option   string `json:"option"`
	Spread   int    `json:"spread"`
	High     string `json:"high"`
	Low      string `json:"low"`
	Question string `json:"question"`
}

type cruxSet struct {
	FalseUnanimity bool         `json:"falseUnanimity"`
	Cruxes         []debateCrux `json:"cruxes"`
	Continuing     []string     `json:"continuing"`
}

type debateConcession struct {
	Lens  string `json:"lens"`
	Point string `json:"point"`
}

const (
	refPacket = "PACKET"
	refChair  = "CHAIR"
)

// evidenceRef is the typed reference of a move: a packet pointer or a chair note id.
type evidenceRef struct {
	Kind    string `json:"kind"`
	Pointer string `json:"pointer,omitempty"`
	ID      string `json:"id,omitempty"`
}

type debateMove struct {
	Option   string       `json:"option"`
	From     int          `json:"from"`
	To       int          `json:"to"`
	Ref      *evidenceRef `json:"ref,omitempty"`
	Evidence string       `json:"evidence"`
}

type debateReply struct {
	Lens              string            `json:"lens"`
	DisagreesMostWith string            `json:"disagreesMostWith"`
	Rebuttal          string            `json:"rebuttal"`
	Concedes          *debateConcession `json:"concedes,omitempty"`
	Moves             []debateMove      `json:"moves,omitempty"`
	ConditionsForYes  []string          `json:"conditionsForYes,omitempty"`
}

type debateExchange struct {
	Round   int           `json:"round"`
	Replies []debateReply `json:"replies"`
}

type chairNote struct {
	ID         string `json:"id,omitempty"`
	AfterRound int    `json:"afterRound"`
	Text       string `json:"text"`
}

type debateMitigation struct {
	Option     string `json:"option"`
	Lens       string `json:"lens"`
	Mitigation string `json:"mitigation"`
}

type debateAdjudication struct {
	Verdict     string             `json:"verdict"`
	Resolution  string             `json:"resolution"`
	Mitigations []debateMitigation `json:"mitigations,omitempty"`
}

type debateIntegrity struct {
	DigestVerified   bool `json:"digestVerified"`
	MutationDetected bool `json:"mutationDetected"`
}

type rejectedMove struct {
	Round  int    `json:"round"`
	Lens   string `json:"lens"`
	Option string `json:"option"`
	From   int    `json:"from"`
	To     int    `json:"to"`
	Reason string `json:"reason"`
}

type debateDissent struct {
	Lens    string `json:"lens"`
	Prefers string `json:"prefers"`
	Thesis  string `json:"thesis"`
}

type debateResult struct {
	SchemaVersion   string             `json:"schemaVersion,omitempty"`
	Means           map[string]float64 `json:"means"`
	Leader          string             `json:"leader"`
	Spread          int                `json:"spread"`
	Cap             string             `json:"cap"`
	CapReasons      []string           `json:"capReasons"`
	Preconditions   []string           `json:"preconditions"`
	Dissents        []debateDissent    `json:"dissents"`
	UnevidencedMove []rejectedMove     `json:"unevidencedMoves"`
	Outcome         string             `json:"outcome"`
}

type debate struct {
	SchemaVersion  string              `json:"schemaVersion"`
	Kind           string              `json:"kind"`
	DebateID       string              `json:"debateId"`
	RequestID      string              `json:"requestId"`
	Mode           string              `json:"mode"`
	PacketDigest   string              `json:"packetDigest"`
	SourceRevision string              `json:"sourceRevision"`
	Options        []debateOption      `json:"options"`
	Seats          []debateSeat        `json:"seats"`
	Cards          []debateCard        `json:"cards"`
	Cruxes         *cruxSet            `json:"cruxes,omitempty"`
	Exchanges      []debateExchange    `json:"exchanges,omitempty"`
	Chair          []chairNote         `json:"chair,omitempty"`
	Adjudication   *debateAdjudication `json:"adjudication,omitempty"`
	Result         *debateResult       `json:"result,omitempty"`
	Outcome        string              `json:"outcome,omitempty"`
	Integrity      *debateIntegrity    `json:"integrity,omitempty"`
}

func (db *debate) card(lens string) *debateCard {
	for i := range db.Cards {
		if db.Cards[i].Lens == lens {
			return &db.Cards[i]
		}
	}
	return nil
}

func (db *debate) seat(lens string) *debateSeat {
	for i := range db.Seats {
		if db.Seats[i].Lens == lens {
			return &db.Seats[i]
		}
	}
	return nil
}

func (db *debate) label(option string) string {
	for _, o := range db.Options {
		if o.ID == option {
			return o.Label
		}
	}
	return option
}

// carded are the seats that returned a complete card, in seat order.
func (db *debate) carded() []*debateCard {
	var out []*debateCard
	for _, s := range db.Seats {
		if c := db.card(s.Lens); c != nil && s.Status == "RETURNED" {
			out = append(out, c)
		}
	}
	return out
}

// topPick is the option a score set ranks first; a tie goes to the earlier option.
func (db *debate) topPick(scores map[string]int) string {
	best := ""
	for _, o := range db.Options {
		if best == "" || scores[o.ID] > scores[best] {
			best = o.ID
		}
	}
	return best
}

// ComputeCruxes names where the blind cards clash. A crux is an option whose
// scores are spread by three points or more; the two widest are kept, each
// with its highest and its lowest scorer. Cards that agree on the pick and score
// it within one point of each other are a false unanimity: the first challenging
// seat must then argue the case against the shared pick.
func ComputeCruxes(db *debate) cruxSet {
	out := cruxSet{Cruxes: []debateCrux{}, Continuing: []string{}}
	cards := db.carded()
	if len(cards) < 2 {
		return out
	}
	type span struct {
		option            string
		spread, high, low int
		highLens, lowLens string
		order             int
	}
	var spans []span
	for i, o := range db.Options {
		s := span{option: o.ID, order: i, high: -1, low: 11}
		for _, c := range cards {
			score := c.Options[o.ID].Score
			if score > s.high {
				s.high, s.highLens = score, c.Lens
			}
			if score < s.low {
				s.low, s.lowLens = score, c.Lens
			}
		}
		s.spread = s.high - s.low
		spans = append(spans, s)
	}
	picks := map[string]bool{}
	for _, c := range cards {
		picks[db.topPick(cardScores(c))] = true
	}
	pick := db.topPick(cardScores(cards[0]))
	narrow := false
	for _, s := range spans {
		if s.option == pick {
			narrow = s.spread <= 1
		}
	}
	if len(picks) == 1 && narrow {
		out.FalseUnanimity = true
		challenger := ""
		for _, c := range cards {
			if db.seat(c.Lens).Side == "CHALLENGING" {
				challenger = c.Lens
				break
			}
		}
		if challenger == "" {
			challenger = cards[len(cards)-1].Lens
		}
		defender := ""
		for _, c := range cards {
			if c.Lens != challenger && (defender == "" || c.Options[pick].Score > db.card(defender).Options[pick].Score) {
				defender = c.Lens
			}
		}
		spread := 0
		for _, s := range spans {
			if s.option == pick {
				spread = s.spread
			}
		}
		out.Cruxes = append(out.Cruxes, debateCrux{
			Kind: "FALSE_UNANIMITY", Option: pick, Spread: spread, High: defender, Low: challenger,
			Question: fmt.Sprintf("Every seat picked %s within one point. What is the strongest case against %s that no seat argued?", pick, db.label(pick)),
		})
		out.Continuing = orderLenses(db, defender, challenger)
		return out
	}
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].spread != spans[j].spread {
			return spans[i].spread > spans[j].spread
		}
		return spans[i].order < spans[j].order
	})
	var lenses []string
	for _, s := range spans {
		if s.spread < cruxSpread || len(out.Cruxes) == cruxMax {
			break
		}
		out.Cruxes = append(out.Cruxes, debateCrux{
			Kind: "SPREAD", Option: s.option, Spread: s.spread, High: s.highLens, Low: s.lowLens,
			Question: fmt.Sprintf("Why is %s a %d to %s and a %d to %s?", db.label(s.option), s.high, s.highLens, s.low, s.lowLens),
		})
		lenses = append(lenses, s.highLens, s.lowLens)
	}
	out.Continuing = orderLenses(db, lenses...)
	return out
}

func cardScores(c *debateCard) map[string]int {
	out := map[string]int{}
	for id, v := range c.Options {
		out[id] = v.Score
	}
	return out
}

// orderLenses returns the named lenses once each, in seat order.
func orderLenses(db *debate, lenses ...string) []string {
	out := []string{}
	for _, s := range db.Seats {
		if contains(lenses, s.Lens) {
			out = append(out, s.Lens)
		}
	}
	return out
}

func squash(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// requestStrings collects every string value of a request, whitespace-squashed.
func requestStrings(v any, out *[]string) {
	switch x := v.(type) {
	case string:
		*out = append(*out, squash(x))
	case []any:
		for _, item := range x {
			requestStrings(item, out)
		}
	case *pyjson.Object:
		for _, k := range x.Keys() {
			requestStrings(x.Value(k), out)
		}
	}
}

// packetItem resolves a JSON Pointer into the request. The root is not an item.
func packetItem(request *pyjson.Object, pointer string) (any, bool) {
	if request == nil || !strings.HasPrefix(pointer, "/") {
		return nil, false
	}
	var node any = request
	for _, token := range strings.Split(pointer[1:], "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		switch x := node.(type) {
		case *pyjson.Object:
			v, ok := x.Get(token)
			if !ok {
				return nil, false
			}
			node = v
		case []any:
			i, err := strconv.Atoi(token)
			if err != nil || i < 0 || i >= len(x) || strconv.Itoa(i) != token {
				return nil, false
			}
			node = x[i]
		default:
			return nil, false
		}
	}
	return node, true
}

// evidenceTexts are the texts a move's reference names; reason is set when it is missing or dangling.
func (db *debate) evidenceTexts(ref *evidenceRef, request *pyjson.Object, round int) (texts []string, reason string) {
	if ref == nil || ref.Kind == "" {
		return nil, "the move cites no typed reference, a packet pointer or a chair note id"
	}
	switch ref.Kind {
	case refPacket:
		node, ok := packetItem(request, ref.Pointer)
		if !ok {
			return nil, fmt.Sprintf("the packet reference %q is not an item of the request", ref.Pointer)
		}
		text, isString := node.(string)
		if !isString {
			return nil, fmt.Sprintf("the packet reference %q is not a single string of the request", ref.Pointer)
		}
		return []string{squash(text)}, ""
	case refChair:
		var found []chairNote
		for _, note := range db.Chair {
			if ref.ID != "" && note.ID == ref.ID {
				found = append(found, note)
			}
		}
		switch {
		case len(found) == 0:
			return nil, fmt.Sprintf("the chair note %q does not exist in the record", ref.ID)
		case len(found) > 1:
			return nil, fmt.Sprintf("the chair note id %q is not unique", ref.ID)
		case found[0].AfterRound >= round:
			return nil, fmt.Sprintf("the chair note %q was written after this round", ref.ID)
		}
		return []string{squash(found[0].Text)}, ""
	}
	return nil, fmt.Sprintf("the reference kind %q is neither PACKET nor CHAIR", ref.Kind)
}

// legacyTexts are the texts a council-debate-v1 move may quote: the whole packet and the chair notes of earlier rounds.
func (db *debate) legacyTexts(request *pyjson.Object, round int) []string {
	var corpus []string
	if request != nil {
		requestStrings(request, &corpus)
	}
	for _, note := range db.Chair {
		if note.AfterRound < round {
			corpus = append(corpus, squash(note.Text))
		}
	}
	return corpus
}

// evidenced reports whether a quote of twelve or more characters is in one of the texts.
func evidenced(quote string, corpus []string) bool {
	q := squash(quote)
	if len([]rune(q)) < evidenceMinRunes {
		return false
	}
	for _, text := range corpus {
		if strings.Contains(text, q) {
			return true
		}
	}
	return false
}

// ComputeResult applies the moves that quote the item they cite, then the caps.
func ComputeResult(db *debate, request *pyjson.Object) debateResult {
	res := debateResult{
		Means: map[string]float64{}, CapReasons: []string{}, Preconditions: []string{},
		Dissents: []debateDissent{}, UnevidencedMove: []rejectedMove{},
	}
	cards := db.carded()
	legacy := db.SchemaVersion == debateSchemaV1
	if !legacy {
		res.SchemaVersion = debateSchemaVersion
	}
	final := map[string]map[string]int{}
	for _, c := range cards {
		final[c.Lens] = cardScores(c)
	}
	for _, ex := range db.Exchanges {
		for _, reply := range ex.Replies {
			scores, ok := final[reply.Lens]
			if !ok {
				continue
			}
			for _, m := range reply.Moves {
				reason := ""
				var texts []string
				var refReason string
				if legacy {
					texts = db.legacyTexts(request, ex.Round)
				} else {
					texts, refReason = db.evidenceTexts(m.Ref, request, ex.Round)
				}
				switch {
				case scores[m.Option] != m.From:
					reason = "from does not match the seat's current score"
				case refReason != "":
					reason = refReason
				case !evidenced(m.Evidence, texts) && legacy:
					reason = "the evidence quotes neither the packet nor a chair note"
				case !evidenced(m.Evidence, texts):
					reason = "the evidence is not a quote of the item the move cites"
				}
				if reason != "" {
					res.UnevidencedMove = append(res.UnevidencedMove, rejectedMove{ex.Round, reply.Lens, m.Option, m.From, m.To, reason})
					continue
				}
				scores[m.Option] = m.To
			}
		}
	}
	totals := map[string]int{}
	for _, o := range db.Options {
		for _, c := range cards {
			totals[o.ID] += final[c.Lens][o.ID]
		}
		if len(cards) > 0 {
			res.Means[o.ID], _ = strconv.ParseFloat(strconv.FormatFloat(float64(totals[o.ID])/float64(len(cards)), 'f', 2, 64), 64)
		}
	}
	tied := false
	for _, o := range db.Options {
		switch {
		case res.Leader == "" || totals[o.ID] > totals[res.Leader]:
			res.Leader, tied = o.ID, false
		case totals[o.ID] == totals[res.Leader]:
			tied = true
		}
	}
	res.Cap = "GO"
	lower := func(to, reason string) {
		if rank(to) < rank(res.Cap) {
			res.Cap = to
		}
		res.CapReasons = append(res.CapReasons, reason)
	}
	if tied || len(cards) == 0 {
		res.Leader = ""
		lower("UNRESOLVED", "no option leads: the top mean scores are tied")
	}
	for _, s := range db.Seats {
		if s.Side == "CHALLENGING" && s.Status != "RETURNED" {
			lower("UNRESOLVED", "challenging seat "+s.Lens+" did not return")
		}
	}
	if res.Leader != "" {
		high, low, lowLens := 0, 11, ""
		oneWay := false
		for _, c := range cards {
			score := final[c.Lens][res.Leader]
			if score > high {
				high = score
			}
			if score < low {
				low, lowLens = score, c.Lens
			}
			view := c.Options[res.Leader]
			if view.Door == "ONE_WAY" {
				oneWay = true
			}
			if view.RuinRisk == "LIKELY" {
				mitigation := ""
				if db.Adjudication != nil {
					for _, m := range db.Adjudication.Mitigations {
						if m.Option == res.Leader && m.Lens == c.Lens && strings.TrimSpace(m.Mitigation) != "" {
							mitigation = m.Mitigation
						}
					}
				}
				if mitigation == "" {
					lower("RESHAPE", c.Lens+" rates ruin likely on "+res.Leader+" and no mitigation answers it")
				} else {
					lower("GO_WITH_CONDITIONS", c.Lens+" rates ruin likely on "+res.Leader+"; the mitigation is a precondition")
					res.Preconditions = append(res.Preconditions, mitigation)
				}
			}
			own := final[c.Lens]
			if prefers := db.topPick(own); own[prefers] > own[res.Leader] {
				res.Dissents = append(res.Dissents, debateDissent{c.Lens, prefers, c.Thesis})
			}
		}
		res.Spread = high - low
		if oneWay && res.Spread >= doorSpread {
			lower("GO_WITH_CONDITIONS", fmt.Sprintf("%s is a one-way door and its scores are spread by %d", res.Leader, res.Spread))
			if test := strings.TrimSpace(db.card(lowLens).CheapestTest); test != "" {
				res.Preconditions = append(res.Preconditions, test)
			}
		}
	}
	res.Outcome = "UNRESOLVED"
	if db.Adjudication != nil && rank(db.Adjudication.Verdict) > 0 {
		res.Outcome = db.Adjudication.Verdict
		if rank(res.Cap) < rank(res.Outcome) {
			res.Outcome = res.Cap
		}
	}
	return res
}

func rank(outcome string) int {
	for i, o := range debateOutcomes {
		if o == outcome {
			return i
		}
	}
	return -1
}

// ValidateDebate is the defects of a debate record beyond its schema. request
// is nil when none was given, which is itself a defect.
func ValidateDebate(db *debate, request *pyjson.Object) []string {
	errs := &errList{}
	if request == nil {
		errs.add("$.request is required to verify the packet digest")
	} else {
		computed := RequestDigest(request)
		if strField(request, "mode") != debateMode {
			errs.add("$.mode of the request must be DEBATE")
		}
		if db.RequestID != strField(request, "requestId") {
			errs.add("$.requestId does not match request")
		}
		if db.SourceRevision != strField(request, "sourceRevision") {
			errs.add("$.sourceRevision does not match request")
		}
		if strField(request, "packetDigest") != computed || db.PacketDigest != computed {
			errs.add("$.packetDigest does not match computed request digest")
		}
		var asked []debateOption
		_ = json.Unmarshal([]byte(pyjson.Dumps(request.Value("options"), pyjson.Default)), &asked)
		if fmt.Sprint(asked) != fmt.Sprint(db.Options) {
			errs.add("$.options does not match the options of the request")
		}
	}
	if db.Integrity == nil || !db.Integrity.DigestVerified {
		errs.add("$.integrity.digestVerified must be true")
	}
	if db.Integrity != nil && db.Integrity.MutationDetected {
		errs.add("$.integrity.mutationDetected invalidates the debate")
	}
	if n := len(db.Options); n < 2 || n > 5 {
		errs.add("$.options needs two to five options, found %d", n)
	}
	ids := map[string]bool{}
	for _, o := range db.Options {
		if ids[o.ID] {
			errs.add("$.options repeats %s", o.ID)
		}
		ids[o.ID] = true
	}
	var helpful, challenging []string
	seen := map[string]bool{}
	for _, s := range db.Seats {
		if seen[s.Lens] {
			errs.add("$.seats repeats lens %s", s.Lens)
		}
		seen[s.Lens] = true
		if !strings.HasPrefix(s.Lens, s.Stance+"/") {
			errs.add("$.seats lens %s does not start with its stance %s/", s.Lens, s.Stance)
		}
		switch {
		case s.Side == "HELPFUL" && contains(helpfulStances, s.Stance):
			helpful = append(helpful, s.Stance)
		case s.Side == "CHALLENGING" && contains(challengingStances, s.Stance):
			challenging = append(challenging, s.Stance)
		default:
			errs.add("$.seats %s has stance %s on the wrong side %s", s.Lens, s.Stance, s.Side)
		}
		if s.Status == "RETURNED" && db.card(s.Lens) == nil {
			errs.add("$.cards has no card for returned seat %s", s.Lens)
		}
	}
	sort.Strings(helpful)
	sort.Strings(challenging)
	wantHelpful := append([]string(nil), helpfulStances...)
	wantChallenging := append([]string(nil), challengingStances...)
	sort.Strings(wantHelpful)
	sort.Strings(wantChallenging)
	if fmt.Sprint(helpful) != fmt.Sprint(wantHelpful) || fmt.Sprint(challenging) != fmt.Sprint(wantChallenging) {
		errs.add("$.seats needs one seat per stance: three helpful and three challenging")
	}
	for _, c := range db.Cards {
		s := db.seat(c.Lens)
		if s == nil || s.Status != "RETURNED" {
			errs.add("$.cards %s is not a returned seat of this debate", c.Lens)
		}
		if len(c.Options) != len(db.Options) {
			errs.add("$.cards %s must score every option exactly once", c.Lens)
		}
		for _, id := range sortedKeys(c.Options) {
			view := c.Options[id]
			if !ids[id] {
				errs.add("$.cards %s scores unknown option %s", c.Lens, id)
			}
			if view.Score < 1 || view.Score > 10 {
				errs.add("$.cards %s option %s score must be 1 to 10", c.Lens, id)
			}
			if !contains([]string{"NONE", "POSSIBLE", "LIKELY"}, view.RuinRisk) || !contains([]string{"ONE_WAY", "TWO_WAY"}, view.Door) {
				errs.add("$.cards %s option %s needs ruinRisk NONE, POSSIBLE or LIKELY and door ONE_WAY or TWO_WAY", c.Lens, id)
			}
		}
	}
	if len(db.carded()) < debateMinCards {
		errs.add("$.cards DEGRADED: fewer than %d seats returned a card; a degraded debate writes no record", debateMinCards)
	}
	want := ComputeCruxes(db)
	if db.Cruxes == nil || !sameJSON(*db.Cruxes, want) {
		errs.add("$.cruxes does not match the cruxes computed from the cards")
	}
	if len(db.Exchanges) > 2 {
		errs.add("$.exchanges allows at most two exchange rounds")
	}
	for i, ex := range db.Exchanges {
		if ex.Round != i+2 {
			errs.add("$.exchanges[%d].round must be %d", i, i+2)
		}
		replied := map[string]bool{}
		for _, r := range ex.Replies {
			if !contains(want.Continuing, r.Lens) {
				errs.add("$.exchanges round %d reply from %s, which is not a continuing seat", ex.Round, r.Lens)
			}
			if replied[r.Lens] {
				errs.add("$.exchanges round %d has two replies from %s", ex.Round, r.Lens)
			}
			replied[r.Lens] = true
			if r.DisagreesMostWith == r.Lens || db.card(r.DisagreesMostWith) == nil {
				errs.add("$.exchanges round %d %s disagreesMostWith must name another seat's card", ex.Round, r.Lens)
			}
			if r.Concedes != nil && (r.Concedes.Lens == r.Lens || db.card(r.Concedes.Lens) == nil) {
				errs.add("$.exchanges round %d %s concedes must name another seat's card", ex.Round, r.Lens)
			}
			for _, m := range r.Moves {
				if !ids[m.Option] {
					errs.add("$.exchanges round %d %s moves unknown option %s", ex.Round, r.Lens, m.Option)
				}
			}
		}
	}
	chairIDs := map[string]bool{}
	for _, note := range db.Chair {
		if note.AfterRound < 1 || note.AfterRound > len(db.Exchanges)+1 {
			errs.add("$.chair afterRound %d is not a round of this debate", note.AfterRound)
		}
		if note.ID == "" {
			continue
		}
		if !chairIDRE.MatchString(note.ID) {
			errs.add("$.chair id %s must look like C1", note.ID)
		}
		if chairIDs[note.ID] {
			errs.add("$.chair repeats id %s", note.ID)
		}
		chairIDs[note.ID] = true
	}
	if db.Adjudication == nil {
		errs.add("$.adjudication is required")
	}
	result := ComputeResult(db, request)
	if db.Result == nil || !sameJSON(*db.Result, result) {
		errs.add("$.result does not match the result computed from the cards, moves and caps")
	}
	if db.Outcome != result.Outcome {
		errs.add("$.outcome %s does not follow the caps (expected %s)", db.Outcome, result.Outcome)
	}
	return errs.items
}

func sameJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// DebateEvents is the debate as an ordered event list. A record that has only
// grown since the last call yields the earlier events unchanged as a prefix,
// so a viewer can follow a debate by re-reading it and keeping its position.
func DebateEvents(db *debate, request *pyjson.Object) []map[string]any {
	var events []map[string]any
	emit := func(kind string, body map[string]any) {
		body["seq"] = len(events) + 1
		body["type"] = kind
		body["debateId"] = db.DebateID
		events = append(events, body)
	}
	seats := []map[string]any{}
	for _, s := range db.Seats {
		seats = append(seats, map[string]any{"lens": s.Lens, "stance": s.Stance, "side": s.Side, "status": s.Status})
	}
	emit("debate.opened", map[string]any{"options": db.Options, "seats": seats})
	emit("round.started", map[string]any{"round": 1, "kind": "BLIND"})
	for _, c := range db.carded() {
		emit("seat.card", map[string]any{"round": 1, "lens": c.Lens, "thesis": c.Thesis, "cheapestTest": c.CheapestTest, "options": c.Options})
	}
	if db.Cruxes == nil {
		return events
	}
	for _, c := range db.Cruxes.Cruxes {
		emit("crux.opened", map[string]any{"kind": c.Kind, "option": c.Option, "spread": c.Spread, "high": c.High, "low": c.Low, "question": c.Question})
	}
	notes := func(after int) {
		for _, n := range db.Chair {
			if n.AfterRound == after {
				body := map[string]any{"afterRound": after, "text": n.Text}
				if n.ID != "" {
					body["id"] = n.ID
				}
				emit("chair.note", body)
			}
		}
	}
	notes(1)
	rejected := map[string]string{}
	for _, r := range ComputeResult(db, request).UnevidencedMove {
		rejected[fmt.Sprintf("%d|%s|%s|%d|%d", r.Round, r.Lens, r.Option, r.From, r.To)] = r.Reason
	}
	for _, ex := range db.Exchanges {
		emit("round.started", map[string]any{"round": ex.Round, "kind": "EXCHANGE", "seats": db.Cruxes.Continuing})
		for _, r := range ex.Replies {
			emit("seat.rebuttal", map[string]any{"round": ex.Round, "lens": r.Lens, "to": r.DisagreesMostWith, "text": r.Rebuttal, "conditionsForYes": r.ConditionsForYes})
			if r.Concedes != nil {
				emit("seat.conceded", map[string]any{"round": ex.Round, "lens": r.Lens, "to": r.Concedes.Lens, "point": r.Concedes.Point})
			}
			for _, m := range r.Moves {
				reason, bad := rejected[fmt.Sprintf("%d|%s|%s|%d|%d", ex.Round, r.Lens, m.Option, m.From, m.To)]
				body := map[string]any{"round": ex.Round, "lens": r.Lens, "option": m.Option, "from": m.From, "to": m.To, "evidence": m.Evidence, "counted": !bad}
				if m.Ref != nil {
					body["ref"] = m.Ref
				}
				if bad {
					body["reason"] = reason
				}
				emit("seat.moved", body)
			}
		}
		notes(ex.Round)
	}
	if db.Adjudication != nil {
		res := ComputeResult(db, request)
		emit("verdict.ready", map[string]any{
			"verdict": db.Adjudication.Verdict, "outcome": res.Outcome, "resolution": db.Adjudication.Resolution,
			"leader": res.Leader, "means": res.Means, "spread": res.Spread, "cap": res.Cap, "capReasons": res.CapReasons,
			"preconditions": res.Preconditions, "dissents": res.Dissents,
		})
	}
	return events
}

// packetReferences lists each string of the request with the pointer a move cites it by.
func packetReferences(request *pyjson.Object) string {
	var lines []string
	var walk func(v any, pointer string)
	walk = func(v any, pointer string) {
		switch x := v.(type) {
		case string:
			text := []rune(squash(x))
			if len(text) > 60 {
				text = append(text[:60], '…')
			}
			lines = append(lines, fmt.Sprintf("%s  %q", pointer, string(text)))
		case []any:
			for i, item := range x {
				walk(item, pointer+"/"+strconv.Itoa(i))
			}
		case *pyjson.Object:
			for _, k := range x.Keys() {
				walk(x.Value(k), pointer+"/"+strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1"))
			}
		}
	}
	walk(request, "")
	return strings.Join(lines, "\n")
}

// BuildDebatePayload is what a continuing seat reads in an exchange round: the
// same packet, the stance, role card and rubric of its round-1 payload, its own card, the cruxes, the other seats' cards by lens (never
// by model), the earlier exchange and the chair's notes.
func BuildDebatePayload(instructions, packetText, seatPayload string, db *debate, lens string, round int, request *pyjson.Object) string {
	show := func(v any) string {
		b, _ := json.MarshalIndent(v, "", "  ")
		return string(b)
	}
	var others []*debateCard
	for _, c := range db.carded() {
		if c.Lens != lens {
			others = append(others, c)
		}
	}
	blocks := []struct{ name, body string }{
		{"SEAT INSTRUCTIONS", strings.TrimSpace(instructions)},
		{"PACKET", strings.TrimSpace(packetText)},
	}
	if request != nil {
		if refs := packetReferences(request); refs != "" {
			blocks = append(blocks, struct{ name, body string }{"PACKET REFERENCES", refs})
		}
	}
	blocks = append(blocks, []struct{ name, body string }{
		{"STANCE", firstSection(payloadSections(seatPayload), "STANCE")},
		{"ROLE CARD", firstSection(payloadSections(seatPayload), "ROLE CARD")},
		{"RUBRIC", firstSection(payloadSections(seatPayload), "RUBRIC")},
		{"YOUR CARD", "LENS: " + lens + "\nROUND: " + strconv.Itoa(round) + "\n\n" + show(db.card(lens))},
		{"CRUXES", show(db.Cruxes)},
		{"OTHER CARDS", show(others)},
	}...)
	var earlier []debateExchange
	for _, ex := range db.Exchanges {
		if ex.Round < round {
			earlier = append(earlier, ex)
		}
	}
	if len(earlier) > 0 {
		blocks = append(blocks, struct{ name, body string }{"EARLIER EXCHANGE", show(earlier)})
	}
	var notes []chairNote
	for _, n := range db.Chair {
		if n.AfterRound < round {
			notes = append(notes, n)
		}
	}
	if len(notes) > 0 {
		blocks = append(blocks, struct{ name, body string }{"CHAIR", show(notes)})
	}
	parts := make([]string, len(blocks))
	for i, b := range blocks {
		parts[i] = "=== " + b.name + " ===\n" + b.body
	}
	return strings.Join(parts, "\n\n") + "\n"
}

// readDebate reads a debate file twice: as a generic value for the schema and
// as the typed record for the computation.
func (d *Deps) readDebate(path string) (*debate, *pyjson.Object, error) {
	value, err := d.readJSON(path)
	if err != nil {
		return nil, nil, err
	}
	obj, ok := value.(*pyjson.Object)
	if !ok {
		return nil, nil, fmt.Errorf("%s is not a JSON object", path)
	}
	db := &debate{}
	if err := json.Unmarshal([]byte(pyjson.Dumps(obj, pyjson.Options{Indent: -1})), db); err != nil {
		return nil, nil, fmt.Errorf("%s: %s", path, err)
	}
	return db, obj, nil
}

// debateArgs reads "<debate.json> [--request <req.json>]" and loads both.
func (d *Deps) debateArgs(usage string, args []string) (db *debate, obj, request *pyjson.Object, code int) {
	debatePath, requestPath := "", ""
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--request" && i+1 < len(args):
			i++
			requestPath = args[i]
		case debatePath == "" && !strings.HasPrefix(args[i], "--"):
			debatePath = args[i]
		default:
			return nil, nil, nil, d.usageError(usage)
		}
	}
	if debatePath == "" {
		return nil, nil, nil, d.usageError(usage)
	}
	db, obj, err := d.readDebate(debatePath)
	if err != nil {
		return nil, nil, nil, d.usageError(err.Error())
	}
	if requestPath != "" {
		value, rerr := d.readJSON(requestPath)
		if rerr != nil {
			return nil, nil, nil, d.usageError(rerr.Error())
		}
		if request, _ = value.(*pyjson.Object); request == nil {
			return nil, nil, nil, d.usageError("request is not a JSON object")
		}
	}
	return db, obj, request, 0
}

func (d *Deps) printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Fprintln(d.Stdout, string(b))
}

func (d *Deps) cmdCruxes(args []string) int {
	db, _, _, code := d.debateArgs("usage: legion council cruxes <debate.json>", args)
	if db == nil {
		return code
	}
	d.printJSON(ComputeCruxes(db))
	return 0
}

func (d *Deps) cmdDebateResult(args []string) int {
	db, _, request, code := d.debateArgs("usage: legion council debate-result <debate.json> --request <req.json>", args)
	if db == nil {
		return code
	}
	if request == nil {
		return d.usageError("--request is required: a move counts only when it quotes the packet item or chair note it cites")
	}
	typed := *db
	typed.SchemaVersion = debateSchemaVersion
	d.printJSON(ComputeResult(&typed, request))
	return 0
}

func (d *Deps) cmdDebateEvents(args []string) int {
	db, _, request, code := d.debateArgs("usage: legion council debate-events <debate.json> [--request <req.json>]", args)
	if db == nil {
		return code
	}
	for _, event := range DebateEvents(db, request) {
		line, _ := json.Marshal(event)
		fmt.Fprintln(d.Stdout, string(line))
	}
	return 0
}

func (d *Deps) cmdValidateDebate(args []string) int {
	db, obj, request, code := d.debateArgs("usage: legion council validate-debate <debate.json> --request <req.json>", args)
	if db == nil {
		return code
	}
	if db.SchemaVersion != debateSchemaV1 && db.SchemaVersion != debateSchemaVersion {
		return d.usageError(fmt.Sprintf("$.schemaVersion %q is not %s or %s", db.SchemaVersion, debateSchemaV1, debateSchemaVersion))
	}
	schema, err := d.readJSON(filepath.Join(d.pluginRoot(), "skills", "council", "lib", "schemas", db.SchemaVersion+".schema.json"))
	if err != nil {
		return d.usageError(err.Error())
	}
	errs := ValidateAgainstSchema(obj, schema)
	if token := findForbiddenToken(obj); token != "" {
		errs = append(errs, "$ contains forbidden authority token "+token)
	}
	if len(errs) == 0 {
		errs = ValidateDebate(db, request)
	}
	if len(errs) == 0 {
		if db.SchemaVersion == debateSchemaV1 {
			fmt.Fprintln(d.Stdout, "legacy record: untyped moves counted under the v1 rule")
		}
		fmt.Fprintln(d.Stdout, "PASS: Council debate is valid")
		return 0
	}
	d.printDefects("debate", errs)
	return 1
}

func (d *Deps) cmdDebatePayload(args []string) int {
	specs := []flagSpec{
		{name: "instructions", required: true},
		{name: "packet", required: true},
		{name: "seat-payload", required: true},
		{name: "debate", required: true},
		{name: "lens", required: true},
		{name: "round", required: true, choices: []string{"2", "3"}},
		{name: "request"},
		{name: "out"},
	}
	usage := "usage: legion council debate-payload [-h] --instructions INSTRUCTIONS --packet PACKET --seat-payload ROUND1_PAYLOAD --debate DEBATE --lens LENS --round {2,3} [--request REQUEST] [--out OUT]"
	values, code, done := d.parseFlags("legion council debate-payload", usage, specs, args)
	if done {
		return code
	}
	instructions, err := readText(values["instructions"])
	if err != nil {
		return d.usageError(pyError(err, values["instructions"]))
	}
	packet, err := readText(values["packet"])
	if err != nil {
		return d.usageError(pyError(err, values["packet"]))
	}
	seatPayload, err := readText(values["seat-payload"])
	if err != nil {
		return d.usageError(pyError(err, values["seat-payload"]))
	}
	if own, _ := payloadLens(payloadSections(seatPayload)); own != values["lens"] {
		return d.usageError(fmt.Sprintf("--seat-payload is the round-1 payload of %s, not of %s", own, values["lens"]))
	}
	db, _, err := d.readDebate(values["debate"])
	if err != nil {
		return d.usageError(err.Error())
	}
	if db.Cruxes == nil || !sameJSON(*db.Cruxes, ComputeCruxes(db)) {
		return d.usageError("the debate's cruxes are missing or stale; store the output of legion council cruxes first")
	}
	if !contains(db.Cruxes.Continuing, values["lens"]) {
		return d.usageError(fmt.Sprintf("%s is not a continuing seat; continuing: %s", values["lens"], strings.Join(db.Cruxes.Continuing, ", ")))
	}
	var request *pyjson.Object
	if path, has := values["request"]; has {
		value, rerr := d.readJSON(path)
		if rerr != nil {
			return d.usageError(rerr.Error())
		}
		if request, _ = value.(*pyjson.Object); request == nil {
			return d.usageError("request is not a JSON object")
		}
	}
	round, _ := strconv.Atoi(values["round"])
	payload := BuildDebatePayload(instructions, packet, seatPayload, db, values["lens"], round, request)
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
