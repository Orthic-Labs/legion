package scaledown

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func reasonOf(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	r, ok := err.(*Refused)
	if !ok {
		t.Fatalf("error %T %v is not *Refused", err, err)
	}
	return r.Reason
}

func TestResolveHost(t *testing.T) {
	cases := []struct {
		name     string
		override string
		env      map[string]string
		want     string
		refused  string
	}{
		{name: "default", want: defaultHost},
		{name: "override lowered", override: "API.Example.COM", want: "api.example.com"},
		{name: "env override", env: map[string]string{"LEGION_SCALEDOWN_HOST": "  svc.example.org "}, want: "svc.example.org"},
		{name: "space refused", override: "bad host.example", refused: "scaledown host is not a plain host name"},
		{name: "no dot refused", override: "localhost", refused: "scaledown host is not a plain host name"},
		{name: "ip refused", override: "1.2.3.4", refused: "scaledown host is not a plain host name"},
		{name: "too long refused", override: strings.Repeat("a", 60) + "." + strings.Repeat("b", 250) + ".com", refused: "scaledown host is not a plain host name"},
		{name: "leading hyphen refused", override: "-x.example.com", refused: "scaledown host is not a plain host name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := resolveHost(c.override, envOf(c.env))
			if reason := reasonOf(t, err); reason != c.refused {
				t.Fatalf("refusal = %q, want %q", reason, c.refused)
			}
			if got != c.want {
				t.Fatalf("host = %q, want %q", got, c.want)
			}
		})
	}
}

