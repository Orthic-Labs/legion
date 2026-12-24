package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// obligationPolicy names the rules that freeze and close obligations. A change
// of the rules changes the name, so no earlier answer is reused under new rules.
const obligationPolicy = "tauri-ipc/1"

const obligationsGap = "review.obligations"

// Obligation states.
const (
	ObligationChecked = "CHECKED"
	ObligationGap     = "GAP"
	ObligationNA      = "NA"
)

// Evidence types. Reading source never closes an obligation that needs a run.
const (
	EvidenceSource  = "source"
	EvidenceRuntime = "runtime"
)

// ReviewObligation is one thing a reviewer must show, frozen before any reviewer
// runs: here, one Tauri command from its registration through its handler to the
// state it changes, in one app. A file in an accepted packet never closes it.
type ReviewObligation struct {
	ID      string `json:"obligation_id"`
	Family  string `json:"family"`
	AppRoot string `json:"app_root"`
	Command string `json:"command"`
	Lens    string `json:"lens,omitempty"`
	Unit    string `json:"unit,omitempty"`
	Claim   string `json:"claim"`
	// Evidence is the evidence type that closes the obligation.
	Evidence string `json:"evidence_type"`
	// Sites are the places a CHECKED answer must cite, as "role path:line".
	Sites       []string `json:"sites"`
	GuideDigest string   `json:"guide_digest,omitempty"`
	// Dependencies are the lockfiles and crates the answer rests on.
	Dependencies []string `json:"dependency_context,omitempty"`
	// Gaps say why the plan already knows no answer can close it.
	Gaps []string `json:"gaps,omitempty"`
}

// ObligationPlan is the finite list of obligations of a review.
type ObligationPlan struct {
	Policy string             `json:"policy"`
	Items  []ReviewObligation `json:"items"`
	// Dynamic lists the command registrations whose names the source does not state.
	Dynamic []string `json:"dynamic,omitempty"`
}

// evidenceRefs reads one reference or a list of them.
type evidenceRefs []string

func (r *evidenceRefs) UnmarshalJSON(raw []byte) error {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		*r = evidenceRefs{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		return errors.New("evidence_ref must be a string or a list of strings")
	}
	*r = many
	return nil
}

// ObligationAnswer is a reviewer's answer to one obligation.
type ObligationAnswer struct {
	ID           string       `json:"obligation_id"`
	Status       string       `json:"status"`
	Observation  string       `json:"observation,omitempty"`
	EvidenceRef  evidenceRefs `json:"evidence_ref,omitempty"`
	EvidenceType string       `json:"evidence_type,omitempty"`
	Reason       string       `json:"reason,omitempty"`
	SnapshotSHA  string       `json:"snapshot_sha,omitempty"`
	AppRoot      string       `json:"app_root,omitempty"`
	GuideDigest  string       `json:"guide_digest,omitempty"`
	Dependencies []string     `json:"dependency_context,omitempty"`
	// Findings are the ids of the findings of this result that break the claim.
	Findings []string `json:"findings,omitempty"`
}

// ObligationStatus is one obligation of the report.
type ObligationStatus struct {
	ID          string   `json:"obligation_id"`
	AppRoot     string   `json:"app_root"`
	Command     string   `json:"command"`
	Lens        string   `json:"lens,omitempty"`
	Unit        string   `json:"unit,omitempty"`
	Status      string   `json:"status"`
	Observation string   `json:"observation,omitempty"`
	Evidence    []string `json:"evidence_ref,omitempty"`
	Reasons     []string `json:"reasons,omitempty"`
	// Defects are the standing finding groups on a CHECKED obligation, with their challenge.
	Defects []string `json:"defects,omitempty"`
}

// ObligationCoverage counts the obligations apart from the packets.
type ObligationCoverage struct {
	Applicable int                `json:"applicable"`
	Checked    int                `json:"checked"`
	Gap        int                `json:"gap"`
	NA         int                `json:"na"`
	Dynamic    int                `json:"dynamicRegistrationsUnresolved"`
	Scope      string             `json:"scope"`
	Items      []ObligationStatus `json:"items"`
}

// obligationLenses judge what a command's effect does, the likeliest first.
var obligationLenses = []string{"reasoning.security", "reasoning.data-safety", "reasoning.correctness", "reasoning.resilience"}

func obligationApp(app string) string {
	if app == "" {
		return "."
	}
	return app
}

