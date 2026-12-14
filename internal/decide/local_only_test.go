package decide

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type localRig struct {
	client *Client
	dials  []string
	mu     sync.Mutex
}

func newLocalRig(t *testing.T, env map[string]string, s Settings) *localRig {
	t.Helper()
	r := &localRig{}
	r.client = New(Deps{Lookup: lookupOf(env), Home: t.TempDir(), Config: StaticConfig(s)})
	r.client.onDial = func(addr string) {
		r.mu.Lock()
		r.dials = append(r.dials, addr)
		r.mu.Unlock()
	}
	return r
}

func localSettings(backend string) Settings {
	s := onSettings(backend)
	s.LocalOnly = true
	return s
}

func (r *localRig) ask(state any) (Result, error) {
	return r.client.Decide(context.Background(), Request{State: state, Questions: noulQuestions, Label: "test"})
}

const okBody = `{"answers": {"q": {"noul": 0.25}}}`

func countingServer(t *testing.T, status int, body string, headers map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

func TestLocalOnlyLoopbackServerAnswers(t *testing.T) {
	srv, n := countingServer(t, 200, okBody, nil)
	r := newLocalRig(t, map[string]string{"LEGION_DECIDE_URL": srv.URL + "/v1/systemone"}, localSettings("systemone"))
	res, err := r.ask("hello")
	if err != nil {
		t.Fatal(err)
	}
	if n.Load() != 1 || res.Answers["q"]["p"] != 0.25 {
		t.Fatalf("requests = %d, answers = %v", n.Load(), res.Answers)
	}
	if len(r.dials) != 1 || !strings.HasPrefix(r.dials[0], "127.0.0.1:") {
		t.Fatalf("dials = %v", r.dials)
	}
}

func TestLocalOnlyEnvironmentSwitch(t *testing.T) {
	r := newLocalRig(t, map[string]string{"LEGION_DECIDE_LOCAL_ONLY": "1", "LEGION_DECIDE_URL": "http://example.invalid:9/x"}, onSettings("systemone"))
	if _, err := r.ask("hello"); err == nil || !strings.Contains(err.Error(), "local-only mode") {
		t.Fatalf("err = %v", err)
	}
	if len(r.dials) != 0 {
		t.Fatalf("dials = %v", r.dials)
	}
}

func TestLocalOnlyRefusesNonLoopbackAddress(t *testing.T) {
	for _, url := range []string{
		"http://example.invalid:9/v1/systemone",
		"http://localhost.example.invalid:9/",
		"http://10.0.0.1:9/",
		"http://[2001:db8::1]:9/",
		"ftp://127.0.0.1:9/",
		"unix:///tmp/model.sock",
		"http://127.0.0.1.example.invalid/",
		"",
	} {
		r := newLocalRig(t, map[string]string{"LEGION_DECIDE_URL": url}, localSettings("systemone"))
		_, err := r.ask("hello")
		if err == nil || !strings.Contains(err.Error(), "local-only mode") || !IsDecideError(err) {
			t.Fatalf("%q: err = %v", url, err)
		}
		if len(r.dials) != 0 {
			t.Fatalf("%q: dials = %v", url, r.dials)
		}
	}
}

func TestLocalOnlyAcceptsLoopbackLiterals(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "127.9.9.9", "[::1]", "localhost", "LOCALHOST"} {
		if !isLocalURL("http://" + host + ":8088/v1/systemone") {
			t.Fatalf("%s refused", host)
		}
	}
}

func TestLocalOnlyOversizeRequestRefused(t *testing.T) {
	srv, n := countingServer(t, 200, okBody, nil)
	env := map[string]string{
		"LEGION_DECIDE_URL": srv.URL, "SUBQ_API_KEY": "k", "OPENROUTER_API_KEY": "k",
	}
	s := localSettings("systemone")
	r := newLocalRig(t, env, s)
	long := strings.Repeat("x", int(s.LongContextChars)+1)
	_, err := r.ask(long)
	want := "request of 90001 characters exceeds the local-only limit of 90000"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v", err)
	}
	if n.Load() != 0 || len(r.dials) != 0 {
		t.Fatalf("requests = %d, dials = %v", n.Load(), r.dials)
	}
}

func TestLocalOnlyRefusesExternalBackends(t *testing.T) {
	env := map[string]string{
		"SUBQ_API_KEY": "k", "OPENROUTER_API_KEY": "k", "TYPESAFE_API_KEY": "k",
		"SCALEDOWN_API_KEY": "k", "CLOUDFLARE_API_TOKEN": "k", "CLOUDFLARE_ACCOUNT_ID": "a",
	}
	for _, backend := range []string{"subq", "openrouter", "typesafe", "scaledown", "scaledown-or", "cloudflare", "auto"} {
		r := newLocalRig(t, env, localSettings(backend))
		_, err := r.ask("hello")
		if err == nil || !strings.Contains(err.Error(), "local-only mode") || !strings.Contains(err.Error(), "is not a loopback address") {
			t.Fatalf("%s: err = %v", backend, err)
		}
		if len(r.dials) != 0 {
			t.Fatalf("%s: dials = %v", backend, r.dials)
		}
	}
}

