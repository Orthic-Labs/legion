package decide

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
)

type fakeDoer struct {
	mu      sync.Mutex
	calls   int
	last    *http.Request
	body    string
	handler func(req *http.Request) (*http.Response, error)
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.calls++
	f.last = req
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		f.body = string(b)
	}
	handler := f.handler
	f.mu.Unlock()
	return handler(req)
}

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func replier(status int, body string) func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) { return reply(status, body) }
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func lookupOf(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

type rig struct {
	client *Client
	doer   *fakeDoer
	home   string
	clock  *clock
}

func newRig(t *testing.T, env map[string]string, settings Settings, handler func(*http.Request) (*http.Response, error)) *rig {
	t.Helper()
	home := t.TempDir()
	doer := &fakeDoer{handler: handler}
	clk := &clock{t: time.Unix(1_700_000_000, 0)}
	client := New(Deps{Lookup: lookupOf(env), Home: home, HTTP: doer, Now: clk.now, Config: StaticConfig(settings)})
	return &rig{client: client, doer: doer, home: home, clock: clk}
}

func onSettings(backend string) Settings {
	s := DefaultSettings()
	s.Backend = backend
	return s
}

var noulQuestions = map[string]any{"q": map[string]any{"type": "noul", "instructions": "Is it an error?"}}

func (r *rig) usageLines(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(r.home, ".legion", "cache", "decide-usage.jsonl"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestResolveBackend(t *testing.T) {
	cases := []struct {
		name      string
		env       map[string]string
		backend   string
		wantName  string
		wantModel string
	}{
		{"off by default", nil, "off", "", ""},
		{"none value", nil, "none", "", ""},
		{"unknown name", map[string]string{"X": "1"}, "bogus", "", ""},
		{"missing key", nil, "openrouter", "", ""},
		{"openrouter with key", map[string]string{"OPENROUTER_API_KEY": "k"}, "openrouter", "openrouter", "typesafe/jev-1.13"},
		{"plugin option key", map[string]string{"CLAUDE_PLUGIN_OPTION_SUBQ_API_KEY": "k"}, "subq", "subq", "subq-snap-1.2"},
		{"alternate scaledown key", map[string]string{"DECISIONS_API_KEY": "k"}, "scaledown", "scaledown", "classify-1"},
		{"env overrides config", map[string]string{"LEGION_DECIDE_BACKEND": "TypeSafe", "TYPESAFE_API_KEY": "k"}, "openrouter", "typesafe", "jev-latest"},
		{"env turns off", map[string]string{"LEGION_DECIDE_BACKEND": "off", "TYPESAFE_API_KEY": "k"}, "typesafe", "", ""},
		{"model from env", map[string]string{"LEGION_DECIDE_MODEL": "m-env", "TYPESAFE_API_KEY": "k"}, "typesafe", "typesafe", "m-env"},
		{"systemone needs no key", nil, "systemone", "systemone", "laya"},
		{"auto prefers local url", map[string]string{"LEGION_DECIDE_URL": "http://x", "SUBQ_API_KEY": "k"}, "auto", "systemone", "laya"},
		{"auto scaledown", map[string]string{"SCALEDOWN_API_KEY": "k", "SUBQ_API_KEY": "k"}, "auto", "scaledown", "classify-1"},
		{"auto subq", map[string]string{"SUBQ_API_KEY": "k", "OPENROUTER_API_KEY": "k"}, "auto", "subq", "subq-snap-1.2"},
		{"auto cloudflare needs account", map[string]string{"CLOUDFLARE_API_TOKEN": "k"}, "auto", "", ""},
		{"auto cloudflare", map[string]string{"CLOUDFLARE_API_TOKEN": "k", "CLOUDFLARE_ACCOUNT_ID": "a"}, "auto", "cloudflare", "clef-flash"},
		{"auto nothing", nil, "auto", "", ""},
	}
	for _, c := range cases {
		s := onSettings(c.backend)
		name, model := resolveBackend(s, envReader{lookup: lookupOf(c.env)})
		if name != c.wantName || model != c.wantModel {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", c.name, name, model, c.wantName, c.wantModel)
		}
	}
	s := onSettings("typesafe")
	s.Model = "m-cfg"
	name, model := resolveBackend(s, envReader{lookup: lookupOf(map[string]string{"TYPESAFE_API_KEY": "k"})})
	if name != "typesafe" || model != "m-cfg" {
		t.Errorf("config model: got (%q, %q)", name, model)
	}
}

func TestDecideNoulRoundTripAndCache(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "secret-key"}
	r := newRig(t, env, onSettings("openrouter"), replier(200, `{"answers": {"q": {"noul": 0.93}}, "model": "m-real", "usage": {"input_tokens": 12, "cost": 0.5}}`))
	res, err := r.client.Decide(context.Background(), Request{State: "The build failed", Questions: noulQuestions, Label: "test"})
	if err != nil {
		t.Fatal(err)
	}
	got := res.Answers["q"]
	if got["type"] != "noul" || got["p"] != 0.93 {
		t.Fatalf("answer = %#v", got)
	}
	if res.Backend != "openrouter" || res.Cached {
		t.Errorf("result = %#v", res)
	}
	req := r.doer.last
	if req.URL.String() != "https://openrouter.ai/api/alpha/decisions" || req.Method != http.MethodPost {
		t.Errorf("request = %s %s", req.Method, req.URL)
	}
	if req.Header.Get("Authorization") != "Bearer secret-key" || req.Header.Get("User-Agent") != "legion/1.0" || req.Header.Get("Content-Type") != "application/json" {
		t.Errorf("headers = %v", req.Header)
	}
	wantBody := `{"model": "typesafe/jev-1.13", "state": "The build failed", "questions": {"q": {"instructions": "Is it an error?", "type": "noul"}}}`
	if r.doer.body != wantBody {
		t.Errorf("body = %s\nwant   %s", r.doer.body, wantBody)
	}
	again, err := r.client.Decide(context.Background(), Request{State: "The build failed", Questions: noulQuestions, Label: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if r.doer.calls != 1 || !again.Cached || again.Answers["q"]["p"] != 0.93 {
		t.Errorf("second call: calls=%d cached=%v answers=%#v", r.doer.calls, again.Cached, again.Answers)
	}
	r.clock.advance(8 * 24 * time.Hour)
	if _, err := r.client.Decide(context.Background(), Request{State: "The build failed", Questions: noulQuestions}); err != nil {
		t.Fatal(err)
	}
	if r.doer.calls != 2 {
		t.Errorf("an expired cache entry must call the backend again, calls=%d", r.doer.calls)
	}
	lines := r.usageLines(t)
	if len(lines) != 3 || !strings.Contains(lines[0], `"model": "m-real"`) || !strings.Contains(lines[0], `"in_tok": 12`) || !strings.Contains(lines[1], `"cache": true`) {
		t.Errorf("usage lines = %q", lines)
	}
}

func TestCacheKeyMatchesPython(t *testing.T) {
	text := `{"model": "m1", "state": {"items": {"a": "héllo 中", "b": ["x", 1, 2.5, true, null]}}, "questions": {"q": {"type": "choice", "instructions": "Pick \"one\".", "criteria": {"a": "A", "b": "B"}}, "r": {"type": "score", "instructions": "s", "criteria": ["lo", "hi"]}}}`
	v, err := pyjson.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	const want = "e8274c439064dd2d5b75d3ce47030c37fa80a4e8e5676e843eab9fd1dae3de3a"
	if got := cacheKey("openrouter", v.(*pyjson.Object)); got != want {
		t.Errorf("cacheKey = %s, want the Python digest %s", got, want)
	}
}

func TestDecideFailures(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	cases := []struct {
		name    string
		backend string
		env     map[string]string
		handler func(*http.Request) (*http.Response, error)
		want    string
	}{
		{"off", "off", env, replier(200, `{}`), "decision model is off; set decide.backend"},
		{"missing provider key", "openrouter", nil, replier(200, `{}`), "decision model is off"},
		{"http 500", "openrouter", env, replier(500, `boom`), "openrouter request failed: HTTP Error 500: Internal Server Error"},
		{"transport error", "openrouter", env, func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") }, "openrouter request failed: connection refused"},
		{"malformed json", "openrouter", env, replier(200, `not json`), "openrouter request failed: Expecting value: line 1 column 1 (char 0)"},
		{"no answers object", "openrouter", env, replier(200, `{"answers": []}`), "unexpected response shape: {'answers': []}"},
		{"array reply", "openrouter", env, replier(200, `[1, 2]`), "unexpected response shape: [1, 2]"},
	}
	for _, c := range cases {
		r := newRig(t, c.env, onSettings(c.backend), c.handler)
		_, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions})
		if err == nil || !IsDecideError(err) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want a DecideError containing %q", c.name, err, c.want)
		}
	}
}

func TestHookModeFailsSoft(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	for _, c := range []struct {
		name    string
		backend string
		handler func(*http.Request) (*http.Response, error)
	}{
		{"off", "off", replier(200, `{}`)},
		{"server error", "openrouter", replier(503, `x`)},
		{"garbage", "openrouter", replier(200, `{{`)},
	} {
		r := newRig(t, env, onSettings(c.backend), c.handler)
		res, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions, Hook: true})
		if err != nil || res.Answers != nil || res.Skip == "" {
			t.Errorf("%s: res=%#v err=%v, want no answers, a skip reason and no error", c.name, res, err)
		}
	}
}

