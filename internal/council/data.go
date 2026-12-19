// Package council is the Go port of tools/council/seats.py and bin/lg-council:
// the helper commands of the Council skill. It computes the canonical request
// digest, validates Council records and external review packets, builds and
// checks the isolated seat payloads, prints the seat roster and lens mix, and
// runs the NIM streaming seat. The seats themselves run in other tools; this
// package never calls a seat model except through nim-seat.
package council

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

var (
	helpfulStances      = []string{"improvement-path", "scope-alternatives", "user-outcome"}
	challengingStances  = []string{"red-team", "security-ops", "minimize"}
	blockerHelpful      = []string{"improvement-path"}
	blockerChallenging  = []string{"red-team", "security-ops"}
	forbiddenTokens     = []string{"DECISION_SEALED", "CONTROL_PASS"}
	recordOnlyKeys      = []string{"recordId", "seats", "adjudication", "outcome", "integrity", "providerMetadata", "lane"}
	payloadSectionNames = []string{"SEAT INSTRUCTIONS", "PACKET", "STANCE", "ROLE CARD", "RUBRIC"}
	contractBoundaries  = []string{
		"changesSealedDecision",
		"changesLockedInvariant",
		"changesAcceptance",
		"expandsScope",
		"addsMaterialDependency",
		"changesPublicBehavior",
		"altersSecurity",
		"exceedsEffectClass",
	}
)

// outcomes is OUTCOMES: the supported, revise and unresolved outcome of each mode.
var outcomes = map[string][3]string{
	"DECISION_CHALLENGE": {"SUPPORTED", "REVISE", "UNRESOLVED"},
	"BLOCKER_CONSULT":    {"CONTRACT_SAFE", "AMENDMENT_REQUIRED", "INSUFFICIENT_EVIDENCE"},
}

// Seat is one entry of the roster: a model and the provider that runs it.
// The provider is recorded as the seat's transport.
type Seat struct {
	Name      string
	Model     string
	Transport string
}

var seatOrder = []string{"improvement-path", "scope-alternatives", "user-outcome", "red-team", "security-ops", "minimize"}

const (
	hostProvider    = "host"
	defaultModel    = "default"
	adjudicatorSeat = "adjudicator"
	seatsFileEnv    = "LEGION_COUNCIL_SEATS"
)

// seatProviders are the providers a seat can be assigned to. host is the
// convening host's own council-seat subagent, on the model the host gives its
// subagents; the others are the command lines of SeatCommand.
var seatProviders = []string{hostProvider, "claude", "codex", "muse", "nim"}

// hostSeat is every seat and the adjudicator until an assignment says otherwise.
var hostSeat = Seat{"Host default", defaultModel, hostProvider}

// seatMix is SEAT_MIX: for each artifact type the helpful and the challenging
// role cards, in stance order. A card of the form domain:Role takes its card
// from another domain's lens file.
var seatMix = map[string][2][3]string{
	"code":             {{"Senior Developer", "Lead Architect", "QA/Test Lead"}, {"Lead Architect", "Security/Reliability Reviewer", "Senior Developer"}},
	"plan":             {{"Implementation Lead", "Decision Reviewer", "Customer/User Lens"}, {"Risk Inversion Reviewer", "Operator", "Implementation Lead"}},
	"blogs":            {{"Editor", "SEO/Discovery Reviewer", "Brand Voice Editor"}, {"Fact Checker", "compliance-risk:Claims/Substantiation Reviewer", "Editor"}},
	"design":           {{"Interaction Designer", "Conversion UX Reviewer", "Product Designer"}, {"Visual Designer", "Accessibility Reviewer", "UX Copy Editor"}},
	"offer":            {{"Hormozi Offer Architect", "Pricing/Friction Reviewer", "Demand Skeptic"}, {"Demand Skeptic", "Proof/Claims Reviewer", "Pricing/Friction Reviewer"}},
	"launch":           {{"Product Readiness Reviewer", "GTM Lead", "Comms Reviewer"}, {"Product Readiness Reviewer", "Ops Risk Reviewer", "Analytics Reviewer"}},
	"ad":               {{"Creative Strategist", "Media Buyer", "Skeptical Buyer"}, {"Landing Page Skeptic", "Compliance Reviewer", "Media Buyer"}},
	"business-plan":    {{"Finance/Unit Economics Reviewer", "Growth/GTM Reviewer", "Market Skeptic"}, {"Risk Inversion Reviewer", "Operator", "Finance/Unit Economics Reviewer"}},
	"brand-voice":      {{"Brand Guardian", "Cross-Brand Isolation Reviewer", "Audience Empathy Reviewer"}, {"Claims Police", "Cross-Brand Isolation Reviewer", "Brand Guardian"}},
	"compliance-risk":  {{"Platform Policy Reviewer", "IP/Trademark Reviewer", "Claims/Substantiation Reviewer"}, {"Claims/Substantiation Reviewer", "Payments/Account Risk Reviewer", "IP/Trademark Reviewer"}},
	"content-strategy": {{"Editorial Director", "Distribution Strategist", "Audience Researcher"}, {"Editorial Director", "Distribution Strategist", "Capacity Operator"}},
	"idea":             {{"Operator", "Market Skeptic", "JTBD Reviewer"}, {"Munger Inversion Reviewer", "Operator", "Graham Validator"}},
	"image":            {{"Art Director", "Creative Director", "Skeptical Viewer"}, {"Creative Director", "Production QA", "Art Director"}},
	"priority":         {{"Portfolio Operator", "Strategic Fit Reviewer", "Energy/Attention Reviewer"}, {"Opportunity Cost Reviewer", "Cashflow Reviewer", "Portfolio Operator"}},
	"seo":              {{"Technical Foundation Reviewer", "On-Page/Keyword Reviewer", "Answer-First/AEO Reviewer"}, {"Search Skeptic", "Off-Page White-Hat Reviewer", "E-E-A-T Evidence Reviewer"}},
	"video":            {{"Editor", "Creative Director", "Skeptical Social Viewer"}, {"Continuity Supervisor", "Production QA", "Editor"}},
}

