package decide

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/decide/pyjson"
	"github.com/Orthic-Labs/legion/internal/repoctx"
)

// Backends is _DECIDE_BACKENDS: the values decide.backend accepts.
var Backends = []string{"off", "auto", "scaledown", "subq", "typesafe", "openrouter", "scaledown-or", "cloudflare", "systemone"}

// Settings are the decide.* keys of the configuration, with the defaults of
// the Python schema in core/lib/lg.py.
type Settings struct {
	Backend          string
	Shadow           bool
	CommitClassifier string
	CommitCorpus     string
	LongBackend      string
	LongContextChars int64
	Model            string
	TimeoutS         float64
	HookTimeoutS     float64
	CacheTTLS        int64
	BreakerFailures  int64
	BreakerCooldownS int64
	MaxItemsPerCall  int64
	MaxCharsPerItem  int64
	// LocalOnly keeps every request on this machine (decide.local_only).
	LocalOnly bool
}

// DefaultSettings returns the schema defaults.
func DefaultSettings() Settings {
	return Settings{
		Backend:          "off",
		Shadow:           true,
		CommitClassifier: "off",
		LongBackend:      "subq",
		LongContextChars: 90000,
		TimeoutS:         6.0,
		HookTimeoutS:     1.5,
		CacheTTLS:        604800,
		BreakerFailures:  3,
		BreakerCooldownS: 600,
		MaxItemsPerCall:  48,
		MaxCharsPerItem:  3500,
	}
}

// ConfigSource supplies the decide settings. The configuration loader of the
// hook engine can implement it; FileConfig reads the two config files itself.
type ConfigSource interface {
	DecideSettings() (Settings, error)
}

// StaticConfig is a ConfigSource that returns fixed settings.
type StaticConfig Settings

// DecideSettings returns the fixed settings.
func (s StaticConfig) DecideSettings() (Settings, error) { return Settings(s), nil }

// FileConfig reads decide.* from ~/.legion/config.json and then from
// <project>/.legion/config.json, as lg.load_config layers them. A layer that
// is not valid JSON is skipped whole, and a key of the wrong type keeps the
// value from the layer below.
type FileConfig struct {
	// Home is the user's home directory. Empty uses os.UserHomeDir.
	Home string
	// Project is the project root. Empty uses repoctx.ProjectRoot.
	Project string
}

// DecideSettings loads the layered settings.
func (f FileConfig) DecideSettings() (Settings, error) {
	s := DefaultSettings()
	home := f.Home
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return s, err
		}
		home = h
	}
	proj := f.Project
	if proj == "" {
		p, err := repoctx.ProjectRoot()
		if err != nil {
			return s, err
		}
		proj = p
	}
	for _, path := range []string{
		filepath.Join(home, ".legion", "config.json"),
		filepath.Join(proj, ".legion", "config.json"),
	} {
		layer, ok := readConfigLayer(path)
		if !ok {
			continue
		}
		applyDecideKeys(&s, layer)
	}
	return s, nil
}

// readConfigLayer reads one config file. A missing file is an empty layer; an
// unreadable or invalid file is skipped (ok false).
func readConfigLayer(path string) (*pyjson.Object, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.Is(err, os.ErrNotExist)
	}
	v, err := pyjson.Parse(data)
	if err != nil {
		return nil, false
	}
	obj, _ := v.(*pyjson.Object)
	return obj, true
}

func finiteNumber(v any) (float64, bool) {
	f, ok := pyjson.Float(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func smallInt(v any) (int64, bool) {
	n, ok := v.(int64)
	return n, ok
}

func enumValue(v any, allowed []string) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	for _, a := range allowed {
		if a == s {
			return s, true
		}
	}
	return "", false
}

// applyDecideKeys copies every valid decide.* key of layer onto s.
func applyDecideKeys(s *Settings, layer *pyjson.Object) {
	d, ok := layer.Value("decide").(*pyjson.Object)
	if !ok {
		return
	}
	if v, ok := enumValue(d.Value("backend"), Backends); ok {
		s.Backend = v
	}
	if v, ok := d.Value("local_only").(bool); ok {
		s.LocalOnly = v
	}
	if v, ok := d.Value("shadow").(bool); ok {
		s.Shadow = v
	}
	if v, ok := enumValue(d.Value("commit_classifier"), []string{"on", "off"}); ok {
		s.CommitClassifier = v
	}
	if v, ok := d.Value("commit_corpus").(string); ok {
		s.CommitCorpus = v
	}
	if v, ok := d.Value("long_backend").(string); ok {
		s.LongBackend = v
	}
	if v, ok := smallInt(d.Value("long_context_chars")); ok {
		s.LongContextChars = v
	}
	if raw, present := d.Get("model"); present {
		if raw == nil {
			s.Model = ""
		} else if v, ok := raw.(string); ok {
			s.Model = v
		}
	}
	if v, ok := finiteNumber(d.Value("timeout_s")); ok {
		s.TimeoutS = v
	}
	if v, ok := finiteNumber(d.Value("hook_timeout_s")); ok {
		s.HookTimeoutS = v
	}
	if v, ok := smallInt(d.Value("cache_ttl_s")); ok {
		s.CacheTTLS = v
	}
	if v, ok := smallInt(d.Value("breaker_failures")); ok {
		s.BreakerFailures = v
	}
	if v, ok := smallInt(d.Value("breaker_cooldown_s")); ok {
		s.BreakerCooldownS = v
	}
	if v, ok := smallInt(d.Value("max_items_per_call")); ok {
		s.MaxItemsPerCall = v
	}
	if v, ok := smallInt(d.Value("max_chars_per_item")); ok {
		s.MaxCharsPerItem = v
	}
}

// lowerOr returns the first non-empty value, lower-cased, else def.
func lowerOr(def string, values ...string) string {
	for _, v := range values {
		if v != "" {
			return strings.ToLower(v)
		}
	}
	return def
}