func TestHookShadowWithholdsAnswers(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	reply := `{"answers": {"q": {"noul": 0.9}}}`
	shadow := onSettings("openrouter")
	r := newRig(t, env, shadow, replier(200, reply))
	res, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions, Hook: true, Label: "route"})
	if err != nil || res.Answers != nil || !res.Withheld {
		t.Fatalf("shadow hook: res=%#v err=%v", res, err)
	}
	lines := r.usageLines(t)
	if len(lines) != 2 || !strings.Contains(lines[1], `"shadow": true`) || !strings.Contains(lines[1], `"p": 0.9`) {
		t.Errorf("shadow usage = %q", lines)
	}
	again, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions, Hook: true})
	if err != nil || again.Answers != nil || !again.Withheld || !again.Cached {
		t.Errorf("cached shadow hook: %#v err=%v", again, err)
	}
	live := onSettings("openrouter")
	live.Shadow = false
	r2 := newRig(t, env, live, replier(200, reply))
	res2, err := r2.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions, Hook: true})
	if err != nil || res2.Answers["q"]["p"] != 0.9 {
		t.Errorf("enforcing hook: res=%#v err=%v", res2, err)
	}
}

func TestCircuitBreaker(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	r := newRig(t, env, onSettings("openrouter"), replier(500, `x`))
	ask := func() error {
		_, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions})
		return err
	}
	for i := 0; i < 3; i++ {
		if err := ask(); err == nil || !strings.Contains(err.Error(), "HTTP Error 500") {
			t.Fatalf("failure %d: %v", i+1, err)
		}
	}
	if err := ask(); err == nil || !strings.Contains(err.Error(), "circuit breaker open after repeated failures; retry later") {
		t.Fatalf("breaker should be open: %v", err)
	}
	if r.doer.calls != 3 {
		t.Errorf("an open breaker must not call the backend, calls=%d", r.doer.calls)
	}
	r.clock.advance(601 * time.Second)
	r.doer.handler = replier(200, `{"answers": {"q": {"noul": 0.5}}}`)
	if err := ask(); err != nil {
		t.Fatalf("after the cooldown: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.home, ".legion", "cache", "breaker.json")); !os.IsNotExist(err) {
		t.Errorf("a success must clear the breaker file, stat err = %v", err)
	}
}

