package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const ordinaryVerdictKind = "legion-audit-verdict"

// GroupStatus is a finding group and what the challenge made of it.
type GroupStatus struct {
	Status string `json:"status,omitempty"`
	FindingGroup
	Challenge string `json:"challenge"`
	Reason    string `json:"reason,omitempty"`
	// LensSeverity is the severity the lenses gave, kept when the challenge calibrated Severity.
	LensSeverity string `json:"lensSeverity,omitempty"`
}

// OrdinaryRun is an ordinary run read back: the facts, the review and the verdict derived from them.
type OrdinaryRun struct {
	Facts         OrdinaryFacts
	Files         FrozenFiles
	Rows          []CheckRow
	Lenses        []LensCoverage
	Plan          *ReviewPlan
	Groups        []GroupStatus
	Causes        *CauseSummaries
	Reviewed      int
	AcceptedUnits int
	// Packets counts dispatch, Obligations what the reviews showed. Neither stands for the other.
	Packets       PacketCoverage
	Obligations   *ObligationCoverage
	Scope         int
	Judged        int
	Sampled       bool
	Verdict       string
	Whole         string
	Blockers      []string
	GapIDs        []string
	Rejected      []RejectedFinding
	Pending       []ObservationTask
	Decisions     []ObservationDecision
	Topics        []SecurityTopic
	TopicUnits    int
	SecurityUnits int
	FactsHash     string
}

// LensCoverage is what one lens was assigned and what it read. Counts are
// per lens: a file read by one lens is not read by the others.
type LensCoverage struct {
	Lens          string `json:"lens"`
	Planned       bool   `json:"planned"`
	AssignedUnits int    `json:"assignedUnits"`
	AcceptedUnits int    `json:"acceptedUnits"`
	AssignedFiles int    `json:"assignedFiles"`
	// FilesInAccepted counts the files of the accepted packets. It says what a lens was given, not what it checked.
	FilesInAccepted int  `json:"files_in_accepted_packets"`
	NotAssigned     int  `json:"notAssigned"`
	RequiredGap     bool `json:"requiredGap"`
}

