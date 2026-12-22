package research

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeTransport stands in for the network: no test here opens a socket.
type fakeTransport struct {
	mu     sync.Mutex
	calls  []*http.Request
	answer func(req *http.Request) (*http.Response, error)
}

func (f *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.calls = append(f.calls, req)
	f.mu.Unlock()
	return f.answer(req)
}

func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func providers(openalex, crossref func() (*http.Response, error)) *fakeTransport {
	return &fakeTransport{answer: func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "api.openalex.org" {
			return openalex()
		}
		return crossref()
	}}
}

func clean(doi string) *fakeTransport {
	return providers(
		func() (*http.Response, error) {
			return reply(200, `{"doi":"https://doi.org/`+doi+`","is_retracted":false}`)
		},
		func() (*http.Response, error) {
			return reply(200, `{"status":"ok","message":{"DOI":"`+strings.ToUpper(doi)+`"}}`)
		})
}

func retractionRun(t *testing.T, ft *fakeTransport, dois string, mutate func(*Options)) (map[string]any, *Error) {
	t.Helper()
	dir := t.TempDir()
	o := Options{Step: "retraction", DOIs: writeTemp(t, dir, "dois.txt", dois), transport: ft}
	if mutate != nil {
		mutate(&o)
	}
	return Run(o)
}

func firstRow(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	rows := dig(res, "result", "results").([]any)
	if len(rows) == 0 {
		t.Fatal("no rows")
	}
	return rows[0].(map[string]any)
}

func TestLiveRetractionCleanAnswersAreVerified(t *testing.T) {
	ft := clean("10.1000/abc")
	res, err := retractionRun(t, ft, "10.1000/ABC\n", nil)
	if err != nil || res["status"] != "ok" {
		t.Fatalf("a clean live sweep must be ok: %v %v", res, err)
	}
	row := firstRow(t, res)
	if row["status"] != "verified" || row["retracted"] != false || row["block"] != false {
		t.Fatalf("row = %v", row)
	}
	if dig(res, "result", "fetch_mode") != "live" {
		t.Fatalf("fetch_mode = %v", dig(res, "result", "fetch_mode"))
	}
	if len(ft.calls) != 2 {
		t.Fatalf("want one request per provider, got %d", len(ft.calls))
	}
	for _, req := range ft.calls {
		if req.URL.Scheme != "https" || (req.URL.Host != "api.openalex.org" && req.URL.Host != "api.crossref.org") || req.URL.RawQuery != "" || req.Method != http.MethodGet {
			t.Errorf("request outside the pinned hosts: %v", req.URL)
		}
		for name := range req.Header {
			if name != "Accept" && name != "User-Agent" {
				t.Errorf("header %s must not be sent", name)
			}
		}
		if strings.Contains(req.Header.Get("User-Agent"), "@") {
			t.Errorf("the user agent must carry no address")
		}
	}
}

func TestLiveRetractionFindsARetraction(t *testing.T) {
	ft := providers(
		func() (*http.Response, error) {
			return reply(200, `{"doi":"https://doi.org/10.1000/abc","is_retracted":true}`)
		},
		func() (*http.Response, error) {
			return reply(200, `{"message":{"DOI":"10.1000/abc","updated-by":[{"type":"retraction"}]}}`)
		})
	res, err := retractionRun(t, ft, "10.1000/abc\n", nil)
	row := firstRow(t, res)
	if err == nil || err.Code != 2 || res["status"] != "failed" || row["retracted"] != true || row["block"] != true {
		t.Fatalf("a retracted DOI must block: %v %v", res, err)
	}
	disclosed := func(o *Options) { o.Disclosed = writeTemp(t, t.TempDir(), "d.txt", "10.1000/abc\n") }
	if res, err = retractionRun(t, ft, "10.1000/abc\n", disclosed); err != nil || res["status"] != "ok" {
		t.Fatalf("a disclosed retraction does not block: %v %v", res, err)
	}
}

func TestCrossrefAloneCanReportARetraction(t *testing.T) {
	ft := providers(
		func() (*http.Response, error) { return nil, errors.New("openalex down") },
		func() (*http.Response, error) {
			return reply(200, `{"message":{"DOI":"10.1000/abc","updated-by":[{"type":"withdrawal"}]}}`)
		})
	res, _ := retractionRun(t, ft, "10.1000/abc\n", nil)
	row := firstRow(t, res)
	if row["status"] != "verified" || row["retracted"] != true || row["warnings"] == nil {
		t.Fatalf("one provider can establish a retraction and the outage is kept as a warning: %v", row)
	}
}

