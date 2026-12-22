package research

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var doiPattern = regexp.MustCompile(`^10\.\d{4,9}/\S+$`)

// The only network this command opens: two fixed hosts on port 443, one answer each per DOI.
var (
	retractionRequestTimeout = 5 * time.Second
	retractionSweepTimeout   = 30 * time.Second
	retractionHosts          = []string{"api.openalex.org", "api.crossref.org"}
)

const retractionMaxBody = 2 << 20

func normDOI(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, prefix := range []string{
		"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/",
		"doi.org/", "dx.doi.org/",
	} {
		if strings.HasPrefix(s, prefix) {
			return strings.TrimPrefix(s, prefix)
		}
	}
	if strings.HasPrefix(s, "doi:") {
		return strings.TrimSpace(strings.TrimPrefix(s, "doi:"))
	}
	return s
}

// validDOI also refuses dot segments, which would walk out of the /works/ path.
func validDOI(doi string) bool {
	if !doiPattern.MatchString(doi) {
		return false
	}
	for _, seg := range strings.Split(doi, "/") {
		if seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
func readLines(path string) ([]string, *Error) {
	if path == "" {
		return nil, usage("path is required")
	}
	b, e := read(path)
	if e != nil {
		return nil, usage(e.Error())
	}
	var out []string
	for _, s := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out, nil
}

func liveClient(rt http.RoundTripper) *http.Client {
	if rt == nil {
		dialer := &net.Dialer{Timeout: retractionRequestTimeout}
		rt = &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil || port != "443" || !contains(retractionHosts, host) {
					return nil, fmt.Errorf("refusing connection to %s", addr)
				}
				return dialer.DialContext(ctx, network, addr)
			},
			TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
			DisableKeepAlives:     true,
			ResponseHeaderTimeout: retractionRequestTimeout,
		}
	}
	return &http.Client{Transport: rt, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

type providerAnswer struct {
	provider, sha, err string
	retracted          bool
}

func providerName(host string) string {
	if host == "api.openalex.org" {
		return "openalex"
	}
	return "crossref"
}

// lookupURL escapes the user-supplied DOI into the URL path.
func lookupURL(host, doi string) string {
	path := "/works/" + doi
	if host == "api.openalex.org" {
		path = "/works/doi:" + doi
	}
	u := url.URL{Scheme: "https", Host: host, Path: path}
	return u.String()
}

// readAnswer returns the retracted flag, or why the answer cannot be used.
func readAnswer(provider, doi string, m map[string]any) (bool, string) {
	const mismatch = "the DOI in the answer does not match the DOI asked"
	if provider == "openalex" {
		if normDOI(idString(m["doi"])) != doi {
			return false, mismatch
		}
		flag, ok := m["is_retracted"].(bool)
		if !ok {
			return false, "the answer has no is_retracted flag"
		}
		return flag, ""
	}
	msg, ok := m["message"].(map[string]any)
	if !ok || normDOI(idString(msg["DOI"])) != doi {
		return false, mismatch
	}
	const malformed = "the answer's updated-by list is malformed"
	raw, present := msg["updated-by"]
	updates, isList := raw.([]any)
	if present && !isList {
		return false, malformed
	}
	unreadable := false
	for _, u := range updates {
		um, _ := u.(map[string]any)
		switch kind := strings.ToLower(idString(um["type"])); kind {
		case "retraction", "withdrawal", "removal":
			return true, ""
		case "":
			unreadable = true
		}
	}
	if unreadable {
		return false, malformed
	}
	return false, ""
}

func fetchProvider(ctx context.Context, client *http.Client, host, doi string) providerAnswer {
	ans := providerAnswer{provider: providerName(host)}
	rctx, cancel := context.WithTimeout(ctx, retractionRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, lookupURL(host, doi), nil)
	if err != nil {
		ans.err = "request could not be built"
		return ans
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "legion-research")
	resp, err := client.Do(req)
	if err != nil {
		ans.err = "request failed: " + err.Error()
		return ans
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		ans.err = fmt.Sprintf("http status %d", resp.StatusCode)
		return ans
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, retractionMaxBody+1))
	if err != nil {
		ans.err = "read failed: " + err.Error()
		return ans
	}
	if len(body) > retractionMaxBody {
		ans.err = "response exceeds 2 MiB"
		return ans
	}
	sum := sha256.Sum256(body)
	ans.sha = hex.EncodeToString(sum[:])
	var m map[string]any
	if json.Unmarshal(body, &m) != nil || m == nil {
		ans.err = "response is not a JSON object"
		return ans
	}
	retracted, why := readAnswer(ans.provider, doi, m)
	if why != "" {
		ans.err = why
		return ans
	}
	ans.retracted = retracted
	return ans
}

// liveRow asks both providers. One of them can establish a retraction, but only both together can say that no
// notice was found; with one missing the row is partial and says who answered.
func liveRow(ctx context.Context, client *http.Client, doi string, row map[string]any) {
	var answers []providerAnswer
	for _, host := range retractionHosts {
		if ctx.Err() != nil {
			answers = append(answers, providerAnswer{provider: providerName(host), err: "sweep budget exceeded"})
			continue
		}
		answers = append(answers, fetchProvider(ctx, client, host, doi))
	}
	answered, retracted := []string{}, false
	errs := []string{}
	provenance := []any{}
	for _, a := range answers {
		p := map[string]any{"provider": a.provider, "status": "ok"}
		if a.err != "" {
			p["status"], p["error"] = "error", a.err
			errs = append(errs, a.provider+": "+a.err)
		} else {
			p["retracted"], p["payload_sha256"] = a.retracted, a.sha
			answered = append(answered, a.provider)
			retracted = retracted || a.retracted
		}
		provenance = append(provenance, p)
	}
	at := time.Now().UTC().Format(time.RFC3339)
	row["provenance"] = map[string]any{"kind": "live", "checked_at": at, "providers": provenance}
	none := "no notice found at " + strings.Join(answered, " and ") + " at " + at
	switch {
	case len(answered) == 0:
		row["status"], row["retracted"], row["errors"] = "unknown", nil, errs
	case retracted:
		row["status"], row["retracted"], row["sources"], row["scope"] = "verified", true, answered, "retraction notice recorded"
		if len(errs) > 0 {
			row["warnings"] = errs
		}
	case len(errs) > 0:
		row["status"], row["retracted"], row["sources"] = "partial", nil, answered
		row["scope"], row["errors"] = none, append([]string{none}, errs...)
	default:
		row["status"], row["retracted"], row["sources"], row["scope"] = "verified", false, answered, none
	}
}

// settled is false for every row that does not answer the question, a prepared negative answer included:
// a fixture stands in for a provider in a test and never clears a live check.
func settled(row map[string]any) bool {
	switch row["status"] {
	case "verified":
		return true
	case "fixture":
		return row["retracted"] == true
	}
	return false
}

func runRetraction(o Options) (map[string]any, *Error) {
	dois, e := readLines(o.DOIs)
	if e != nil {
		return nil, e
	}
	disclosed := []string{}
	if o.Disclosed != "" {
		disclosed, e = readLines(o.Disclosed)
		if e != nil {
			return nil, e
		}
	}
	ds := map[string]bool{}
	for _, d := range disclosed {
		if doi := normDOI(d); validDOI(doi) {
			ds[doi] = true
		}
	}
	fixture := map[string]any{}
	if o.RetractionFixture != "" {
		b, x := read(o.RetractionFixture)
		if x != nil {
			return nil, usage(x.Error())
		}
		var rawFixture map[string]any
		if x = json.Unmarshal(b, &rawFixture); x != nil {
			return nil, usage("invalid retraction fixture: " + x.Error())
		}
		for key, value := range rawFixture {
			doi := normDOI(key)
			if validDOI(doi) {
				if _, seen := fixture[doi]; seen {
					return nil, usage("duplicate retraction fixture DOI")
				}
				fixture[doi] = value
			}
		}
	}
	mode := "live"
	if o.RetractionFixture != "" {
		mode = "fixture-offline"
	} else if o.Offline {
		mode = "offline"
	}
	var client *http.Client
	sweep, cancel := context.WithTimeout(context.Background(), retractionSweepTimeout)
	defer cancel()
	seen := map[string]bool{}
	rows := []any{}
	unknown := 0
	invalid := 0
	blocked := false
	for _, raw := range dois {
		raw = strings.TrimSpace(raw)
		doi := normDOI(raw)
		if raw == "" || seen[doi] {
			continue
		}
		seen[doi] = true
		row := map[string]any{"doi": doi}
		if !validDOI(doi) {
			invalid++
			row["status"] = "invalid"
			row["retracted"] = nil
			errorText := "invalid DOI"
			if doi == "" {
				errorText = "empty DOI"
			}
			row["errors"] = []string{errorText}
		} else if v, ok := fixture[doi]; ok {
			obj, ok := v.(map[string]any)
			if !ok {
				invalid++
				row["status"] = "invalid"
				row["retracted"] = nil
				row["errors"] = []string{"fixture entry is not an object"}
			} else {
				fixtureDOI, hasDOI := obj["doi"]
				if hasDOI {
					s, stringOK := fixtureDOI.(string)
					if !stringOK || normDOI(s) != doi {
						invalid++
						row["status"] = "invalid"
						row["retracted"] = nil
						row["errors"] = []string{"fixture DOI does not match requested DOI"}
						obj = nil
					}
				}
				if obj != nil {
					retracted, hasRetracted := obj["retracted"]
					if !hasRetracted {
						retracted, hasRetracted = obj["is_retracted"]
					}
					valueOK := hasRetracted
					if valueOK {
						_, valueOK = retracted.(bool)
					}
					if !valueOK {
						invalid++
						row["status"] = "invalid"
						row["retracted"] = nil
						row["errors"] = []string{"fixture retracted must be a boolean"}
					} else {
						for k, value := range obj {
							row[k] = value
						}
						row["doi"] = doi
						row["retracted"] = retracted
						row["status"] = "fixture"
						row["sources"] = []string{"fixture"}
						if retracted != true {
							unknown++
						}
						h := sha256.Sum256(mustJSON(v))
						row["provenance"] = map[string]any{"kind": "fixture", "provider": "caller-supplied", "payload_sha256": hex.EncodeToString(h[:])}
					}
				}
			}
		} else if mode == "live" {
			if client == nil {
				client = liveClient(o.transport)
			}
			liveRow(sweep, client, doi, row)
			if !settled(row) {
				unknown++
			}
		} else {
			row["status"] = "unknown"
			row["retracted"] = nil
			row["errors"] = []string{"unavailable:network-step-not-run"}
			unknown++
		}
		retracted, _ := row["retracted"].(bool)
		dis := ds[doi]
		block := (retracted && !dis) || (!o.AllowUnknown && !settled(row)) || row["status"] == "invalid"
		row["disclosed"] = dis
		row["block"] = block
		if block {
			blocked = true
		}
		rows = append(rows, row)
	}
	result := map[string]any{"dois_checked": len(rows), "results": rows, "block_brief": blocked, "unknown_count": unknown, "invalid_count": invalid, "terminal_failure": false, "fetch_mode": mode}
	status := "ok"
	code := (*Error)(nil)
	if unknown > 0 && !o.AllowUnknown {
		status = "unavailable"
		result["reason"] = "unavailable:network-step-not-run"
		switch mode {
		case "live":
			result["reason"] = "unavailable:live-lookup-incomplete"
		case "fixture-offline":
			result["reason"] = "unavailable:fixture-is-not-a-live-check"
		}
		code = &Error{2, "retraction verification unavailable"}
	} else if invalid > 0 || blocked {
		status = "failed"
		code = &Error{2, "invalid, retracted, or unknown DOI blocks brief"}
	}
	return envelope("retraction", status, result), code
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