// ComputeOrdinaryRun reads a run folder and derives its verdict. Nothing here trusts a stored verdict.
func ComputeOrdinaryRun(run string) (*OrdinaryRun, error) {
	facts, err := ReadOrdinaryFacts(run)
	if err != nil {
		return nil, err
	}
	files, err := ReadFrozenFiles(run)
	if err != nil {
		return nil, err
	}
	rawFacts, err := os.ReadFile(filepath.Join(run, "facts.json"))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(rawFacts)
	r := &OrdinaryRun{Facts: facts, Files: files, Judged: len(files.Judged()), FactsHash: "sha256:" + hex.EncodeToString(sum[:])}
	scopes := LensScopes{Lenses: map[string]LensScope{}}
	if _, err := os.Lstat(filepath.Join(run, "lenses.json")); err == nil {
		if scopes, err = ReadLensScopes(run, files); err != nil {
			return nil, err
		}
	}
	if _, err := os.Lstat(filepath.Join(run, "review.json")); err == nil {
		plan, err := ReadReviewPlan(run)
		if err != nil {
			return nil, err
		}
		r.Plan = &plan
		r.Sampled = plan.Sampled
	}
	records, err := ReadReviewRecords(run)
	if err != nil {
		return nil, err
	}
	covered := map[string]map[string]bool{}
	accepted := map[string]int{}
	reviewed := map[string]bool{}
	for _, rec := range records {
		if err := checkRecordAgainstPlan(rec, r.Plan); err != nil {
			return nil, err
		}
		if rec.Lens == "reasoning.security" {
			r.SecurityUnits++
			if len(rec.Topics) > 0 {
				r.TopicUnits++
			}
		}
		accepted[rec.Lens]++
		if covered[rec.Lens] == nil {
			covered[rec.Lens] = map[string]bool{}
		}
		for _, p := range rec.Files {
			covered[rec.Lens][p] = true
			reviewed[p] = true
		}
		r.Rejected = append(r.Rejected, prefixRejected(rec.Lens+"/"+rec.Unit+"/", rec.Rejected)...)
	}
	r.Reviewed, r.Scope, r.AcceptedUnits = len(reviewed), r.Judged, len(records)
	scopeSet := map[string]bool{}
	for _, f := range files.Judged() {
		scopeSet[f.Path] = true
	}
	if r.Sampled {
		r.Scope = len(r.Plan.Sample)
		scopeSet = map[string]bool{}
		for _, p := range r.Plan.Sample {
			scopeSet[p] = true
		}
	}
	r.Topics = securityTopics(r.Plan, records)
	challenges, err := ReadChallengeRecords(run)
	if err != nil {
		return nil, err
	}
	groups, err := reviewedGroups(run, files, records)
	if err != nil {
		return nil, err
	}
	lensFindings := map[string]int{}
	for _, g := range groups {
		status := GroupStatus{FindingGroup: g, Challenge: "unchallenged"}
		if rec, ok := challenges[g.ID]; ok && rec.Digest == g.Digest {
			status.Challenge, status.Reason = rec.Verdict, rec.Reason
			if rec.Severity != "" && rec.Severity != g.Severity && validChallengeSeverity(rec.Verdict, rec.Severity) {
				status.LensSeverity, status.Severity = g.Severity, rec.Severity
			}
			if validChallengeStatus(g, rec.Verdict, rec.Status) {
				status.Status = rec.Status
			}
		}
		r.Groups = append(r.Groups, status)
		if status.Challenge != ChallengeRefuted {
			for _, m := range g.Members {
				lensFindings[m.Lens]++
			}
		}
	}
	if r.Causes, err = ReadCauseSummaries(run); err != nil {
		return nil, err
	}
	if r.Causes != nil {
		confirmed := map[string]string{}
		for _, g := range r.Groups {
			if g.Challenge == ChallengeConfirmed {
				confirmed[g.ID] = g.Digest
			}
		}
		if err := checkCauseSummaries(*r.Causes, confirmed); err != nil {
			return nil, err
		}
	}
	r.Rows = make([]CheckRow, len(facts.Checks))
	for i, row := range facts.Checks {
		if row.Kind == "reviewer" && row.Status == CheckGap {
			row = settleLensRow(run, row, scopes, r.Plan, covered[row.ID], scopeSet, r.Sampled)
			row.Findings = lensFindings[row.ID]
		}
		r.Rows[i] = row
	}
	r.Lenses = lensCoverage(r, scopes, covered, accepted)
	if facts.Observations != "" {
		if err := applyObservationReview(run, r); err != nil {
			return nil, err
		}
	}
	r.Packets = packetCoverage(r.Plan, len(records), len(reviewed))
	r.Obligations = obligationCoverage(r.Plan, records, r.Groups)
	r.Blockers, r.GapIDs = ordinaryBlockers(r)
	r.Verdict, r.Whole = ordinaryVerdict(r)
	return r, nil
}

func lensCoverage(r *OrdinaryRun, scopes LensScopes, covered map[string]map[string]bool, accepted map[string]int) []LensCoverage {
	if r.Plan == nil {
		return nil
	}
	planned := map[string]ReviewLens{}
	ids := []string{}
	for _, l := range r.Plan.Lenses {
		planned[l.ID] = l
		ids = append(ids, l.ID)
	}
	for id := range scopes.Lenses {
		if _, ok := planned[id]; !ok {
			ids = append(ids, id)
		}
	}
	gap := map[string]bool{}
	for _, row := range r.Rows {
		if row.Kind == "reviewer" && row.Required && row.Status == CheckGap {
			gap[row.ID] = true
		}
	}
	sort.Strings(ids)
	out := make([]LensCoverage, 0, len(ids))
	for _, id := range ids {
		l, ok := planned[id]
		c := LensCoverage{Lens: id, Planned: ok, AssignedUnits: len(l.Units), AcceptedUnits: accepted[id], AssignedFiles: l.Files, FilesInAccepted: len(covered[id]), RequiredGap: gap[id]}
		if scope, has := scopes.Lenses[id]; has && len(scope.Paths) > l.Files {
			c.NotAssigned = len(scope.Paths) - l.Files
		}
		out = append(out, c)
	}
	return out
}

