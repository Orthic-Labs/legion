package lgtask

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/Orthic-Labs/legion/internal/ladder"
	"github.com/Orthic-Labs/legion/internal/state"
)

// Ported from core/lib/lg.py: the config schema, defaults, layer sanitizing
// and load_config. The two layers are ~/.legion/config.json then
// <project>/.legion/config.json; unknown or ill-typed keys are ignored and
// reported by lg-doctor.

type schemaKey struct {
	Key  string
	Tag  string
	Def  any
	Prot bool
}

func strList(items ...string) []any {
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

var verifyIgnoreDefault = strList(
	"*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
	"node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
)

const decideBackends = "off|auto|scaledown|subq|typesafe|openrouter|scaledown-or|cloudflare|systemone"

var schema = []schemaKey{
	{"verify.commands", "cmdlist", []any{}, false},
	{"verify.timeout_s", "int", 900, false},
	{"verify.autodetect", "bool", false, false},
	{"verify.ignore", "liststr", verifyIgnoreDefault, false},
	{"ladder.mode", "enum:local|managed", "local", true},
	{"ladder.freshness_s", "int", 86400, true},
	{"ladder.R0.source", "enum:commands|verdict", "commands", true},
	{"ladder.R0.verdict_file", "str?", nil, true},
	{"ladder.R0.cmd", "str?", nil, true},
	{"ladder.R1.source", "enum:seam", "seam", true},
	{"ladder.R2.source", "enum:commands|receipt", "commands", true},
	{"ladder.R3.source", "enum:commands|receipt", "commands", true},
	{"ladder.R2.cmd", "str?", nil, true},
	{"ladder.R3.cmd", "str?", nil, true},
	{"ladder.R3.ci_cmd", "str?", nil, true},
	{"push.policy", "enum:by_depth|r3", "by_depth", true},
	{"push.qualification", "enum:local|ci", "local", true},
	{"receipt.verify_cmd", "liststr?", nil, true},
	{"receipt.pins", "obj?", nil, true},
	{"receipt.glob", "str?", nil, false},
	{"seam.provider", "enum:manifest|blueprint", "manifest", false},
	{"seam.timeout_ms", "int", 2000, false},
	{"budget.turn_calls", "int", 30, false},
	{"budget.dedupe", "bool", true, true},
	{"budget.dedupe_ttl_h", "num", 12, true},
	{"budget.expensive", "liststr", strList(ladder.Expensive...), false},
	{"budget.dedupe_inputs", "liststr", []any{}, false},
	{"budget.dedupe_env", "liststr", []any{}, false},
	{"loops.enabled", "bool", true, false},
	{"loops.repeat_n", "int", 3, false},
	{"loops.window", "int", 12, false},
	{"loops.hard_stop_after", "int", 3, false},
	{"loops.task_nudge_n", "int", 5, false},
	{"loops.task_halt_n", "int", 8, false},
	{"loops.task_ttl_h", "num", 72, false},
	{"checks.enabled", "bool", true, true},
	{"checks.weakening", "bool", true, true},
	{"checks.freeze", "bool", true, true},
	{"checks.gates", "bool", true, true},
	{"checks.cleanup", "bool", true, true},
	{"checks.suppressions", "bool", true, true},
	{"checks.drift", "bool", true, true},
	{"checks.complexity", "bool", true, true},
	{"checks.max_new_files", "int", 3, false},
	{"checks.max_items", "int", 8, false},
	{"stop_nudge.enabled", "bool", true, false},
	{"stop_verify.enabled", "bool", true, true},
	{"stop_verify.require_full", "bool", true, true},
	{"stop_verify.require_commands", "bool", true, true},
	{"gate.enabled", "bool", true, true},
	{"gate.rules", "rulelist", []any{}, true},
	{"gate.require_verified_delivery", "bool", true, true},
	{"gate.protected_branches", "liststr", strList("main", "master", "production", "prod", "release"), true},
	{"gate.secret_scan_on_commit", "bool", true, true},
	{"gate.raw_build_owner", "enum:auto|legion|build-control-policy", "auto", true},
	{"gate.use_model", "bool", false, false},
	{"gate.deny_p", "num", 0.85, false},
	{"gate.ask_p", "num", 0.55, false},
	{"edits.protect", "liststr", strList(".env", ".env.*", "*.pem", "*.key", "id_rsa*", ".git/*"), true},
	{"edits.note", "liststr", strList("package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "poetry.lock", "uv.lock", "go.sum"), false},
	{"approvals.ttl_s", "int", 900, true},
	{"interrupt.policy", "enum:minimal|none", "minimal", true},
	{"run_halt.scope", "enum:repo_kind", "repo_kind", false},
	{"run_halt.enforced_by", "enum:legion|check-app", "legion", true},
	{"run_halt.submit", "submitlist", []any{}, true},
	{"signer.command", "liststr?", nil, true},
	{"signer.mode", "enum:unsigned|signed", "unsigned", true},
	{"blueprint.enabled", "bool", false, false},
	{"blueprint.command", "liststr?", nil, false},
	{"blueprint.timeout_ms", "int", 2000, false},
	{"conditions.source", "enum:blueprint?", nil, false},
	{"depth.critical_paths", "liststr", strList(ladder.DefaultCritical...), true},
	{"router.enabled", "bool", true, false},
	{"router.use_model", "bool", false, false},
	{"router.shadow", "bool", true, false},
	{"router.min_p", "num", 0.70, false},
	{"ports.orders", "bool", true, false},
	{"ports.named_skill", "bool", true, false},
	{"ports.progress", "bool", true, false},
	{"ports.designer", "bool", true, false},
	{"ports.skill_records", "bool", true, false},
	{"ports.orders_budget_bytes", "int", 4096, false},
	{"squeeze.enabled", "bool", true, false},
	{"squeeze.max_chars", "int", 6000, false},
	{"squeeze.head", "int", 25, false},
	{"squeeze.tail", "int", 60, false},
	{"squeeze.exempt", "liststr", strList(
		`^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b`, `#\s*no-squeeze`, "LEGION_NO_SQUEEZE=1"), false},
	{"screen.enabled", "bool", true, false},
	{"screen.min_chars", "int", 400, false},
	{"screen.flag_p", "num", 0.80, false},
	{"compact.auto_handoff", "bool", true, false},
	{"model_switch.warn_over_usd", "num", 0.50, false},
	{"decide.backend", "enum:" + decideBackends, "off", false},
	{"decide.shadow", "bool", true, false},
	{"decide.local_only", "bool", false, false},
	{"cognition.enabled", "bool", true, false},
	{"update.check", "bool", true, false},
	{"update.auto_apply", "bool", false, false},
	{"update.channel", "enum:stable|development", "stable", false},
	{"update.pin", "str", "", false},
	{"update.source", "str", "", false},
	{"decide.commit_classifier", "enum:on|off", "off", false},
	{"decide.commit_corpus", "str", "", false},
	{"decide.long_backend", "str", "subq", false},
	{"decide.long_context_chars", "int", 90000, false},
	{"decide.model", "str?", nil, false},
	{"decide.timeout_s", "num", 6.0, false},
	{"decide.hook_timeout_s", "num", 1.5, false},
	{"decide.cache_ttl_s", "int", 604800, false},
	{"decide.breaker_failures", "int", 3, false},
	{"decide.breaker_cooldown_s", "int", 600, false},
	{"decide.max_items_per_call", "int", 48, false},
	{"decide.max_chars_per_item", "int", 3500, false},
	{"land.health_cmd", "str", "", false},
}

var (
	schemaIndex = func() map[string]schemaKey {
		m := make(map[string]schemaKey, len(schema))
		for _, k := range schema {
			m[k.Key] = k
		}
		return m
	}()
	leafObjects = map[string]bool{"receipt.pins": true}
)

// ProtectedKey reports whether changing key is a rule change (owner-only).
func ProtectedKey(key string) bool { return schemaIndex[key].Prot }

// KnownKey reports whether key is in the schema.
func KnownKey(key string) bool { _, ok := schemaIndex[key]; return ok }

// KeyTag returns the type tag of a schema key.
func KeyTag(key string) string { return schemaIndex[key].Tag }

// deepCopy copies decoded JSON values.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = deepCopy(item)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = deepCopy(item)
		}
		return out
	}
	return v
}

