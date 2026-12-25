// Package decide is the single decision-model entry point of Legion: the Go
// port of lg.decide in core/lib/lg.py. A caller sends a state and a set of
// typed questions (noul, choice or score); the package picks a backend from the
// configuration and the environment, posts the request over HTTP, validates the
// answers, and keeps a response cache, a circuit breaker and a usage log under
// ~/.legion/cache exactly as the Python did.
//
// In hook mode every failure returns no answers instead of an error, and in
// shadow mode the answers are logged and withheld. Outside hook mode a failure
// is a *DecideError.
package decide

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

const userAgent = "legion/1.0"

// Request is one call of lg.decide.
type Request struct {
	// State is the text or the nested values the questions are about.
	State any
	// Questions maps a question id to its definition: type (noul, choice or
	// score), instructions and, for choice and score, criteria.
	Questions map[string]any
	// Timeout overrides the configured timeout. Zero uses decide.timeout_s, or
	// decide.hook_timeout_s in hook mode.
	Timeout time.Duration
	// Hook selects the fail-soft mode of the hook engine and the router.
	Hook bool
	// Label names the caller in the usage log.
	Label string
	// Config overrides the configuration source for this call.
	Config *Settings
}

// Result is what lg.decide returned. Answers is nil where Python returned None.
type Result struct {
	// Answers maps a question id to its normalized answer. A noul answer has
	// type and p. A choice answer has type, choice, p, probs and confidence. A
	// score answer has type, score, level, index, probs and confidence. Every
	// number is float64.
	Answers map[string]map[string]any
	Backend string
	Model   string
	// Cached is true when the answers came from the response cache.
	Cached bool
	// Withheld is true when hook mode and shadow mode kept usable answers back.
	Withheld bool
	// Skip is the reason a hook-mode call returned no answers because of a
	// failure.
	Skip string
}

// DecideError is _DecideError: a decision that could not be made.
type DecideError struct {
	Msg string
}

// Error returns the message.
func (e *DecideError) Error() string { return e.Msg }

// IsDecideError reports whether err is or wraps a *DecideError.
func IsDecideError(err error) bool {
	var d *DecideError
	return errors.As(err, &d)
}

func decideErrorf(format string, args ...any) error {
	return &DecideError{Msg: fmt.Sprintf(format, args...)}
}

// HTTPDoer is the HTTP transport. Tests inject a fake; production uses
// http.Client.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// EventSink receives one record for every usage-log line. The default drops
// them; the state store writer can implement it.
type EventSink interface {
	Event(name string, payload map[string]any)
}

type noEvents struct{}

func (noEvents) Event(string, map[string]any) {}

// Deps are the services a Client uses. Every field has a working default.
type Deps struct {
	// Lookup reads the environment. Nil uses os.LookupEnv.
	Lookup func(string) (string, bool)
	// Home is the user's home directory. Empty uses os.UserHomeDir.
	Home string
	// HTTP is the transport. Nil uses a plain http.Client.
	HTTP HTTPDoer
	// Now is the clock. Nil uses time.Now.
	Now func() time.Time
	// Config supplies the settings. Nil uses FileConfig.
	Config ConfigSource
	// Events receives usage records. Nil drops them.
	Events EventSink
}

// Client makes decisions with a fixed set of dependencies.
type Client struct {
	deps       Deps
	env        envReader
	customHTTP bool
	onDial     func(addr string)
}

