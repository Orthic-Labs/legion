package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	ordinaryReviewPlanKind = "legion-audit-review-plan"
	ordinaryUnitKind       = "legion-audit-unit"
	ordinaryReviewKind     = "legion-audit-review"
	ordinaryChallengeKind  = "legion-audit-challenge"
	// MaxUnitFiles and MaxUnitBytes bound the files one reviewer reads in one unit.
	MaxUnitFiles = 12
	MaxUnitBytes = 64 << 10
)

// ReviewUnit is a small group of files one reviewer reads for one lens.
type ReviewUnit struct {
	ID     string   `json:"id"`
	Digest string   `json:"digest"`
	Files  []string `json:"files"`
	Bytes  int64    `json:"bytes"`
}

// ReviewLens is one reviewer lens of the review plan and the units that cover its files.
type ReviewLens struct {
	ID        string   `json:"id"`
	Questions []string `json:"questions,omitempty"`
	Contract  string   `json:"contract"`
	Files     int      `json:"files"`
	Units     []string `json:"units"`
}

// ReviewPlan is review.json: the lenses and units a review will cover, fixed before any reviewer runs.
type ReviewPlan struct {
	SchemaVersion  int           `json:"schemaVersion"`
	Kind           string        `json:"kind"`
	FilesDigest    string        `json:"filesDigest"`
	Sampled        bool          `json:"sampled"`
	Sample         []string      `json:"sample"`
	ChangedFrom    string        `json:"changedFrom,omitempty"`
	OmittedChanges []string      `json:"omittedChanges,omitempty"`
	Standards      []unitPath    `json:"standards,omitempty"`
	Context        []unitPath    `json:"context,omitempty"`
	Limits         *ReviewLimits `json:"limits,omitempty"`
	// GuidanceVersion is 0 for a plan frozen before lens guidance was packaged.
	GuidanceVersion int             `json:"guidanceVersion,omitempty"`
	GuideSource     *GuideSource    `json:"guideSource,omitempty"`
	Invocations     []InvocationRef `json:"invocations,omitempty"`
	// Obligations is what the review must show, apart from the files it reads.
	Obligations *ObligationPlan `json:"obligations,omitempty"`
	// Dependencies are counted apart from the app's files.
	Dependencies []DependencyPackage `json:"dependencies,omitempty"`
	Lenses       []ReviewLens        `json:"lenses"`
	Units        []ReviewUnit        `json:"units"`
}

type unitFile struct {
	SchemaVersion int        `json:"schemaVersion"`
	Kind          string     `json:"kind"`
	Unit          string     `json:"unit"`
	Digest        string     `json:"digest"`
	FilesDigest   string     `json:"filesDigest"`
	Files         []unitPath `json:"files"`
	Context       []unitPath `json:"context,omitempty"`
}

type unitPath struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

var lensIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)

// DefaultReviewLenses are the lenses a review covers when none is named: every planned lens that reads files.
func DefaultReviewLenses(scopes LensScopes) []string {
	var out []string
	for id := range scopes.Lenses {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func sampleFiles(judged []FrozenFile, n int) []string {
	type keyed struct{ key, path string }
	keys := make([]keyed, 0, len(judged))
	for _, f := range judged {
		sum := sha256.Sum256([]byte(f.Path + "\x00" + f.Digest))
		keys = append(keys, keyed{hex.EncodeToString(sum[:]), f.Path})
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].key < keys[j].key })
	if n > len(keys) {
		n = len(keys)
	}
	out := make([]string, 0, n)
	for _, k := range keys[:n] {
		out = append(out, k.path)
	}
	sort.Strings(out)
	return out
}

// BuildReviewPlan groups the files of the chosen lenses into units and freezes the plan; a sample limits it to n files.
func BuildReviewPlan(run string, lensIDs []string, sample int) (ReviewPlan, error) {
	return PlanReview(run, ReviewOptions{Lenses: lensIDs, Sample: sample})
}

