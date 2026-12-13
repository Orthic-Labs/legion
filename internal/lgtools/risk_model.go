package lgtools

import (
	"fmt"
	"regexp"

	"github.com/Orthic-Labs/legion/internal/repoctx"
	"github.com/Orthic-Labs/legion/internal/route"
)

// This file ports the decision-model half of bin/lg-risk: LEVELS, model_scores
// and the combination rule in main. The model is the route.Decider the caller
// supplies (lg.decide). With no decider the heuristic result stands.

const (
	riskChunk     = 32
	riskTextCap   = 4000
	riskConfFloor = 0.5
)

// riskLevels is LEVELS: the four criteria a hunk is scored against.
var riskLevels = []string{
	"trivial: formatting, comments, docs, renames with no behavior change, or new tests only",
	"low: local logic change whose effect is visible in the hunk and covered by nearby tests",
	"medium: changes behavior other code depends on: error handling, data shapes, config, defaults, queries",
	"high: security, auth, permissions, money, data migration or deletion, concurrency, or a public API contract",
}

var unsafeKeyRE = regexp.MustCompile(`[^A-Za-z0-9_]`)

// RiskModel is the decision model lg-risk consults. Ask is lg.decide. Name is
// the backend name that is printed as model=. A nil Ask means no model.
type RiskModel struct {
	Ask  route.Decider
	Name string
}

// modelItem is one hunk sent to the model: its id and the text the model reads.
type modelItem struct {
	ID   string
	Text string
}

// modelItems is the items dict of lg-risk: hunks outside the docs paths, keyed
// by hunk id, with "file\ntext" as the text. A later hunk with the same id
// replaces an earlier one, as a Python dict does.
func modelItems(hunks []repoctx.Hunk) []modelItem {
	index := map[string]int{}
	var out []modelItem
	for _, h := range hunks {
		if docsPath.MatchString(h.File) {
			continue
		}
		item := modelItem{ID: h.ID, Text: h.File + "\n" + h.Text}
		if i, seen := index[h.ID]; seen {
			out[i] = item
			continue
		}
		index[h.ID] = len(out)
		out = append(out, item)
	}
	return out
}

// safeKey is the question name for a hunk id: every character outside
// [A-Za-z0-9_] becomes "_".
func safeKey(id string) string {
	return unsafeKeyRE.ReplaceAllString(id, "_")
}

// ModelScores is lg-risk's model_scores: the model's answer for each item, in
// chunks of 32 items. An answer without an index is dropped. A decider error
// stops the scoring, and the caller falls back to heuristics.
func ModelScores(items []modelItem, ask route.Decider) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	for start := 0; start < len(items); start += riskChunk {
		end := start + riskChunk
		if end > len(items) {
			end = len(items)
		}
		chunk := items[start:end]
		stateItems := map[string]any{}
		questions := map[string]any{}
		safe := make([]string, len(chunk))
		for i, item := range chunk {
			s := safeKey(item.ID)
			safe[i] = s
			stateItems[s] = repoctx.RunePrefix(item.Text, riskTextCap)
			questions[s] = map[string]any{
				"type":         "score",
				"instructions": fmt.Sprintf("How risky is it to merge this diff hunk without careful review? Judge only `items.%s`.", s),
				"criteria":     riskLevels,
			}
		}
		answers, err := ask(map[string]any{"items": stateItems}, questions, "risk")
		if err != nil {
			return nil, err
		}
		for i, item := range chunk {
			a, ok := answers[safe[i]].(map[string]any)
			if !ok {
				continue
			}
			if idx, present := a["index"]; present && idx != nil {
				out[item.ID] = a
			}
		}
	}
	return out, nil
}

// modelIndex reads the model's index for a hunk. ok is false when the index is
// not a number between 0 and 3, the four levels of the tier table.
func modelIndex(a map[string]any) (int, bool) {
	f, ok := a["index"].(float64)
	if !ok || f < 0 || f > 3 || f != float64(int(f)) {
		return 0, false
	}
	return int(f), true
}

// modelConfidence is answer.get("confidence") or 0.
func modelConfidence(a map[string]any) float64 {
	f, _ := a["confidence"].(float64)
	return f
}

// combineModel applies the rule in lg-risk's main to one hunk. A model level
// above the heuristic level at confidence 0.5 or more raises it. Any model
// answer adds a model:<index> reason.
func combineModel(lvl int, why []string, a map[string]any, ok bool) (int, []string) {
	if !ok {
		return lvl, why
	}
	idx, valid := modelIndex(a)
	if !valid {
		return lvl, why
	}
	if modelConfidence(a) >= riskConfFloor && idx > lvl {
		return idx, append(why, fmt.Sprintf("model:%d", idx))
	}
	return lvl, append(why, fmt.Sprintf("model:%d", idx))
}
