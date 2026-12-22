package audit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ObservationTask is reproducible from the frozen providers. Related controls
// are reviewed only after the individual observations have a disposition.
type ObservationTask struct {
	Subject         string                `json:"subject"`
	Stage           string                `json:"stage"`
	InputDigest     string                `json:"inputDigest"`
	Items           []Observation         `json:"items"`
	Prior           []ObservationDecision `json:"prior,omitempty"`
	ModelDigest     string                `json:"modelDigest,omitempty"`
	RelationsDigest string                `json:"relationsDigest,omitempty"`
}

type ObservationDecision struct {
	Subject      string            `json:"subject"`
	InputDigest  string            `json:"inputDigest"`
	Reviewer     string            `json:"reviewer"`
	FreshContext bool              `json:"freshContext"`
	Verdict      string            `json:"verdict"`
	Reason       string            `json:"reason"`
	Anchors      []ReasoningAnchor `json:"anchors"`
	Controls     string            `json:"controls,omitempty"`
	Connection   string            `json:"connection,omitempty"`
	Exclusions   []string          `json:"exclusions,omitempty"`
}

type decisionBatch struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Kind          string                `json:"kind"`
	Decisions     []ObservationDecision `json:"decisions"`
}

func decisionFile(id string) string {
	return strings.TrimPrefix(bytesDigest([]byte(id)), "sha256:") + ".json"
}

func decodeDecisions(raw []byte, dest any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("extra data after decision document")
	}
	return nil
}

func observationInputs(run string, r *OrdinaryRun) (observationSet, []policyRelation, error) {
	var set observationSet
	if r.Facts.Observations != ObservationIndex || r.Facts.OutputIndex != OrdinaryEvidenceIndex {
		return set, nil, errors.New("unexpected observation or output index")
	}
	root, err := os.OpenRoot(run)
	if err != nil {
		return set, nil, err
	}
	defer root.Close()
	info, err := root.Lstat("checks")
	if err != nil || !info.IsDir() {
		return set, nil, errors.New("missing or redirected checks directory")
	}
	raw, err := root.ReadFile(OrdinaryEvidenceIndex)
	var index map[string]string
	if err != nil || json.Unmarshal(raw, &index) != nil {
		return set, nil, errors.New("invalid observation output index")
	}
	outputs := map[string][]byte{}
	names := []string{ObservationIndex, executedOutputName(surfaceCheck), executedOutputName(relationshipCheck)}
	for _, name := range candidateSuites {
		if _, ok := index[executedOutputName(name)]; ok {
			names = append(names, executedOutputName(name))
		}
	}
	for _, name := range names {
		path := filepath.FromSlash(name)
		info, err := root.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			return set, nil, fmt.Errorf("missing or redirected observation evidence %s", name)
		}
		raw, err := root.ReadFile(path)
		if err != nil || index[name] != bytesDigest(raw) {
			return set, nil, fmt.Errorf("missing or changed observation evidence %s", name)
		}
		outputs[name] = raw
	}
	set = collectSuiteObservations(r.Files, outputs)
	model, relations := outputs[executedOutputName(surfaceCheck)], outputs[executedOutputName(relationshipCheck)]
	set.ModelDigest, set.RelationsDigest = bytesDigest(model), bytesDigest(relations)
	if !bytes.Equal(outputs[ObservationIndex], objectBytes(set)) {
		return set, nil, errors.New("observation index differs from the frozen suite results")
	}
	var inventory struct {
		Kind        string
		FilesDigest string
		Sources     []policySubject
	}
	var links struct {
		Kind          string
		ModelDigest   string
		Relationships []policyRelation
	}
	if json.Unmarshal(model, &inventory) != nil || inventory.Kind != "security-model" || inventory.FilesDigest != r.Files.Digest ||
		json.Unmarshal(relations, &links) != nil || links.Kind != "attack-path-hypotheses" || links.ModelDigest != set.ModelDigest {
		return set, nil, errors.New("relationship evidence does not match source model")
	}
	selected := map[string]bool{}
	for _, subject := range inventory.Sources {
		selected[subject.File] = true
	}
	for _, row := range r.Rows {
		if row.ID == surfaceCheck && row.Status == CheckChecked && row.Files != len(selected) {
			return set, nil, errors.New("incomplete source model")
		}
	}
	computed, expected, _ := policyEvidence(r.Files, selected, set.Items)
	if !bytes.Equal(objectBytes(computed), objectBytes(inventory.Sources)) || !bytes.Equal(objectBytes(expected), objectBytes(links.Relationships)) {
		return set, nil, errors.New("source or relationship evidence differs from observations")
	}
	return set, links.Relationships, nil
}