// The pair 10.1000/original and 10.1000/notice is made up. Crossref links the two in both directions.
func TestARetractionNoticeIsNotTheRetractedPaper(t *testing.T) {
	flag := func(doi, value string) func() (*http.Response, error) {
		return func() (*http.Response, error) {
			return reply(200, `{"doi":"https://doi.org/`+doi+`","is_retracted":`+value+`}`)
		}
	}
	record := func(doi, field, kind, target string) func() (*http.Response, error) {
		return func() (*http.Response, error) {
			return reply(200, `{"message":{"DOI":"`+doi+`","`+field+`":[{"type":"`+kind+`","DOI":"`+target+`"}]}}`)
		}
	}
	down := func() (*http.Response, error) { return nil, errors.New("openalex down") }
	const original, notice = "10.1000/original", "10.1000/notice"
	for name, c := range map[string]struct {
		doi              string
		openalex, answer func() (*http.Response, error)
		disposition      string
		retracted        any
	}{
		"original":                     {original, flag(original, "true"), record(original, "updated-by", "retraction", notice), "retracted", true},
		"notice":                       {notice, flag(notice, "false"), record(notice, "update-to", "retraction", original), "retraction_notice", nil},
		"notice, openalex flags it":    {notice, flag(notice, "true"), record(notice, "update-to", "retraction", original), "retraction_notice", nil},
		"notice, openalex down":        {notice, down, record(notice, "update-to", "retraction", original), "retraction_notice", nil},
		"notice on the paper's page":   {original, flag(original, "false"), record(original, "update-to", "withdrawal", original), "retracted", true},
		"partial retraction":           {original, flag(original, "false"), record(original, "updated-by", "partial_retraction", notice), "retracted", true},
		"misspelt type":                {original, flag(original, "false"), record(original, "updated-by", "Retration", notice), "retracted", true},
		"notice that names no paper":   {notice, flag(notice, "false"), record(notice, "update-to", "retraction", ""), "unknown", nil},
		"control: a correction notice": {notice, flag(notice, "false"), record(notice, "update-to", "correction", original), "no_notice_found", false},
	} {
		res, err := retractionRun(t, providers(c.openalex, c.answer), c.doi+"\n", nil)
		row := firstRow(t, res)
		if row["disposition"] != c.disposition || row["retracted"] != c.retracted {
			t.Errorf("%s: %v", name, row)
		}
		if clear := c.disposition == "no_notice_found"; (err == nil) != clear || row["block"] == clear {
			t.Errorf("%s: only a full negative may pass: %v %v", name, err, row)
		}
		if about, _ := row["notice_about"].([]string); (len(about) == 1 && about[0] == original) != (c.disposition == "retraction_notice") {
			t.Errorf("%s: notice_about %v", name, about)
		}
	}
	none := &fakeTransport{answer: func(*http.Request) (*http.Response, error) { return reply(500, "") }}
	prepared := writeTemp(t, t.TempDir(), "n.json", `{"10.1000/notice":{"retracted":false,"disposition":"retraction_notice"}}`)
	res, err := retractionRun(t, none, notice+"\n", func(o *Options) { o.RetractionFixture = prepared })
	if row := firstRow(t, res); err == nil || res["status"] != "failed" || row["status"] != "fixture" || row["disposition"] != "retraction_notice" || row["block"] != true {
		t.Errorf("a prepared notice blocks and stays marked as prepared: %v %v", res, err)
	}
}