// PlanReview freezes one repository or explicitly restricted review. Limits
// affect packing only. They can never reduce a lens's denominator.
func PlanReview(run string, opts ReviewOptions) (ReviewPlan, error) {
	lensIDs, sample := opts.Lenses, opts.Sample
	limits, err := opts.limits()
	if err != nil {
		return ReviewPlan{}, err
	}
	root, err := OrdinaryRoot(run)
	if err != nil {
		return ReviewPlan{}, err
	}
	files, err := ReadFrozenFiles(run)
	if err != nil {
		return ReviewPlan{}, err
	}
	scopes, err := ReadLensScopes(run, files)
	if err != nil {
		return ReviewPlan{}, err
	}
	if len(lensIDs) == 0 {
		lensIDs = DefaultReviewLenses(scopes)
	}
	lensIDs = append([]string(nil), lensIDs...)
	sort.Strings(lensIDs)
	for i, id := range lensIDs {
		if _, ok := scopes.Lenses[id]; !ok {
			return ReviewPlan{}, fmt.Errorf("%s is not a lens with files to read in this run", id)
		}
		if i > 0 && lensIDs[i-1] == id {
			return ReviewPlan{}, fmt.Errorf("lens %s is named twice", id)
		}
	}
	if len(lensIDs) == 0 {
		return ReviewPlan{}, errors.New("this run has no lens with files to read")
	}
	if sample < 0 {
		return ReviewPlan{}, errors.New("a sample cannot be negative")
	}
	inScope := map[string]bool{}
	judged := files.Judged()
	scopePaths := make([]string, 0, len(judged))
	for _, f := range judged {
		scopePaths = append(scopePaths, f.Path)
	}
	plan := ReviewPlan{SchemaVersion: 1, Kind: ordinaryReviewPlanKind, FilesDigest: files.Digest, Sample: []string{}, Limits: &limits, Standards: reviewStandards(judged)}
	plan.Context, err = reviewContext(files, opts.Context, opts.Isolate)
	if err != nil {
		return ReviewPlan{}, err
	}
	if sample > 0 {
		plan.Sampled, plan.Sample = true, sampleFiles(judged, sample)
		scopePaths = plan.Sample
	}
	if opts.ChangedFrom != "" {
		plan.ChangedFrom, plan.Sample, plan.OmittedChanges, err = changedReviewFiles(root, opts.ChangedFrom, judged)
		if err != nil {
			return ReviewPlan{}, err
		}
		plan.Sampled, scopePaths = true, plan.Sample
	}
	for _, p := range scopePaths {
		inScope[p] = true
	}
	// An input the host must handle separately still counts in every
	// applicable lens. It cannot make the rest of its unit unreadable.
	isolate := map[string]bool{}
	for _, p := range opts.Isolate {
		if !inScope[p] {
			return ReviewPlan{}, fmt.Errorf("file %q is outside the selected review", p)
		}
		isolate[p] = true
	}
	digests := map[string]string{}
	for _, f := range files.Files {
		digests[f.Path] = f.Digest
	}
	boundaries, err := resumeBoundaries(run, opts.Previous)
	if err != nil {
		return ReviewPlan{}, err
	}
	units := map[string]string{}
	sizes := map[string]int64{}
	sizeOf := func(p string) (int64, error) {
		if size, ok := sizes[p]; ok {
			return size, nil
		}
		info, statErr := os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
		if statErr != nil || !info.Mode().IsRegular() {
			return 0, fmt.Errorf("%s cannot be read as a regular file", p)
		}
		sizes[p] = info.Size()
		return info.Size(), nil
	}
	scan := scanFlows(root, files, opts.DependencyRoot)
	groupOf, err := scan.groups(limits, sizeOf)
	if err != nil {
		return ReviewPlan{}, err
	}
	for _, id := range lensIDs {
		lens := ReviewLens{ID: id, Contract: scopes.Lenses[id].Contract, Units: []string{}}
		lens.Questions, err = reviewQuestions(id)
		if err != nil {
			return ReviewPlan{}, err
		}
		var current ReviewUnit
		flush := func() {
			if len(current.Files) == 0 {
				return
			}
			sort.Strings(current.Files)
			key := unitDigest("", current.Files, digests)
			uid, exists := units[key]
			if !exists {
				uid = fmt.Sprintf("u%03d", len(plan.Units)+1)
				current.ID = uid
				current.Digest = plan.packetDigest(uid, current.Files, digests)
				units[key] = uid
				plan.Units = append(plan.Units, current)
			}
			lens.Units = append(lens.Units, uid)
			current = ReviewUnit{}
		}
		for _, batch := range boundaries[id].batches(scopes.Lenses[id].Paths, inScope) {
			batch = clusterFlows(batch, groupOf)
			for i, p := range batch {
				size, err := sizeOf(p)
				if err != nil {
					return ReviewPlan{}, err
				}
				// A known flow stays in one unit when it fits in an empty one.
				if g, grouped := groupOf[p]; grouped && (i == 0 || groupOf[batch[i-1]] != g) {
					n, total, whole := 0, int64(0), true
					for _, q := range batch[i:] {
						if groupOf[q] != g {
							break
						}
						qs, err := sizeOf(q)
						if err != nil {
							return ReviewPlan{}, err
						}
						n, total, whole = n+1, total+qs, whole && !isolate[q]
					}
					if whole && n <= limits.Files && total <= limits.Bytes && (len(current.Files)+n > limits.Files || current.Bytes+total > limits.Bytes) {
						flush()
					}
				}
				if isolate[p] || len(current.Files) >= limits.Files || current.Bytes+size > limits.Bytes {
					flush()
				}
				current.Files = append(current.Files, p)
				current.Bytes += size
				lens.Files++
				if isolate[p] {
					flush()
				}
			}
			flush()
		}
		plan.Lenses = append(plan.Lenses, lens)
	}
	if plan.Units == nil {
		plan.Units = []ReviewUnit{}
	}
	invocations, err := plan.freezeGuidance(root, files, opts.SkillDir, scan)
	if err != nil {
		return ReviewPlan{}, err
	}
	if _, statErr := os.Lstat(filepath.Join(run, "review.json")); statErr == nil {
		existing, err := ReadReviewPlan(run)
		if err != nil {
			return ReviewPlan{}, err
		}
		if existing.GuidanceVersion < guidanceVersion {
			return ReviewPlan{}, errors.New("the review plan of this run was frozen before lens guidance was packaged in its present form; its units stay readable, but guides and obligations are delivered only by a new run")
		}
		a, _ := json.Marshal(existing)
		b, _ := json.Marshal(plan)
		if string(a) != string(b) {
			return ReviewPlan{}, errors.New("the review plan is already frozen with different lenses, limits, scope or guides; start a new audit run to change it")
		}
		return existing, nil
	}
	for _, u := range plan.Units {
		raw, err := plan.packet(u, digests)
		if err != nil {
			return ReviewPlan{}, err
		}
		if err := writeReviewFile(run, "units/"+u.ID+".json", raw); err != nil {
			return ReviewPlan{}, err
		}
	}
	names := make([]string, 0, len(invocations))
	for name := range invocations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := writeReviewFile(run, name, invocations[name]); err != nil {
			return ReviewPlan{}, err
		}
	}
	raw, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return ReviewPlan{}, err
	}
	return plan, writeRunFile(run, "review.json", append(raw, '\n'))
}