func prefixRejected(prefix string, in []RejectedFinding) []RejectedFinding {
	out := make([]RejectedFinding, 0, len(in))
	for _, f := range in {
		out = append(out, RejectedFinding{ID: prefix + f.ID, Reason: f.Reason})
	}
	return out
}

func checkRecordAgainstPlan(rec ReviewRecord, plan *ReviewPlan) error {
	if plan == nil {
		return fmt.Errorf("review record %s/%s exists but the run has no review plan", rec.Lens, rec.Unit)
	}
	for _, u := range plan.Units {
		if u.ID != rec.Unit {
			continue
		}
		if u.Digest != rec.PacketDigest || strings.Join(u.Files, "\n") != strings.Join(rec.Files, "\n") {
			return fmt.Errorf("review record %s/%s does not match the review plan", rec.Lens, rec.Unit)
		}
		if plan.GuidanceVersion > 0 && rec.InvocationDigest != plan.invocationRef(rec.Lens, rec.Unit).Digest {
			return fmt.Errorf("review record %s/%s does not answer the invocation frozen in the review plan", rec.Lens, rec.Unit)
		}
		for _, l := range plan.Lenses {
			if l.ID == rec.Lens && containsText(l.Units, rec.Unit) {
				return validateTopicNotes(l, rec.Topics)
			}
		}
	}
	return fmt.Errorf("review record %s/%s is not part of the review plan", rec.Lens, rec.Unit)
}

func settleLensRow(run string, row CheckRow, scopes LensScopes, plan *ReviewPlan, covered, scope map[string]bool, sampled bool) CheckRow {
	lens, ok := scopes.Lenses[row.ID]
	if !ok || plan == nil {
		return row
	}
	var planned *ReviewLens
	for i := range plan.Lenses {
		if plan.Lenses[i].ID == row.ID {
			planned = &plan.Lenses[i]
		}
	}
	if planned == nil {
		row.Rerun = "legion audit " + FolderToken
		row.Close = "start a new run with " + row.Rerun + " and include this lens when planning legion audit units <new-run>"
		return row
	}
	need := 0
	missing := 0
	for _, p := range lens.Paths {
		if !scope[p] {
			continue
		}
		need++
		if !covered[p] {
			missing++
		}
	}
	row.Files = need
	withheld := plan.withheldEvidence(row.ID)
	switch {
	case need == 0 && sampled:
		row.Status, row.Gaps, row.Rerun, row.Close = CheckNA, nil, "", ""
		row.Reason = "the sample holds no file this lens reads"
	case need > 0 && missing == 0 && len(withheld) > 0:
		row.Status, row.Gaps, row.Rerun = CheckGap, withheld, "legion audit "+FolderToken
		row.Close = "start a new run with " + row.Rerun + ", then legion audit units <new-run> --dependency-root <folder of vendored or unpacked crate sources> so the named source can be read; a call that still does not resolve stays a GAP"
	case need > 0 && missing == 0:
		row.Status, row.Gaps, row.Rerun, row.Close = CheckChecked, nil, "", ""
		row.Evidence = "reviews/" + row.ID + "/"
	default:
		row.Status = CheckGap
		row.Gaps = append([]string{fmt.Sprintf("lens-reviewed:%s:%d/%d", row.ID, need-missing, need)}, withheld...)
		var todo []string
		for _, u := range planned.Units {
			if _, err := os.Lstat(filepath.Join(run, "reviews", row.ID, u+".json")); err != nil {
				todo = append(todo, u)
			}
		}
		row.Rerun = "legion audit ingest --run " + RunToken + " --provider " + row.ID + " --result <file>"
		row.Close = "review units " + strings.Join(todo, ", ") + " for " + row.ID + " and submit each result with " + row.Rerun
	}
	return row
}