const (
	packetMode = "PACKET_ONLY — DO_NOT_RUN_COUNCIL"

	nimHost    = "integrate.api.nvidia.com"
	nimPath    = "/v1/chat/completions"
	nimKeyName = "NIM_API_KEY"
	nimAltKey  = "NVIDIA_API_KEY"
)

var packetHeadings = []string{
	"# EXTERNAL REVIEW PACKET",
	"## 0. Packet Control",
	"## 1. Problem in Plain Language",
	"## 2. User Intent",
	"### Exact request",
	"### Desired outcome",
	"### Definition of success",
	"## 3. What Went Wrong",
	"## 4. Current System & State",
	"## 5. Constraints & Invariants",
	"## 6. Existing Attempts & Inputs",
	"## 7. Evidence Bundle",
	"## 8. Known Unknowns",
	"## 9. Questions for Reviewer",
	"## 10. Response Contract",
}

var packetLabels = []string{
	"**Created:**",
	"**Mode:**",
	"**Audience:**",
	"**Packet path:**",
	"**Requested response:**",
}

var forbiddenStorage = []string{
	"temp", "tmp", ".tmp", "temporary", "cache", ".cache", "review-run", "review-runs",
	".review-runs", ".council-runs", "scratch",
}

var bannedPhrases = []string{
	"as discussed", "see previous chat", "continue where we left off", "you already know",
	"prior-thread context", "prior chat context", "earlier conversation", "inherited context",
	"remembered state", "implicit credentials", "old messages", "earlier messages",
	"prior session", "old session",
}

// secretPatterns are SECRET_PATTERNS: a name and a regular expression.
var secretPatterns = []struct{ name, pattern string }{
	{"literal secret", "(?i)(?:api[_-]?key|secret|token|password)\\s*[:=]\\s*[`\"']?[A-Za-z0-9+/=_-]{12,}"},
	{"authorization header", `(?i)\bAuthorization\s*:\s*(?:Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{12,}`},
	{"bearer credential", `(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{20,}`},
	{"private key", `-----BEGIN (?:RSA |EC |OPENSSH |PGP )?PRIVATE KEY-----`},
	{"OpenAI-like key", `\bsk-[A-Za-z0-9_-]{20,}\b`},
	{"GitHub token", `\bgh[pousr]_[A-Za-z0-9]{20,}\b`},
	{"Slack token", `\bxox[a-z]-[A-Za-z0-9-]{10,}\b`},
	{"AWS access key", `\bAKIA[0-9A-Z]{16}\b`},
}

