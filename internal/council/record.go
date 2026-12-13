package council

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

// errList collects defect lines in the order they are found.
type errList struct {
	items []string
}

func (e *errList) add(format string, args ...any) {
	e.items = append(e.items, fmt.Sprintf(format, args...))
}

func asObject(v any) *pyjson.Object {
	o, _ := v.(*pyjson.Object)
	return o
}

// strField is str_field: the string under key, or "".
func strField(v any, key string) string {
	if o, ok := v.(*pyjson.Object); ok {
		if s, isStr := o.Value(key).(string); isStr {
			return s
		}
	}
	return ""
}

// isPresent is is_present: the key exists and is not null.
func isPresent(v any, key string) bool {
	o, ok := v.(*pyjson.Object)
	return ok && o.Value(key) != nil
}

func isList(v any) bool {
	_, ok := v.([]any)
	return ok
}

// canonical is canonical(): compact JSON with keys sorted at every depth and
// non-ASCII text left as is.
func canonical(v any) string {
	switch x := pyjson.Deep(v).(type) {
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = canonical(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *pyjson.Object:
		keys := x.Keys()
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = pyjson.Dumps(k, scalarOptions) + ":" + canonical(x.Value(k))
		}
		return "{" + strings.Join(parts, ",") + "}"
	default:
		return pyjson.Dumps(x, scalarOptions)
	}
}

var scalarOptions = pyjson.Options{Indent: -1}