func ordinaryBlockers(r *OrdinaryRun) (blockers, gaps []string) {
	for _, row := range r.Rows {
		if row.Failed {
			blockers = append(blockers, row.ID+" failed in the gate's stored result")
		}
		if row.Status == CheckGap && row.Required {
			gaps = append(gaps, row.ID)
		}
	}
	for _, f := range r.Facts.Findings {
		if blocksVerdict(f.Severity) {
			blockers = append(blockers, fmt.Sprintf("%s finding %s (%s) at %s", f.Check, f.ID, f.Severity, f.Location))
		}
	}
	for _, g := range r.Groups {
		// An uncertain group below high stays in the report without holding the verdict at UNKNOWN.
		if g.Challenge == "unchallenged" || g.Challenge == ChallengeUncertain && blocksVerdict(g.Severity) {
			gaps = append(gaps, "challenge."+g.ID)
		}
		if g.Challenge != ChallengeRefuted && blocksVerdict(g.Severity) {
			blockers = append(blockers, fmt.Sprintf("finding group %s (%s, %s) in %s, challenge: %s", g.ID, g.Severity, g.Cause, g.Path, g.Challenge))
		}
	}
	if len(r.Rejected) > 0 {
		gaps = append(gaps, "review.rejected")
	}
	if r.Obligations.open() {
		gaps = append(gaps, obligationsGap)
	}
	if r.Plan != nil && len(r.Plan.OmittedChanges) > 0 {
		gaps = append(gaps, "review.omitted-changes")
	}
	sort.Strings(blockers)
	sort.Strings(gaps)
	return blockers, gaps
}

func ordinaryVerdict(r *OrdinaryRun) (verdict, whole string) {
	switch {
	case len(r.Blockers) > 0:
		return VerdictBlock, VerdictBlock
	case len(r.GapIDs) > 0, r.Scope == 0, r.Reviewed < r.Scope:
		return VerdictUnknown, VerdictUnknown
	case r.Sampled:
		return VerdictPass, VerdictUnknown
	}
	return VerdictPass, VerdictPass
}

// OrdinaryVerdictRecord is verdict.json.
type OrdinaryVerdictRecord struct {
	SchemaVersion   int            `json:"schemaVersion"`
	Kind            string         `json:"kind"`
	Verdict         string         `json:"verdict"`
	WholeRepository string         `json:"wholeRepository"`
	Sampled         bool           `json:"sampled"`
	FilesInAccepted int            `json:"files_in_accepted_packets"`
	Of              int            `json:"of"`
	Counts          map[string]int `json:"counts"`
	Blockers        []string       `json:"blockers"`
	RequiredGaps    []string       `json:"requiredGaps"`
	FilesDigest     string         `json:"filesDigest"`
	FactsDigest     string         `json:"factsDigest"`
	LensCoverage    []LensCoverage `json:"lensCoverage,omitempty"`
	// The four results of a run, each apart from the others.
	PacketExecution    PacketCoverage      `json:"packetExecution"`
	ObligationStatus   *ObligationCoverage `json:"obligationStatus,omitempty"`
	DeterministicTools map[string]int      `json:"deterministicTools"`
	ConfirmedFindings  []ConfirmedFinding  `json:"confirmedFindings"`
}

// ConfirmedFinding is one finding group the challenge confirmed.
type ConfirmedFinding struct {
	Group      string `json:"group"`
	Behavior   string `json:"impactedBehavior"`
	Location   string `json:"location"`
	Severity   string `json:"severity"`
	Confidence string `json:"confidence"`
	Repair     string `json:"repairStatus"`
}

