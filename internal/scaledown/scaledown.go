// Package scaledown ports core/lib/scaledown.py: the classify call to the
// ScaleDown API that the router's tier-1 model and the lg-risk model use. It
// refuses rather than guesses. Every failure returns a *Refused whose text is
// the reason Python's _Refused carried, and callers keep their heuristic
// result. The key and the classified text never appear in an error.
package scaledown

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultHost  = "api.scaledown.xyz"
	classifyPath = "/classify"
	callCap      = 3 * time.Second
	keychainCap  = 800 * time.Millisecond
	maxResponse  = 64 * 1024
	maxLabels    = 16
	maxText      = 200000
	maxKeyFile   = 4096
	maxHostLen   = 253
)

var (
	hostRE    = regexp.MustCompile(`^([A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)
	numericRE = regexp.MustCompile(`^[0-9.]+$`)
	keyNames  = []string{"SCALEDOWN_API_KEY", "CLAUDE_PLUGIN_OPTION_SCALEDOWN_API_KEY"}
)

// nonGlobal are the address ranges Python's ipaddress.is_global rejects, plus
// multicast. The list is stricter than Python at 192.0.0.0/24, where Python
// accepts 192.0.0.9 and 192.0.0.10.
var nonGlobal = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

// Refused is a classify call that produced no scores. Error returns the
// reason, which is safe to log.
type Refused struct {
	Reason string
}

// Error returns the refusal reason.
func (e *Refused) Error() string {
	return e.Reason
}

func refuse(reason string) error {
	return &Refused{Reason: reason}
}

// Label is one class to score: a name and the rubric the model reads.
type Label struct {
	Name   string
	Rubric string
}

// Score is the model's probability for one label.
type Score struct {
	Name string
	P    float64
}

// Options are the per-call settings. The zero value reads the environment,
// the user's home directory and the default host and timeout.
type Options struct {
	// Host overrides the API host (classify's host argument).
	Host string
	// Timeout caps the whole call. Zero or less uses 3 seconds.
	Timeout time.Duration
	// Getenv reads environment variables. Nil uses os.Getenv.
	Getenv func(string) string
	// Home is the home directory for the key file. Empty resolves it from
	// HOME, USERPROFILE and then the user's home directory.
	Home string
}

// Classify is scaledown.classify: it scores text against each label and
// returns one Score per label, in label order.
func Classify(labels []Label, text string, opt Options) ([]Score, error) {
	env := opt.Getenv
	if env == nil {
		env = os.Getenv
	}
	if off(env) {
		return nil, refuse("classify is switched off")
	}
	pairs, err := validLabels(labels)
	if err != nil {
		return nil, err
	}
	timeout := callCap
	if opt.Timeout > 0 {
		timeout = opt.Timeout
	}
	started := time.Now()
	host, err := resolveHost(opt.Host, env)
	if err != nil {
		return nil, err
	}
	key := apiKey(env, homeDir(env, opt.Home))
	if key == "" {
		return nil, refuse("no api key")
	}
	left := timeout - time.Since(started)
	if left <= 0 {
		return nil, refuse("classify timed out")
	}
	body := requestBody{
		Text:       truncateRunes(text, maxText),
		MultiLabel: true,
		Reasoning:  false,
	}
	for _, l := range pairs {
		body.Labels = append(body.Labels, labelBody{Name: l.Name, Rubric: l.Rubric})
	}
	value, err := send(host, key, body, left)
	if err != nil {
		return nil, err
	}
	scores := parseScores(value)
	if scores == nil {
		return nil, refuse("response had no scores")
	}
	out := make([]Score, 0, len(pairs))
	for _, l := range pairs {
		p, ok := scores[l.Name]
		if !ok {
			return nil, refuse("response missed a label")
		}
		out = append(out, Score{Name: l.Name, P: p})
	}
	return out, nil
}

// ParseLabels is scaledown._pairs for JSON-shaped input. Each item is a string
// (name and rubric), an object with "name" and an optional "rubric" (the name
// when rubric is absent or empty), or a two-item array (name, rubric).
func ParseLabels(items []any) ([]Label, error) {
	if len(items) == 0 || len(items) > maxLabels {
		return nil, refuse("label count out of range")
	}
	out := make([]Label, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case string:
			out = append(out, Label{Name: v, Rubric: v})
		case map[string]any:
			name, okName := v["name"].(string)
			rubric, okRubric := v["rubric"].(string)
			if falsy(v["rubric"]) {
				rubric, okRubric = name, okName
			}
			if !okName || !okRubric {
				return nil, refuse("label is not a string")
			}
			out = append(out, Label{Name: name, Rubric: rubric})
		case []any:
			if len(v) != 2 {
				return nil, refuse("label is not a string")
			}
			name, okName := v[0].(string)
			rubric, okRubric := v[1].(string)
			if !okName || !okRubric {
				return nil, refuse("label is not a string")
			}
			out = append(out, Label{Name: name, Rubric: rubric})
		default:
			return nil, refuse("label is not a string")
		}
	}
	return out, nil
}

// validLabels checks the label count, that each name and rubric is non-blank,
// and that names are unique. The per-label check runs first, as Python does.
func validLabels(labels []Label) ([]Label, error) {
	if len(labels) == 0 || len(labels) > maxLabels {
		return nil, refuse("label count out of range")
	}
	for _, l := range labels {
		if strings.TrimSpace(l.Name) == "" || strings.TrimSpace(l.Rubric) == "" {
			return nil, refuse("label is not a string")
		}
	}
	seen := make(map[string]bool, len(labels))
	for _, l := range labels {
		if seen[l.Name] {
			return nil, refuse("label names repeat")
		}
		seen[l.Name] = true
	}
	return labels, nil
}

type labelBody struct {
	Name   string `json:"name"`
	Rubric string `json:"rubric"`
}

type requestBody struct {
	Text       string      `json:"text"`
	Labels     []labelBody `json:"labels"`
	MultiLabel bool        `json:"multi_label"`
	Reasoning  bool        `json:"reasoning"`
}

func off(env func(string) string) bool {
	for _, part := range strings.Split(env("LEGION_HOOK_OFF"), ",") {
		if strings.TrimSpace(part) == "classify" {
			return true
		}
	}
	return false
}

func clean(raw string) string {
	return strings.TrimSpace(raw)
}

// falsy is Python's truthiness for a decoded JSON value: null, "", false, 0,
// and empty arrays and objects.
func falsy(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case bool:
		return !t
	case float64:
		return t == 0
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}

func resolveHost(override string, env func(string) string) (string, error) {
	value := clean(override)
	if value == "" {
		value = clean(env("LEGION_SCALEDOWN_HOST"))
	}
	if value == "" {
		value = defaultHost
	}
	value = strings.ToLower(value)
	if len(value) > maxHostLen || !hostRE.MatchString(value) || numericRE.MatchString(value) {
		return "", refuse("scaledown host is not a plain host name")
	}
	return value, nil
}

func homeDir(env func(string) string, override string) string {
	if override != "" {
		return override
	}
	if h := env("HOME"); h != "" {
		return h
	}
	if h := env("USERPROFILE"); h != "" {
		return h
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// apiKey is scaledown._api_key: the environment variables, then the macOS
// keychain, then ~/.legion/scaledown-api-key.
func apiKey(env func(string) string, home string) string {
	for _, name := range keyNames {
		if found := clean(env(name)); found != "" {
			return found
		}
	}
	if found := keychainKey(); found != "" {
		return found
	}
	return fileKey(home)
}

// keychainKey reads the generic password "legion-scaledown" from the macOS
// keychain. Other platforms have no keychain and return "".
var keychainKey = readKeychainKey

func readKeychainKey() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), keychainCap)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/security", "find-generic-password", "-s", "legion-scaledown", "-w").Output()
	if err != nil {
		return ""
	}
	return clean(strings.ToValidUTF8(string(out), "�"))
}

func fileKey(home string) string {
	if home == "" {
		return ""
	}
	f, err := os.Open(filepath.Join(home, ".legion", "scaledown-api-key"))
	if err != nil {
		return ""
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
	if err != nil {
		return ""
	}
	return clean(strings.ToValidUTF8(string(data), "�"))
}

// publicAddress is scaledown._public_address: the first address of host that
// is globally routable. The connection is pinned to it, so a second lookup
// cannot change the target.
func publicAddress(host string, deadline time.Time) (string, error) {
	if !time.Now().Before(deadline) {
		return "", refuse("classify timed out")
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return "", refuse("classify request failed")
	}
	for _, a := range addrs {
		if isGlobal(a) {
			return a.WithZone("").String(), nil
		}
	}
	return "", refuse("host has no public address")
}

// isGlobal reports whether a is outside every range in nonGlobal. IPv4-mapped
// IPv6 addresses are treated as not global, as Python's ::ffff:0:0/96 is.
func isGlobal(a netip.Addr) bool {
	if !a.IsValid() || a.Is4In6() {
		return false
	}
	a = a.WithZone("")
	for _, p := range nonGlobal {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// send is scaledown._send: one POST to /classify on the pinned public address,
// with TLS verified against host and no redirects, proxies or keep-alives.
func send(host, key string, body requestBody, timeout time.Duration) (any, error) {
	deadline := time.Now().Add(timeout)
	address, err := publicAddress(host, deadline)
	if err != nil {
		return nil, err
	}
	if !time.Now().Before(deadline) {
		return nil, refuse("classify timed out")
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, refuse("classify request failed")
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host+classifyPath, bytes.NewReader(payload))
	if err != nil {
		return nil, refuse("classify request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "legion/1.0")
	req.Header.Set("x-api-key", key)
	dialer := &net.Dialer{}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, net.JoinHostPort(address, "443"))
		},
		TLSClientConfig:   &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
		DisableKeepAlives: true,
		Proxy:             nil,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, refuse("classify request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, refuse("classify request failed")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, refuse("classify request failed")
	}
	if len(data) > maxResponse {
		return nil, refuse("unreadable response")
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, refuse("unreadable response")
	}
	return value, nil
}

// parseScores is scaledown._scores: the "scores" object of the response, or
// results[0].scores, keeping finite numbers in [0, 1] (with a 1e-6 margin).
// It returns nil when no score is usable.
func parseScores(value any) map[string]float64 {
	obj, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	found := obj["scores"]
	if found == nil {
		if results, isList := obj["results"].([]any); isList && len(results) > 0 {
			if first, isObj := results[0].(map[string]any); isObj {
				found = first["scores"]
			}
		}
	}
	values, ok := found.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]float64, len(values))
	for name, raw := range values {
		score, isNum := raw.(float64)
		if !isNum || math.IsNaN(score) || math.IsInf(score, 0) || score < -1e-6 || score > 1+1e-6 {
			continue
		}
		out[name] = score
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