func unitDigest(id string, paths []string, digests map[string]string) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\n", id)
	for _, p := range paths {
		fmt.Fprintf(h, "%s\t%s\n", p, digests[p])
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// ReadReviewPlan reads review.json and checks it against the frozen file list.
func ReadReviewPlan(run string) (ReviewPlan, error) {
	raw, err := os.ReadFile(filepath.Join(run, "review.json"))
	if err != nil {
		return ReviewPlan{}, err
	}
	var plan ReviewPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return ReviewPlan{}, fmt.Errorf("review.json is not valid: %w", err)
	}
	files, err := ReadFrozenFiles(run)
	if err != nil {
		return ReviewPlan{}, err
	}
	if plan.Kind != ordinaryReviewPlanKind || plan.SchemaVersion != 1 || plan.FilesDigest != files.Digest {
		return ReviewPlan{}, errors.New("review.json does not belong to this file list")
	}
	digests := map[string]string{}
	for _, f := range files.Files {
		digests[f.Path] = f.Digest
	}
	for _, u := range plan.Units {
		if plan.packetDigest(u.ID, u.Files, digests) != u.Digest {
			return ReviewPlan{}, fmt.Errorf("unit %s does not match the frozen file list", u.ID)
		}
	}
	for _, l := range plan.Lenses {
		if !lensIDPattern.MatchString(l.ID) {
			return ReviewPlan{}, fmt.Errorf("lens id %q is not valid", l.ID)
		}
	}
	if err := validateReviewPlan(plan, files); err != nil {
		return ReviewPlan{}, err
	}
	return plan, checkReviewAssignment(run, plan, files)
}