func TestParseLabels(t *testing.T) {
	cases := []struct {
		name    string
		items   []any
		want    []Label
		refused string
	}{
		{name: "string item", items: []any{"risk"}, want: []Label{{"risk", "risk"}}},
		{name: "object with rubric", items: []any{map[string]any{"name": "a", "rubric": "x"}}, want: []Label{{"a", "x"}}},
		{name: "object falsy rubric uses name", items: []any{map[string]any{"name": "a", "rubric": ""}}, want: []Label{{"a", "a"}}},
		{name: "object zero rubric uses name", items: []any{map[string]any{"name": "a", "rubric": 0.0}}, want: []Label{{"a", "a"}}},
		{name: "pair", items: []any{[]any{"a", "x"}}, want: []Label{{"a", "x"}}},
		{name: "empty list", items: nil, refused: "label count out of range"},
		{name: "too many", items: make([]any, 17), refused: "label count out of range"},
		{name: "number item", items: []any{3.0}, refused: "label is not a string"},
		{name: "object name not string", items: []any{map[string]any{"name": 1.0}}, refused: "label is not a string"},
		{name: "pair wrong length", items: []any{[]any{"a"}}, refused: "label is not a string"},
		{name: "pair non-string rubric", items: []any{[]any{"a", 2.0}}, refused: "label is not a string"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseLabels(c.items)
			if reason := reasonOf(t, err); reason != c.refused {
				t.Fatalf("refusal = %q, want %q", reason, c.refused)
			}
			if c.refused != "" {
				return
			}
			if len(got) != len(c.want) {
				t.Fatalf("got %d labels, want %d", len(got), len(c.want))
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("label %d = %+v, want %+v", i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestValidLabels(t *testing.T) {
	cases := []struct {
		name    string
		labels  []Label
		refused string
	}{
		{name: "ok", labels: []Label{{"a", "x"}, {"b", "y"}}},
		{name: "blank name", labels: []Label{{" ", "x"}}, refused: "label is not a string"},
		{name: "blank rubric", labels: []Label{{"a", "\t"}}, refused: "label is not a string"},
		{name: "repeat", labels: []Label{{"a", "x"}, {"a", "y"}}, refused: "label names repeat"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := validLabels(c.labels)
			if reason := reasonOf(t, err); reason != c.refused {
				t.Fatalf("refusal = %q, want %q", reason, c.refused)
			}
		})
	}
}

func TestParseScores(t *testing.T) {
	cases := []struct {
		name  string
		value any
		want  map[string]float64
	}{
		{name: "top level", value: map[string]any{"scores": map[string]any{"a": 0.25}}, want: map[string]float64{"a": 0.25}},
		{name: "results first", value: map[string]any{"results": []any{map[string]any{"scores": map[string]any{"b": 1.0}}}}, want: map[string]float64{"b": 1}},
		{name: "bool skipped", value: map[string]any{"scores": map[string]any{"a": true, "b": 0.5}}, want: map[string]float64{"b": 0.5}},
		{name: "out of range skipped", value: map[string]any{"scores": map[string]any{"a": 1.5, "b": -0.5, "c": 0.1}}, want: map[string]float64{"c": 0.1}},
		{name: "small negative kept", value: map[string]any{"scores": map[string]any{"a": -1e-7}}, want: map[string]float64{"a": -1e-7}},
		{name: "not an object", value: []any{}, want: nil},
		{name: "scores not object", value: map[string]any{"scores": 0.5}, want: nil},
		{name: "empty after filtering", value: map[string]any{"scores": map[string]any{"a": "0.5"}}, want: nil},
		{name: "results empty", value: map[string]any{"results": []any{}}, want: nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseScores(c.value)
			if (got == nil) != (c.want == nil) || len(got) != len(c.want) {
				t.Fatalf("scores = %v, want %v", got, c.want)
			}
			for k, v := range c.want {
				if got[k] != v {
					t.Fatalf("score %q = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}

func TestIsGlobal(t *testing.T) {
	cases := map[string]bool{
		"8.8.8.8":         true,
		"2606:4700::1111": true,
		"10.0.0.1":        false,
		"127.0.0.1":       false,
		"169.254.1.1":     false,
		"100.64.0.1":      false,
		"172.16.5.5":      false,
		"192.168.1.1":     false,
		"224.0.0.1":       false,
		"255.255.255.255": false,
		"::1":             false,
		"fe80::1":         false,
		"fd00::1":         false,
		"::ffff:8.8.8.8":  false,
		"ff02::1":         false,
		"2001:db8::1":     false,
	}
	for text, want := range cases {
		addr, err := netip.ParseAddr(text)
		if err != nil {
			t.Fatalf("parse %s: %v", text, err)
		}
		if got := isGlobal(addr); got != want {
			t.Errorf("isGlobal(%s) = %v, want %v", text, got, want)
		}
	}
	if isGlobal(netip.Addr{}) {
		t.Errorf("zero address reported global")
	}
}

func TestOff(t *testing.T) {
	cases := map[string]bool{
		"":                  false,
		"classify":          true,
		" risk , classify ": true,
		"risk,stop":         false,
		"classifyx":         false,
	}
	for raw, want := range cases {
		if got := off(envOf(map[string]string{"LEGION_HOOK_OFF": raw})); got != want {
			t.Errorf("off(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestClassifyRefusals(t *testing.T) {
	keychainKey = func() string { return "" }
	t.Cleanup(func() { keychainKey = readKeychainKey })
	ok := []Label{{"a", "x"}}
	cases := []struct {
		name    string
		labels  []Label
		text    string
		env     map[string]string
		opt     Options
		refused string
	}{
		{name: "switched off", labels: ok, env: map[string]string{"LEGION_HOOK_OFF": "classify"}, refused: "classify is switched off"},
		{name: "bad labels", labels: nil, refused: "label count out of range"},
		{name: "bad host", labels: ok, env: map[string]string{"SCALEDOWN_API_KEY": "k"}, opt: Options{Host: "bad host"}, refused: "scaledown host is not a plain host name"},
		{name: "no key", labels: ok, opt: Options{Home: filepath.Join(t.TempDir(), "none")}, refused: "no api key"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			opt := c.opt
			opt.Getenv = envOf(c.env)
			if opt.Home == "" {
				opt.Home = t.TempDir()
			}
			_, err := Classify(c.labels, c.text, opt)
			if reason := reasonOf(t, err); reason != c.refused {
				t.Fatalf("refusal = %q, want %q", reason, c.refused)
			}
		})
	}
}

func TestFileKey(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".legion"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := fileKey(home); got != "" {
		t.Fatalf("missing key file gave %q", got)
	}
	if err := os.WriteFile(filepath.Join(home, ".legion", "scaledown-api-key"), []byte("  secret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := fileKey(home); got != "secret-value" {
		t.Fatalf("fileKey = %q, want secret-value", got)
	}
	if got := fileKey(""); got != "" {
		t.Fatalf("empty home gave %q", got)
	}
}

func TestTruncateRunes(t *testing.T) {
	cases := []struct {
		in   string
		n    int
		want string
	}{
		{"abc", 5, "abc"},
		{"abcdef", 3, "abc"},
		{"héllo", 2, "hé"},
		{"", 0, ""},
	}
	for _, c := range cases {
		if got := truncateRunes(c.in, c.n); got != c.want {
			t.Errorf("truncateRunes(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}