// freezeObligations lists the obligations of the plan and gives each to the lens
// and unit that hold its handler. inScope limits a sampled review to its files.
func (p *ReviewPlan) freezeObligations(files FrozenFiles, scan flowScan, invocations map[string]*ReviewInvocation) {
	out := ObligationPlan{Policy: obligationPolicy, Items: []ReviewObligation{}}
	sampled := map[string]bool{}
	for _, s := range p.Sample {
		sampled[s] = true
	}
	covered := func(s string) bool { return !p.Sampled || sampled[s] }
	for _, d := range scan.dynamic {
		if covered(d.Path) {
			out.Dynamic = append(out.Dynamic, fmt.Sprintf("%s:%d", d.Path, d.Line))
		}
	}
	sort.Strings(out.Dynamic)
	units := map[string]ReviewUnit{}
	for _, u := range p.Units {
		units[u.ID] = u
	}
	names := make([]string, 0, len(scan.flows))
	for name := range scan.flows {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fl := scan.flows[name]
		owner := slices.IndexFunc(fl.Sites, func(s flowSite) bool { return s.Role == "handler" })
		applies := slices.ContainsFunc(fl.Sites, func(s flowSite) bool { return covered(s.Path) })
		if owner >= 0 {
			applies = covered(fl.Sites[owner].Path)
		}
		if !applies {
			continue
		}
		o := ReviewObligation{ID: "tauri-ipc:" + obligationApp(fl.App) + ":" + fl.Command, Family: "tauri-ipc", AppRoot: obligationApp(fl.App), Command: fl.Command,
			Claim:    "the registered command reaches this handler, and the handler checks its input, reports failure and leaves the state it changes consistent",
			Evidence: EvidenceSource, Gaps: slices.Clone(fl.Blocked)}
		for _, m := range fl.Missing {
			if m != noCallerNote {
				o.Gaps = append(o.Gaps, m)
			}
		}
		for _, prefix := range fl.Deps {
			if pkg := scan.packages[prefix]; pkg != nil {
				o.Dependencies = append(o.Dependencies, pkg.label())
				o.Gaps = append(o.Gaps, "the effect lies in "+pkg.label()+", and a local copy of a crate does not prove the locked bytes")
			}
		}
		if owner >= 0 {
			for _, lens := range p.Lenses {
				if rank := slices.Index(obligationLenses, lens.ID); rank < 0 || o.Lens != "" && rank > slices.Index(obligationLenses, o.Lens) {
					continue
				}
				for _, id := range lens.Units {
					if slices.Contains(units[id].Files, fl.Sites[owner].Path) {
						o.Lens, o.Unit = lens.ID, id
					}
				}
			}
			if o.Lens == "" {
				o.Gaps = append(o.Gaps, "no planned lens that judges effects reads the handler")
			}
		}
		inv := invocations[o.Lens+"\x00"+o.Unit]
		for _, s := range fl.Sites {
			if s.Role == "caller" {
				continue
			}
			o.Sites = append(o.Sites, fmt.Sprintf("%s %s:%d", s.Role, s.Path, s.Line))
			if inv == nil || s.Role == "dependency" || slices.Contains(units[o.Unit].Files, s.Path) ||
				slices.ContainsFunc(inv.Counterparts, func(c Counterpart) bool { return c.Path == s.Path && c.Line == s.Line }) {
				continue
			}
			o.Gaps = append(o.Gaps, fmt.Sprintf("the packet omits the %s %s:%d", s.Role, s.Path, s.Line))
		}
		if o.Sites == nil {
			o.Sites = []string{}
		}
		if owner >= 0 {
			for _, f := range lockfilesFor(files, []string{fl.Sites[owner].Path}) {
				o.Dependencies = append(o.Dependencies, f.Path+"@"+f.Digest)
			}
		}
		slices.Sort(o.Gaps)
		o.Gaps = slices.Compact(o.Gaps)
		if inv != nil {
			o.GuideDigest = rubricDigest(*inv)
			inv.Obligations = append(inv.Obligations, o)
		}
		out.Items = append(out.Items, o)
	}
	p.Obligations = &out
}

func rubricDigest(inv ReviewInvocation) string {
	return bytesDigest(objectBytes([]any{obligationPolicy, inv.Contract, inv.Questions, inv.Standards, inv.GuideSource, inv.Guides}))
}

var lockfileKinds = map[string][]string{
	"Cargo.lock":        {".rs", ".toml"},
	"go.sum":            {".go", ".mod"},
	"package-lock.json": jsLockExts, "pnpm-lock.yaml": jsLockExts, "yarn.lock": jsLockExts, "bun.lock": jsLockExts, "bun.lockb": jsLockExts,
	"Package.resolved": {".swift"},
}

var jsLockExts = append([]string{".json", ".astro"}, jsFlowExts...)

