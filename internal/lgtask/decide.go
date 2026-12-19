package lgtask

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-decide, ported from bin/lg-decide. The commands, their output and exit
// codes are ported; the network clients of the decision model (lg.decide and
// scaledown.classify) sit behind the Decider and Classifier interfaces and the
// default implementations here report "not available" (see the lane report).

const decideProg = "lg-decide"

const decideHelp = `lg-decide: typed judgments from a decision model, and the commit classifier.

  legion decide doctor
  legion decide yes "Is this a flaky failure?" --state-file log.txt [--yes D --no D]
  legion decide pick "Which team owns this?" --option payments="Checkout" --option frontend="UI" --state "..."
  legion decide rate "How risky is this change?" --level low --level medium --level high --state-file diff.patch
  legion decide classify --items items.jsonl --instructions "Classify the failure." --class real="Assertion" --class flaky="Timing"
  legion decide check --items items.jsonl --question "Does it touch auth?" [--yes D --no D]
  legion decide score --items items.jsonl --question "Merge risk" --level low --level medium --level high
  legion decide rank --items items.jsonl --query "Where is retry backoff configured?" [--top 5]
  legion decide ask --questions-json '{"q": {...}}' --state-json '{...}'
  legion decide usage [--last N]
  legion decide commit [--rev REV | --diff FILE|-] [--corpus FILE] [--label NAME=RUBRIC ...] [--max-chars N] [--threshold P]
  legion decide commit-accuracy --labels FILE [--corpus FILE] [--threshold P]

Items are JSONL {"id", "text"} or plain lines. Output is TSV, or JSON with --json.
Exit codes: 0 ok, 2 no backend or request failed, 3 commit flagged in enforcing mode.
`

const (
	maxCharsDefault = 20000
	maxCharsLimit   = 150000
	corpusRows      = 20
	corpusRowChars  = 600
	accuracyMarker  = "commit-classifier-accuracy.json"
	passRepeats     = 18
	maxFalse        = 2
	accuracyGroup   = 20
)

// Answer is one normalized decision answer ({"type": "noul", "p": 0.93}, ...).
type Answer = map[string]any

// Label is a commit-classifier label with its rubric.
type Label struct{ Name, Rubric string }

// Score is a classifier score for one label.
type Score struct {
	Name  string
	Value float64
}

// DecideError is a failed or refused decision request.
type DecideError struct{ Message string }

func (e *DecideError) Error() string { return e.Message }

// Decider answers typed questions about a state with a decision model.
type Decider interface {
	// Backend resolves the configured backend; "" means off.
	Backend(cfg map[string]any) (backend, model string)
	// Decide asks questions (qid to question) about the subject state.
	Decide(subject any, questions state.OMap, timeout float64, label string, cfg map[string]any) (map[string]Answer, error)
}

// Classifier scores a text against labels (the commit classifier).
type Classifier interface {
	HasKey() bool
	Classify(labels []Label, text, host string) ([]Score, error)
}

type backendSpec struct {
	Keys  []string
	Model string
}

var decideBackendSpecs = map[string]backendSpec{
	"typesafe":     {[]string{"TYPESAFE_API_KEY"}, "jev-latest"},
	"subq":         {[]string{"SUBQ_API_KEY", "SUBQUADRATIC_API_KEY"}, "subq-snap-1.2"},
	"openrouter":   {[]string{"OPENROUTER_API_KEY"}, "typesafe/jev-1.13"},
	"scaledown":    {[]string{"SCALEDOWN_API_KEY", "DECISIONS_API_KEY"}, "classify-1"},
	"scaledown-or": {[]string{"OPENROUTER_API_KEY"}, "scaledown/classify-1"},
	"cloudflare":   {[]string{"CLOUDFLARE_API_TOKEN"}, "clef-flash"},
	"systemone":    {[]string{"LEGION_DECIDE_KEY"}, "laya"},
}

func envKey(getenv func(string) string, names []string) string {
	for _, n := range names {
		if v := getenv(n); v != "" {
			return v
		}
		if v := getenv("CLAUDE_PLUGIN_OPTION_" + n); v != "" {
			return v
		}
	}
	return ""
}

// ResolveBackend ports lg._resolve_backend.
func ResolveBackend(cfg map[string]any, getenv func(string) string) (backend, model string) {
	want := strings.ToLower(getenv("LEGION_DECIDE_BACKEND"))
	if want == "" {
		want, _ = state.CfgGet(cfg, "decide.backend", "off").(string)
		want = strings.ToLower(want)
	}
	if want == "" || want == "off" || want == "none" {
		return "", ""
	}
	if want == "auto" {
		switch {
		case getenv("LEGION_DECIDE_URL") != "":
			want = "systemone"
		case envKey(getenv, decideBackendSpecs["scaledown"].Keys) != "":
			want = "scaledown"
		case envKey(getenv, decideBackendSpecs["subq"].Keys) != "":
			want = "subq"
		case envKey(getenv, decideBackendSpecs["typesafe"].Keys) != "":
			want = "typesafe"
		case envKey(getenv, decideBackendSpecs["openrouter"].Keys) != "":
			want = "openrouter"
		case envKey(getenv, []string{"CLOUDFLARE_API_TOKEN"}) != "" && getenv("CLOUDFLARE_ACCOUNT_ID") != "":
			want = "cloudflare"
		default:
			return "", ""
		}
	}
	spec, known := decideBackendSpecs[want]
	if !known {
		return "", ""
	}
	if want != "systemone" && envKey(getenv, spec.Keys) == "" {
		return "", ""
	}
	model = getenv("LEGION_DECIDE_MODEL")
	if model == "" {
		model, _ = state.CfgGet(cfg, "decide.model", nil).(string)
	}
	if model == "" {
		model = spec.Model
	}
	return want, model
}

