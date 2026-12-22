package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	causesKind = "legion-audit-causes"
	causesFile = "causes/causes.json"
	maxCauses  = 30
)

var causeEvidenceKinds = []string{"traced", "reviewer-inferred", "runtime-witness"}

// CauseGroupRef cites one challenged group by its id and digest.
type CauseGroupRef struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

// CauseSummary is a report-level root cause over confirmed groups. It never
// changes a group, its digest or its challenge.
type CauseSummary struct {
	ID        string          `json:"id"`
	Title     string          `json:"title"`
	Effect    string          `json:"effect"`
	Owner     string          `json:"owner"`
	Consumers []string        `json:"consumers"`
	Groups    []CauseGroupRef `json:"groups"`
	Impact    string          `json:"impact"`
	Evidence  string          `json:"evidence"`
	FixOwner  string          `json:"fixOwner"`
	Witness   string          `json:"witness"`
}

// CitedStrength is something a reviewer reported as sound, with a source quote.
// The quote check proves that the lines exist, not that the claim holds.
type CitedStrength struct {
	Claim string `json:"claim"`
	Path  string `json:"path"`
	Line  uint64 `json:"line"`
	Text  string `json:"text"`
}

// CauseSummaries is causes/causes.json, written once after the challenge.
type CauseSummaries struct {
	SchemaVersion int             `json:"schemaVersion"`
	Kind          string          `json:"kind"`
	Causes        []CauseSummary  `json:"causes"`
	Strengths     []CitedStrength `json:"strengths"`
}

// confirmedGroups maps the id of each group a challenge confirmed to its current digest.
func confirmedGroups(run string, files FrozenFiles) (map[string]string, error) {
	records, err := ReadReviewRecords(run)
	if err != nil {
		return nil, err
	}
	challenges, err := ReadChallengeRecords(run)
	if err != nil {
		return nil, err
	}
	groups, err := reviewedGroups(run, files, records)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, g := range groups {
		if c, ok := challenges[g.ID]; ok && c.Digest == g.Digest && c.Verdict == ChallengeConfirmed {
			out[g.ID] = g.Digest
		}
	}
	return out, nil
}

func boundedWords(s string, limit int) bool {
	s = strings.TrimSpace(s)
	return s != "" && len(s) <= limit
}

// checkCauseSummaries refuses a summary that cites an unconfirmed or changed
// group, cites a group twice, or carries an unbounded or unknown field.
func checkCauseSummaries(doc CauseSummaries, confirmed map[string]string) error {
	if doc.SchemaVersion != 1 || doc.Kind != causesKind {
		return errors.New("not a legion-audit-causes document")
	}
	if len(doc.Causes) > maxCauses || len(doc.Strengths) > maxCauses {
		return fmt.Errorf("at most %d causes and %d strengths are allowed", maxCauses, maxCauses)
	}
	ids, cited := map[string]bool{}, map[string]bool{}
	for _, c := range doc.Causes {
		if !boundedWords(c.ID, 64) || ids[c.ID] || !boundedWords(c.Title, 200) || !boundedWords(c.Effect, 600) || !boundedWords(c.Owner, 200) ||
			!boundedWords(c.Impact, 400) || !boundedWords(c.FixOwner, 200) || !boundedWords(c.Witness, 400) || !slices.Contains(causeEvidenceKinds, c.Evidence) || len(c.Groups) == 0 || len(c.Groups) > 20 || len(c.Consumers) > 20 {
			return fmt.Errorf("invalid cause %q: every field is required and bounded, and evidence is one of %s", c.ID, strings.Join(causeEvidenceKinds, ", "))
		}
		ids[c.ID] = true
		for _, consumer := range c.Consumers {
			if !boundedWords(consumer, 200) {
				return fmt.Errorf("invalid consumer in cause %s", c.ID)
			}
		}
		for _, g := range c.Groups {
			digest, ok := confirmed[g.ID]
			if !ok || digest != g.Digest {
				return fmt.Errorf("cause %s cites group %s, which is not confirmed at that digest", c.ID, g.ID)
			}
			if cited[g.ID] {
				return fmt.Errorf("group %s is cited by two causes; different causes stay separate", g.ID)
			}
			cited[g.ID] = true
		}
	}
	for _, s := range doc.Strengths {
		if !boundedWords(s.Claim, 400) || !safeReasoningPath(s.Path) {
			return errors.New("invalid strength")
		}
	}
	return nil
}