// lockfilesFor returns the lockfiles in the folders above the given files that
// decide what those files build against, whether or not the audit judges them.
func lockfilesFor(files FrozenFiles, paths []string) []FrozenFile {
	var out []FrozenFile
	for _, f := range files.Files {
		exts, ok := lockfileKinds[path.Base(f.Path)]
		if !ok {
			continue
		}
		dir := path.Dir(f.Path)
		if slices.ContainsFunc(paths, func(p string) bool {
			return slices.Contains(exts, strings.ToLower(path.Ext(p))) && (dir == "." || strings.HasPrefix(p, dir+"/"))
		}) {
			out = append(out, f)
		}
	}
	return out
}

// reviewBasis lists what outside a unit its review rests on: the files of every
// flow that touches the unit and the lockfiles above it. A change in one of them
// makes an earlier answer stale even when the unit's own files are the same.
func (s flowScan) reviewBasis(files FrozenFiles, unit []string) []unitPath {
	byPath := map[string]string{}
	for _, fl := range s.flows {
		if !slices.ContainsFunc(fl.Sites, func(site flowSite) bool { return slices.Contains(unit, site.Path) }) {
			continue
		}
		for _, site := range fl.Sites {
			if !slices.Contains(unit, site.Path) {
				byPath[site.Path] = site.Digest
			}
		}
	}
	for _, f := range lockfilesFor(files, unit) {
		if !slices.Contains(unit, f.Path) {
			byPath[f.Path] = f.Digest
		}
	}
	// nil when empty: the saved invocation omits it, and its digest must read back the same.
	var out []unitPath
	for p, d := range byPath {
		out = append(out, unitPath{Path: p, Digest: d})
	}
	slices.SortFunc(out, func(a, b unitPath) int { return strings.Compare(a.Path, b.Path) })
	return out
}

var evidenceRange = regexp.MustCompile(`^(.+):([1-9][0-9]*)-([1-9][0-9]*)$`)

// checkObligationAnswers refuses an answer that does not fit the obligations its
// invocation froze. sources holds the bytes of the unit and its counterparts;
// receipts are the recorded outputs of the tools of this run.
func checkObligationAnswers(inv ReviewInvocation, answers []ObligationAnswer, sources map[string][]byte, receipts, findings []string) []RejectedFinding {
	var out []RejectedFinding
	byID := map[string]ReviewObligation{}
	for _, o := range inv.Obligations {
		byID[o.ID] = o
	}
	seen := map[string]bool{}
	for _, a := range answers {
		o, known := byID[a.ID]
		var why string
		switch {
		case !known:
			why = "no obligation of this lens and unit has that obligation_id"
		case seen[a.ID]:
			why = "the obligation is answered twice"
		default:
			why = o.refuse(a, inv.FilesDigest, sources, receipts, findings)
		}
		seen[a.ID] = true
		if why != "" {
			out = append(out, RejectedFinding{ID: a.ID, Reason: why})
		}
	}
	return out
}

func (o ReviewObligation) refuse(a ObligationAnswer, snapshot string, sources map[string][]byte, receipts, findings []string) string {
	for _, id := range a.Findings {
		if !slices.Contains(findings, id) {
			return fmt.Sprintf("it names the finding %q, which this result does not hold", id)
		}
	}
	switch a.Status {
	case ObligationGap:
		if strings.TrimSpace(a.Reason) == "" {
			return "a GAP needs a reason"
		}
		return ""
	case ObligationNA:
		if strings.TrimSpace(a.Reason) == "" {
			return "NA needs the reason the obligation does not apply"
		}
	case ObligationChecked:
	default:
		return "status must be CHECKED, GAP or NA"
	}
	switch {
	case a.SnapshotSHA != snapshot:
		return "snapshot_sha is not the filesDigest of this invocation"
	case a.AppRoot != o.AppRoot:
		return fmt.Sprintf("app_root is %q and the obligation belongs to %q", a.AppRoot, o.AppRoot)
	case a.GuideDigest != o.GuideDigest:
		return "guide_digest is not the one this obligation was frozen with"
	case !slices.Equal(a.Dependencies, o.Dependencies):
		return "dependency_context is not the one this obligation was frozen with"
	case a.Status == ObligationNA:
		return ""
	case strings.TrimSpace(a.Observation) == "":
		return "CHECKED needs the observation that shows the claim holds or fails"
	case a.EvidenceType != EvidenceSource && a.EvidenceType != EvidenceRuntime:
		return "evidence_type must be source or runtime"
	case o.Evidence == EvidenceRuntime && a.EvidenceType != EvidenceRuntime:
		return "reading source does not close a claim about a run"
	}
	type span struct {
		path     string
		from, to int
	}
	var spans []span
	receipt := false
	for _, ref := range a.EvidenceRef {
		if slices.Contains(receipts, ref) {
			receipt = true
			continue
		}
		m := evidenceRange.FindStringSubmatch(ref)
		if m == nil {
			return fmt.Sprintf("evidence_ref %q is not path:start-end or an output this run recorded", ref)
		}
		raw, ok := sources[m[1]]
		from, errFrom := strconv.Atoi(m[2])
		to, errTo := strconv.Atoi(m[3])
		lines := strings.Count(string(raw), "\n") + 1
		if !ok || errFrom != nil || errTo != nil || from > to || to > lines {
			return fmt.Sprintf("evidence_ref %q is outside the files this packet holds", ref)
		}
		spans = append(spans, span{m[1], from, to})
	}
	if a.EvidenceType == EvidenceRuntime && !receipt {
		return "runtime evidence needs an evidence_ref to an output this run recorded"
	}
	for _, site := range o.Sites {
		role, at, _ := strings.Cut(site, " ")
		i := strings.LastIndex(at, ":")
		if i < 0 || role == "dependency" {
			continue
		}
		line, _ := strconv.Atoi(at[i+1:])
		if !slices.ContainsFunc(spans, func(s span) bool { return s.path == at[:i] && s.from <= line && line <= s.to }) {
			return "no evidence_ref covers the " + role + " at " + at
		}
	}
	return ""
}