func (r *OrdinaryRun) confirmedFindings() []ConfirmedFinding {
	out := []ConfirmedFinding{}
	for _, g := range r.Groups {
		if g.Challenge == ChallengeConfirmed {
			out = append(out, ConfirmedFinding{Group: g.ID, Behavior: g.Members[0].Claim, Location: fmt.Sprintf("%s:%d", g.Path, g.Members[0].Line), Severity: g.Severity, Confidence: "confirmed by an independent challenge", Repair: "not verified"})
		}
	}
	return out
}

// Record returns the verdict.json of the run.
func (r *OrdinaryRun) Record() OrdinaryVerdictRecord {
	return OrdinaryVerdictRecord{
		SchemaVersion: 2, Kind: ordinaryVerdictKind, Verdict: r.Verdict, WholeRepository: r.Whole, Sampled: r.Sampled,
		FilesInAccepted: r.Reviewed, Of: r.Judged, Counts: CheckCounts(r.Rows), Blockers: nonNilStrings(r.Blockers), RequiredGaps: nonNilStrings(r.GapIDs),
		FilesDigest: r.Files.Digest, FactsDigest: r.FactsHash, LensCoverage: r.Lenses,
		PacketExecution: r.Packets, ObligationStatus: r.Obligations, DeterministicTools: toolOutcomes(r.Rows), ConfirmedFindings: r.confirmedFindings(),
	}
}

// WriteOrdinaryReport derives the verdict and writes report.md and verdict.json. Running it again replaces both.
func WriteOrdinaryReport(run string) (*OrdinaryRun, error) {
	r, err := ComputeOrdinaryRun(run)
	if err != nil {
		return nil, err
	}
	folder, err := OrdinaryRoot(run)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(run)
	if err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(r.Record(), "", "  ")
	if err != nil {
		return nil, err
	}
	if err := replaceOrdinaryFile(run, "verdict.json", append(raw, '\n')); err != nil {
		return nil, err
	}
	if err := replaceOrdinaryFile(run, "report.md", []byte(RenderOrdinaryReport(r, folder, abs))); err != nil {
		return nil, err
	}
	return r, nil
}

// VerdictLine is the line of report.md that carries the verdict.
func VerdictLine(verdict string) string { return "**Verdict: " + verdict + "**" }