func TestOneMissingProviderLeavesANegativePartial(t *testing.T) {
	ok := func() (*http.Response, error) { return reply(200, `{"message":{"DOI":"10.1000/abc"}}`) }
	down := func() (*http.Response, error) { return nil, errors.New("openalex down") }
	res, err := retractionRun(t, providers(down, ok), "10.1000/abc\n", nil)
	row := firstRow(t, res)
	scope, _ := row["scope"].(string)
	if err == nil || res["status"] != "unavailable" || row["status"] != "partial" || row["retracted"] != nil || row["block"] != true || !strings.HasPrefix(scope, "no notice found at crossref at 2") {
		t.Fatalf("one negative answer is not a clear: %v %v", res["status"], row)
	}
	flag := func() (*http.Response, error) {
		return reply(200, `{"doi":"https://doi.org/10.1000/abc","is_retracted":false}`)
	}
	for _, list := range []string{`"retraction"`, `["retraction"]`, `[{"label":"Retraction"}]`} {
		bad := func() (*http.Response, error) {
			return reply(200, `{"message":{"DOI":"10.1000/abc","updated-by":`+list+`}}`)
		}
		res, _ = retractionRun(t, providers(flag, bad), "10.1000/abc\n", nil)
		if row = firstRow(t, res); row["status"] != "partial" || row["retracted"] != nil {
			t.Errorf("malformed updated-by %s must not count as a negative: %v", list, row)
		}
	}
	corrected := func() (*http.Response, error) {
		return reply(200, `{"message":{"DOI":"10.1000/abc","updated-by":[{"type":"correction"}]}}`)
	}
	res, err = retractionRun(t, providers(flag, corrected), "10.1000/abc\n", nil)
	if row = firstRow(t, res); err != nil || row["status"] != "verified" || row["retracted"] != false || row["scope"] == nil {
		t.Errorf("positive control: a correction is not a retraction and both providers answered: %v %v", row, err)
	}
}

func TestLiveOutageAndMismatchAreUnknownNeverClean(t *testing.T) {
	cases := map[string]*fakeTransport{
		"outage": providers(
			func() (*http.Response, error) { return nil, errors.New("connection refused") },
			func() (*http.Response, error) { return nil, errors.New("connection refused") }),
		"server error": providers(
			func() (*http.Response, error) { return reply(503, "") },
			func() (*http.Response, error) { return reply(500, "") }),
		"redirect": providers(
			func() (*http.Response, error) { return reply(302, "") },
			func() (*http.Response, error) { return reply(301, "") }),
		"not json": providers(
			func() (*http.Response, error) { return reply(200, "<html>") },
			func() (*http.Response, error) { return reply(200, "[]") }),
		"other doi": providers(
			func() (*http.Response, error) {
				return reply(200, `{"doi":"https://doi.org/10.9999/other","is_retracted":false}`)
			},
			func() (*http.Response, error) { return reply(200, `{"message":{"DOI":"10.9999/other"}}`) }),
		"no flag": providers(
			func() (*http.Response, error) { return reply(200, `{"doi":"https://doi.org/10.1000/abc"}`) },
			func() (*http.Response, error) { return reply(200, `{"message":{}}`) }),
		"too large": providers(
			func() (*http.Response, error) { return reply(200, strings.Repeat("a", retractionMaxBody+1)) },
			func() (*http.Response, error) { return reply(200, strings.Repeat("a", retractionMaxBody+1)) }),
	}
	for name, ft := range cases {
		res, err := retractionRun(t, ft, "10.1000/abc\n", nil)
		row := firstRow(t, res)
		if err == nil || err.Code != 2 || res["status"] != "unavailable" || row["status"] != "unknown" || row["block"] != true || row["retracted"] != nil {
			t.Errorf("%s: must be unknown and blocking, got %v %v", name, res["status"], row)
		}
		if len(ft.calls) != 2 {
			t.Errorf("%s: redirects must not be followed and each provider is asked once, got %d calls", name, len(ft.calls))
		}
	}
	ft := cases["outage"]
	res, err := retractionRun(t, ft, "10.1000/abc\n", func(o *Options) { o.AllowUnknown = true })
	if err != nil || firstRow(t, res)["status"] != "unknown" || firstRow(t, res)["retracted"] != nil {
		t.Fatalf("--allow-unknown must not turn unknown into clean: %v %v", res, err)
	}
}

func TestSweepBudgetStopsFurtherLookups(t *testing.T) {
	old := retractionSweepTimeout
	retractionSweepTimeout = -time.Second
	defer func() { retractionSweepTimeout = old }()
	ft := clean("10.1000/abc")
	res, err := retractionRun(t, ft, "10.1000/abc\n", nil)
	if err == nil || firstRow(t, res)["status"] != "unknown" || len(ft.calls) != 0 {
		t.Fatalf("an exhausted sweep budget must leave the DOI unknown without asking: %v %v %d", res, err, len(ft.calls))
	}
}