// DigestValue is digest_value: sha256: and the hash of the canonical form.
func DigestValue(v any) string {
	sum := sha256.Sum256([]byte(canonical(v)))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// RequestDigest is request_digest: the digest of a request without its
// top-level packetDigest.
func RequestDigest(request any) string {
	if o, ok := request.(*pyjson.Object); ok {
		projection := o.Copy()
		projection.Delete("packetDigest")
		return DigestValue(projection)
	}
	return DigestValue(request)
}

// findForbiddenToken is find_forbidden_token: the first authority token found
// in any string value of v.
func findForbiddenToken(v any) string {
	switch x := v.(type) {
	case string:
		for _, token := range forbiddenTokens {
			if strings.Contains(x, token) {
				return token
			}
		}
	case []any:
		for _, item := range x {
			if hit := findForbiddenToken(item); hit != "" {
				return hit
			}
		}
	case *pyjson.Object:
		for _, k := range x.Keys() {
			if hit := findForbiddenToken(x.Value(k)); hit != "" {
				return hit
			}
		}
	}
	return ""
}

// seatsOf is seats_of: the record's seats, with an empty object for any seat
// that is not an object.
func seatsOf(record any) []*pyjson.Object {
	o, ok := record.(*pyjson.Object)
	if !ok {
		return nil
	}
	list, isArr := o.Value("seats").([]any)
	if !isArr {
		return nil
	}
	out := make([]*pyjson.Object, len(list))
	for i, item := range list {
		if so, isObj := item.(*pyjson.Object); isObj {
			out[i] = so
		} else {
			out[i] = pyjson.NewObject()
		}
	}
	return out
}

func adjudicationOf(record any) *pyjson.Object {
	o, ok := record.(*pyjson.Object)
	if !ok {
		return nil
	}
	return asObject(o.Value("adjudication"))
}

func challengingSeatFailed(record any) bool {
	for _, s := range seatsOf(record) {
		if strField(s, "side") == "CHALLENGING" && strField(s, "status") != "RETURNED" {
			return true
		}
	}
	return false
}

func adjudicationBlocksSupport(adjudication *pyjson.Object) bool {
	p0 := false
	if findings, ok := adjudication.Value("findings").([]any); ok {
		for _, f := range findings {
			if strField(f, "tier") == "P0" {
				p0 = true
			}
		}
	}
	missing := false
	if trace, ok := adjudication.Value("requirementTrace").([]any); ok {
		for _, r := range trace {
			if strField(r, "status") == "MISSING" {
				missing = true
			}
		}
	}
	return p0 || missing
}

func validateChallengingScores(seat *pyjson.Object, label string, errs *errList) {
	if pos, ok := seat.Value("position").(string); !ok || (pos != "SUPPORTED" && pos != "REVISE" && pos != "UNRESOLVED") {
		errs.add("$.seats %s CHALLENGING seat needs position SUPPORTED|REVISE|UNRESOLVED", label)
	}
	if score, ok := seat.Value("score").(int64); !ok || score < 1 || score > 10 {
		errs.add("$.seats %s CHALLENGING seat needs an integer score 1-10", label)
	}
	scores := asObject(seat.Value("scores"))
	if scores.Len() > 0 {
		for _, k := range scores.Keys() {
			f, isNum := pyjson.Float(scores.Value(k))
			if !isNum || f < 1.0 || f > 10.0 {
				errs.add("$.seats %s scores must each be a number 1-10", label)
				break
			}
		}
	} else {
		errs.add("$.seats %s CHALLENGING seat needs per-dimension scores", label)
	}
}

func validateSeats(record any, mode string, errs *errList) {
	seats := seatsOf(record)
	lenses := map[string]bool{}
	cards := map[[2]string]bool{}
	var helpful, challenging []string
	for _, seat := range seats {
		lens := strings.TrimSpace(strField(seat, "lens"))
		side := strField(seat, "side")
		stance := strField(seat, "stance")
		status := strField(seat, "status")
		label := lens
		if label == "" {
			label = "<no lens>"
		}
		if seat.Value("isolated") != true {
			errs.add("$.seats %s must be isolated", label)
		}
		if lens == "" {
			errs.add("$.seats every seat needs a lens id")
		} else {
			if lenses[lens] {
				errs.add("$.seats lens %s is used by more than one seat", lens)
			}
			lenses[lens] = true
			card := lens
			if _, after, found := strings.Cut(lens, "/"); found {
				card = after
			}
			if cards[[2]string{side, card}] {
				errs.add("$.seats card %s appears more than once on the %s side", card, side)
			}
			cards[[2]string{side, card}] = true
			if stance != "" && !strings.HasPrefix(lens, stance+"/") {
				errs.add("$.seats lens %s does not start with its stance %s/", lens, stance)
			}
		}
		switch side {
		case "HELPFUL":
			helpful = append(helpful, stance)
			if !contains(helpfulStances, stance) {
				errs.add("$.seats %s stance %s is not a HELPFUL stance", label, stance)
			}
			for _, key := range []string{"position", "score", "scores"} {
				if isPresent(seat, key) {
					errs.add("$.seats %s is HELPFUL and must not carry %s (advice only)", label, key)
				}
			}
		case "CHALLENGING":
			challenging = append(challenging, stance)
			if !contains(challengingStances, stance) {
				errs.add("$.seats %s stance %s is not a CHALLENGING stance", label, stance)
			}
			if status == "RETURNED" {
				validateChallengingScores(seat, label, errs)
			}
		default:
			errs.add("$.seats %s side must be HELPFUL or CHALLENGING", label)
		}
		if status == "RETURNED" {
			if !isList(seat.Value("requirementTrace")) {
				errs.add("$.seats %s RETURNED seat needs requirementTrace", label)
			}
			if asObject(seat.Value("framingCheck")) == nil {
				errs.add("$.seats %s RETURNED seat needs framingCheck", label)
			}
		} else if status != "FAILED" {
			errs.add("$.seats %s status must be RETURNED or FAILED", label)
		}
	}
	var total int
	var helpfulAllowed, challengingAllowed []string
	switch mode {
	case "DECISION_CHALLENGE":
		total, helpfulAllowed, challengingAllowed = 6, helpfulStances, challengingStances
	case "BLOCKER_CONSULT":
		total, helpfulAllowed, challengingAllowed = 3, blockerHelpful, blockerChallenging
	default:
		return
	}
	if len(seats) != total {
		errs.add("$.seats %s needs exactly %d seats, found %d", mode, total, len(seats))
	}
	for _, side := range []struct {
		name    string
		stances []string
		allowed []string
	}{
		{"HELPFUL", helpful, helpfulAllowed},
		{"CHALLENGING", challenging, challengingAllowed},
	} {
		distinct := map[string]bool{}
		for _, s := range side.stances {
			distinct[s] = true
		}
		if len(distinct) != len(side.stances) {
			errs.add("$.seats %s seats need distinct stances", side.name)
		}
		for _, want := range side.allowed {
			if !distinct[want] {
				errs.add("$.seats %s is missing the %s stance %s", mode, side.name, want)
			}
		}
		if len(side.stances) != len(side.allowed) {
			errs.add("$.seats %s needs exactly %d %s seats, found %d", mode, len(side.allowed), side.name, len(side.stances))
		}
	}
}

func validateAdjudicationFindings(record any, adjudication *pyjson.Object, errs *errList) {
	lenses := map[string]bool{}
	for _, s := range seatsOf(record) {
		lenses[strField(s, "lens")] = true
	}
	rulings, _ := adjudication.Value("findingRulings").([]any)
	ruled := map[string]bool{}
	for _, r := range rulings {
		ruled[strField(r, "findingId")] = true
	}
	merged, _ := adjudication.Value("findings").([]any)
	for _, finding := range merged {
		fid := strField(finding, "findingId")
		if !ruled[fid] {
			errs.add("$.adjudication.findingRulings missing ruling for %s", fid)
		}
		var raised []any
		if fo, ok := finding.(*pyjson.Object); ok {
			raised, _ = fo.Value("raisedBy").([]any)
		}
		if len(raised) == 0 {
			errs.add("$.adjudication.findings %s needs raisedBy seat lenses", fid)
		}
		for _, lens := range raised {
			if s, isStr := lens.(string); isStr && !lenses[s] {
				errs.add("$.adjudication.findings %s raisedBy %s is not a seat in this record", fid, s)
			}
		}
	}
}

func validateAdjudicationAndOutcome(record any, mode string, errs *errList) {
	adjudication := adjudicationOf(record)
	var verdictValue *string
	forcedRevise := false
	triple, modeKnown := outcomes[mode]
	if adjudication != nil {
		verdict := strField(adjudication, "verdict")
		verdictValue = &verdict
		if modeKnown && verdict != triple[0] && verdict != triple[1] && verdict != triple[2] {
			errs.add("$.adjudication.verdict is invalid for %s", mode)
		}
		ruledBy := strField(adjudication, "ruledBy")
		override := isPresent(adjudication, "userOverride")
		switch ruledBy {
		case "ADJUDICATOR":
			if override {
				errs.add("$.adjudication.userOverride requires ruledBy USER")
			}
		case "USER":
			if !override {
				errs.add("$.adjudication ruledBy USER requires userOverride")
			}
		default:
			errs.add("$.adjudication.ruledBy must be ADJUDICATOR or USER")
		}
		if ruledBy != "USER" && adjudicationBlocksSupport(adjudication) {
			forcedRevise = true
			if modeKnown && verdict == triple[0] {
				errs.add("$.adjudication.verdict %s conflicts with a merged P0 finding or a MISSING requirement; the verdict must be %s", triple[0], triple[1])
			}
		}
		validateAdjudicationFindings(record, adjudication, errs)
	}
	expected, ok := DecideVerdict(mode, challengingSeatFailed(record), verdictValue, forcedRevise)
	if ok {
		outcome := strField(record, "outcome")
		inAllowed := outcome == triple[0] || outcome == triple[1] || outcome == triple[2]
		if outcome != expected && modeKnown && inAllowed {
			errs.add("$.outcome %s does not follow the verdict rule (expected %s)", outcome, expected)
		}
	}
}

// ValidateRecordFields is validate_record_fields: the defects of a Council
// record beyond what the schema checks. request is nil when none was given.
func ValidateRecordFields(record, request *pyjson.Object) []string {
	errs := &errList{}
	mode := strField(record, "mode")
	if mode == "PACKET_ONLY" {
		errs.add("$.mode PACKET_ONLY cannot produce a CouncilRecord")
	}
	computed := ""
	if request != nil {
		computed = RequestDigest(request)
		if !pyjson.Equal(record.Value("requestId"), request.Value("requestId")) {
			errs.add("$.requestId does not match request")
		}
		if !pyjson.Equal(record.Value("mode"), request.Value("mode")) {
			errs.add("$.mode does not match request")
		}
		if !pyjson.Equal(request.Value("packetDigest"), computed) {
			errs.add("$.packetDigest does not match request content")
		}
		if !pyjson.Equal(record.Value("packetDigest"), computed) {
			errs.add("$.packetDigest does not match computed request digest")
		}
		if !pyjson.Equal(record.Value("sourceRevision"), request.Value("sourceRevision")) {
			errs.add("$.sourceRevision does not match request")
		}
		if !pyjson.Equal(record.Value("round"), request.Value("round")) {
			errs.add("$.round does not match request")
		}
	}
	if record.Has("round") {
		if r, ok := record.Value("round").(int64); !ok || (r != 1 && r != 2) {
			errs.add("$.round must be 1 or 2")
		}
	}
	if triple, ok := outcomes[mode]; ok {
		outcome, isStr := record.Value("outcome").(string)
		if !isStr || (outcome != triple[0] && outcome != triple[1] && outcome != triple[2]) {
			errs.add("$.outcome is invalid for %s", mode)
		}
	}
	if token := findForbiddenToken(record); token != "" {
		errs.add("$ contains forbidden authority token %s", token)
	}
	integrity := asObject(record.Value("integrity"))
	digestFlag := integrity.Value("digestVerified") == true
	digestOK := request != nil &&
		pyjson.Equal(request.Value("packetDigest"), computed) &&
		pyjson.Equal(record.Value("packetDigest"), computed)
	if request == nil {
		errs.add("$.request is required to verify packet digest")
	}
	if !digestFlag {
		errs.add("$.integrity.digestVerified must be true")
	} else if !digestOK {
		errs.add("$.integrity.digestVerified cannot be accepted without a matching request digest")
	}
	if integrity.Value("mutationDetected") == true {
		errs.add("$.integrity.mutationDetected invalidates review")
	}
	validateSeats(record, mode, errs)
	validateAdjudicationAndOutcome(record, mode, errs)
	return errs.items
}
