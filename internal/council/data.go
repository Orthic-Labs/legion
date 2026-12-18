// Package council is the Go port of tools/council/seats.py and bin/lg-council:
// the helper commands of the Council skill. It computes the canonical request
// digest, validates Council records and external review packets, builds and
// checks the isolated seat payloads, prints the seat roster and lens mix, and
// runs the NIM streaming seat. The seats themselves run in other tools; this
// package never calls a seat model except through nim-seat.
package council

import (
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
	swapAuthors = []string{"codex", "astra"}
)

// outcomes is OUTCOMES: the supported, revise and unresolved outcome of each mode.
var outcomes = map[string][3]string{
	"DECISION_CHALLENGE": {"SUPPORTED", "REVISE", "UNRESOLVED"},
	"BLOCKER_CONSULT":    {"CONTRACT_SAFE", "AMENDMENT_REQUIRED", "INSUFFICIENT_EVIDENCE"},
}

// Seat is one entry of the roster: a model and how it is reached.
type Seat struct {
	Name      string
	Model     string
	Transport string
}

var seatOrder = []string{"improvement-path", "scope-alternatives", "user-outcome", "red-team", "security-ops", "minimize"}

var seatRoster = map[string]Seat{
	"improvement-path":   {"Wonder full", "muse-wonder-full-1.0", "muse"},
	"scope-alternatives": {"DeepSeek V4.1 Flash", "deepseek-ai/deepseek-v4.1-flash", "nim"},
	"user-outcome":       {"Kimi K2.6", "moonshotai/kimi-k2.6", "nim"},
	"red-team":           {"Fable 5.1", "claude-fable-5-1", "claude"},
	"security-ops":       {"GLM 5.3", "z-ai/glm-5.3", "nim"},
	"minimize":           {"GLM 5.3 Flash", "z-ai/glm-5.3-flash", "nim"},
}

var (
	adjudicator        = Seat{"Astra 6", "gpt-6-astra", "codex"}
	swappedAdjudicator = Seat{"Fable 5.1", "claude-fable-5-1", "claude"}
	swappedRedTeam     = Seat{"Astra 6", "gpt-6-astra", "codex"}
)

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
	"seat-payload", "check-isolation", "boundaries", "cruxes", "debate-payload", "debate-result",
	"debate-events", "validate-debate",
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

// Roster is seat_roster: the seats in roster order, and the adjudicator.
type Roster struct {
	Order       []string
	Seats       map[string]Seat
	Adjudicator Seat
}

// SeatRoster is seat_roster. A Codex or Astra author swaps the red-team seat and
// the adjudicator so that no seat reviews its own family. BLOCKER_CONSULT keeps
// three seats.
func SeatRoster(author, mode string) Roster {
	seats := map[string]Seat{}
	for k, v := range seatRoster {
		seats[k] = v
	}
	adj := adjudicator
	if a := strings.ToLower(strings.TrimSpace(author)); a != "" && contains(swapAuthors, a) {
		adj = swappedAdjudicator
		seats["red-team"] = swappedRedTeam
	}
	order := append([]string(nil), seatOrder...)
	if mode == "BLOCKER_CONSULT" {
		order = append(append([]string(nil), blockerHelpful...), blockerChallenging...)
		kept := map[string]Seat{}
		for _, k := range order {
			kept[k] = seats[k]
		}
		seats = kept
	}
	return Roster{Order: order, Seats: seats, Adjudicator: adj}
}

// SeatCommand is seat_command: the argument list that runs a seat. It returns
// nil for an unknown transport.
func SeatCommand(entry Seat, seatFile, replyFile, effort string) []string {
	switch entry.Transport {
	case "muse":
		return []string{"muse", "exec", "--model", entry.Model, "--disable-write", "--disable-shell", "--prompt-file", seatFile}
	case "claude":
		return []string{"claude", "-p", "--model", entry.Model, "--permission-mode", "plan"}
	case "codex":
		return []string{"codex", "exec", "-m", entry.Model, "-s", "read-only", "--skip-git-repo-check", "-"}
	case "nim":
		return []string{"lg-council", "nim-seat", "--model", entry.Model, "--prompt-file", seatFile, "--out", replyFile, "--reasoning-effort", effort}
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