func TestTimeout(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	blocked := func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	r := newRig(t, env, onSettings("openrouter"), blocked)
	_, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions, Timeout: 30 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "openrouter request failed: timed out") {
		t.Errorf("err = %v", err)
	}
}

func TestPayloadsPerBackend(t *testing.T) {
	state := map[string]any{"items": map[string]any{"b": "two", "a": []string{"x", "y"}}}
	questions := map[string]any{"q": map[string]any{"type": "noul", "instructions": "Flaky?", "criteria": map[string]any{"true": "T.", "false": "F."}}}
	cases := []struct {
		backend string
		env     map[string]string
		wantURL string
		header  string
		value   string
		body    string
	}{
		{
			"scaledown", map[string]string{"SCALEDOWN_API_KEY": "sk"},
			"https://api.scaledown.xyz/v1/scaledown", "x-api-key", "sk",
			`{"model": "classify-1", "state": {"text": "### items.a\n- x\n- y\n\n### items.b\ntwo"}, "questions": {"q": {"instructions": "Flaky? Answer yes when: T. Answer no when: F.", "type": "noul"}}}`,
		},
		{
			"cloudflare", map[string]string{"CLOUDFLARE_API_TOKEN": "ct", "CLOUDFLARE_ACCOUNT_ID": "acct"},
			"https://api.cloudflare.com/client/v4/accounts/acct/ai/run/@cf/cloudflare/clef-flash", "Authorization", "Bearer ct",
			`{"state": {"items": {"a": ["x", "y"], "b": "two"}}, "questions": {"q": {"criteria": {"false": "F.", "true": "T."}, "instructions": "Flaky?", "type": "noul"}}}`,
		},
		{
			"subq", map[string]string{"SUBQ_API_KEY": "qk", "SUBQ_BASE_URL": "https://example.test/v1/"},
			"https://example.test/v1/systemone", "Authorization", "Bearer qk",
			`{"model": "subq-snap-1.2", "state": {"items": {"a": ["x", "y"], "b": "two"}}, "questions": {"q": {"criteria": {"false": "F.", "true": "T."}, "instructions": "Flaky?", "type": "noul"}}}`,
		},
	}
	for _, c := range cases {
		r := newRig(t, c.env, onSettings(c.backend), replier(200, `{"answers": {}}`))
		if _, err := r.client.Decide(context.Background(), Request{State: state, Questions: questions}); err != nil {
			t.Errorf("%s: %v", c.backend, err)
			continue
		}
		if got := r.doer.last.URL.String(); got != c.wantURL {
			t.Errorf("%s: url = %s, want %s", c.backend, got, c.wantURL)
		}
		if got := r.doer.last.Header.Get(c.header); got != c.value {
			t.Errorf("%s: %s = %q, want %q", c.backend, c.header, got, c.value)
		}
		if r.doer.body != c.body {
			t.Errorf("%s: body =\n%s\nwant\n%s", c.backend, r.doer.body, c.body)
		}
	}
}