// UnavailableDecider resolves the backend like lg.py but has no network client.
type UnavailableDecider struct{}

// Backend resolves the configured backend.
func (UnavailableDecider) Backend(cfg map[string]any) (string, string) {
	return ResolveBackend(cfg, os.Getenv)
}

// Decide always fails: this build carries no decision model client.
func (d UnavailableDecider) Decide(_ any, _ state.OMap, _ float64, _ string, cfg map[string]any) (map[string]Answer, error) {
	backend, _ := d.Backend(cfg)
	if backend == "" {
		return nil, &DecideError{"decision model is off; set decide.backend in .legion/config.json or LEGION_DECIDE_BACKEND"}
	}
	return nil, &DecideError{"the " + backend + " decision backend has no client in the Go build yet"}
}

// UnavailableClassifier finds the ScaleDown key like scaledown.py but has no client.
type UnavailableClassifier struct{}

func cleanKey(raw string) string { return strings.TrimSpace(raw) }

// HasKey reports whether a ScaleDown API key is configured.
func (UnavailableClassifier) HasKey() bool {
	for _, name := range []string{"SCALEDOWN_API_KEY", "CLAUDE_PLUGIN_OPTION_SCALEDOWN_API_KEY"} {
		if cleanKey(os.Getenv(name)) != "" {
			return true
		}
	}
	home := os.Getenv("HOME")
	if home == "" {
		home = os.Getenv("USERPROFILE")
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	f, err := os.Open(filepath.Join(home, ".legion", "scaledown-api-key"))
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	return cleanKey(string(buf[:n])) != ""
}

// Classify always fails: this build carries no ScaleDown client.
func (UnavailableClassifier) Classify([]Label, string, string) ([]Score, error) {
	return nil, errors.New("classify request failed")
}

type decideSpecs map[string]cmdSpec

func stateOpts() []optSpec {
	return []optSpec{
		{Dest: "state", Flags: []string{"--state"}, Kind: kindValue},
		{Dest: "state_file", Flags: []string{"--state-file"}, Kind: kindValue},
		{Dest: "state_json", Flags: []string{"--state-json"}, Kind: kindValue},
	}
}

func withState(spec cmdSpec) cmdSpec {
	spec.Opts = append(spec.Opts, stateOpts()...)
	return spec
}

func decideCommandSpecs() decideSpecs {
	yesNo := []optSpec{
		{Dest: "yes_d", Flags: []string{"--yes"}, Kind: kindValue},
		{Dest: "no_d", Flags: []string{"--no"}, Kind: kindValue},
	}
	items := optSpec{Dest: "items", Flags: []string{"--items"}, Kind: kindValue, Required: true}
	return decideSpecs{
		"doctor": {Opts: []optSpec{{Dest: "threshold", Flags: []string{"--threshold"}, Kind: kindValue, Type: "float"}}},
		"yes":    withState(cmdSpec{Pos: []posSpec{{Dest: "question"}}, Opts: yesNo}),
		"pick": withState(cmdSpec{Pos: []posSpec{{Dest: "question"}}, Opts: []optSpec{
			{Dest: "option", Flags: []string{"--option"}, Kind: kindAppend, Required: true}}}),
		"rate": withState(cmdSpec{Pos: []posSpec{{Dest: "question"}}, Opts: []optSpec{
			{Dest: "level", Flags: []string{"--level"}, Kind: kindAppend, Required: true}}}),
		"classify": {Opts: []optSpec{items,
			{Dest: "instructions", Flags: []string{"--instructions"}, Kind: kindValue, Required: true},
			{Dest: "classes", Flags: []string{"--class"}, Kind: kindAppend, Required: true}}},
		"check": {Opts: append([]optSpec{items,
			{Dest: "question", Flags: []string{"--question"}, Kind: kindValue, Required: true}}, yesNo...)},
		"score": {Opts: []optSpec{items,
			{Dest: "question", Flags: []string{"--question"}, Kind: kindValue, Required: true},
			{Dest: "level", Flags: []string{"--level"}, Kind: kindAppend, Required: true}}},
		"rank": {Opts: []optSpec{items,
			{Dest: "query", Flags: []string{"--query"}, Kind: kindValue, Required: true},
			{Dest: "top", Flags: []string{"--top"}, Kind: kindValue, Type: "int"}}},
		"ask": withState(cmdSpec{Opts: []optSpec{
			{Dest: "questions_json", Flags: []string{"--questions-json"}, Kind: kindValue, Required: true}}}),
		"usage": {Opts: []optSpec{{Dest: "last", Flags: []string{"--last"}, Kind: kindValue, Type: "int"}}},
		"commit": {Opts: []optSpec{
			{Dest: "rev", Flags: []string{"--rev"}, Kind: kindValue},
			{Dest: "diff", Flags: []string{"--diff"}, Kind: kindValue},
			{Dest: "corpus", Flags: []string{"--corpus"}, Kind: kindValue},
			{Dest: "label", Flags: []string{"--label"}, Kind: kindAppend},
			{Dest: "max_chars", Flags: []string{"--max-chars"}, Kind: kindValue, Type: "int"},
			{Dest: "threshold", Flags: []string{"--threshold"}, Kind: kindValue, Type: "float"},
			{Dest: "host", Flags: []string{"--host"}, Kind: kindValue},
			{Dest: "cwd", Flags: []string{"--cwd"}, Kind: kindValue}}},
		"commit-accuracy": {Opts: []optSpec{
			{Dest: "labels", Flags: []string{"--labels"}, Kind: kindValue, Required: true},
			{Dest: "corpus", Flags: []string{"--corpus"}, Kind: kindValue},
			{Dest: "threshold", Flags: []string{"--threshold"}, Kind: kindValue, Type: "float"},
			{Dest: "host", Flags: []string{"--host"}, Kind: kindValue}}},
	}
}

// decideExit carries a SystemExit(code) out of nested helpers.
type decideExit struct{ code int }

type decideRun struct {
	env      *Env
	cfg      map[string]any
	json     bool
	hi       float64
	timeout  float64
	hasTime  bool
	args     *parsedArgs
	proj     string
	explicit bool
}

func (d *decideRun) fail(format string, args ...any) {
	fmt.Fprintf(d.env.Stderr, "lg-decide: %s\n", fmt.Sprintf(format, args...))
	panic(decideExit{2})
}

func (d *decideRun) cfgString(key, def string) string {
	if s, ok := state.CfgGet(d.cfg, key, nil).(string); ok {
		return s
	}
	return def
}

func (d *decideRun) backendValue() string {
	v := strings.ToLower(d.env.getenv("LEGION_DECIDE_BACKEND"))
	if v == "" {
		v = strings.ToLower(d.cfgString("decide.backend", ""))
	}
	if v == "" {
		v = "off"
	}
	return v
}

func (d *decideRun) shadow() bool {
	if b, ok := state.CfgGet(d.cfg, "decide.shadow", true).(bool); ok {
		return b
	}
	return true
}

func (d *decideRun) cacheDir() string {
	dir := filepath.Join(d.env.Home, ".legion", "cache")
	_ = os.MkdirAll(dir, 0o700)
	return dir
}

func (d *decideRun) readState(a *parsedArgs) any {
	switch {
	case a.Has("state_json"):
		v, err := state.DecodeOrdered(a.Str("state_json"))
		if err != nil {
			d.fail("decision request failed: %v", err)
		}
		return v
	case a.Has("state_file"):
		text, err := readText(a.Str("state_file"))
		if err != nil {
			d.fail("%v", err)
		}
		return text
	case a.Has("state"):
		return a.Str("state")
	}
	if !d.env.stdinTerminal() && d.env.Stdin != nil {
		raw, _ := io.ReadAll(d.env.Stdin)
		return string(raw)
	}
	d.fail("provide --state, --state-file, --state-json or stdin")
	return nil
}

type itemList struct {
	keys []string
	text map[string]string
}

func (l *itemList) put(key, text string) {
	if _, ok := l.text[key]; !ok {
		l.keys = append(l.keys, key)
	}
	l.text[key] = text
}

func (d *decideRun) readItems(path string) *itemList {
	var r io.Reader
	if path == "-" {
		r = d.env.Stdin
	} else {
		f, err := os.Open(path)
		if err != nil {
			d.fail("%v", err)
		}
		defer f.Close()
		r = f
	}
	items := &itemList{text: map[string]string{}}
	reader := bufio.NewReader(r)
	for n := 1; ; n++ {
		line, err := reader.ReadString('\n')
		if line != "" {
			line = strings.TrimRight(line, "\n")
			if strings.TrimSpace(line) != "" {
				d.addItem(items, n, line)
			}
		}
		if err != nil {
			break
		}
	}
	return items
}

func (d *decideRun) addItem(items *itemList, n int, line string) {
	if v, err := state.DecodeOrdered(line); err == nil {
		if obj, ok := v.(state.OMap); ok {
			name := fmt.Sprintf("L%d", n)
			if id, has := obj.Get("id"); has {
				name = pyStr(id)
			}
			text := ""
			if t, has := obj.Get("text"); has && truthyAny(t) {
				text = pyStr(t)
			} else {
				var rest state.OMap
				for _, kv := range obj {
					if kv.Key != "id" {
						rest = append(rest, kv)
					}
				}
				if rest == nil {
					rest = state.OMap{}
				}
				text = state.PyJSON(rest, state.DefaultStyle)
			}
			if f, has := obj.Get("file"); has && truthyAny(f) {
				if t, hasText := obj.Get("text"); hasText && truthyAny(t) {
					text = pyStr(f) + "\n" + pyStr(t)
				}
			}
			items.put(name, text)
			return
		}
	}
	items.put(fmt.Sprintf("L%d", n), line)
}

func truthyAny(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	}
	if f, ok := state.AsFloat(v); ok {
		return f != 0
	}
	return true
}