// New returns a Client. Missing dependencies take their defaults.
func New(deps Deps) *Client {
	if deps.Lookup == nil {
		deps.Lookup = os.LookupEnv
	}
	custom := deps.HTTP != nil
	if deps.HTTP == nil {
		deps.HTTP = &http.Client{}
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Config == nil {
		deps.Config = FileConfig{Home: deps.Home}
	}
	if deps.Events == nil {
		deps.Events = noEvents{}
	}
	return &Client{deps: deps, env: envReader{lookup: deps.Lookup}, customHTTP: custom}
}

var defaultClient = New(Deps{})

// Decide is lg.decide with the default dependencies.
func Decide(ctx context.Context, req Request) (Result, error) {
	return defaultClient.Decide(ctx, req)
}

func (c *Client) settings(req Request) (Settings, error) {
	if req.Config != nil {
		return *req.Config, nil
	}
	return c.deps.Config.DecideSettings()
}

// Backend is _resolve_backend for the current configuration: the backend name
// and model, or two empty strings when the decision model is off.
func (c *Client) Backend() (string, string, error) {
	s, err := c.settings(Request{})
	if err != nil {
		return "", "", err
	}
	name, model := resolveBackend(s, c.env)
	return name, model, nil
}

// ScaledownBackend is _decide_backend_is_scaledown in the router: true when
// decide.backend names scaledown, or names auto and resolves to it. A failure to
// resolve counts as scaledown for auto, as in Python.
func (c *Client) ScaledownBackend() bool {
	s, err := c.settings(Request{})
	if err != nil {
		return false
	}
	value := lowerOr("off", c.env.get("LEGION_DECIDE_BACKEND"), s.Backend)
	switch value {
	case "scaledown":
		return true
	case "auto":
		name, _ := resolveBackend(s, c.env)
		return name == "scaledown"
	}
	return false
}

func (c *Client) epoch() float64 {
	return float64(c.deps.Now().UnixNano()) / 1e9
}

// Decide asks the decision model. See the package comment for the modes.
func (c *Client) Decide(ctx context.Context, req Request) (Result, error) {
	res, err := c.decide(ctx, req)
	if err == nil {
		return res, nil
	}
	if errors.Is(err, errWithheld) {
		res.Answers = nil
		return res, nil
	}
	if req.Hook {
		return Result{Skip: err.Error(), Backend: res.Backend, Model: res.Model}, nil
	}
	if IsDecideError(err) {
		return res, err
	}
	return res, decideErrorf("decision request failed: %s", err.Error())
}

func (c *Client) decide(ctx context.Context, req Request) (Result, error) {
	s, err := c.settings(req)
	if err != nil {
		return Result{}, err
	}
	backend, model := resolveBackend(s, c.env)

	state := pyjson.Deep(req.State)
	questions := pyjson.NewObject()
	names := make([]string, 0, len(req.Questions))
	for k := range req.Questions {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		questions.Set(k, pyjson.Deep(req.Questions[k]))
	}

	size := 0
	if text, isText := state.(string); isText {
		size = utf8.RuneCountInString(text)
	} else {
		size = utf8.RuneCountInString(pyjson.Dumps(state, pyjson.Options{Indent: -1}))
	}
	// The long-context switch only moves a request between providers the user
	// enabled. With the model off (backend == "") it must never choose one:
	// "off" means no state leaves the machine. (Python's lg.decide switched
	// even when off; that is a data-egress defect, not behavior to keep.)
	localOnly := c.localOnly(s)
	if long, known := backendTable[s.LongBackend]; known && !localOnly && backend != "" && int64(size) > s.LongContextChars &&
		backend != s.LongBackend && c.env.key(long.keys) != "" {
		backend, model = s.LongBackend, long.model(c.env)
	}
	if backend == "" {
		return Result{}, decideErrorf("decision model is off; set decide.backend in .legion/config.json or LEGION_DECIDE_BACKEND")
	}
	res := Result{Backend: backend, Model: model}
	if err := c.checkEndpoint(localOnly, backend, backendTable[backend].url(c.env)); err != nil {
		return res, err
	}
	if localOnly && int64(size) > s.LongContextChars {
		return res, decideErrorf("decision model is in local-only mode: request of %d characters exceeds the local-only limit of %d", size, s.LongContextChars)
	}
	cache, err := c.cacheDir()
	if err != nil {
		return res, err
	}
	if c.breakerOpen(cache) {
		return res, decideErrorf("circuit breaker open after repeated failures; retry later")
	}

	body := pyjson.NewObject()
	body.Set("model", model)
	body.Set("state", state)
	body.Set("questions", questions)
	key := cacheKey(backend, body)
	cpath := filepath.Join(cache, "decide", key[:2], key+".json")
	shadow := s.Shadow
	if cached, found, cerr := c.readCache(cpath, s); cerr != nil {
		return res, cerr
	} else if found {
		c.usage(ctx, cache, newRec("backend", backend, "model", model, "label", req.Label, "cache", true, "n", int64(questions.Len())))
		res.Cached = true
		if req.Hook && shadow {
			res.Withheld = true
			return res, errWithheld
		}
		res.Answers = cached
		return res, nil
	}

	spec := backendTable[backend]
	url := spec.url(c.env)
	var payload *pyjson.Object
	switch {
	case backend == "cloudflare":
		url = strings.ReplaceAll(url, "{model}", model)
		payload = pyjson.NewObject()
		payload.Set("state", state)
		payload.Set("questions", questions)
	case spec.textState:
		folded := pyjson.NewObject()
		for _, qid := range questions.Keys() {
			q, isObj := questions.Value(qid).(*pyjson.Object)
			if !isObj {
				return res, fmt.Errorf("question %s is not an object", qid)
			}
			folded.Set(qid, foldCriteria(q))
		}
		text := pyjson.NewObject()
		text.Set("text", renderStateText(state))
		payload = pyjson.NewObject()
		payload.Set("model", model)
		payload.Set("state", text)
		payload.Set("questions", folded)
	default:
		payload = body
	}

	t := req.Timeout
	if t <= 0 {
		seconds := s.TimeoutS
		if req.Hook {
			seconds = s.HookTimeoutS
		}
		t = time.Duration(seconds * float64(time.Second))
	}
	started := c.deps.Now()
	data, rerr := c.post(ctx, spec, url, payload, t, localOnly)
	elapsed := func() int64 { return c.deps.Now().Sub(started).Milliseconds() }
	if rerr != nil {
		c.breakerRecord(cache, false, s)
		c.usage(ctx, cache, newRec("backend", backend, "model", model, "label", req.Label,
			"error", runePrefix(rerr.Error(), 200), "ms", elapsed()))
		return res, decideErrorf("%s request failed: %s", backend, rerr.Error())
	}
	if obj, isObj := data.(*pyjson.Object); isObj {
		if inner, innerObj := obj.Value("result").(*pyjson.Object); innerObj {
			data = inner
		}
	}
	dataObj, _ := data.(*pyjson.Object)
	raw, _ := dataObj.Value("answers").(*pyjson.Object)
	if raw == nil {
		c.breakerRecord(cache, false, s)
		return res, decideErrorf("unexpected response shape: %s", runePrefix(pyjson.Str(data), 300))
	}
	answers := pyjson.NewObject()
	for _, qid := range questions.Keys() {
		q, isObj := questions.Value(qid).(*pyjson.Object)
		if !isObj {
			return res, fmt.Errorf("question %s is not an object", qid)
		}
		qtype, _ := q.Value("type").(string)
		norm, nerr := normalizeAnswer(qtype, raw.Value(qid), q.Value("criteria"))
		if nerr != nil {
			return res, nerr
		}
		if norm != nil {
			answers.Set(qid, norm)
		}
	}
	c.breakerRecord(cache, true, s)
	reported := any(model)
	if dataObj.Has("model") {
		reported = dataObj.Value("model")
	}
	usage, _ := dataObj.Value("usage").(*pyjson.Object)
	c.usage(ctx, cache, newRec("backend", backend, "model", reported, "label", req.Label, "n", int64(questions.Len()),
		"ok", int64(answers.Len()), "ms", elapsed(), "in_tok", usage.Value("input_tokens"), "cost", usage.Value("cost")))
	c.writeCache(cpath, answers)
	if req.Hook && shadow {
		kept := pyjson.NewObject()
		for _, qid := range answers.Keys() {
			slim := pyjson.NewObject()
			full, _ := answers.Value(qid).(*pyjson.Object)
			for _, k := range full.Keys() {
				switch k {
				case "choice", "p", "score", "level":
					slim.Set(k, full.Value(k))
				}
			}
			kept.Set(qid, slim)
		}
		c.usage(ctx, cache, newRec("backend", backend, "model", reported, "label", req.Label, "shadow", true, "answers", kept))
		res.Withheld = true
		return res, errWithheld
	}
	res.Answers = answersMap(answers)
	return res, nil
}

// cacheKey is the response cache key: the SHA-256 of Python's
// json.dumps([backend, body], sort_keys=True, ensure_ascii=False).
func cacheKey(backend string, body *pyjson.Object) string {
	text := pyjson.Dumps([]any{backend, body}, pyjson.Options{SortKeys: true, Indent: -1})
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// errWithheld is the internal signal for a Python `return None` that is not a
// failure. Decide turns it into an empty result.
var errWithheld = errors.New("answers withheld in shadow mode")

func answersMap(answers *pyjson.Object) map[string]map[string]any {
	out := make(map[string]map[string]any, answers.Len())
	for _, qid := range answers.Keys() {
		if m, ok := plain(answers.Value(qid)).(map[string]any); ok {
			out[qid] = m
		}
	}
	return out
}

func runePrefix(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	return string(runes[:n])
}

// post sends the payload and decodes the JSON reply.
func (c *Client) post(ctx context.Context, spec backendSpec, url string, payload *pyjson.Object, timeout time.Duration, localOnly bool) (any, error) {
	body := pyjson.Dumps(payload, pyjson.Default)
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	doer := c.deps.HTTP
	if localOnly {
		if !isLocalURL(hreq.URL.String()) {
			return nil, fmt.Errorf("local-only mode refuses to send to %s", hreq.URL.Host)
		}
		if !c.customHTTP {
			doer = c.localOnlyHTTP()
		}
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("User-Agent", userAgent)
	if k := c.env.key(spec.keys); k != "" {
		if spec.auth == "x-api-key" {
			hreq.Header.Set("x-api-key", k)
		} else {
			hreq.Header.Set("Authorization", "Bearer "+k)
		}
	}
	resp, err := doer.Do(hreq)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, errors.New("timed out")
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("HTTP Error %d: %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, errors.New("timed out")
		}
		return nil, err
	}
	text := strings.ToValidUTF8(string(raw), "�")
	return pyjson.Parse([]byte(text))
}