func TestLocalOnlyHookModeAbstains(t *testing.T) {
	r := newLocalRig(t, map[string]string{"SUBQ_API_KEY": "k"}, localSettings("subq"))
	res, err := r.client.Decide(context.Background(), Request{State: "x", Questions: noulQuestions, Hook: true})
	if err != nil || res.Answers != nil || !strings.Contains(res.Skip, "local-only mode") {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

func TestLocalOnlyRedirectToRemoteRefused(t *testing.T) {
	srv, n := countingServer(t, http.StatusFound, "", map[string]string{"Location": "http://example.invalid:9/steal"})
	r := newLocalRig(t, map[string]string{"LEGION_DECIDE_URL": srv.URL}, localSettings("systemone"))
	_, err := r.ask("hello")
	if err == nil || !strings.Contains(err.Error(), "refuses a redirect to example.invalid:9") {
		t.Fatalf("err = %v", err)
	}
	if n.Load() != 1 {
		t.Fatalf("local requests = %d", n.Load())
	}
	for _, d := range r.dials {
		if strings.Contains(d, "example.invalid") {
			t.Fatalf("dialed the redirect target: %v", r.dials)
		}
	}
}

func TestLocalOnlyIgnoresProxyEnvironment(t *testing.T) {
	proxy, hits := countingServer(t, 200, okBody, nil)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("ALL_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	srv, n := countingServer(t, 200, okBody, nil)
	r := newLocalRig(t, map[string]string{"LEGION_DECIDE_URL": srv.URL}, localSettings("systemone"))
	if _, err := r.ask("hello"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 0 || n.Load() != 1 {
		t.Fatalf("proxy hits = %d, model hits = %d", hits.Load(), n.Load())
	}
	tr := r.client.localOnlyHTTP().(*http.Client).Transport.(*http.Transport)
	if tr.Proxy != nil {
		t.Fatal("local-only transport has a proxy")
	}
}

func TestLocalOnlyDialRefusesRemoteAddress(t *testing.T) {
	r := newLocalRig(t, nil, localSettings("systemone"))
	for _, addr := range []string{"93.184.216.34:80", "example.invalid:80", "[2001:db8::1]:80"} {
		if conn, err := r.client.dialLoopback(context.Background(), "tcp", addr); err == nil {
			conn.Close()
			t.Fatalf("dialed %s", addr)
		}
	}
}

func TestLocalOnlyFinalDispatchRechecksHost(t *testing.T) {
	r := newRig(t, nil, localSettings("systemone"), replier(200, okBody))
	for _, target := range []string{"https://example.invalid/x", "http://10.1.1.1/x"} {
		_, err := r.client.post(context.Background(), backendTable["systemone"], target, nil, 0, true)
		if err == nil || !strings.Contains(err.Error(), "local-only mode refuses to send") {
			t.Fatalf("%s: err = %v", target, err)
		}
	}
	if r.doer.calls != 0 {
		t.Fatalf("calls = %d", r.doer.calls)
	}
}

func TestLocalOffKeepsLongContextSwitch(t *testing.T) {
	env := map[string]string{"SUBQ_API_KEY": "k"}
	r := newRig(t, env, onSettings("openrouter"), replier(200, okBody))
	env["OPENROUTER_API_KEY"] = "k"
	long := strings.Repeat("x", int(DefaultSettings().LongContextChars)+10)
	res, err := r.client.Decide(context.Background(), Request{State: long, Questions: noulQuestions})
	if err != nil || res.Backend != "subq" {
		t.Fatalf("backend = %q, err = %v", res.Backend, err)
	}
}

func TestMalformedProbabilitiesAbstain(t *testing.T) {
	for _, p := range []string{`NaN`, `-0.5`, `1.5`, `"0.5"`, `null`, `[0.5]`, `Infinity`} {
		body := `{"answers": {"q": {"noul": ` + p + `}}}`
		r := newRig(t, nil, onSettings("systemone"), replier(200, body))
		res, err := r.client.Decide(context.Background(), Request{State: "x", Questions: noulQuestions})
		if err != nil || len(res.Answers) != 0 {
			t.Fatalf("%s: answers = %v, err = %v", p, res.Answers, err)
		}
	}
	for _, body := range []string{`{}`, `{"answers": null}`, `{"answers": []}`, `[]`} {
		r := newRig(t, nil, onSettings("systemone"), replier(200, body))
		if _, err := r.client.Decide(context.Background(), Request{State: "x", Questions: noulQuestions}); err == nil {
			t.Fatalf("%s: accepted", body)
		}
	}
}