// pyStr is str(value) for decoded JSON values and the numbers lg-decide prints.
func pyStr(v any) string {
	switch t := v.(type) {
	case nil:
		return "None"
	case bool:
		if t {
			return "True"
		}
		return "False"
	case string:
		return t
	}
	return state.PyJSON(v, state.NoASCIIStyle)
}

func pyRound(x float64, digits int) float64 {
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', digits, 64), 64)
	if err != nil {
		return x
	}
	return rounded
}

func kvList(pairs []string) state.OMap {
	var out state.OMap
	for _, p := range pairs {
		if eq := strings.IndexByte(p, '='); eq >= 0 {
			k := strings.TrimSpace(p[:eq])
			v := strings.TrimSpace(p[eq+1:])
			if v == "" {
				out = out.Set(k, nil)
			} else {
				out = out.Set(k, v)
			}
		} else {
			out = out.Set(strings.TrimSpace(p), nil)
		}
	}
	return out
}

func (d *decideRun) show(rows []state.OMap, header []string) {
	if d.json {
		list := make([]any, len(rows))
		for i, r := range rows {
			list[i] = r
		}
		d.env.outln(state.PyJSON(list, state.NoASCIIStyle))
		return
	}
	d.env.outln(strings.Join(header, "\t"))
	for _, r := range rows {
		cells := make([]string, len(header))
		for i, h := range header {
			v, has := r.Get(h)
			if !has {
				cells[i] = ""
			} else {
				cells[i] = pyStr(v)
			}
		}
		d.env.outln(strings.Join(cells, "\t"))
	}
}