func TestDOIIsEscapedIntoTheURLPath(t *testing.T) {
	doi := "10.1000/a?b#c%20d"
	var seen []*http.Request
	ft := providers(
		func() (*http.Response, error) {
			return reply(200, `{"doi":"https://doi.org/`+doi+`","is_retracted":false}`)
		},
		func() (*http.Response, error) { return reply(200, `{"message":{"DOI":"`+doi+`"}}`) })
	inner := ft.answer
	ft.answer = func(req *http.Request) (*http.Response, error) {
		seen = append(seen, req)
		return inner(req)
	}
	res, err := retractionRun(t, ft, doi+"\n", nil)
	if err != nil || res["status"] != "ok" {
		t.Fatalf("an unusual DOI must round-trip: %v %v", res, err)
	}
	for _, req := range seen {
		if req.URL.RawQuery != "" || req.URL.Fragment != "" || !strings.Contains(req.URL.EscapedPath(), "%3F") || !strings.Contains(req.URL.EscapedPath(), "%23") || !strings.Contains(req.URL.EscapedPath(), "%25") {
			t.Errorf("DOI characters must stay in the path, got %s", req.URL.String())
		}
	}
	ft = clean("10.1000/x")
	res, _ = retractionRun(t, ft, "10.1000/../x\n", nil)
	if firstRow(t, res)["status"] != "invalid" || len(ft.calls) != 0 {
		t.Fatalf("a DOI with a dot segment is invalid and never sent: %v", firstRow(t, res))
	}
}

func TestOfflineOpensNoSocket(t *testing.T) {
	ft := &fakeTransport{answer: func(req *http.Request) (*http.Response, error) {
		t.Errorf("--offline must not reach the transport: %v", req.URL)
		return reply(500, "")
	}}
	res, err := retractionRun(t, ft, "10.1000/abc\n", func(o *Options) { o.Offline = true })
	if err == nil || err.Code != 2 || res["status"] != "unavailable" || dig(res, "result", "reason") != "unavailable:network-step-not-run" || dig(res, "result", "fetch_mode") != "offline" {
		t.Fatalf("offline must be unavailable: %v %v", res, err)
	}
	if len(ft.calls) != 0 {
		t.Fatalf("offline made %d requests", len(ft.calls))
	}
	row := firstRow(t, res)
	if row["status"] != "unknown" || row["block"] != true {
		t.Fatalf("row = %v", row)
	}
}

func TestFixtureRunsNeverUseTheNetwork(t *testing.T) {
	ft := &fakeTransport{answer: func(req *http.Request) (*http.Response, error) {
		t.Errorf("a fixture run must not reach the transport: %v", req.URL)
		return reply(500, "")
	}}
	fixture := writeTemp(t, t.TempDir(), "f.json", `{"10.1000/abc":{"retracted":false}}`)
	for _, offline := range []bool{false, true} {
		res, err := retractionRun(t, ft, "10.1000/abc\n", func(o *Options) { o.RetractionFixture, o.Offline = fixture, offline })
		row := firstRow(t, res)
		if err == nil || res["status"] != "unavailable" || dig(res, "result", "fetch_mode") != "fixture-offline" || row["status"] != "fixture" || row["retracted"] != false || row["block"] != true {
			t.Fatalf("offline=%v: a prepared negative answer must not clear a DOI: %v %v", offline, res, err)
		}
	}
	positive := writeTemp(t, t.TempDir(), "p.json", `{"10.1000/abc":{"retracted":true}}`)
	res, _ := retractionRun(t, ft, "10.1000/abc\n", func(o *Options) { o.RetractionFixture = positive })
	if res["status"] != "failed" || firstRow(t, res)["retracted"] != true {
		t.Fatalf("a prepared retraction still blocks: %v", res)
	}
	res, err := retractionRun(t, ft, "10.1000/zzz\n", func(o *Options) { o.RetractionFixture = fixture })
	if err == nil || res["status"] != "unavailable" || firstRow(t, res)["status"] != "unknown" {
		t.Fatalf("a DOI missing from the fixture stays unknown: %v %v", res, err)
	}
	if len(ft.calls) != 0 {
		t.Fatalf("fixture runs made %d requests", len(ft.calls))
	}
}