func TestLongContextSwitchesBackend(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k", "SUBQ_API_KEY": "s"}
	s := onSettings("openrouter")
	s.LongContextChars = 100
	r := newRig(t, env, s, replier(200, `{"answers": {}}`))
	if _, err := r.client.Decide(context.Background(), Request{State: strings.Repeat("x", 101), Questions: noulQuestions}); err != nil {
		t.Fatal(err)
	}
	if got := r.doer.last.URL.String(); got != "https://api.subq.ai/v1/systemone" {
		t.Errorf("long state url = %s", got)
	}
	r2 := newRig(t, env, s, replier(200, `{"answers": {}}`))
	if _, err := r2.client.Decide(context.Background(), Request{State: strings.Repeat("x", 100), Questions: noulQuestions}); err != nil {
		t.Fatal(err)
	}
	if got := r2.doer.last.URL.String(); got != "https://openrouter.ai/api/alpha/decisions" {
		t.Errorf("short state url = %s", got)
	}
}

func TestResultWrapping(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	body := `{"result": {"answers": {"q": {"noul": 0.4}}}}`
	r := newRig(t, env, onSettings("openrouter"), replier(200, body))
	res, err := r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions})
	if err != nil || res.Answers["q"]["p"] != 0.4 {
		t.Errorf("result wrapper: %#v err=%v", res, err)
	}
	r = newRig(t, env, onSettings("openrouter"), replier(200, `{"answers": {"q": {"noul": 7}}}`))
	res, err = r.client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions})
	if err != nil || len(res.Answers) != 0 {
		t.Errorf("an out-of-range probability drops the answer: %#v err=%v", res, err)
	}
}

func TestBadAnswerShapeIsAWrappedFailure(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	questions := map[string]any{"q": map[string]any{"type": "choice", "instructions": "i", "criteria": map[string]any{"a": "A"}}}
	r := newRig(t, env, onSettings("openrouter"), replier(200, `{"answers": {"q": {"choice": "a", "probs": [1]}}}`))
	_, err := r.client.Decide(context.Background(), Request{State: "s", Questions: questions})
	if err == nil || !IsDecideError(err) || !strings.HasPrefix(err.Error(), "decision request failed: ") {
		t.Errorf("err = %v", err)
	}
}