func noul(instructions, yes, no string) state.OMap {
	q := state.OMap{{Key: "type", Value: "noul"}, {Key: "instructions", Value: instructions}}
	if yes != "" || no != "" {
		y, n := yes, no
		if y == "" {
			y = "Yes."
		}
		if n == "" {
			n = "No."
		}
		q = append(q, state.KV{Key: "criteria", Value: state.OMap{{Key: "true", Value: y}, {Key: "false", Value: n}}})
	}
	return q
}

func choiceQ(instructions string, options state.OMap) state.OMap {
	return state.OMap{{Key: "type", Value: "choice"}, {Key: "instructions", Value: instructions}, {Key: "criteria", Value: options}}
}

func scoreQ(instructions string, levels []string) state.OMap {
	list := make([]any, len(levels))
	for i, l := range levels {
		list[i] = l
	}
	return state.OMap{{Key: "type", Value: "score"}, {Key: "instructions", Value: instructions}, {Key: "criteria", Value: list}}
}

func ansFloat(a Answer, key string) float64 {
	f, _ := state.AsFloat(a[key])
	return f
}

func ansString(a Answer, key string) string {
	s, _ := a[key].(string)
	return s
}

func verdictOf(ans Answer, hi, lo float64) string {
	if ans == nil {
		return "unknown"
	}
	switch ansString(ans, "type") {
	case "noul":
		p := ansFloat(ans, "p")
		switch {
		case p >= hi:
			return "yes"
		case p <= lo:
			return "no"
		}
		return "uncertain"
	case "choice":
		if ansFloat(ans, "p") >= hi {
			return ansString(ans, "choice")
		}
		return "review"
	case "score":
		if ansFloat(ans, "confidence") >= hi {
			return ansString(ans, "level")
		}
		return "review"
	}
	return "unknown"
}

func (d *decideRun) decider() Decider {
	if d.env.Decider != nil {
		return d.env.Decider
	}
	return UnavailableDecider{}
}

func (d *decideRun) classifier() Classifier {
	if d.env.Classifier != nil {
		return d.env.Classifier
	}
	return UnavailableClassifier{}
}

func (d *decideRun) backendOf() string {
	b, _ := d.decider().Backend(d.cfg)
	return b
}

func (d *decideRun) genericGuard() {
	if d.backendValue() == "scaledown" || d.backendOf() == "scaledown" {
		d.fail("the scaledown backend serves the commit classifier only; set decide.backend to another backend for this command")
	}
}

func (d *decideRun) ask(st any, questions state.OMap, label string) map[string]Answer {
	d.genericGuard()
	timeout := 0.0
	if d.hasTime {
		timeout = d.timeout
	}
	ans, err := d.decider().Decide(st, questions, timeout, label, d.cfg)
	if err != nil {
		d.fail("%s", err)
	}
	return ans
}

type itemResult struct {
	key string
	ans Answer
}

func (d *decideRun) perItem(items *itemList, makeQ func(safe string) state.OMap, label string) []itemResult {
	d.genericGuard()
	per := int(state.CfgIntOr(d.cfg, "decide.max_items_per_call", 48))
	if per < 1 {
		per = 1
	}
	capChars := int(state.CfgIntOr(d.cfg, "decide.max_chars_per_item", 3500))
	safeRe := regexp.MustCompile(`[^A-Za-z0-9_]`)
	safe := map[string]string{}
	for _, k := range items.keys {
		safe[k] = safeRe.ReplaceAllString(k, "_")
	}
	var chunks [][]string
	var cur []string
	size := 0
	for _, k := range items.keys {
		text := state.TruncateRunes(items.text[k], capChars)
		if len(cur) > 0 && (len(cur) >= per || size+len([]rune(text)) > 100000) {
			chunks = append(chunks, cur)
			cur, size = nil, 0
		}
		cur = append(cur, k)
		size += len([]rune(text))
	}
	if len(cur) > 0 {
		chunks = append(chunks, cur)
	}
	results := make([][]itemResult, len(chunks))
	errs := make([]error, len(chunks))
	var wg sync.WaitGroup
	sem := make(chan struct{}, minInt(8, maxInt(1, len(chunks))))
	for i, chunk := range chunks {
		wg.Add(1)
		go func(i int, chunk []string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			stateItems := state.OMap{}
			qs := state.OMap{}
			for _, k := range chunk {
				stateItems = stateItems.Set(safe[k], state.TruncateRunes(items.text[k], capChars))
				qs = qs.Set("q_"+safe[k], makeQ(safe[k]))
			}
			got, err := d.decider().Decide(state.OMap{{Key: "items", Value: stateItems}}, qs, 0, label, d.cfg)
			if err != nil {
				errs[i] = err
				return
			}
			for _, k := range chunk {
				results[i] = append(results[i], itemResult{k, got["q_"+safe[k]]})
			}
		}(i, chunk)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			d.fail("%s", err)
		}
	}
	var out []itemResult
	for _, r := range results {
		out = append(out, r...)
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (d *decideRun) usageRecords() []map[string]any {
	path := filepath.Join(d.cacheDir(), "decide-usage.jsonl")
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var recs []map[string]any
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 16<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if v, err := state.DecodeJSON(line); err == nil {
			if m, ok := v.(map[string]any); ok {
				recs = append(recs, m)
			}
		}
	}
	return recs
}