// toolReceipts lists the outputs the tools of a run recorded and that are there.
func toolReceipts(run string) ([]string, error) {
	facts, err := ReadOrdinaryFacts(run)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range facts.Tools {
		if t.Output == "" {
			continue
		}
		if info, err := os.Lstat(filepath.Join(run, filepath.FromSlash(t.Output))); err == nil && info.Mode().IsRegular() {
			out = append(out, t.Output)
		}
	}
	return out, nil
}

// obligationsOpen reports whether a record leaves unanswered an obligation that
// an answer could close, so a resumed run asks again.
func obligationsOpen(inv ReviewInvocation, answers []ObligationAnswer) bool {
	return slices.ContainsFunc(inv.Obligations, func(o ReviewObligation) bool {
		return len(o.Gaps) == 0 && !slices.ContainsFunc(answers, func(a ObligationAnswer) bool { return a.ID == o.ID && a.Status != ObligationGap })
	})
}

func (o ReviewObligation) settle(records []ReviewRecord, groups []GroupStatus) ObligationStatus {
	out := ObligationStatus{ID: o.ID, AppRoot: o.AppRoot, Command: o.Command, Lens: o.Lens, Unit: o.Unit, Status: ObligationGap, Reasons: slices.Clone(o.Gaps)}
	at := slices.IndexFunc(records, func(r ReviewRecord) bool { return r.Lens == o.Lens && r.Unit == o.Unit })
	if at < 0 {
		if len(o.Gaps) == 0 {
			out.Reasons = append(out.Reasons, "its packet is not reviewed yet")
		}
		return out
	}
	record := records[at]
	i := slices.IndexFunc(record.Obligations, func(a ObligationAnswer) bool { return a.ID == o.ID })
	if i < 0 {
		if len(o.Gaps) == 0 {
			out.Reasons = append(out.Reasons, "the accepted packet gives no evidence for it")
		}
		return out
	}
	a := record.Obligations[i]
	out.Observation, out.Evidence = a.Observation, a.EvidenceRef
	if a.Status == ObligationGap {
		out.Reasons = append(out.Reasons, a.Reason)
	}
	for _, g := range groups {
		if g.Challenge != ChallengeRefuted && slices.ContainsFunc(g.Members, func(m GroupMember) bool {
			return m.Lens == record.Lens && m.Unit == record.Unit && slices.Contains(a.Findings, m.Finding)
		}) {
			out.Defects = append(out.Defects, g.ID+" "+g.Challenge)
		}
	}
	if len(o.Gaps) > 0 || a.Status == ObligationGap {
		return out
	}
	out.Status = a.Status
	if a.Status == ObligationNA {
		out.Reasons = []string{a.Reason}
	}
	return out
}

func obligationCoverage(plan *ReviewPlan, records []ReviewRecord, groups []GroupStatus) *ObligationCoverage {
	if plan == nil || plan.Obligations == nil {
		return nil
	}
	c := &ObligationCoverage{Dynamic: len(plan.Obligations.Dynamic), Items: []ObligationStatus{},
		Scope: fmt.Sprintf("Tauri commands in local source only; dynamic registrations unresolved: %d", len(plan.Obligations.Dynamic))}
	for _, o := range plan.Obligations.Items {
		s := o.settle(records, groups)
		switch s.Status {
		case ObligationChecked:
			c.Checked++
		case ObligationNA:
			c.NA++
		default:
			c.Gap++
		}
		c.Items = append(c.Items, s)
	}
	c.Applicable = c.Checked + c.Gap
	return c
}