// checkStrengthQuotes proves each strength quotes whole lines of a judged file.
func checkStrengthQuotes(root string, files FrozenFiles, doc CauseSummaries) error {
	byPath := map[string]FrozenFile{}
	for _, f := range files.Judged() {
		byPath[f.Path] = f
	}
	for _, s := range doc.Strengths {
		f, ok := byPath[s.Path]
		if !ok {
			return fmt.Errorf("strength cites %s, which is not a judged file", s.Path)
		}
		src, err := ReadJudgedSources(root, []FrozenFile{f})
		if err != nil {
			return err
		}
		if err := validateReasoningAnchor(ReasoningAnchor{Path: s.Path, Line: s.Line, Text: s.Text}, src); err != nil {
			return fmt.Errorf("strength at %s:%d: %w", s.Path, s.Line, err)
		}
	}
	return nil
}

// StoreCauseSummaries validates and stores the report-level cause summaries once.
func StoreCauseSummaries(run string, raw []byte) (CauseSummaries, error) {
	var doc CauseSummaries
	root, err := OrdinaryRoot(run)
	if err != nil {
		return doc, err
	}
	files, err := ReadFrozenFiles(run)
	if err != nil {
		return doc, err
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return CauseSummaries{}, errors.New("not a legion-audit-causes document")
	}
	confirmed, err := confirmedGroups(run, files)
	if err != nil {
		return CauseSummaries{}, err
	}
	if err := checkCauseSummaries(doc, confirmed); err != nil {
		return CauseSummaries{}, err
	}
	if err := checkStrengthQuotes(root, files, doc); err != nil {
		return CauseSummaries{}, err
	}
	if _, err := os.Lstat(filepath.Join(run, filepath.FromSlash(causesFile))); err == nil {
		return CauseSummaries{}, errors.New("the cause summaries of this run are already recorded")
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return CauseSummaries{}, err
	}
	return doc, writeReviewFile(run, causesFile, append(out, '\n'))
}

// ReadCauseSummaries returns the stored summaries, or nil when the run has none.
func ReadCauseSummaries(run string) (*CauseSummaries, error) {
	root, err := os.OpenRoot(run)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := filepath.FromSlash(causesFile)
	info, err := root.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, errors.New("the cause summaries are unreadable or redirected")
	}
	raw, err := root.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var doc CauseSummaries
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, errors.New("the cause summaries are not valid JSON")
	}
	return &doc, nil
}

// verifyCauseSummaries re-checks stored summaries against the groups and sources as they are now.
func verifyCauseSummaries(run, root string, files FrozenFiles) []string {
	doc, err := ReadCauseSummaries(run)
	if err != nil {
		return []string{err.Error()}
	}
	if doc == nil {
		return nil
	}
	confirmed, err := confirmedGroups(run, files)
	if err != nil {
		return []string{err.Error()}
	}
	if err := checkCauseSummaries(*doc, confirmed); err != nil {
		return []string{err.Error()}
	}
	if err := checkStrengthQuotes(root, files, *doc); err != nil {
		return []string{err.Error()}
	}
	return nil
}

func renderCauseSummaries(b *strings.Builder, doc *CauseSummaries) {
	if doc == nil || (len(doc.Causes) == 0 && len(doc.Strengths) == 0) {
		return
	}
	if len(doc.Causes) > 0 {
		b.WriteString("## Root causes\n\nEach row summarizes confirmed groups and changes none of them. Causes are listed in the order the summary ranks them. A reviewer-inferred risk is not a runtime witness.\n\n")
		b.WriteString("| Cause | Observed effect | Owner and consumers | Impact | Evidence | Fix owner | Acceptance witness | Groups |\n|---|---|---|---|---|---|---|---|\n")
		for _, c := range doc.Causes {
			var refs []string
			for _, g := range c.Groups {
				short := strings.TrimPrefix(g.Digest, "sha256:")
				refs = append(refs, reportCode(g.ID+"@"+short[:min(12, len(short))]))
			}
			owner := c.Owner
			if len(c.Consumers) > 0 {
				owner += "; consumers: " + strings.Join(c.Consumers, ", ")
			}
			fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s | %s | %s |\n", reportText(c.Title), reportText(c.Effect), reportText(owner), reportText(c.Impact), reportText(c.Evidence), reportText(c.FixOwner), reportText(c.Witness), strings.Join(refs, " "))
		}
		b.WriteString("\n")
	}
	if len(doc.Strengths) > 0 {
		b.WriteString("## Strengths reviewers reported\n\nEach quotes source lines that exist. The audit checked the quotes, not the claims, so none of these is verified.\n\n")
		for _, s := range doc.Strengths {
			fmt.Fprintf(b, "- %s %s, line %d: %s\n", reportText(s.Claim), reportCode(s.Path), s.Line, reportCode(strings.ReplaceAll(strings.TrimSpace(s.Text), "\n", " / ")))
		}
		b.WriteString("\n")
	}
}