func (d *decideRun) cmdUsage() {
	recs := d.usageRecords()
	if last := int(d.args.Int("last")); last > 0 && len(recs) > last {
		recs = recs[len(recs)-last:]
	}
	var calls []map[string]any
	hits, errCount := 0, 0
	for _, r := range recs {
		cache, hasErr := truthyAny(r["cache"]), truthyAny(r["error"])
		if cache {
			hits++
		}
		if hasErr {
			errCount++
		}
		if !cache && !hasErr {
			calls = append(calls, r)
		}
	}
	var ms []float64
	cost := 0.0
	qs := 0.0
	for _, r := range calls {
		if v, ok := state.AsFloat(r["ms"]); ok && r["ms"] != nil {
			ms = append(ms, v)
		}
		if v, ok := state.AsFloat(r["cost"]); ok {
			cost += v
		}
		if v, ok := state.AsFloat(r["n"]); ok {
			qs += v
		}
	}
	sort.Float64s(ms)
	p50, p95 := 0.0, 0.0
	if len(ms) > 0 {
		p50 = ms[len(ms)/2]
		p95 = ms[len(ms)-1]
		if len(ms) >= 20 {
			p95 = ms[int(float64(len(ms))*0.95)-1]
		}
	}
	d.env.out("calls=%d questions=%d cache_hits=%d errors=%d p50=%dms p95=%dms reported_cost=$%.4f\n",
		len(calls), int(qs), hits, errCount, int(p50), int(p95), cost)
	by := map[string]int{}
	for _, r := range recs {
		label := "-"
		if s, ok := r["label"].(string); ok && s != "" {
			label = s
		}
		by[label]++
	}
	type kv struct {
		k string
		n int
	}
	var pairs []kv
	for k, n := range by {
		pairs = append(pairs, kv{k, n})
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].n != pairs[j].n {
			return pairs[i].n > pairs[j].n
		}
		return pairs[i].k < pairs[j].k
	})
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = fmt.Sprintf("%s=%d", p.k, p.n)
	}
	d.env.outln("by label: " + strings.Join(parts, ", "))
}

func (d *decideRun) markerPath() string { return filepath.Join(d.cacheDir(), accuracyMarker) }

func (d *decideRun) accuracyPassed(threshold float64) bool {
	raw, err := os.ReadFile(d.markerPath())
	if err != nil {
		return false
	}
	v, err := state.DecodeJSON(string(raw))
	obj, ok := v.(map[string]any)
	if err != nil || !ok {
		return false
	}
	passed, _ := obj["passed"].(bool)
	got, isNum := state.AsFloat(obj["threshold"])
	return passed && isNum && got == threshold
}

func (d *decideRun) classifierState(corpus string) string {
	value := d.backendValue()
	flag := strings.ToLower(pyStr(state.CfgGet(d.cfg, "decide.commit_classifier", "off")))
	if value != "scaledown" && flag != "on" {
		return "off"
	}
	if corpus == "" && d.cfgString("decide.commit_corpus", "") == "" {
		return "no-corpus"
	}
	if value == "scaledown" {
		return "on"
	}
	if d.classifier().HasKey() {
		return "on"
	}
	return "no-key"
}

func (d *decideRun) commitGate(corpus string) {
	switch d.classifierState(corpus) {
	case "off":
		d.fail("the commit classifier is off: set decide.commit_classifier on, with an approved corpus (decide.commit_corpus), to send diffs and corpus rows to ScaleDown")
	case "no-corpus":
		d.fail("the commit classifier is on but has no approved corpus: set decide.commit_corpus or pass --corpus")
	case "no-key":
		d.fail("the commit classifier is on but no ScaleDown key is set")
	}
}

func (d *decideRun) cmdDoctor() {
	value := d.backendValue()
	backend, model := d.decider().Backend(d.cfg)
	threshold := 0.5
	if d.args.Has("threshold") {
		threshold = d.args.Float("threshold")
	}
	mode := "enforcing"
	if d.shadow() {
		mode = "shadow"
	}
	desc := map[string]string{
		"on":        "on after every commit (" + mode + ")",
		"off":       "off (the default; decide.commit_classifier)",
		"no-corpus": "on, but no approved corpus file is set (decide.commit_corpus)",
		"no-key":    "on, but no ScaleDown key is set",
	}
	d.env.out("commit classifier: %s\n", desc[d.classifierState("")])
	if value == "scaledown" {
		d.env.outln("backend: scaledown  (commit classifier only; generic commands refuse it)")
		d.env.out("mode: %s\n", mode)
		pass := "not passed"
		if d.accuracyPassed(threshold) {
			pass = "passed"
		}
		d.env.out("accuracy test: %s\n", pass)
		d.env.outln("Note: legion decide commit sends the diff, cut at a stated size, and the matching corpus rows to ScaleDown.")
		return
	}
	if backend == "" {
		d.env.outln("backend: off (hooks use rules only; this is the default)\n" +
			"opt in: {\"decide\": {\"backend\": \"auto\"}} in .legion/config.json or ~/.legion/config.json " +
			"(or LEGION_DECIDE_BACKEND=auto), plus one of SUBQ_API_KEY | TYPESAFE_API_KEY | OPENROUTER_API_KEY | " +
			"CLOUDFLARE_API_TOKEN+CLOUDFLARE_ACCOUNT_ID | LEGION_DECIDE_URL (a local server keeps your code on your machine).\n" +
			"The commit classifier is separate and off by default: it runs only with decide.commit_classifier on (or decide.backend " +
			"scaledown), an approved corpus in decide.commit_corpus, and a ScaleDown key; it then sends the commit diff and the corpus " +
			"rows to ScaleDown.\n" +
			"Note: with a backend on, the items you pass go to that provider.")
		panic(decideExit{2})
	}
	d.env.out("backend: %s  model: %s\n", backend, model)
	questions := state.OMap{{Key: "is_error", Value: noul("Does `state` describe a failure?", "", "")}}
	timeout := 10.0
	if d.hasTime && d.timeout != 0 {
		timeout = d.timeout
	}
	answers, err := d.decider().Decide("The build failed: TypeError: cannot read properties of undefined (reading 'id')",
		questions, timeout, "doctor", d.cfg)
	if err != nil {
		d.fail("%s", err)
	}
	if a, ok := answers["is_error"]; ok && a != nil {
		d.env.out("round trip ok: P(yes)=%.3f (expect high)\n", ansFloat(a, "p"))
	} else {
		d.env.outln("round trip returned no usable answer")
	}
}