// ReviewLocation retains additional source quotes without changing the primary cause.
type ReviewLocation struct {
	Path string `json:"path"`
	Line uint64 `json:"line"`
	Text string `json:"text"`
}

func validateReviewLocations(f ReasoningLensFinding, locations []ReviewLocation, sources map[string][]byte) error {
	if err := ValidateReasoningFinding(f, sources); err != nil {
		return err
	}
	for _, loc := range locations {
		a := ReasoningAnchor(loc)
		if !safeReasoningPath(a.Path) || !coversReasoningEvidence(f.Evidence, a) {
			return errors.New("additional location needs a matching evidence reference")
		}
		if err := validateReasoningAnchor(a, sources); err != nil {
			return err
		}
	}
	return nil
}

// ReviewFinding is a finding that passed the quote check.
type ReviewFinding struct {
	Locations    []ReviewLocation `json:"locations,omitempty"`
	ID           string           `json:"id"`
	Severity     string           `json:"severity"`
	Title        string           `json:"title"`
	Claim        string           `json:"claim"`
	Cause        string           `json:"cause"`
	Path         string           `json:"path"`
	Line         uint64           `json:"line"`
	Quote        string           `json:"quote"`
	Evidence     []string         `json:"evidence"`
	Reproduction string           `json:"reproduction,omitempty"`
}

// RejectedFinding is a finding the audit refused, with the reason.
type RejectedFinding struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// ReviewRecord is what one accepted reviewer result leaves in reviews/<lens>/<unit>.json.
type ReviewRecord struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Lens          string `json:"lens"`
	Unit          string `json:"unit"`
	PacketDigest  string `json:"packetDigest"`
	// InvocationDigest names the frozen invocation the reviewer answered. Plans without lens guidance have none.
	InvocationDigest string            `json:"invocationDigest,omitempty"`
	Files            []string          `json:"files"`
	Findings         []ReviewFinding   `json:"findings"`
	Rejected         []RejectedFinding `json:"rejected"`
	ResumedFrom      string            `json:"resumedFrom,omitempty"`
	Topics           map[string]string `json:"topics,omitempty"`
	// Obligations are the answers with their evidence. Files alone prove none of them.
	Obligations []ObligationAnswer `json:"obligations,omitempty"`
}

// A retained topic note is a reviewer's statement about the current unit.
// It never certifies a scanner. Older records may carry no topic notes.
func validateTopicNotes(lens ReviewLens, notes map[string]string) error {
	if notes == nil {
		return nil
	}
	if lens.ID != "reasoning.security" || len(notes) == 0 {
		return errors.New("topic notes require the security lens and its full question set")
	}
	expected := 0
	for _, question := range lens.Questions {
		id, _, ok := strings.Cut(question, " — ")
		if !ok || !strings.HasPrefix(id, "security.") {
			continue
		}
		expected++
		note := strings.TrimSpace(notes[id])
		if note == "" || len(note) > 4096 {
			return fmt.Errorf("missing or oversized topic note for %s", id)
		}
	}
	if len(notes) != expected {
		return errors.New("topic notes do not match the frozen questions")
	}
	return nil
}

var severityWords = map[string]bool{"critical": true, "high": true, "medium": true, "low": true}

// RefusedResultError lists every finding that kept a reviewer result from being stored; the reviewer corrects them and submits again.
type RefusedResultError struct {
	Rejected []RejectedFinding
}

func (e *RefusedResultError) Error() string {
	return fmt.Sprintf("%d finding(s) refused, nothing stored: correct or drop them and submit the result again", len(e.Rejected))
}

