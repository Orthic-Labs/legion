package decide

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// newRec builds an ordered record from key and value pairs.
func newRec(kv ...any) *pyjson.Object {
	o := pyjson.NewObject()
	for i := 0; i+1 < len(kv); i += 2 {
		if key, ok := kv[i].(string); ok {
			o.Set(key, kv[i+1])
		}
	}
	return o
}

func (c *Client) home() (string, error) {
	if c.deps.Home != "" {
		return c.deps.Home, nil
	}
	return os.UserHomeDir()
}

// cacheDir is _cache_dir: ~/.legion/cache, created when missing.
func (c *Client) cacheDir() (string, error) {
	home, err := c.home()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".legion", "cache")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// readPlainJSON is _read_plain_json: the file's object, or nil for a missing,
// unreadable or non-object file.
func readPlainJSON(path string) *pyjson.Object {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	v, err := pyjson.Parse(data)
	if err != nil {
		return nil
	}
	obj, _ := v.(*pyjson.Object)
	return obj
}

func breakerPath(cache string) string { return filepath.Join(cache, "breaker.json") }

// breakerOpen is _breaker_open: true while open_until is in the future.
func (c *Client) breakerOpen(cache string) bool {
	b := readPlainJSON(breakerPath(cache))
	until, ok := pyjson.Float(b.Value("open_until"))
	return ok && until > c.epoch()
}

// breakerRecord is _breaker_record. A success clears the breaker file. A
// failure counts, and enough failures open the breaker for the cooldown.
func (c *Client) breakerRecord(cache string, ok bool, s Settings) {
	path := breakerPath(cache)
	b := readPlainJSON(path)
	if ok {
		if b.Len() > 0 {
			_ = os.Remove(path)
		}
		return
	}
	if b == nil {
		b = pyjson.NewObject()
	}
	fails := 0.0
	if f, isNum := pyjson.Float(b.Value("fails")); isNum {
		fails = f
	}
	fails++
	b.Set("fails", int64(fails))
	if fails >= float64(s.BreakerFailures) {
		b.Set("open_until", c.epoch()+float64(s.BreakerCooldownS))
		b.Set("fails", int64(0))
	}
	_ = os.WriteFile(path, []byte(pyjson.Dumps(b, pyjson.Default)), 0o644)
}

// readCache reads a cached answer set. found is true when the entry exists and
// is younger than decide.cache_ttl_s. An entry without an answers object is a
// Python KeyError, so it is an error here.
func (c *Client) readCache(path string, s Settings) (map[string]map[string]any, bool, error) {
	entry := readPlainJSON(path)
	if entry.Len() == 0 {
		return nil, false, nil
	}
	ts, _ := pyjson.Float(entry.Value("ts"))
	if c.epoch()-ts >= float64(s.CacheTTLS) {
		return nil, false, nil
	}
	answers, ok := entry.Value("answers").(*pyjson.Object)
	if !ok {
		return nil, false, errors.New("'answers'")
	}
	return answersMap(answers), true, nil
}

// writeCache stores an answer set. A failure is ignored, as in Python.
func (c *Client) writeCache(path string, answers *pyjson.Object) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	entry := newRec("ts", c.epoch(), "answers", answers)
	_ = os.WriteFile(path, []byte(pyjson.Dumps(entry, pyjson.Default)), 0o644)
}

// usage is _usage: one JSON line appended to decide-usage.jsonl, and the same
// record to the event sink. Failures are ignored.
func (c *Client) usage(ctx context.Context, cache string, rec *pyjson.Object) {
	if !rec.Has("shadow") { // the call it belongs to has its own record
		call := telemetry.Call{Model: pyjson.Str(rec.Value("model")), Cached: rec.Has("cache"), Outcome: rundb.Pass}
		call.MS, _ = pyjson.Float(rec.Value("ms"))
		if cost, ok := pyjson.Float(rec.Value("cost")); ok {
			call.Cost = &cost
		}
		if rec.Has("error") {
			call.Outcome = rundb.Fail
		}
		telemetry.From(ctx).Asked(call)
	}
	rec.Set("ts", math.Round(c.epoch()*1000)/1000)
	if c.deps.Events != nil {
		c.deps.Events.Event("decide_usage", plain(rec).(map[string]any))
	}
	f, err := os.OpenFile(filepath.Join(cache, "decide-usage.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(pyjson.Dumps(rec, pyjson.Default) + "\n")
}