func (d *decideRun) readDiff() string {
	a := d.args
	if a.Has("diff") {
		if a.Str("diff") == "-" {
			raw, _ := io.ReadAll(d.env.Stdin)
			return string(raw)
		}
		text, err := readText(a.Str("diff"))
		if err != nil {
			d.fail("%v", err)
		}
		return text
	}
	rev := a.Str("rev")
	if rev == "" {
		rev = "HEAD"
	}
	out, ok := state.Git(d.proj, 10*time.Second, "show", "--format=", "--no-color", rev)
	if !ok {
		d.fail("git show failed for %s", rev)
	}
	return out
}

func corpusText(d *decideRun, path string) string {
	if path == "" {
		return ""
	}
	items := d.readItems(path)
	var rows []string
	for i, k := range items.keys {
		if i >= corpusRows {
			break
		}
		row := state.TruncateRunes(items.text[k], corpusRowChars)
		rows = append(rows, "- "+strings.ReplaceAll(row, "\n", " "))
	}
	return strings.Join(rows, "\n")
}

func buildText(diff, corpus string, limit int) string {
	runes := []rune(diff)
	cut := diff
	note := ""
	if len(runes) > limit {
		cut = string(runes[:limit])
		note = fmt.Sprintf(" (cut at %d characters)", limit)
	}
	text := "COMMIT DIFF" + note + "\n" + cut
	if corpus != "" {
		text += "\n\nRECORDED REPEAT MISTAKES\n" + corpus
	}
	return text
}

func (d *decideRun) labels() []Label {
	given := kvList(d.args.List("label"))
	if len(given) == 0 {
		return []Label{defaultLabel}
	}
	out := make([]Label, 0, len(given))
	for _, kv := range given {
		rubric, _ := kv.Value.(string)
		if rubric == "" {
			rubric = kv.Key
		}
		out = append(out, Label{kv.Key, rubric})
	}
	return out
}

var defaultLabel = Label{"repeat", "The change repeats a mistake that is already recorded in the corpus rows: the same defect pattern fixed again."}

func (d *decideRun) classify(labels []Label, text string) []Score {
	scores, err := d.classifier().Classify(labels, text, d.args.Str("host"))
	if err != nil {
		msg := err.Error()
		if msg == "" {
			msg = "classify failed"
		}
		d.fail("%s", msg)
	}
	return scores
}

func (d *decideRun) threshold() float64 {
	if d.args.Has("threshold") {
		return d.args.Float("threshold")
	}
	return 0.5
}

func (d *decideRun) cmdCommit() {
	a := d.args
	d.commitGate(a.Str("corpus"))
	shadow := d.shadow()
	threshold := d.threshold()
	if !shadow && !d.accuracyPassed(threshold) {
		d.fail("enforcing mode needs a passing accuracy test; run legion decide commit-accuracy, or leave decide.shadow true")
	}
	maxChars := int64(maxCharsDefault)
	if a.Has("max_chars") {
		maxChars = a.Int("max_chars")
	}
	limit := int(maxChars)
	if limit > maxCharsLimit {
		limit = maxCharsLimit
	}
	if limit < 1000 {
		limit = 1000
	}
	diff := d.readDiff()
	if strings.TrimSpace(diff) == "" {
		d.fail("the diff is empty")
	}
	corpus := a.Str("corpus")
	if corpus == "" {
		corpus = d.cfgString("decide.commit_corpus", "")
	}
	text := buildText(diff, corpusText(d, corpus), limit)
	scored := d.classify(d.labels(), text)
	var rows []state.OMap
	var flagged []string
	scoreMap := map[string]any{}
	for _, s := range scored {
		value := pyRound(s.Value, 4)
		isFlagged := s.Value >= threshold
		rows = append(rows, state.OMap{{Key: "label", Value: s.Name}, {Key: "score", Value: value}, {Key: "flagged", Value: isFlagged}})
		scoreMap[s.Name] = value
		if isFlagged {
			flagged = append(flagged, s.Name)
		}
	}
	mode := "enforcing"
	if shadow {
		mode = "shadow"
	}
	rev := a.Str("rev")
	if rev == "" {
		rev = "HEAD"
		if a.Has("diff") {
			rev = "diff"
		}
	}
	if st, err := state.OpenRepo(d.env.ctx(), d.env.Driver, d.env.Home, d.proj); err == nil {
		flaggedList := make([]any, len(flagged))
		for i, f := range flagged {
			flaggedList[i] = f
		}
		st.AppendEvent(d.env.ctx(), "commit_classify", map[string]any{
			"rev": rev, "mode": mode, "threshold": threshold, "scores": scoreMap, "flagged": flaggedList,
			"chars": len([]rune(text)),
		}, "", "", "")
		st.Close()
	}
	if !d.json {
		d.env.out("mode: %s\n", mode)
	}
	d.show(rows, []string{"label", "score", "flagged"})
	if len(flagged) > 0 && !shadow {
		panic(decideExit{3})
	}
}