// IngestLensResult stores one reviewer result only when every finding passes, so a bad quote costs a resubmission, never the review.
func IngestLensResult(run, provider string, raw []byte) (ReviewRecord, error) {
	root, err := OrdinaryRoot(run)
	if err != nil {
		return ReviewRecord{}, err
	}
	files, err := ReadFrozenFiles(run)
	if err != nil {
		return ReviewRecord{}, err
	}
	plan, err := ReadReviewPlan(run)
	if err != nil {
		return ReviewRecord{}, fmt.Errorf("the run has no review plan: run legion audit units first (%w)", err)
	}
	result, err := DecodeReasoningLensResult(raw)
	if err != nil {
		return ReviewRecord{}, fmt.Errorf("not a valid lens result: %w", err)
	}
	if provider != "" && provider != result.Provider {
		return ReviewRecord{}, fmt.Errorf("the result is for %s, not %s", result.Provider, provider)
	}
	var lens *ReviewLens
	for i := range plan.Lenses {
		if plan.Lenses[i].ID == result.Provider {
			lens = &plan.Lenses[i]
		}
	}
	if lens == nil {
		return ReviewRecord{}, fmt.Errorf("%s is not a lens of this review plan", result.Provider)
	}
	if result.PlanDigest != files.Digest {
		return ReviewRecord{}, errors.New("planDigest is not the digest of this run's frozen file list")
	}
	var unit *ReviewUnit
	for i := range plan.Units {
		if plan.Units[i].Digest == result.PacketDigest {
			unit = &plan.Units[i]
		}
	}
	if unit == nil || !containsText(lens.Units, unit.ID) {
		return ReviewRecord{}, errors.New("packetDigest is not the digest of a unit of this lens")
	}
	target := filepath.Join(run, "reviews", lens.ID, unit.ID+".json")
	if _, err := os.Lstat(target); err == nil {
		return ReviewRecord{}, fmt.Errorf("unit %s was already ingested for %s", unit.ID, lens.ID)
	}
	byPath := map[string]FrozenFile{}
	digests := map[string]string{}
	for _, f := range files.Files {
		byPath[f.Path] = f
		digests[f.Path] = f.Digest
	}
	if err := plan.checkPacket(run, *unit, digests); err != nil {
		return ReviewRecord{}, err
	}
	inv, err := plan.checkInvocation(run, *lens, *unit)
	if err != nil {
		return ReviewRecord{}, err
	}
	var top struct {
		InvocationDigest string                       `json:"invocationDigest"`
		Findings         []map[string]json.RawMessage `json:"findings"`
		Topics           map[string]string            `json:"topics"`
		Obligations      json.RawMessage              `json:"obligations"`
	}
	if err := json.Unmarshal(raw, &top); err != nil || len(top.Findings) != len(result.Findings) {
		return ReviewRecord{}, errors.New("findings cannot be read twice")
	}
	ref := plan.invocationRef(lens.ID, unit.ID)
	if plan.GuidanceVersion > 0 && top.InvocationDigest != ref.Digest {
		return ReviewRecord{}, fmt.Errorf("invocationDigest %q is not the digest review.json lists for %s %s; a review must answer that exact invocation", top.InvocationDigest, lens.ID, unit.ID)
	}
	cited, err := plan.counterpartSources(root, byPath, inv)
	if err != nil {
		return ReviewRecord{}, err
	}
	if err := plan.checkContext(root, byPath); err != nil {
		return ReviewRecord{}, err
	}
	unitFiles := make([]FrozenFile, 0, len(unit.Files))
	for _, p := range unit.Files {
		unitFiles = append(unitFiles, byPath[p])
	}
	sources, err := ReadJudgedSources(root, unitFiles)
	if err != nil {
		return ReviewRecord{}, err
	}
	for name, raw := range cited {
		sources[name] = raw
	}
	record := ReviewRecord{SchemaVersion: 1, Kind: ordinaryReviewKind, Lens: lens.ID, Unit: unit.ID, PacketDigest: unit.Digest, InvocationDigest: ref.Digest, Files: unit.Files, Findings: []ReviewFinding{}, Rejected: []RejectedFinding{}}
	if err := validateTopicNotes(*lens, top.Topics); err != nil {
		return ReviewRecord{}, err
	}
	record.Topics = top.Topics
	for i, f := range result.Findings {
		reject := func(reason string) {
			record.Rejected = append(record.Rejected, RejectedFinding{ID: f.ID, Reason: reason})
		}
		extra := top.Findings[i]
		if _, admissible := sources[f.Anchor.Path]; !admissible {
			reject("the quote is in a file outside this unit and its counterparts")
			continue
		}
		var locations []ReviewLocation
		if raw, ok := extra["locations"]; ok && (json.Unmarshal(raw, &locations) != nil || locations == nil) {
			reject("locations must be an array of source quotes")
			continue
		}
		if err := validateReviewLocations(f, locations, sources); err != nil {
			reject(err.Error())
			continue
		}
		severity, _ := rawString(extra["severity"])
		severity = strings.ToLower(strings.TrimSpace(severity))
		if !severityWords[severity] {
			reject("severity must be critical, high, medium or low")
			continue
		}
		title, _ := rawString(extra["title"])
		claim, _ := rawString(extra["claim"])
		if strings.TrimSpace(title) == "" || strings.TrimSpace(claim) == "" {
			reject("title and claim are required")
			continue
		}
		cause, _ := rawString(extra["cause"])
		reproduction, _ := rawString(extra["reproduction"])
		kind, _ := rawString(extra["kind"])
		if (kind == "bug" || lens.ID == "reasoning.correctness") && strings.TrimSpace(reproduction) == "" {
			reject("a bug needs a reproducing command or test")
			continue
		}
		record.Findings = append(record.Findings, ReviewFinding{Locations: locations, ID: f.ID, Severity: severity, Title: strings.TrimSpace(title), Claim: strings.TrimSpace(claim), Cause: strings.TrimSpace(cause), Path: f.Anchor.Path, Line: f.Anchor.Line, Quote: f.Anchor.Text, Evidence: f.Evidence, Reproduction: strings.TrimSpace(reproduction)})
	}
	if len(top.Obligations) > 0 {
		if err := json.Unmarshal(top.Obligations, &record.Obligations); err != nil {
			return ReviewRecord{}, fmt.Errorf("obligations: %w", err)
		}
		receipts, err := toolReceipts(run)
		if err != nil {
			return ReviewRecord{}, err
		}
		record.Rejected = append(record.Rejected, checkObligationAnswers(inv, record.Obligations, sources, receipts, acceptedIDs(record.Findings))...)
	}
	if len(record.Rejected) > 0 {
		return record, &RefusedResultError{Rejected: record.Rejected}
	}
	out, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return ReviewRecord{}, err
	}
	return record, writeReviewFile(run, "reviews/"+lens.ID+"/"+unit.ID+".json", append(out, '\n'))
}