// commandNames is COMMANDS in the order of the usage line.
var commandNames = []string{
	"digest", "validate-record", "validate-packet", "nim-seat", "lens", "mix", "seats",
	"seat-payload", "check-isolation", "boundaries", "board", "check-quotes", "brain-fetch", "brain-check", "brain-sources", "brain-add", "cruxes", "debate-payload", "debate-result",
	"debate-events", "validate-debate", "ideas-payload", "ideas-result", "ideas-events", "validate-ideas", "record-dir",
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// AllowedOutcomes is allowed_outcomes: the three outcomes of a mode, or false.
func AllowedOutcomes(mode string) ([3]string, bool) {
	t, ok := outcomes[mode]
	return t, ok
}

// DecideVerdict is decide_verdict: the outcome a record must carry given
// whether a challenging seat failed and what the adjudicator ruled. A nil
// verdict means no adjudication. The second result is false for an unknown mode.
func DecideVerdict(mode string, challengingSeatFailed bool, verdict *string, forcedRevise bool) (string, bool) {
	triple, ok := outcomes[mode]
	if !ok {
		return "", false
	}
	supported, revise, unresolved := triple[0], triple[1], triple[2]
	if challengingSeatFailed || verdict == nil {
		return unresolved, true
	}
	switch *verdict {
	case supported:
		if forcedRevise {
			return revise, true
		}
		return supported, true
	case revise:
		return revise, true
	}
	return unresolved, true
}

// LensID is lens_id: stance/domain:slug, where the slug is the role in lower
// case with every run of non-letters turned into one dash.
func LensID(stance, domain, role string) string {
	slug := strings.Trim(nonLetters.ReplaceAllString(strings.ToLower(role), "-"), "-")
	return stance + "/" + domain + ":" + slug
}

// MixEntry is one seat of the lens mix for an artifact type.
type MixEntry struct {
	Stance string
	Domain string
	Role   string
	Lens   string
}

// SeatMix is seat_mix: six entries, helpful stances first, or false for an
// unknown artifact type.
func SeatMix(artifact string) ([]MixEntry, bool) {
	entry, ok := seatMix[artifact]
	if !ok {
		return nil, false
	}
	var mix []MixEntry
	for side, stances := range [][]string{helpfulStances, challengingStances} {
		for i, stance := range stances {
			domain, card := artifact, entry[side][i]
			if before, after, found := strings.Cut(card, ":"); found {
				domain, card = before, after
			}
			mix = append(mix, MixEntry{Stance: stance, Domain: domain, Role: card, Lens: LensID(stance, domain, card)})
		}
	}
	return mix, true
}

// Roster is the seats in roster order, and the adjudicator.
type Roster struct {
	Order       []string
	Seats       map[string]Seat
	Adjudicator Seat
}

// SeatAssignment sets the provider, the model or both for one seat. Target is a
// stance, "adjudicator" or "all". An empty field leaves that half unchanged.
type SeatAssignment struct {
	Target   string
	Provider string
	Model    string
}

// SeatRoster is the roster of a mode. Every seat and the adjudicator run on the
// host's default subagent model unless an assignment names a provider, a model
// or both; later assignments win. BLOCKER_CONSULT keeps three seats. The error
// names a bad assignment.
func SeatRoster(mode string, assignments []SeatAssignment) (Roster, error) {
	order := append([]string(nil), seatOrder...)
	if mode == "BLOCKER_CONSULT" {
		order = append(append([]string(nil), blockerHelpful...), blockerChallenging...)
	}
	r := Roster{Order: order, Seats: map[string]Seat{}, Adjudicator: hostSeat}
	for _, k := range order {
		r.Seats[k] = hostSeat
	}
	apply := func(s Seat, a SeatAssignment) Seat {
		if a.Provider != "" && a.Provider != s.Transport {
			s.Transport = a.Provider
			if a.Model == "" {
				s.Model = defaultModel
			}
		}
		if a.Model != "" {
			s.Model = a.Model
		}
		s.Name = s.Transport + " " + s.Model
		if s.Transport == hostProvider && s.Model == defaultModel {
			s.Name = hostSeat.Name
		}
		return s
	}
	for _, a := range assignments {
		if a.Provider != "" && !contains(seatProviders, a.Provider) {
			return r, fmt.Errorf("unknown provider %s; known: %s", a.Provider, strings.Join(seatProviders, ", "))
		}
		switch {
		case a.Target == "all":
			for _, k := range order {
				r.Seats[k] = apply(r.Seats[k], a)
			}
			r.Adjudicator = apply(r.Adjudicator, a)
		case a.Target == adjudicatorSeat:
			r.Adjudicator = apply(r.Adjudicator, a)
		case contains(seatOrder, a.Target):
			if _, ok := r.Seats[a.Target]; ok {
				r.Seats[a.Target] = apply(r.Seats[a.Target], a)
			}
		default:
			return r, fmt.Errorf("unknown seat %s; known: all, adjudicator, %s", a.Target, strings.Join(seatOrder, ", "))
		}
	}
	for _, k := range append(append([]string(nil), order...), adjudicatorSeat) {
		s := r.Adjudicator
		if k != adjudicatorSeat {
			s = r.Seats[k]
		}
		if s.Transport == "nim" && s.Model == defaultModel {
			return r, fmt.Errorf("%s: provider nim has no default model; name one", k)
		}
	}
	return r, nil
}

// ParseSeatAssignment reads "<seat>=<provider>:<model>". Either side of the
// colon may be empty: "red-team=codex" sets only the provider and
// "red-team=:gpt-6" only the model.
func ParseSeatAssignment(text string) (SeatAssignment, error) {
	target, value, ok := strings.Cut(text, "=")
	provider, model, _ := strings.Cut(value, ":")
	a := SeatAssignment{strings.TrimSpace(target), strings.TrimSpace(provider), strings.TrimSpace(model)}
	if !ok || a.Target == "" || (a.Provider == "" && a.Model == "") {
		return a, fmt.Errorf("seat assignment %q must be <seat>=<provider>:<model> with a provider, a model or both", text)
	}
	return a, nil
}

// seatFileAssignments reads the standing assignments of a seats file:
// {"all": {"provider": "...", "model": "..."}, "red-team": {...}, "adjudicator": {...}}.
// "all" applies first, then the named seats in roster order.
func seatFileAssignments(value any) ([]SeatAssignment, error) {
	obj, ok := value.(*pyjson.Object)
	if !ok {
		return nil, fmt.Errorf("the seats file is not a JSON object")
	}
	var out []SeatAssignment
	known := append(append([]string{"all"}, seatOrder...), adjudicatorSeat)
	for _, k := range obj.Keys() {
		if !contains(known, k) {
			return nil, fmt.Errorf("the seats file names unknown seat %s", k)
		}
	}
	for _, k := range known {
		if !obj.Has(k) {
			continue
		}
		entry := asObject(obj.Value(k))
		if entry == nil {
			return nil, fmt.Errorf("the seats file entry %s is not an object", k)
		}
		for _, field := range entry.Keys() {
			if field != "provider" && field != "model" {
				return nil, fmt.Errorf("the seats file entry %s has unknown field %s", k, field)
			}
		}
		a := SeatAssignment{k, strField(entry, "provider"), strField(entry, "model")}
		if a.Provider == "" && a.Model == "" {
			return nil, fmt.Errorf("the seats file entry %s needs a provider, a model or both", k)
		}
		out = append(out, a)
	}
	return out, nil
}

// SeatCommand is the argument list that runs a seat. It returns nil for a host
// seat, which the convening host launches as its own council-seat subagent, and
// for an unknown provider. A default model leaves the provider's own default.
func SeatCommand(entry Seat, seatFile, replyFile, effort string) []string {
	withModel := func(flag string, before, after []string) []string {
		if entry.Model != defaultModel {
			before = append(before, flag, entry.Model)
		}
		return append(before, after...)
	}
	switch entry.Transport {
	case "muse":
		return withModel("--model", []string{"muse", "exec"}, []string{"--disable-write", "--disable-shell", "--prompt-file", seatFile})
	case "claude":
		return withModel("--model", []string{"claude", "-p"}, []string{"--permission-mode", "plan"})
	case "codex":
		return withModel("-m", []string{"codex", "exec"}, []string{"-s", "read-only", "--skip-git-repo-check", "-"})
	case "nim":
		return []string{"legion", "council", "nim-seat", "--model", entry.Model, "--prompt-file", seatFile, "--out", replyFile, "--reasoning-effort", effort}
	}
	return nil
}

func (r Roster) object() *pyjson.Object {
	seats := pyjson.NewObject()
	for _, k := range r.Order {
		seats.Set(k, r.Seats[k].object())
	}
	out := pyjson.NewObject()
	out.Set("seats", seats)
	out.Set("adjudicator", r.Adjudicator.object())
	return out
}

func (s Seat) object() *pyjson.Object {
	o := pyjson.NewObject()
	o.Set("name", s.Name)
	o.Set("model", s.Model)
	o.Set("transport", s.Transport)
	return o
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