func (d *decideRun) cmdAccuracy() {
	a := d.args
	d.commitGate("")
	f, err := os.Open(a.Str("labels"))
	if err != nil {
		d.fail("the labels file is not readable JSONL")
	}
	defer f.Close()
	type row struct{ label, text string }
	var rows []row
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1<<20), 64<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		v, jerr := state.DecodeJSON(line)
		if jerr != nil {
			d.fail("the labels file is not readable JSONL")
		}
		obj, ok := v.(map[string]any)
		if !ok {
			continue
		}
		label, lok := obj["label"].(string)
		text, tok := obj["text"].(string)
		if !tok || text == "" {
			text, tok = obj["diff"].(string)
		}
		if lok && tok {
			rows = append(rows, row{label, text})
		}
	}
	var repeats, fresh []row
	for _, r := range rows {
		switch r.label {
		case "repeat":
			repeats = append(repeats, r)
		case "non-repeat":
			fresh = append(fresh, r)
		}
	}
	if len(repeats) != accuracyGroup || len(fresh) != accuracyGroup || len(rows) != 2*accuracyGroup {
		d.fail("the test needs exactly %d repeat and %d non-repeat rows with label and text", accuracyGroup, accuracyGroup)
	}
	corpus := corpusText(d, a.Str("corpus"))
	threshold := d.threshold()
	flaggedRows := func(set []row) int {
		counts := make([]bool, len(set))
		errs := make([]error, len(set))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 4)
		for i, r := range set {
			wg.Add(1)
			go func(i int, r row) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				scores, cerr := d.classifier().Classify([]Label{defaultLabel}, buildText(r.text, corpus, maxCharsDefault), a.Str("host"))
				if cerr != nil || len(scores) == 0 {
					errs[i] = cerr
					if cerr == nil {
						errs[i] = errors.New("classify failed")
					}
					return
				}
				counts[i] = scores[0].Value >= threshold
			}(i, r)
		}
		wg.Wait()
		n := 0
		for i := range set {
			if errs[i] != nil {
				d.fail("%s", errs[i])
			}
			if counts[i] {
				n++
			}
		}
		return n
	}
	hitRepeats := flaggedRows(repeats)
	hitFresh := flaggedRows(fresh)
	passed := hitRepeats >= passRepeats && hitFresh <= maxFalse
	record := state.OMap{
		{Key: "passed", Value: passed}, {Key: "repeats_flagged", Value: hitRepeats}, {Key: "non_repeats_flagged", Value: hitFresh},
		{Key: "repeats", Value: accuracyGroup}, {Key: "non_repeats", Value: accuracyGroup},
		{Key: "threshold", Value: threshold}, {Key: "ts", Value: time.Now().Unix()},
	}
	if werr := os.WriteFile(d.markerPath(), []byte(state.PyJSON(record, state.DefaultStyle)), 0o600); werr != nil {
		d.fail("%v", werr)
	}
	verdict := "fail"
	if passed {
		verdict = "pass"
	}
	d.env.out("repeats flagged %d of %d (need at least %d); non-repeats flagged %d of %d (allow at most %d): %s\n",
		hitRepeats, accuracyGroup, passRepeats, hitFresh, accuracyGroup, maxFalse, verdict)
	if !passed {
		panic(decideExit{2})
	}
}

func (d *decideRun) noAnswer(ans map[string]Answer) Answer {
	r := ans["q"]
	if r == nil {
		d.fail("no answer")
	}
	return r
}