func readDecisions(run string) (map[string]ObservationDecision, error) {
	found := map[string]ObservationDecision{}
	dir := filepath.Join(run, "decisions")
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return found, nil
	}
	if err != nil || !info.IsDir() {
		return nil, errors.New("invalid decisions directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("invalid decision file %s", entry.Name())
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		var d ObservationDecision
		if err != nil || decodeDecisions(data, &d) != nil || entry.Name() != decisionFile(d.Subject) {
			return nil, fmt.Errorf("invalid recorded decision %s", entry.Name())
		}
		found[d.Subject] = d
	}
	return found, nil
}

func validateDecision(task ObservationTask, d ObservationDecision, src map[string][]byte) error {
	if d.Subject != task.Subject || d.InputDigest != task.InputDigest || !d.FreshContext || strings.TrimSpace(d.Reviewer) == "" || strings.TrimSpace(d.Reason) == "" {
		return errors.New("decision must identify its frozen inputs, fresh reviewer and reason")
	}
	switch d.Verdict {
	case ChallengeConfirmed, ChallengeRefuted, ChallengeUncertain:
	default:
		return errors.New("invalid observation verdict")
	}
	for _, prior := range task.Prior {
		if strings.EqualFold(strings.TrimSpace(prior.Reviewer), strings.TrimSpace(d.Reviewer)) {
			return errors.New("a follow-up needs an independent reviewer")
		}
		if task.Stage == chainCheck && d.Verdict == ChallengeConfirmed && prior.Verdict != ChallengeConfirmed {
			return errors.New("related controls cannot be confirmed with a refuted member")
		}
	}
	for _, o := range task.Items {
		if strings.EqualFold(strings.TrimSpace(d.Reviewer), o.Provider) {
			return errors.New("provider cannot adjudicate its own observation")
		}
	}
	if d.Verdict != ChallengeUncertain {
		if len(d.Exclusions) > 0 {
			return errors.New("excluded observations require an uncertain verdict")
		}
		if task.Stage == chainCheck && (strings.TrimSpace(d.Controls) == "" || strings.TrimSpace(d.Connection) == "") {
			return errors.New("a relationship decision requires both control and connection evidence")
		}
		if len(task.Items) == 0 && (task.Stage != chainCheck || d.Verdict != ChallengeRefuted) {
			return errors.New("an empty relationship set cannot confirm a relationship")
		}
	}
	for _, a := range d.Anchors {
		if err := validateReasoningAnchor(a, src); err != nil {
			return err
		}
	}
	for _, o := range task.Items {
		if d.Verdict == ChallengeUncertain {
			continue
		}
		ok := false
		for _, a := range d.Anchors {
			end := a.Line + uint64(strings.Count(strings.TrimRight(normalizeReasoningNewlines(a.Text), "\n"), "\n"))
			if a.Path == o.Path && (d.Verdict == ChallengeRefuted || a.Line <= uint64(o.Line) && uint64(o.Line) <= end) {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("missing source evidence for %s", o.ID)
		}
	}
	return nil
}

func decisionSources(root string, r *OrdinaryRun, tasks []ObservationTask) (map[string][]byte, error) {
	paths := map[string]bool{}
	dependencies := map[string][]byte{}
	for _, t := range tasks {
		for _, o := range t.Items {
			if !strings.HasPrefix(o.Path, depVirtualPrefix) || r.Plan == nil {
				paths[o.Path] = true
				continue
			}
			raw, err := r.Plan.readDependencyFile(o.Path, o.SourceDigest)
			if err != nil {
				return nil, err
			}
			dependencies[o.Path] = raw
		}
	}
	var selected []FrozenFile
	for _, f := range r.Files.Judged() {
		if paths[f.Path] {
			selected = append(selected, f)
		}
	}
	if len(selected) != len(paths) {
		return nil, errors.New("missing frozen decision source")
	}
	src, err := ReadJudgedSources(root, selected)
	if err != nil {
		return nil, err
	}
	for name, raw := range dependencies {
		src[name] = raw
	}
	return src, nil
}

// IngestObservationDecisions checks the complete batch before writing anything.
// Immutable per-subject files allow interrupted work to be resumed.
func IngestObservationDecisions(run string, raw []byte) (int, error) {
	var batch decisionBatch
	if err := decodeDecisions(raw, &batch); err != nil {
		return 0, err
	}
	if batch.Kind != "legion-observation-decisions" || batch.SchemaVersion != 1 || len(batch.Decisions) == 0 {
		return 0, errors.New("expected a non-empty legion-observation-decisions batch")
	}
	root, err := OrdinaryRoot(run)
	if err != nil {
		return 0, err
	}
	r, err := ComputeOrdinaryRun(run)
	if err != nil {
		return 0, err
	}
	index := map[string]ObservationTask{}
	for _, t := range r.Pending {
		index[t.Subject] = t
	}
	var tasks []ObservationTask
	for _, d := range batch.Decisions {
		task, ok := index[d.Subject]
		if !ok {
			return 0, fmt.Errorf("unknown, answered or repeated observation %q", d.Subject)
		}
		delete(index, d.Subject)
		tasks = append(tasks, task)
	}
	src, err := decisionSources(root, r, tasks)
	if err != nil {
		return 0, err
	}
	for i, d := range batch.Decisions {
		if err := validateDecision(tasks[i], d, src); err != nil {
			return 0, fmt.Errorf("%s: %w", d.Subject, err)
		}
	}
	for i, d := range batch.Decisions {
		if err := writeReviewFile(run, "decisions/"+decisionFile(d.Subject), objectBytes(d)); err != nil {
			return i, err
		}
	}
	return len(batch.Decisions), nil
}

func taskWithInputs(stage string, items []Observation, prior []ObservationDecision, set observationSet) ObservationTask {
	task := ObservationTask{Stage: stage, Items: items, Prior: prior}
	if stage == chainCheck {
		task.ModelDigest = set.ModelDigest
		task.RelationsDigest = set.RelationsDigest
	}
	task.Subject = stage + "/" + strings.TrimPrefix(bytesDigest(objectBytes(items)), "sha256:")
	task.InputDigest = bytesDigest(objectBytes([]any{set.FilesDigest, task}))
	return task
}

// writeReviewFile refuses a redirected parent, a traversal or an overwrite.
// The run is private even on hosts with a permissive umask.
func writeReviewFile(run, name string, data []byte) error {
	if _, err := OrdinaryRoot(run); err != nil {
		return err
	}
	parts := strings.Split(name, "/")
	if !filepath.IsLocal(filepath.FromSlash(name)) || len(parts) < 2 || (name != groupingFile && !slices.Contains([]string{"decisions", "reviews", "challenges", "units", "invocations", "causes"}, parts[0])) {
		return errors.New("invalid review artifact path")
	}
	root, err := os.OpenRoot(run)
	if err != nil {
		return err
	}
	defer root.Close()
	if parts[0] == "reviews" {
		if _, err := root.Lstat("grouping"); !errors.Is(err, os.ErrNotExist) {
			return errors.New("reviews already grouped. Resume into a new run to add reviews")
		}
	}
	dir := ""
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.Contains(part, "\\") {
			return errors.New("invalid review path component")
		}
	}
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		if err := root.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("redirected or missing review directory %q", dir)
		}
	}
	f, err := root.OpenFile(filepath.FromSlash(name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	return errors.Join(err, closeErr)
}
