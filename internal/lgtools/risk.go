package lgtools

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const riskUsage = `legion risk [--base REF | --staged | --worktree]   score hunks, print tiers
legion risk --show deep|light|skip                  print the hunk texts for one tier
legion risk --no-model                              heuristics only
`

var (
	riskyPath    = regexp.MustCompile(`(?i)(auth|login|session|token|secret|crypt|password|permission|acl|rbac|payment|billing|invoice|price|charge|migration|migrate|schema|\.sql$|infra|terraform|\.tf$|k8s|helm|deploy|\.github/workflows|Dockerfile|security|sanitiz|webhook)`)
	docsPath     = regexp.MustCompile(`(?i)(\.(md|mdx|rst|txt|adoc)$|^docs?/|CHANGELOG|LICENSE)`)
	testPath     = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|spec)(/|$)|(_test|\.test|\.spec|_spec)\.\w+$`)
	concurrency  = regexp.MustCompile(`\b(lock|mutex|semaphore|atomic|thread|goroutine|chan\b|async|await|Promise\.all|race|transaction|isolation|retry|backoff)\b`)
	errorsRE     = regexp.MustCompile(`\b(catch|except|rescue|recover|panic|throw|raise|finally|Result<|Err\()`)
	skipTest     = regexp.MustCompile(`(\.skip\(|\bxit\(|\bxdescribe\(|@pytest\.mark\.skip|@unittest\.skip|#\[ignore\]|t\.Skip\()`)
	assertRE     = regexp.MustCompile(`\b(assert|expect\(|should\.|assertEquals|assert_eq!|require\.)`)
	riskTierName = map[int]string{0: "skip", 1: "light", 2: "deep", 3: "deep"}
)

// riskRow is one scored hunk, the lg-risk.json row shape.
type riskRow struct {
	ID    string   `json:"id"`
	File  string   `json:"file"`
	Add   int      `json:"add"`
	Del   int      `json:"del"`
	Text  string   `json:"text"`
	Level int      `json:"level"`
	Tier  string   `json:"tier"`
	Why   []string `json:"why"`
}

type riskCache struct {
	Hunks []riskRow `json:"hunks"`
}

// riskHeuristic is lg-risk's heuristic(h): a level 0 to 3 and the reasons.
func riskHeuristic(h repoctx.Hunk) (int, []string) {
	path, text := h.File, h.Text
	var addedLines, removedLines []string
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "+") {
			addedLines = append(addedLines, l)
		}
		if strings.HasPrefix(l, "-") {
			removedLines = append(removedLines, l)
		}
	}
	added := strings.Join(addedLines, "\n")
	removed := strings.Join(removedLines, "\n")
	lvl := 1
	var reasons []string
	if docsPath.MatchString(path) {
		return 0, []string{"docs"}
	}
	if testPath.MatchString(path) {
		lvl = 0
		if skipTest.MatchString(added) {
			lvl = 3
			reasons = append(reasons, "skips a test")
		}
		if len(assertRE.FindAllStringIndex(removed, -1)) > len(assertRE.FindAllStringIndex(added, -1)) {
			lvl = maxInt(lvl, 2)
			reasons = append(reasons, "removes assertions")
		}
		if len(reasons) == 0 {
			reasons = []string{"test-only"}
		}
		return lvl, reasons
	}
	if riskyPath.MatchString(path) {
		lvl = 3
		reasons = append(reasons, "risky path")
	}
	if concurrency.MatchString(added + removed) {
		lvl = maxInt(lvl, 2)
		reasons = append(reasons, "concurrency/retry")
	}
	if errorsRE.MatchString(added + removed) {
		lvl = maxInt(lvl, 2)
		reasons = append(reasons, "error handling")
	}
	if h.Add+h.Del > 80 {
		lvl = maxInt(lvl, 2)
		reasons = append(reasons, "large")
	}
	var body []string
	for _, l := range strings.Split(text, "\n")[1:] {
		if l == "" {
			body = append(body, "")
		} else if l[0] == '+' || l[0] == '-' {
			body = append(body, strings.TrimSpace(l[1:]))
		}
	}
	if len(body) > 0 {
		commentOnly := true
		for _, b := range body {
			if b != "" && !(strings.HasPrefix(b, "#") || strings.HasPrefix(b, "//") || strings.HasPrefix(b, "/*") ||
				strings.HasPrefix(b, "*") || strings.HasPrefix(b, "--")) {
				commentOnly = false
				break
			}
		}
		if commentOnly {
			return 0, []string{"comments only"}
		}
	}
	if len(reasons) == 0 {
		reasons = []string{"logic"}
	}
	return lvl, reasons
}

func riskRowObject(r riskRow) repoctx.Object {
	return repoctx.Object{
		{Key: "id", Value: r.ID},
		{Key: "file", Value: r.File},
		{Key: "add", Value: r.Add},
		{Key: "del", Value: r.Del},
		{Key: "text", Value: r.Text},
		{Key: "level", Value: r.Level},
		{Key: "tier", Value: r.Tier},
		{Key: "why", Value: r.Why},
	}
}

// RunRisk is bin/lg-risk with no decision model configured: heuristics only.
func RunRisk(args []string, stdout, stderr io.Writer) int {
	return RunRiskModel(args, stdout, stderr, RiskModel{})
}

// RunRiskModel is bin/lg-risk. Heuristics score every hunk. When model.Ask is set
// and --no-model is absent, the model's answers may raise a level, as in Python.
func RunRiskModel(args []string, stdout, stderr io.Writer, model RiskModel) int {
	if hasFlag(args, "--help") || hasFlag(args, "-h") {
		fmt.Fprint(stdout, riskUsage)
		return 0
	}
	proj, err := repoctx.ProjectRoot()
	if err != nil {
		return fail(stderr, "lg-risk", err.Error())
	}
	stateDir, err := repoctx.LegionDir(proj, "state")
	if err != nil {
		return fail(stderr, "lg-risk", err.Error())
	}
	outPath := filepath.Join(stateDir, "risk.json")

	if hasFlag(args, "--show") {
		tier, _, err := strFlag(args, "--show")
		if err != nil {
			return fail(stderr, "lg-risk", err.Error())
		}
		data, err := os.ReadFile(outPath)
		var saved riskCache
		if err != nil || json.Unmarshal(data, &saved) != nil {
			return fail(stderr, "lg-risk", "no saved risk listing; run legion risk first")
		}
		for _, h := range saved.Hunks {
			if h.Tier == tier {
				fmt.Fprintf(stdout, "### %s %s (+%d -%d) [%s]\n%s\n\n", h.ID, h.File, h.Add, h.Del, strings.Join(h.Why, ", "), h.Text)
			}
		}
		return 0
	}

	mode := "base"
	if hasFlag(args, "--staged") {
		mode = "staged"
	} else if hasFlag(args, "--worktree") {
		mode = "worktree"
	}
	base, _, err := strFlag(args, "--base")
	if err != nil {
		return fail(stderr, "lg-risk", err.Error())
	}
	hunks := repoctx.ParseHunks(repoctx.DiffText(mode, base, proj))
	if len(hunks) == 0 {
		fmt.Fprintln(stdout, "lg-risk: no changes")
		return 0
	}
	modelUsed := ""
	var answers map[string]map[string]any
	if items := modelItems(hunks); !hasFlag(args, "--no-model") && model.Ask != nil && len(items) > 0 {
		answers, err = ModelScores(items, model.Ask)
		if err != nil {
			fmt.Fprintf(stderr, "(decision model unavailable: %s; heuristics only)\n", err.Error())
			answers = nil
		} else {
			modelUsed = model.Name
		}
	}

	var rows []riskRow
	for _, h := range hunks {
		lvl, why := riskHeuristic(h)
		a, has := answers[h.ID]
		lvl, why = combineModel(lvl, why, a, has)
		rows = append(rows, riskRow{ID: h.ID, File: h.File, Add: h.Add, Del: h.Del, Text: h.Text,
			Level: lvl, Tier: riskTierName[lvl], Why: why})
	}
	rowObjs := []any{}
	for _, r := range rows {
		rowObjs = append(rowObjs, riskRowObject(r))
	}
	var modelField any
	if modelUsed != "" {
		modelField = modelUsed
	}
	payload := repoctx.PyJSON(repoctx.Object{
		{Key: "mode", Value: mode},
		{Key: "model", Value: modelField},
		{Key: "hunks", Value: rowObjs},
	})
	if err := os.WriteFile(outPath, repoctx.WriteText(payload), 0o644); err != nil {
		return fail(stderr, "lg-risk", err.Error())
	}

	counts := map[string]int{}
	lines := map[string]int{}
	for _, r := range rows {
		counts[r.Tier]++
		lines[r.Tier] += r.Add + r.Del
	}
	shownModel := modelUsed
	if shownModel == "" {
		shownModel = "none"
	}
	fmt.Fprintf(stdout, "lg-risk: %d hunks -> deep %d (%d lines), light %d (%d), skip %d (%d)  model=%s\n",
		len(rows), counts["deep"], lines["deep"], counts["light"], lines["light"], counts["skip"], lines["skip"], shownModel)
	sorted := append([]riskRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Level > sorted[j].Level })
	for _, r := range sorted {
		fmt.Fprintf(stdout, "%-5s\t%s\t%s\t+%d -%d\t%s\n", r.Tier, r.ID, r.File, r.Add, r.Del, strings.Join(r.Why, ", "))
	}
	return 0
}