func (d *decideRun) dispatch(cmd string) {
	a := d.args
	hi := d.hi
	switch cmd {
	case "doctor":
		d.cmdDoctor()
	case "yes":
		r := d.noAnswer(d.ask(d.readState(a), state.OMap{{Key: "q", Value: noul(a.Str("question"), a.Str("yes_d"), a.Str("no_d"))}}, "yes"))
		d.show([]state.OMap{{{Key: "p", Value: pyRound(ansFloat(r, "p"), 4)}, {Key: "verdict", Value: verdictOf(r, hi, 1-hi)}}}, []string{"p", "verdict"})
	case "pick":
		r := d.noAnswer(d.ask(d.readState(a), state.OMap{{Key: "q", Value: choiceQ(a.Str("question"), kvList(a.List("option")))}}, "pick"))
		probs, _ := r["probs"].(map[string]any)
		type pv struct {
			k string
			v float64
		}
		var pairs []pv
		for k, v := range probs {
			f, _ := state.AsFloat(v)
			pairs = append(pairs, pv{k, f})
		}
		sort.SliceStable(pairs, func(i, j int) bool {
			if pairs[i].v != pairs[j].v {
				return pairs[i].v > pairs[j].v
			}
			return pairs[i].k < pairs[j].k
		})
		parts := make([]string, len(pairs))
		for i, p := range pairs {
			parts[i] = fmt.Sprintf("%s=%.2f", p.k, p.v)
		}
		decision := "review"
		if ansFloat(r, "p") >= hi {
			decision = "auto"
		}
		d.show([]state.OMap{{{Key: "choice", Value: ansString(r, "choice")}, {Key: "p", Value: pyRound(ansFloat(r, "p"), 4)},
			{Key: "decision", Value: decision}, {Key: "probs", Value: strings.Join(parts, " ")}}}, []string{"choice", "p", "decision", "probs"})
	case "rate":
		r := d.noAnswer(d.ask(d.readState(a), state.OMap{{Key: "q", Value: scoreQ(a.Str("question"), a.List("level"))}}, "rate"))
		decision := "review"
		if ansFloat(r, "confidence") >= hi {
			decision = "auto"
		}
		d.show([]state.OMap{{{Key: "level", Value: ansString(r, "level")}, {Key: "score", Value: pyRound(ansFloat(r, "score"), 3)},
			{Key: "confidence", Value: pyRound(ansFloat(r, "confidence"), 3)}, {Key: "decision", Value: decision}}},
			[]string{"level", "score", "confidence", "decision"})
	case "classify":
		classes := kvList(a.List("classes"))
		res := d.perItem(d.readItems(a.Str("items")), func(k string) state.OMap {
			return choiceQ(a.Str("instructions")+" Judge only `items."+k+"`.", classes)
		}, "classify")
		var rows []state.OMap
		for _, r := range res {
			label, p, decision := "?", 0.0, "review"
			if r.ans != nil {
				if c := ansString(r.ans, "choice"); c != "" {
					label = c
				}
				p = ansFloat(r.ans, "p")
				if p >= hi {
					decision = "auto"
				}
			}
			rows = append(rows, state.OMap{{Key: "id", Value: r.key}, {Key: "label", Value: label}, {Key: "p", Value: pyRound(p, 3)}, {Key: "decision", Value: decision}})
		}
		d.show(rows, []string{"id", "label", "p", "decision"})
	case "check":
		res := d.perItem(d.readItems(a.Str("items")), func(k string) state.OMap {
			yes, no := a.Str("yes_d"), a.Str("no_d")
			if yes == "" {
				yes = "Yes."
			}
			if no == "" {
				no = "No."
			}
			return noul(a.Str("question")+" Judge only `items."+k+"`.", yes, no)
		}, "check")
		var rows []state.OMap
		for _, r := range res {
			p := 0.5
			if r.ans != nil {
				p = ansFloat(r.ans, "p")
			}
			rows = append(rows, state.OMap{{Key: "id", Value: r.key}, {Key: "p", Value: pyRound(p, 3)}, {Key: "verdict", Value: verdictOf(r.ans, hi, 1-hi)}})
		}
		d.show(rows, []string{"id", "p", "verdict"})
	case "score":
		res := d.perItem(d.readItems(a.Str("items")), func(k string) state.OMap {
			return scoreQ(a.Str("question")+" Judge only `items."+k+"`.", a.List("level"))
		}, "score")
		type scored struct {
			row   state.OMap
			value float64
		}
		var rows []scored
		for _, r := range res {
			level, score, conf, decision := "?", -1.0, 0.0, "review"
			if r.ans != nil {
				if l := ansString(r.ans, "level"); l != "" {
					level = l
				}
				score, conf = ansFloat(r.ans, "score"), ansFloat(r.ans, "confidence")
				if conf >= hi {
					decision = "auto"
				}
			}
			rows = append(rows, scored{state.OMap{{Key: "id", Value: r.key}, {Key: "level", Value: level}, {Key: "score", Value: pyRound(score, 2)},
				{Key: "confidence", Value: pyRound(conf, 2)}, {Key: "decision", Value: decision}}, pyRound(score, 2)})
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].value > rows[j].value })
		out := make([]state.OMap, len(rows))
		for i, r := range rows {
			out[i] = r.row
		}
		d.show(out, []string{"id", "level", "score", "confidence", "decision"})
	case "rank":
		question := "Does this candidate help answer the query: " + a.Str("query") + "?"
		yes := "It contains code or text that directly answers or is needed to answer the query."
		no := "It is unrelated, or only mentions similar words."
		res := d.perItem(d.readItems(a.Str("items")), func(k string) state.OMap {
			return noul(question+" Judge only `items."+k+"`.", yes, no)
		}, "rank")
		type ranked struct {
			id  string
			rel float64
		}
		var rows []ranked
		for _, r := range res {
			p := 0.0
			if r.ans != nil {
				p = ansFloat(r.ans, "p")
			}
			rows = append(rows, ranked{r.key, pyRound(p, 3)})
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].rel > rows[j].rel })
		if top := int(a.Int("top")); top > 0 && len(rows) > top {
			rows = rows[:top]
		}
		out := make([]state.OMap, len(rows))
		for i, r := range rows {
			out[i] = state.OMap{{Key: "id", Value: r.id}, {Key: "relevance", Value: r.rel}}
		}
		d.show(out, []string{"id", "relevance"})
	case "ask":
		v, err := state.DecodeOrdered(a.Str("questions_json"))
		questions, ok := v.(state.OMap)
		if err != nil || !ok {
			d.fail("decision request failed: the questions are not a JSON object")
		}
		ans := d.ask(d.readState(a), questions, "ask")
		asAny := make(map[string]any, len(ans))
		for k, v := range ans {
			asAny[k] = v
		}
		d.env.outln(state.PyJSON(asAny, state.NoASCIIStyle))
	case "usage":
		d.cmdUsage()
	case "commit":
		d.cmdCommit()
	case "commit-accuracy":
		d.cmdAccuracy()
	}
}

// RunDecide runs lg-decide and returns its exit status.
func RunDecide(env *Env, args []string) (code int) {
	specs := decideCommandSpecs()
	run := &decideRun{env: env, hi: 0.8}
	i := 0
parse:
	for i < len(args) {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprint(env.Stdout, decideHelp)
			return 0
		case a == "--json":
			run.json = true
			i++
		case a == "--hi" || a == "--timeout":
			if i+1 >= len(args) {
				env.errf(decideProg, "argument %s: expected one argument", a)
				return 2
			}
			f, err := strconv.ParseFloat(args[i+1], 64)
			if err != nil || math.IsNaN(f) {
				env.errf(decideProg, "argument %s: invalid float value: '%s'", a, args[i+1])
				return 2
			}
			if a == "--hi" {
				run.hi = f
			} else {
				run.timeout, run.hasTime = f, true
			}
			i += 2
		case strings.HasPrefix(a, "-") && len(a) > 1:
			env.errf(decideProg, "unrecognized arguments: %s", a)
			return 2
		default:
			break parse
		}
	}
	if i >= len(args) {
		env.errf(decideProg, "the following arguments are required: cmd")
		return 2
	}
	cmd := args[i]
	spec, known := specs[cmd]
	if !known {
		env.errf(decideProg, "argument cmd: invalid choice: '%s'", cmd)
		return 2
	}
	parsed, err := parseArgs(args[i+1:], spec)
	if err != nil {
		env.errf(decideProg, "%s", err)
		return 2
	}
	run.args = parsed
	if cwd := parsed.Str("cwd"); cwd != "" {
		run.proj = state.ProjectRoot(cwd, env.getenv)
	} else {
		run.proj = env.Project()
	}
	run.cfg, _ = env.LoadConfig(run.proj)
	defer func() {
		if r := recover(); r != nil {
			if exit, ok := r.(decideExit); ok {
				code = exit.code
				return
			}
			panic(r)
		}
	}()
	run.dispatch(cmd)
	return 0
}