// DefaultTree builds the nested default config.
func DefaultTree() map[string]any {
	cfg := map[string]any{}
	for _, k := range schema {
		SetPath(cfg, k.Key, deepCopy(k.Def))
	}
	return cfg
}

// SetPath sets a dotted path, creating objects on the way.
func SetPath(tree map[string]any, dotted string, value any) {
	node := tree
	parts := strings.Split(dotted, ".")
	for _, part := range parts[:len(parts)-1] {
		next, ok := node[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			node[part] = next
		}
		node = next
	}
	node[parts[len(parts)-1]] = value
}

// GetPath reads a dotted path.
func GetPath(tree map[string]any, dotted string) (any, bool) {
	var node any = tree
	for _, part := range strings.Split(dotted, ".") {
		m, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		node, ok = m[part]
		if !ok {
			return nil, false
		}
	}
	return node, true
}

func isInt(v any) bool {
	switch t := v.(type) {
	case json.Number:
		_, err := t.Int64()
		return err == nil
	case int, int32, int64:
		return true
	}
	return false
}

func isNum(v any) bool {
	f, ok := state.AsFloat(v)
	return ok && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// TypeOK checks a value against a schema type tag.
func TypeOK(tag string, value any) bool {
	if strings.HasSuffix(tag, "?") && value == nil {
		return true
	}
	base := strings.TrimRight(tag, "?")
	switch {
	case strings.HasPrefix(base, "enum:"):
		s, ok := value.(string)
		if !ok {
			return false
		}
		for _, allowed := range strings.Split(base[5:], "|") {
			if allowed == s {
				return true
			}
		}
		return false
	case base == "int":
		return isInt(value)
	case base == "num":
		return isNum(value)
	case base == "bool":
		_, ok := value.(bool)
		return ok
	case base == "str":
		_, ok := value.(string)
		return ok
	case base == "liststr":
		_, ok := state.AsStrings(value)
		return ok
	case base == "obj":
		_, ok := value.(map[string]any)
		return ok
	case base == "cmdlist":
		list, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				return false
			}
			if _, ok := m["cmd"].(string); !ok {
				return false
			}
			if name, has := m["name"]; has {
				if _, ok := name.(string); !ok {
					return false
				}
			}
			if r := m["rung"]; r != nil {
				n, isIntRung := state.AsInt(r)
				if _, isBool := r.(bool); isBool || !isInt(r) || !isIntRung || n < 0 || n > 3 {
					return false
				}
			}
			if c := m["compiles"]; c != nil {
				if _, ok := c.(bool); !ok {
					return false
				}
			}
		}
		return true
	case base == "rulelist":
		list, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				return false
			}
			if _, ok := m["match"].(string); !ok {
				return false
			}
			if d, _ := m["decision"].(string); d != "deny" && d != "ask" {
				return false
			}
			if reason, has := m["reason"]; has {
				if _, ok := reason.(string); !ok {
					return false
				}
			}
			if owner, has := m["owner"]; has && owner != nil && owner != "build" {
				return false
			}
		}
		return true
	case base == "submitlist":
		list, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				return false
			}
			if _, ok := m["match"].(string); !ok {
				return false
			}
			if _, ok := m["kind"].(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}

