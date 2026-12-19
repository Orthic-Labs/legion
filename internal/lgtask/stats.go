package lgtask

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Orthic-Labs/legion/internal/state"
)

// lg-stats, ported from bin/lg-stats: what Legion did in this project.

const statsUsage = `legion stats            this project: squeezes, gate verdicts, router hints, loop nudges, stop blocks, hook errors, decision-model usage
legion stats --since 24h | 7d
legion stats --shadow   what the decision model would have decided while in shadow mode
`

var statsLabels = [][2]string{
	{"route", "router hints"}, {"loop", "loop nudges"}, {"budget", "scope-budget nudges"}, {"stop_unverified", "stops allowed unverified"},
	{"screen", "injection flags"}, {"edit", "edit guards"}, {"model_switch", "model-switch prompts"},
	{"run_halt_deny", "run halts and dedupes"}, {"raw_build_seen", "raw builds seen"},
}

// statsCommas is format(n, ",").
func statsCommas(n int64) string {
	neg := n < 0
	digits := strconv.FormatInt(n, 10)
	if neg {
		digits = digits[1:]
	}
	var out []byte
	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, digits[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// statsSince is since_ts: the cut-off in seconds, 0 for none. ok is false when
// --since has no value (Python raised IndexError).
func (e *Env) statsSince(args []string) (t0 float64, ok bool) {
	idx := -1
	for i, a := range args {
		if a == "--since" {
			idx = i
			break
		}
	}
	if idx < 0 {
		return 0, true
	}
	if idx+1 >= len(args) {
		return 0, false
	}
	v := args[idx+1]
	i := 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(v) || (v[i] != 'h' && v[i] != 'd') {
		return 0, true
	}
	n, err := strconv.ParseFloat(v[:i], 64)
	if err != nil {
		return 0, true
	}
	unit := 3600.0
	if v[i] == 'd' {
		unit = 86400
	}
	return float64(e.now().UnixNano())/1e9 - n*unit, true
}

func omapGet(v any, key string) any {
	if m, ok := v.(state.OMap); ok {
		got, _ := m.Get(key)
		return got
	}
	return nil
}

// statsTally keeps insertion order like a Python dict of counters.
type statsTally struct {
	keys   []string
	counts map[string]int
}

func (t *statsTally) add(key string) {
	if t.counts == nil {
		t.counts = map[string]int{}
	}
	if _, ok := t.counts[key]; !ok {
		t.keys = append(t.keys, key)
	}
	t.counts[key]++
}

// RunStats is bin/lg-stats.
func RunStats(e *Env, args []string) int {
	if ctxHas(args, "--help") || ctxHas(args, "-h") {
		e.out("%s", statsUsage)
		return 0
	}
	t0, ok := e.statsSince(args)
	if !ok {
		e.errf("lg-stats", "--since needs a value such as 24h or 7d")
		return 1
	}
	proj := e.Project()
	kindCount := map[string]int{}
	var squeezes int
	var saved int64
	var gate statsTally
	if st := e.existingRepo(proj); st != nil {
		rows, err := st.Rows(e.ctx(), "SELECT kind, data_json, ts FROM events WHERE ts >= ?", int64(t0))
		st.Close()
		if err == nil {
			for _, r := range rows {
				kind := r.Str("kind")
				kindCount[kind]++
				var data map[string]any
				if v, derr := state.DecodeJSON(r.Str("data_json")); derr == nil {
					data, _ = v.(map[string]any)
				}
				switch kind {
				case "squeeze":
					squeezes++
					if n, isInt := state.AsInt(data["saved"]); isInt {
						saved += n
					}
				case "gate":
					code := "-"
					if truthyAny(data["code"]) {
						code = pyStr(data["code"])
					}
					gate.add(pyStr(data["decision"]) + "/" + code)
				}
			}
		}
	}
	e.out("squeeze: %d outputs, %s chars removed (~%s tokens kept out of context)\n", squeezes, statsCommas(saved), statsCommas(floorDiv(saved, 4)))
	if len(gate.keys) > 0 {
		keys := append([]string(nil), gate.keys...)
		sort.Strings(keys)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = k + "=" + strconv.Itoa(gate.counts[k])
		}
		e.outln("gate: " + strings.Join(parts, ", "))
	}
	for _, kl := range statsLabels {
		if kindCount[kl[0]] > 0 {
			e.out("%s: %d\n", kl[1], kindCount[kl[0]])
		}
	}
	if user, err := state.OpenUser(e.ctx(), e.Driver, e.Home); err == nil && user != nil {
		errs, qerr := user.ScalarInt(e.ctx(), 0, "SELECT COUNT(*) FROM hook_errors WHERE repo = ? AND ts >= ?", proj, int64(t0))
		user.Close()
		if qerr != nil {
			errs = 0
		}
		if errs != 0 {
			e.out("hook errors (failed open or denied): %d\n", errs)
		}
	}
	path := filepath.Join(e.Home, ".legion", "cache", "decide-usage.jsonl")
	if _, err := os.Stat(path); err != nil {
		return 0
	}
	raw, _ := readText(path)
	var recs []state.OMap
	for _, line := range splitLines(raw) {
		v, err := state.DecodeOrdered(line)
		if err != nil {
			continue
		}
		rec, isObj := v.(state.OMap)
		if !isObj {
			continue
		}
		ts := 0.0
		if f, isNum := state.AsFloat(omapGet(rec, "ts")); isNum {
			ts = f
		}
		if ts >= t0 {
			recs = append(recs, rec)
		}
	}
	var calls []state.OMap
	hits, errCount := 0, 0
	var shadow []state.OMap
	for _, r := range recs {
		cache, hasErr := truthyAny(omapGet(r, "cache")), truthyAny(omapGet(r, "error"))
		if cache {
			hits++
		}
		if hasErr {
			errCount++
		}
		if !cache && !hasErr {
			calls = append(calls, r)
		}
		if truthyAny(omapGet(r, "shadow")) {
			shadow = append(shadow, r)
		}
	}
	var ms []float64
	cost := 0.0
	for _, r := range calls {
		if f, isNum := state.AsFloat(omapGet(r, "ms")); isNum {
			ms = append(ms, f)
		}
		if f, isNum := state.AsFloat(omapGet(r, "cost")); isNum {
			cost += f
		}
	}
	sort.Float64s(ms)
	p50 := 0
	if len(ms) > 0 {
		p50 = int(ms[len(ms)/2])
	}
	e.out("decision model: %d calls, %d cache hits, %d errors, p50 %d ms, reported $%.4f\n", len(calls), hits, errCount, p50, cost)
	if len(shadow) == 0 && !ctxHas(args, "--shadow") {
		return 0
	}
	e.out("shadow mode: %d answers logged, none acted on\n", len(shadow))
	var outer []string
	inner := map[string]*statsTally{}
	for _, r := range shadow {
		answers, _ := omapGet(r, "answers").(state.OMap)
		for _, kv := range answers {
			key := pyStr(omapGet(r, "label")) + "/" + kv.Key
			p := 0.0
			if f, isNum := state.AsFloat(omapGet(kv.Value, "p")); isNum {
				p = f
			}
			var val any
			switch {
			case truthyAny(omapGet(kv.Value, "choice")):
				val = omapGet(kv.Value, "choice")
			case truthyAny(omapGet(kv.Value, "level")):
				val = omapGet(kv.Value, "level")
			case p >= 0.8:
				val = "yes"
			case p <= 0.2:
				val = "no"
			default:
				val = "unsure"
			}
			t := inner[key]
			if t == nil {
				t = &statsTally{}
				inner[key] = t
				outer = append(outer, key)
			}
			t.add(pyStr(val))
		}
	}
	sort.Strings(outer)
	for _, k := range outer {
		t := inner[k]
		order := append([]string(nil), t.keys...)
		sort.SliceStable(order, func(i, j int) bool { return t.counts[order[i]] > t.counts[order[j]] })
		parts := make([]string, len(order))
		for i, a := range order {
			parts[i] = a + "=" + strconv.Itoa(t.counts[a])
		}
		e.outln("  " + k + ": " + strings.Join(parts, ", "))
	}
	return 0
}