func (c *ObligationCoverage) open() bool { return c != nil && (c.Gap > 0 || c.Dynamic > 0) }

// PacketCoverage counts dispatch only. A file in an accepted packet was given to
// a reviewer; it is no evidence that anything in it was checked.
type PacketCoverage struct {
	Assigned        int `json:"assigned"`
	Accepted        int `json:"accepted"`
	AssignedFiles   int `json:"assigned_files"`
	FilesInAccepted int `json:"files_in_accepted_packets"`
}

func packetCoverage(plan *ReviewPlan, accepted, files int) PacketCoverage {
	c := PacketCoverage{Accepted: accepted, FilesInAccepted: files}
	if plan == nil {
		return c
	}
	assigned := map[string]bool{}
	for _, u := range plan.Units {
		for _, f := range u.Files {
			assigned[f] = true
		}
	}
	for _, l := range plan.Lenses {
		c.Assigned += len(l.Units)
	}
	c.AssignedFiles = len(assigned)
	return c
}

// toolOutcomes counts the deterministic checks as pass, fail, blocked and not-run.
func toolOutcomes(rows []CheckRow) map[string]int {
	out := map[string]int{"pass": 0, "fail": 0, "blocked": 0, "not-run": 0}
	for _, r := range rows {
		switch {
		case r.Kind == "reviewer" || r.Status == CheckNA:
		case r.Failed:
			out["fail"]++
		case r.Status == CheckChecked:
			out["pass"]++
		case r.Evidence != "":
			out["blocked"]++
		default:
			out["not-run"]++
		}
	}
	return out
}

// renderDimensions states the four results of a run apart, so none reads as another.
func renderDimensions(b *strings.Builder, r *OrdinaryRun) {
	p := r.Packets
	fmt.Fprintf(b, "## Coverage & outcome\n\n- Packet execution: %d/%d assigned packets accepted; %d/%d assigned files in accepted packets. A file in an accepted packet was dispatched, not proven checked.\n", p.Accepted, p.Assigned, p.FilesInAccepted, p.AssignedFiles)
	switch c := r.Obligations; {
	case c == nil:
		b.WriteString("- Obligation status: none frozen for this run.\n")
	default:
		fmt.Fprintf(b, "- Obligation status: %d/%d applicable obligations CHECKED; %d GAP; %d reasoned NA. Scope: %s.\n", c.Checked, c.Applicable, c.Gap, c.NA, c.Scope)
	}
	t := toolOutcomes(r.Rows)
	fmt.Fprintf(b, "- Deterministic tool checks: %d pass, %d fail, %d blocked, %d not-run.\n", t["pass"], t["fail"], t["blocked"], t["not-run"])
	confirmed, severities := 0, map[string]int{}
	for _, g := range r.Groups {
		if g.Challenge == ChallengeConfirmed {
			confirmed++
			severities[g.Severity]++
		}
	}
	fmt.Fprintf(b, "- Confirmed findings: %d", confirmed)
	for _, s := range []string{"critical", "high", "medium", "low"} {
		if severities[s] > 0 {
			fmt.Fprintf(b, ", %d %s", severities[s], s)
		}
	}
	b.WriteString(". No repair is verified by this run.\n\n")
	if confirmed == 0 && r.Obligations.open() {
		b.WriteString("No confirmed finding is not a passing result here: obligations remain open.\n\n")
	}
}

func renderObligations(b *strings.Builder, c *ObligationCoverage) {
	if c == nil || len(c.Items) == 0 && c.Dynamic == 0 {
		return
	}
	b.WriteString("## Obligations\n\n")
	for _, o := range c.Items {
		fmt.Fprintf(b, "- %s: %s", reportCode(o.ID), o.Status)
		if len(o.Defects) > 0 {
			fmt.Fprintf(b, " with a defect (%s)", reportText(strings.Join(o.Defects, ", ")))
		}
		if o.Observation != "" {
			b.WriteString(". " + reportText(o.Observation))
		}
		if len(o.Evidence) > 0 {
			fmt.Fprintf(b, " Evidence: %s", reportCode(strings.Join(o.Evidence, ", ")))
		}
		if len(o.Reasons) > 0 {
			fmt.Fprintf(b, " (%s)", reportText(strings.Join(o.Reasons, "; ")))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}