func TestAskAdaptersMatchCallerTypes(t *testing.T) {
	env := map[string]string{"OPENROUTER_API_KEY": "k"}
	questions := map[string]any{"s": map[string]any{"type": "score", "instructions": "i", "criteria": []string{"trivial", "low", "medium", "high"}}}
	reply := `{"answers": {"s": {"score": 2.2, "confidence": 0.8}}}`
	r := newRig(t, env, onSettings("openrouter"), replier(200, reply))
	var tool func(map[string]any, map[string]any, string) (map[string]any, error) = r.client.ToolDecider(context.Background())
	got, err := tool(map[string]any{"items": map[string]any{"s": "diff"}}, questions, "risk")
	if err != nil {
		t.Fatal(err)
	}
	answer, ok := got["s"].(map[string]any)
	if !ok {
		t.Fatalf("answers = %#v", got)
	}
	if idx, isFloat := answer["index"].(float64); !isFloat || idx != 2 {
		t.Errorf("index = %#v, want float64 2", answer["index"])
	}
	if answer["level"] != "medium" || answer["confidence"] != 0.8 {
		t.Errorf("answer = %#v", answer)
	}
	route := r.client.RouteDecider(context.Background())
	hooked, err := route(map[string]any{"request": "x"}, questions, "route")
	if err != nil || len(hooked) != 0 {
		t.Errorf("shadow-mode route decider = %#v, %v; want an empty map and no error", hooked, err)
	}
	off := newRig(t, env, onSettings("off"), replier(200, reply))
	if _, err := off.client.ToolDecider(context.Background())(nil, questions, "risk"); err == nil {
		t.Errorf("a tool decider with the model off must return an error")
	}
	if got, err := off.client.RouteDecider(context.Background())(nil, questions, "route"); err != nil || len(got) != 0 {
		t.Errorf("a route decider with the model off must give nothing: %#v, %v", got, err)
	}
}

func TestBackendAndScaledownBackend(t *testing.T) {
	env := map[string]string{"SCALEDOWN_API_KEY": "k"}
	for _, c := range []struct {
		backend string
		env     map[string]string
		name    string
		sd      bool
	}{
		{"scaledown", env, "scaledown", true},
		{"auto", env, "scaledown", true},
		{"auto", map[string]string{"SUBQ_API_KEY": "k"}, "subq", false},
		{"off", env, "", false},
	} {
		r := newRig(t, c.env, onSettings(c.backend), replier(200, `{}`))
		name, _, err := r.client.Backend()
		if err != nil || name != c.name || r.client.ScaledownBackend() != c.sd {
			t.Errorf("%s: name=%q sd=%v err=%v", c.backend, name, r.client.ScaledownBackend(), err)
		}
	}
}

type recordedEvents struct {
	names []string
}

func (e *recordedEvents) Event(name string, _ map[string]any) { e.names = append(e.names, name) }

func TestEventSinkReceivesUsage(t *testing.T) {
	home := t.TempDir()
	events := &recordedEvents{}
	doer := &fakeDoer{handler: replier(200, `{"answers": {"q": {"noul": 0.5}}}`)}
	client := New(Deps{Lookup: lookupOf(map[string]string{"OPENROUTER_API_KEY": "k"}), Home: home, HTTP: doer, Config: StaticConfig(onSettings("openrouter")), Events: events})
	if _, err := client.Decide(context.Background(), Request{State: "s", Questions: noulQuestions}); err != nil {
		t.Fatal(err)
	}
	if len(events.names) != 1 || events.names[0] != "decide_usage" {
		t.Errorf("events = %v", events.names)
	}
}

func TestFileConfigLayers(t *testing.T) {
	home := t.TempDir()
	proj := t.TempDir()
	write := func(dir, text string) {
		path := filepath.Join(dir, ".legion", "config.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(home, `{"decide": {"backend": "subq", "timeout_s": 9, "shadow": false, "breaker_failures": 5, "max_items_per_call": 2.5}}`)
	write(proj, `{"decide": {"backend": "nonsense", "timeout_s": "slow", "hook_timeout_s": 2.5, "model": "m-proj", "cache_ttl_s": 60}}`)
	s, err := FileConfig{Home: home, Project: proj}.DecideSettings()
	if err != nil {
		t.Fatal(err)
	}
	if s.Backend != "subq" || s.TimeoutS != 9 || s.Shadow || s.BreakerFailures != 5 || s.HookTimeoutS != 2.5 || s.Model != "m-proj" || s.CacheTTLS != 60 {
		t.Errorf("settings = %#v", s)
	}
	if s.MaxItemsPerCall != 48 {
		t.Errorf("a non-integer int key must keep the default, got %d", s.MaxItemsPerCall)
	}
	write(proj, `{not json`)
	s, err = FileConfig{Home: home, Project: proj}.DecideSettings()
	if err != nil || s.Backend != "subq" || s.HookTimeoutS != 1.5 {
		t.Errorf("an invalid layer must be skipped whole: %#v err=%v", s, err)
	}
	empty, err := FileConfig{Home: t.TempDir(), Project: t.TempDir()}.DecideSettings()
	if err != nil || empty != DefaultSettings() {
		t.Errorf("no files must give the defaults: %#v err=%v", empty, err)
	}
}