// Problems records what config loading ignored.
type Problems struct {
	InvalidFiles   []string
	InvalidKeys    []string
	UnknownKeys    []string
	ManagedInvalid bool
	// NoEffect names each setting a layer sets that nothing reads any more, with
	// the file it is in.
	NoEffect []string
}

// noEffect are the settings nothing reads, with the reason; most are of the shell rules Legion no longer has (C04
// 22D-1). They are still accepted, so a configuration that sets one loads.
var noEffect = map[string]string{
	"gate.rules":                   harnessDecides,
	"gate.protected_branches":      harnessDecides,
	"gate.raw_build_owner":         harnessDecides,
	"gate.use_model":               harnessDecides,
	"gate.deny_p":                  harnessDecides,
	"gate.ask_p":                   harnessDecides,
	"run_halt.submit":              harnessDecides,
	"run_halt.enforced_by":         harnessDecides,
	"run_halt.scope":               harnessDecides,
	"stop_verify.require_full":     stopAsksNoProof,
	"stop_verify.require_commands": stopAsksNoProof,
	"budget.dedupe":                noReader,
	"budget.dedupe_ttl_h":          noReader,
	"budget.dedupe_inputs":         noReader,
	"budget.turn_calls":            noReader,
	"loops.repeat_n":               noReader,
	"loops.window":                 noReader,
	"loops.hard_stop_after":        noReader,
	"ports.orders":                 noReader,
	"ports.named_skill":            noReader,
	"ports.progress":               noReader,
	"ports.designer":               noReader,
	"ports.skill_records":          noReader,
	"ports.orders_budget_bytes":    noReader,
	"screen.flag_p":                noReader,
	"conditions.source":            noReader,
	"land.health_cmd":              noReader,
}

