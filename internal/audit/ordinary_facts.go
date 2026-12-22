package audit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

const (
	// OrdinaryFactsKind names facts.json of an ordinary (unsigned) audit run.
	OrdinaryFactsKind = "legion-audit-facts"
	// OrdinaryLensesKind names lenses.json, the files each reviewer lens must read.
	OrdinaryLensesKind = "legion-audit-lenses"
)

// FactsFiles summarises the frozen file list inside facts.json.
type FactsFiles struct {
	Count     int            `json:"count"`
	Judged    int            `json:"judged"`
	NotJudged map[string]int `json:"notJudged"`
	Digest    string         `json:"digest"`
}

// OrdinaryFacts is facts.json of an ordinary run; it holds no clock, no random id and no absolute path.
type OrdinaryFacts struct {
	SchemaVersion int            `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	Commit        string         `json:"commit"`
	Tree          string         `json:"tree"`
	Dirty         bool           `json:"dirty"`
	Files         FactsFiles     `json:"files"`
	Gate          GateFacts      `json:"gate"`
	Observations  string         `json:"observations,omitempty"`
	Visual        []string       `json:"visual,omitempty"`
	OutputIndex   string         `json:"outputIndex,omitempty"`
	Tools         []ToolRecord   `json:"tools"`
	Checks        []CheckRow     `json:"checks"`
	Findings      []ToolFinding  `json:"findings"`
	Counts        map[string]int `json:"counts"`
}

// NewOrdinaryFacts assembles facts.json from the parts of a run. Tools and rows keep a fixed order.
func NewOrdinaryFacts(git GitFacts, files FrozenFiles, gate GateFacts, tools []ToolRecord, rows []CheckRow, findings []ToolFinding) OrdinaryFacts {
	sort.SliceStable(tools, func(i, j int) bool { return tools[i].Check+"\x00"+tools[i].Name < tools[j].Check+"\x00"+tools[j].Name })
	if tools == nil {
		tools = []ToolRecord{}
	}
	if findings == nil {
		findings = []ToolFinding{}
	}
	return OrdinaryFacts{
		SchemaVersion: 2, Kind: OrdinaryFactsKind, Commit: git.Commit, Tree: git.Tree, Dirty: git.Dirty,
		Files: FactsFiles{Count: len(files.Files), Judged: len(files.Judged()), NotJudged: files.SkipCounts(), Digest: files.Digest},
		Gate:  gate, Tools: tools, Checks: rows, Findings: findings, Counts: CheckCounts(rows),
	}
}

// WriteOrdinaryFacts writes facts.json into the run folder.
func WriteOrdinaryFacts(dir string, facts OrdinaryFacts) error {
	raw, err := json.MarshalIndent(facts, "", "  ")
	if err != nil {
		return err
	}
	return writeRunFile(dir, "facts.json", append(raw, '\n'))
}

// IsOrdinaryRun reports whether dir holds an ordinary run, told apart from an old signed run by the kind of facts.json.
func IsOrdinaryRun(dir string) bool {
	raw, err := os.ReadFile(filepath.Join(dir, "facts.json"))
	if err != nil {
		return false
	}
	var head struct {
		Kind          string `json:"kind"`
		SchemaVersion int    `json:"schemaVersion"`
	}
	return json.Unmarshal(raw, &head) == nil && head.Kind == OrdinaryFactsKind && head.SchemaVersion == 2
}

// ReadOrdinaryFacts reads facts.json and checks it against files.json.
func ReadOrdinaryFacts(dir string) (OrdinaryFacts, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "facts.json"))
	if err != nil {
		return OrdinaryFacts{}, err
	}
	var facts OrdinaryFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		return OrdinaryFacts{}, fmt.Errorf("facts.json is not valid: %w", err)
	}
	if facts.Kind != OrdinaryFactsKind || facts.SchemaVersion != 2 {
		return OrdinaryFacts{}, errors.New("facts.json is not an ordinary audit run")
	}
	files, err := ReadFrozenFiles(dir)
	if err != nil {
		return OrdinaryFacts{}, err
	}
	if files.Digest != facts.Files.Digest {
		return OrdinaryFacts{}, errors.New("facts.json names a different file list than files.json")
	}
	seen := map[string]bool{}
	for _, row := range facts.Checks {
		if seen[row.ID] {
			return OrdinaryFacts{}, fmt.Errorf("check %s appears twice in facts.json", row.ID)
		}
		seen[row.ID] = true
		switch row.Status {
		case CheckChecked, CheckNA, CheckGap:
		default:
			return OrdinaryFacts{}, fmt.Errorf("check %s has the state %q", row.ID, row.Status)
		}
		if row.Status == CheckGap && len(row.Gaps) == 0 {
			return OrdinaryFacts{}, fmt.Errorf("check %s is a GAP with no reason", row.ID)
		}
	}
	return facts, nil
}

// LensScope is the set of judged files one reviewer lens must read.
type LensScope struct {
	Contract string   `json:"contract"`
	Paths    []string `json:"paths"`
}

// LensScopes is lenses.json.
type LensScopes struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Kind          string               `json:"kind"`
	FilesDigest   string               `json:"filesDigest"`
	Lenses        map[string]LensScope `json:"lenses"`
}

// SampleOnlyLenses names the lenses whose every readable file is a sample, bundle or record: nothing of this
// repository's own is left for them to judge.
func SampleOnlyLenses(plan *NativePlan, files FrozenFiles) map[string]bool {
	out := map[string]bool{}
	for _, p := range plan.Providers {
		set, err := plan.DenominatorPaths(p.ID)
		if !p.PendingHost || err != nil {
			continue
		}
		skipped, judged := 0, 0
		for _, f := range files.Files {
			switch {
			case !set[f.Path]:
			case f.Judged:
				judged++
			case f.readable():
				skipped++
			}
		}
		out[p.ID] = skipped > 0 && judged == 0
	}
	return out
}

// BuildLensScopes lists the judged files of each planned reviewer lens; a lens that cannot be evaluated gets no entry.
func BuildLensScopes(plan *NativePlan, files FrozenFiles) LensScopes {
	judged := map[string]bool{}
	for _, f := range files.Judged() {
		judged[f.Path] = true
	}
	out := LensScopes{SchemaVersion: 1, Kind: OrdinaryLensesKind, FilesDigest: files.Digest, Lenses: map[string]LensScope{}}
	for _, p := range plan.Providers {
		if !p.PendingHost {
			continue
		}
		contract, ok := reasoningContractFor(p.ID)
		if !ok {
			continue
		}
		set, err := plan.DenominatorPaths(p.ID)
		if err != nil {
			continue
		}
		paths := make([]string, 0, len(set))
		for path := range set {
			if judged[path] {
				paths = append(paths, path)
			}
		}
		if len(paths) == 0 {
			continue
		}
		// Prose, configuration and otherwise unassigned text also need a reader.
		if p.ID == "reasoning.ai-slop" {
			paths = paths[:0]
			for path := range judged {
				paths = append(paths, path)
			}
		}
		sort.Strings(paths)
		out.Lenses[p.ID] = LensScope{Contract: contract.Contract, Paths: paths}
	}
	return out
}

// WriteLensScopes writes lenses.json into the run folder.
func WriteLensScopes(dir string, scopes LensScopes) error {
	raw, err := json.MarshalIndent(scopes, "", "  ")
	if err != nil {
		return err
	}
	return writeRunFile(dir, "lenses.json", append(raw, '\n'))
}

// ReadLensScopes reads lenses.json and checks that it belongs to the frozen file list.
func ReadLensScopes(dir string, files FrozenFiles) (LensScopes, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "lenses.json"))
	if err != nil {
		return LensScopes{}, err
	}
	var scopes LensScopes
	if err := json.Unmarshal(raw, &scopes); err != nil {
		return LensScopes{}, fmt.Errorf("lenses.json is not valid: %w", err)
	}
	if scopes.Kind != OrdinaryLensesKind || scopes.SchemaVersion != 1 || scopes.FilesDigest != files.Digest {
		return LensScopes{}, errors.New("lenses.json does not belong to this file list")
	}
	return scopes, nil
}

// OrdinaryRoot returns the folder an ordinary run belongs to: the run folder sits at <folder>/.audit/<id>.
func OrdinaryRoot(run string) (string, error) {
	abs, err := filepath.Abs(run)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(abs)
	if filepath.Base(parent) != ".audit" {
		return "", fmt.Errorf("%s is not a run folder: it does not sit under a .audit folder", run)
	}
	for _, p := range []string{parent, abs} {
		if stat, e := os.Lstat(p); e != nil || !stat.IsDir() {
			return "", fmt.Errorf("expected a real run directory at %s", p)
		}
	}
	return filepath.Dir(parent), nil
}