func acceptedIDs(findings []ReviewFinding) []string {
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.ID)
	}
	return out
}

// ReadReviewRecords reads every accepted reviewer result of a run, in lens then unit order.
func ReadReviewRecords(run string) ([]ReviewRecord, error) {
	dirs, err := filepath.Glob(filepath.Join(run, "reviews", "*", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(dirs)
	records := make([]ReviewRecord, 0, len(dirs))
	for _, path := range dirs {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var r ReviewRecord
		if err := json.Unmarshal(raw, &r); err != nil || r.Kind != ordinaryReviewKind || r.SchemaVersion != 1 || filepath.Base(path) != r.Unit+".json" || filepath.Base(filepath.Dir(path)) != r.Lens {
			return nil, fmt.Errorf("%s is not a review record", path)
		}
		records = append(records, r)
	}
	return records, nil
}

// GroupMember is one finding inside a group.
type GroupMember struct {
	Locations    []ReviewLocation `json:"locations,omitempty"`
	Lens         string           `json:"lens"`
	Unit         string           `json:"unit"`
	Finding      string           `json:"finding"`
	Severity     string           `json:"severity"`
	Title        string           `json:"title"`
	Claim        string           `json:"claim"`
	Line         uint64           `json:"line"`
	Quote        string           `json:"quote"`
	Reproduction string           `json:"reproduction,omitempty"`
}

// FindingGroup collects the findings that name one file and one root cause. It is challenged once.
type FindingGroup struct {
	ID          string        `json:"id"`
	Path        string        `json:"path"`
	Cause       string        `json:"cause"`
	Severity    string        `json:"severity"`
	Digest      string        `json:"digest"`
	Members     []GroupMember `json:"members"`
	MergedFrom  []string      `json:"mergedFrom,omitempty"`
	MergeReason string        `json:"mergeReason,omitempty"`
}

var spaceRun = regexp.MustCompile(`\s+`)

func causeKey(f ReviewFinding, lens string) string {
	cause := f.Cause
	if strings.TrimSpace(cause) == "" {
		cause = lens + ": " + f.Title
	}
	return strings.ToLower(strings.TrimSpace(spaceRun.ReplaceAllString(cause, " ")))
}

// GroupFindings groups accepted findings by file and root cause. Ids and digests are a function of the findings alone.
func GroupFindings(records []ReviewRecord) []FindingGroup {
	byKey := map[string]*FindingGroup{}
	var keys []string
	for _, r := range records {
		for _, f := range r.Findings {
			key := f.Path + "\x00" + causeKey(f, r.Lens)
			g, ok := byKey[key]
			if !ok {
				g = &FindingGroup{Path: f.Path, Cause: causeKey(f, r.Lens), Severity: f.Severity}
				byKey[key] = g
				keys = append(keys, key)
			}
			if severityRank(f.Severity) > severityRank(g.Severity) {
				g.Severity = f.Severity
			}
			g.Members = append(g.Members, GroupMember{Locations: f.Locations, Lens: r.Lens, Unit: r.Unit, Finding: f.ID, Severity: f.Severity, Title: f.Title, Claim: f.Claim, Line: f.Line, Quote: f.Quote, Reproduction: f.Reproduction})
		}
	}
	sort.Strings(keys)
	out := make([]FindingGroup, 0, len(keys))
	for i, key := range keys {
		g := byKey[key]
		sort.Slice(g.Members, func(a, b int) bool {
			x, y := g.Members[a], g.Members[b]
			return x.Lens+"\x00"+x.Unit+"\x00"+x.Finding < y.Lens+"\x00"+y.Unit+"\x00"+y.Finding
		})
		g.ID = fmt.Sprintf("g%03d", i+1)
		h := sha256.New()
		fmt.Fprintf(h, "%s\n%s\n", g.Path, g.Cause)
		for _, m := range g.Members {
			raw, _ := json.Marshal(m)
			h.Write(raw)
			h.Write([]byte{'\n'})
		}
		g.Digest = "sha256:" + hex.EncodeToString(h.Sum(nil))
		out = append(out, *g)
	}
	return out
}

// Challenge verdicts.
const (
	ChallengeConfirmed = "confirmed"
	ChallengeRefuted   = "refuted"
	ChallengeUncertain = "uncertain"
)

// ChallengeRecord is the accepted challenge of one group.
type ChallengeRecord struct {
	Status        string `json:"status,omitempty"`
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Group         string `json:"group"`
	Digest        string `json:"digest"`
	Verdict       string `json:"verdict"`
	Reason        string `json:"reason"`
	// Severity is the challenger's calibrated severity; empty keeps the lens's own.
	Severity string           `json:"severity,omitempty"`
	Disproof *ReasoningAnchor `json:"disproof,omitempty"`
}

// validChallengeSeverity admits a calibrated severity only on a group that stands; a refutation has none to calibrate.
func validChallengeSeverity(verdict, severity string) bool {
	if severity == "" {
		return true
	}
	return verdict != ChallengeRefuted && slices.Contains([]string{"critical", "high", "medium", "low"}, severity)
}

// ChallengeOutcome says which groups of a challenge result were recorded and which were refused.
type ChallengeOutcome struct {
	Recorded []string          `json:"recorded"`
	Rejected []RejectedFinding `json:"rejected"`
}

type challengeInput struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	Groups        []struct {
		Status   string `json:"status,omitempty"`
		Group    string `json:"group"`
		Digest   string `json:"digest"`
		Verdict  string `json:"verdict"`
		Reason   string `json:"reason"`
		Severity string `json:"severity,omitempty"`
		Disproof *struct {
			Path string `json:"path"`
			Line uint64 `json:"line"`
			Text string `json:"text"`
		} `json:"disproof"`
	} `json:"groups"`
}

// Disagreement is separate from confidence. Never hide a second location.
func validChallengeStatus(g FindingGroup, verdict, status string) bool {
	if status == "" {
		return true
	}
	if status != "disputed" || verdict != ChallengeUncertain || len(g.Members) < 2 {
		return false
	}
	first := g.Members[0]
	different := false
	for _, m := range g.Members {
		if m.Line == 0 || m.Line != first.Line {
			return false
		}
		if m.Lens != first.Lens {
			different = true
		}
	}
	return different
}

// IngestChallenge records a second agent's verdict on groups; a refutation counts only with a disproof quote that passes the check.
func IngestChallenge(run string, raw []byte) (ChallengeOutcome, error) {
	root, err := OrdinaryRoot(run)
	if err != nil {
		return ChallengeOutcome{}, err
	}
	files, err := ReadFrozenFiles(run)
	if err != nil {
		return ChallengeOutcome{}, err
	}
	plan, err := ReadReviewPlan(run)
	if err != nil {
		return ChallengeOutcome{}, fmt.Errorf("the run has no review plan: run legion audit units first (%w)", err)
	}
	records, err := ReadReviewRecords(run)
	if err != nil {
		return ChallengeOutcome{}, err
	}
	current, err := reviewedGroups(run, files, records)
	if err != nil {
		return ChallengeOutcome{}, err
	}
	groups := map[string]FindingGroup{}
	for _, g := range current {
		groups[g.ID] = g
	}
	var in challengeInput
	if err := json.Unmarshal(raw, &in); err != nil || in.Kind != ordinaryChallengeKind || in.SchemaVersion != 1 {
		return ChallengeOutcome{}, errors.New("not a legion-audit-challenge result")
	}
	byPath := map[string]FrozenFile{}
	for _, f := range files.Files {
		byPath[f.Path] = f
	}
	out := ChallengeOutcome{Recorded: []string{}, Rejected: []RejectedFinding{}}
	for _, c := range in.Groups {
		reject := func(reason string) {
			out.Rejected = append(out.Rejected, RejectedFinding{ID: c.Group, Reason: reason})
		}
		g, ok := groups[c.Group]
		switch {
		case !ok:
			reject("no such group")
			continue
		case c.Digest != g.Digest:
			reject("the group changed since it was handed out")
			continue
		case c.Verdict != ChallengeConfirmed && c.Verdict != ChallengeRefuted && c.Verdict != ChallengeUncertain:
			reject("verdict must be confirmed, refuted or uncertain")
			continue
		case !validChallengeStatus(g, c.Verdict, c.Status):
			reject("disputed requires uncertainty and different lenses at one location")
			continue
		case strings.TrimSpace(c.Reason) == "":
			reject("a reason is required")
			continue
		case !validChallengeSeverity(c.Verdict, c.Severity):
			reject("severity must be critical, high, medium or low, on a confirmed or uncertain verdict")
			continue
		}
		target := filepath.Join(run, "challenges", g.ID+".json")
		if _, err := os.Lstat(target); err == nil {
			reject("the group was already challenged")
			continue
		}
		record := ChallengeRecord{SchemaVersion: 1, Kind: ordinaryChallengeKind, Group: g.ID, Digest: g.Digest, Status: c.Status, Verdict: c.Verdict, Reason: strings.TrimSpace(c.Reason), Severity: c.Severity}
		if c.Verdict == ChallengeRefuted {
			if c.Disproof == nil {
				reject("a refutation needs a disproof quote")
				continue
			}
			anchor := ReasoningAnchor{Path: c.Disproof.Path, Line: c.Disproof.Line, Text: c.Disproof.Text}
			sources, err := plan.disproofSources(run, root, byPath, g, anchor.Path)
			if err != nil {
				reject(err.Error())
				continue
			}
			if err := validateReasoningAnchor(anchor, sources); err != nil {
				reject("disproof quote refused: " + err.Error())
				continue
			}
			record.Disproof = &anchor
		}
		doc, err := json.MarshalIndent(record, "", "  ")
		if err != nil {
			return ChallengeOutcome{}, err
		}
		if err := writeReviewFile(run, "challenges/"+g.ID+".json", append(doc, '\n')); err != nil {
			return ChallengeOutcome{}, err
		}
		out.Recorded = append(out.Recorded, g.ID)
	}
	return out, nil
}

// ReadChallengeRecords reads the accepted challenges, keyed by group id.
func ReadChallengeRecords(run string) (map[string]ChallengeRecord, error) {
	paths, err := filepath.Glob(filepath.Join(run, "challenges", "*.json"))
	if err != nil {
		return nil, err
	}
	out := map[string]ChallengeRecord{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var r ChallengeRecord
		if err := json.Unmarshal(raw, &r); err != nil || r.Kind != ordinaryChallengeKind || r.SchemaVersion != 1 || filepath.Base(path) != r.Group+".json" {
			return nil, fmt.Errorf("%s is not a challenge record", path)
		}
		out[r.Group] = r
	}
	return out, nil
}