// RenderOrdinaryReport renders the one report of a run.
func RenderOrdinaryReport(r *OrdinaryRun, folder, run string) string {
	var b strings.Builder
	counts := CheckCounts(r.Rows)
	b.WriteString("# Audit report\n\n")
	b.WriteString(VerdictLine(r.Verdict) + "\n\n")
	fmt.Fprintf(&b, "Whole repository: %s\n\n", r.Whole)
	fmt.Fprintf(&b, "%d of %d files in accepted packets of at least one lens.", r.Reviewed, r.Judged)
	if r.Plan != nil {
		b.WriteString(" The lens coverage below counts each lens apart.")
	}
	if r.Sampled && r.Plan.ChangedFrom != "" {
		fmt.Fprintf(&b, " CHANGED FILES since %s. Only %d selected files can pass. Other files remain UNKNOWN.", reportCode(r.Plan.ChangedFrom), len(r.Plan.Sample))
		for _, p := range r.Plan.OmittedChanges {
			fmt.Fprintf(&b, "\n- Deleted or unreadable change: %s", reportCode(p))
		}
	} else if r.Sampled {
		fmt.Fprintf(&b, " SAMPLED: a sample of %d files was asked for. A PASS covers only that sample; the rest of the repository is UNKNOWN.", len(r.Plan.Sample))
	} else if r.Reviewed < r.Judged {
		b.WriteString(" Not every file was in an accepted packet, so the whole is UNKNOWN unless a finding blocks it.")
	}
	b.WriteString("\n\n")
	if skipped := r.Files.SkipCounts(); len(skipped) > 0 {
		var parts []string
		for reason, n := range skipped {
			parts = append(parts, fmt.Sprintf("%d %s", n, reason))
		}
		sort.Strings(parts)
		fmt.Fprintf(&b, "Not reviewed, by reason: %s.\n\n", strings.Join(parts, ", "))
	}
	if r.Facts.Commit != "" {
		fmt.Fprintf(&b, "Commit %s, tree %s.", r.Facts.Commit, r.Facts.Tree)
		if r.Facts.Dirty {
			b.WriteString(" The working tree differs from that commit.")
		}
		b.WriteString("\n\n")
	}
	required := 0
	for _, row := range r.Rows {
		if row.Required && row.Status == CheckGap {
			required++
		}
	}
	fmt.Fprintf(&b, "Checks: %d CHECKED, %d NA, %d GAP (%d GAP in required checks).\n\n", counts[CheckChecked], counts[CheckNA], counts[CheckGap], required)
	renderDimensions(&b, r)
	awaiting, uncertain := renderReviewProgress(&b, r)
	renderLensCoverage(&b, r)
	renderObligations(&b, r.Obligations)
	renderCommandLedger(&b, r)
	if r.SecurityUnits > 0 {
		fmt.Fprintf(&b, "Security topic notes accompany %d of %d accepted security units. See %s.\n\n", r.TopicUnits, r.SecurityUnits, reportLink("review records", "reviews/reasoning.security/"))
	}
	renderSecurityTopics(&b, r.Topics)
	b.WriteString("## Why\n\n")
	switch r.Verdict {
	case VerdictBlock:
		renderBlockers(&b, r)
	case VerdictUnknown:
		if len(r.GapIDs) > 0 {
			fmt.Fprintf(&b, "- %d required check gaps & %d unresolved review obligations prevent a PASS.\n", required, len(r.GapIDs)-required)
		}
		if r.Scope == 0 {
			b.WriteString("- No file could be read by a reviewer.\n")
		} else if r.Reviewed < r.Scope {
			fmt.Fprintf(&b, "- %d of %d files are in no accepted packet.\n", r.Scope-r.Reviewed, r.Scope)
		}
	default:
		b.WriteString("- Every required check is CHECKED or NA, no blocking finding stands & every file in scope was in an accepted packet of at least one lens.\n")
	}
	renderDecisionSummary(&b, r)
	b.WriteString("\n## Findings\n\n")
	standing, refuted := 0, 0
	groups := append([]GroupStatus(nil), r.Groups...)
	sort.SliceStable(groups, func(i, j int) bool { return severityRank(groups[i].Severity) > severityRank(groups[j].Severity) })
	for _, g := range groups {
		if g.Challenge == ChallengeRefuted {
			refuted++
			continue
		}
		standing++
		if g.Status == "disputed" && validChallengeStatus(g.FindingGroup, g.Challenge, g.Status) {
			fmt.Fprintf(&b, "### %s %s in %s, line %d\n\nStatus: disputed. Challenge: uncertain. %s\n\n", reportText(g.ID), reportText(g.Severity), reportCode(g.Path), g.Members[0].Line, reportText(g.Reason))
			continue
		}
		fmt.Fprintf(&b, "### %s %s in %s\n\nCause: %s. Challenge: %s.", reportText(g.ID), reportText(g.Severity), reportCode(g.Path), reportText(g.Cause), reportText(g.Challenge))
		if g.Reason != "" {
			b.WriteString(" " + reportText(g.Reason))
		}
		if g.LensSeverity != "" {
			fmt.Fprintf(&b, " Severity calibrated from %s by the challenge.", reportText(g.LensSeverity))
		}
		if len(g.MergedFrom) > 0 {
			fmt.Fprintf(&b, "\n\nGrouped %d reports of the same cause. %s", len(g.MergedFrom), reportText(g.MergeReason))
		}
		b.WriteString("\n\n")
		for _, m := range g.Members {
			fmt.Fprintf(&b, "- %s, unit %s, line %d: %s. %s\n  Quote: %s\n", reportText(m.Lens), reportText(m.Unit), m.Line, reportText(m.Title), reportText(m.Claim), reportCode(strings.ReplaceAll(strings.TrimSpace(m.Quote), "\n", " / ")))
			for _, loc := range m.Locations {
				fmt.Fprintf(&b, "  Related source %s, line %d: %s\n", reportCode(loc.Path), loc.Line, reportCode(strings.ReplaceAll(strings.TrimSpace(loc.Text), "\n", " / ")))
			}
			if m.Reproduction != "" {
				fmt.Fprintf(&b, "  Proposed reproduction, not run: %s\n", reportText(m.Reproduction))
			}
		}
		b.WriteString("\n")
	}
	if standing == 0 {
		b.WriteString("No standing review groups.\n\n")
	}
	renderCauseSummaries(&b, r.Causes)
	renderScannerSummary(&b, r.Facts.Findings)
	if refuted > 0 {
		fmt.Fprintf(&b, "%d groups were refuted by the challenge, each with a quote that passed the quote check.\n\n", refuted)
	}
	if len(r.Rejected) > 0 {
		fmt.Fprintf(&b, "## Rejected\n\n%d findings were rejected before the challenge:\n\n", len(r.Rejected))
		for _, rej := range r.Rejected {
			fmt.Fprintf(&b, "- %s: %s\n", reportText(rej.ID), reportText(rej.Reason))
		}
		b.WriteString("\n")
	}
	b.WriteString("## Gaps\n\n")
	if r.Plan != nil && len(r.Plan.OmittedChanges) > 0 {
		b.WriteString("Review the omitted changes against the named base before drawing a conclusion.\n\n")
	}
	if len(r.Rejected) > 0 {
		b.WriteString("Correct rejected quotes in a fresh review. Use `legion audit units <new-run> --resume <previous-run>` to reuse only accepted units.\n\n")
	}
	if awaiting > 0 {
		fmt.Fprintf(&b, "- %d awaiting challenge. Finish open assignments, then use %s & %s.\n", awaiting, reportCode("legion audit groups "+run), reportCode("legion audit challenge "+run+" --result <file>"))
	}
	if uncertain > 0 {
		fmt.Fprintf(&b, "- %d uncertain after challenge. Gather the missing evidence identified in the findings. Start a fresh run with %s & reuse eligible answers with %s.\n", uncertain, reportCode("legion audit "+folder), reportCode("legion audit units <new-run> --resume "+run))
	}
	if r.Obligations.open() {
		fmt.Fprintf(&b, "- %s (required): %d of %d applicable obligations have no accepted evidence; %d dynamic registrations are unresolved. Start a new run, then %s asks again for each open obligation that evidence can close. The others stay a GAP until the source resolves them.\n", reportCode(obligationsGap), r.Obligations.Gap, r.Obligations.Applicable, r.Obligations.Dynamic, reportCode("legion audit units <new-run> --resume "+run))
	}
	gaps := 0
	for _, row := range r.Rows {
		if row.Status != CheckGap {
			continue
		}
		gaps++
		cmd := row.Close
		if cmd == "" {
			cmd = row.Rerun
		}
		if cmd == "" {
			cmd = "none yet (see the reason)"
		}
		required := "required"
		if !row.Required {
			required = "not required"
		}
		why := reportGapReasons(row.Gaps)
		if row.Reason != "" {
			why += " (" + row.Reason + ")"
		}
		fmt.Fprintf(&b, "- %s (%s): %s. To close or rerun: %s\n", reportCode(row.ID), required, reportText(Fill(why, folder, run)), reportCode(Fill(cmd, folder, run)))
	}
	if gaps == 0 && len(r.GapIDs) == 0 && awaiting+uncertain == 0 {
		b.WriteString("None.\n")
	}
	if len(r.Facts.Visual) > 0 {
		b.WriteString("\n## Visual comparison\n\n")
		b.WriteString(reportLink("Comparison & coverage", executedOutputName(visualProviderID)) + "\n\n")
		for _, name := range r.Facts.Visual {
			b.WriteString("- " + reportLink(reportCode(strings.TrimPrefix(name, "checks/")), name) + "\n")
		}
	}
	b.WriteString("\n## Checked evidence\n\n")
	for _, row := range r.Rows {
		if row.Status != CheckChecked {
			continue
		}
		if row.Evidence == "" {
			fmt.Fprintf(&b, "- %s has no recorded output.\n", reportCode(row.ID))
			continue
		}
		b.WriteString("- " + reportLink(reportCode(row.ID), row.Evidence))
		for _, t := range r.Facts.Tools {
			if t.Check == row.ID && t.Output != "" && t.Output != row.Evidence {
				b.WriteString(" · " + reportLink(reportText(t.Name), t.Output))
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n[Initial check status](status.md) · [Commands, versions & exit codes](facts.json)\n")
	return b.String()
}

// OrdinaryVerifyReport is what legion audit verify says about an ordinary run.
type OrdinaryVerifyReport struct {
	Intact   bool     `json:"intact"`
	Verdict  string   `json:"verdict"`
	Problems []string `json:"problems"`
	Drift    []string `json:"drift"`
}

// VerifyOrdinaryRun re-derives the verdict and compares it with verdict.json and report.md; nothing is signed.
func VerifyOrdinaryRun(run string) (OrdinaryVerifyReport, error) {
	out := OrdinaryVerifyReport{Problems: []string{}, Drift: []string{}}
	r, err := ComputeOrdinaryRun(run)
	if err != nil {
		return out, err
	}
	out.Verdict = r.Verdict
	root, err := OrdinaryRoot(run)
	if err != nil {
		return out, err
	}
	for _, f := range r.Files.Judged() {
		if _, err := ReadJudgedSources(root, []FrozenFile{f}); err != nil {
			out.Drift = append(out.Drift, f.Path)
		}
	}
	rawVerdict, err := os.ReadFile(filepath.Join(run, "verdict.json"))
	switch {
	case os.IsNotExist(err):
		out.Problems = append(out.Problems, "verdict.json is missing: run legion audit report")
	case err != nil:
		return out, err
	default:
		var stored OrdinaryVerdictRecord
		want, _ := json.Marshal(r.Record())
		decodeErr := json.Unmarshal(rawVerdict, &stored)
		got, _ := json.Marshal(stored)
		if decodeErr != nil || string(got) != string(want) {
			out.Problems = append(out.Problems, "verdict.json differs from the verdict derived from the run: run legion audit report to refresh it, or the run was edited")
		}
	}
	abs, err := filepath.Abs(run)
	if err != nil {
		return out, err
	}
	report, err := os.ReadFile(filepath.Join(run, "report.md"))
	switch {
	case os.IsNotExist(err):
		out.Problems = append(out.Problems, "report.md is missing: run legion audit report")
	case err != nil:
		return out, err
	case !strings.Contains(string(report), VerdictLine(r.Verdict)+"\n"):
		out.Problems = append(out.Problems, "report.md does not carry the derived verdict "+r.Verdict)
	}
	if err == nil && r.Facts.OutputIndex != "" && string(report) != RenderOrdinaryReport(r, root, abs) {
		out.Problems = append(out.Problems, "report.md differs from the report derived from the run")
	}
	out.Problems = append(out.Problems, checkOutputIndex(run, r.Facts)...)
	if len(out.Drift) == 0 {
		out.Problems = append(out.Problems, verifyReviewEvidence(run, root, r.Files, r.Plan)...)
	}
	out.Intact = len(out.Problems) == 0 && len(out.Drift) == 0
	return out, nil
}