const (
	harnessDecides  = "Legion decides no shell command. Put the rule in the host's own permission settings."
	stopAsksNoProof = "the end of a turn asks for no proof; git's own push hook reads the gate's stored result."
	noReader        = "nothing reads it."
)

func hasSchemaPrefix(dotted string) bool {
	for _, k := range schema {
		if k.Key == dotted || strings.HasPrefix(k.Key, dotted+".") {
			return true
		}
	}
	return false
}

func walkUnknown(layer map[string]any, prefix string, out *[]string) {
	for key, value := range layer {
		dotted := key
		if prefix != "" {
			dotted = prefix + "." + key
		}
		if _, ok := schemaIndex[dotted]; ok || leafObjects[dotted] {
			continue
		}
		if m, isMap := value.(map[string]any); isMap && hasSchemaPrefix(dotted) {
			walkUnknown(m, dotted, out)
		} else {
			*out = append(*out, dotted)
		}
	}
}

// Sanitize flattens a layer to its valid schema keys, noting the rest.
func Sanitize(layer map[string]any, problems *Problems) map[string]any {
	flat := map[string]any{}
	if layer == nil {
		return flat
	}
	var unknown []string
	walkUnknown(layer, "", &unknown)
	sortStrings(unknown)
	problems.UnknownKeys = append(problems.UnknownKeys, unknown...)
	for _, k := range schema {
		node, ok := GetPath(layer, k.Key)
		if !ok {
			continue
		}
		if TypeOK(k.Tag, node) {
			flat[k.Key] = deepCopy(node)
		} else {
			problems.InvalidKeys = append(problems.InvalidKeys, k.Key)
		}
	}
	return flat
}

// UserConfigPath is ~/.legion/config.json.
func (e *Env) UserConfigPath() string { return filepath.Join(e.Home, ".legion", "config.json") }

// RepoConfigPath is <proj>/.legion/config.json.
func RepoConfigPath(proj string) string { return filepath.Join(proj, ".legion", "config.json") }

// readLayer reads one config layer; ok is false for an unreadable or
// non-object file, and a missing file is an empty layer.
func readLayer(path string) (layer map[string]any, ok bool) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]any{}, true
	}
	if err != nil {
		return map[string]any{}, false
	}
	v, err := state.DecodeJSON(string(raw))
	if err != nil {
		return map[string]any{}, false
	}
	m, isMap := v.(map[string]any)
	if !isMap {
		return map[string]any{}, true
	}
	return m, true
}

// LoadConfig resolves the effective config of a project and what it ignored.
func (e *Env) LoadConfig(proj string) (map[string]any, Problems) {
	var problems Problems
	cfg := DefaultTree()
	for _, path := range []string{e.UserConfigPath(), RepoConfigPath(proj)} {
		layer, ok := readLayer(path)
		if !ok {
			problems.InvalidFiles = append(problems.InvalidFiles, path)
			continue
		}
		flat := Sanitize(layer, &problems)
		for _, k := range schema {
			if v, has := flat[k.Key]; has {
				if why, inert := noEffect[k.Key]; inert {
					problems.NoEffect = append(problems.NoEffect, k.Key+" in "+path+" has no effect: "+why)
				}
				SetPath(cfg, k.Key, v)
			}
		}
	}
	if state.CfgGet(cfg, "ladder.mode", "local") == "managed" {
		str := func(key string) string { s, _ := state.CfgGet(cfg, key, nil).(string); return s }
		valid := str("ladder.R0.source") == "verdict" && str("ladder.R0.verdict_file") != "" &&
			str("ladder.R2.source") == "receipt" && str("ladder.R3.source") == "receipt"
		if !valid {
			SetPath(cfg, "ladder.mode", "local")
			problems.ManagedInvalid = true
		}
	}
	return cfg, problems
}

// SignerMode is lg.signer_mode.
func signerMode(cfg map[string]any) string {
	if state.CfgGet(cfg, "signer.mode", "unsigned") == "signed" {
		return "signed"
	}
	return "unsigned"
}
