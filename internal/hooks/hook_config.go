package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// hookCfgEntry is one row of core/lib/lg.py's _SCHEMA: a dotted key, its type
// tag and its default. A tag ending in "?" also accepts null.
type hookCfgEntry struct {
	key string
	tag string
	def any
}

var hgExpensive = []string{
	`\bcargo\s+(build|test|check|clippy|run|nextest)\b`,
	`\b(npm|pnpm|yarn|bun)\s+(run\s+)?(build|test|typecheck|lint|e2e)\b`,
	`\bnpx\s+(tsc|jest|vitest|playwright|cypress)\b`,
	`(^|[;&|]\s*|\s)(pytest|tox|nox)\b|\bpython3?\s+-m\s+pytest\b`,
	`\b(mvn|gradle|gradlew|bazel|buck2?|xcodebuild|dotnet\s+(build|test))\b`,
	`\bswift\s+(build|test)\b`,
	`\bdocker\s+(build|compose\s+build)\b`,
	`\bmake\b`,
}

var hgVerifyIgnore = []string{
	"*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
	"node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc",
}

var hgCriticalPaths = []string{
	"**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**",
	"**/*.entitlements", "**/payments/**", "**/billing/**",
}

var hgEditsProtect = []string{".env", ".env.*", "*.pem", "*.key", "id_rsa*", ".git/*"}
var hgEditsNote = []string{"package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "poetry.lock", "uv.lock", "go.sum"}
var hgSqueezeExempt = []string{
	`^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b`,
	`#\s*no-squeeze`,
	"LEGION_NO_SQUEEZE=1",
}

const hgDecideBackends = "off|auto|scaledown|subq|typesafe|openrouter|scaledown-or|cloudflare|systemone"

var hookCfgSchema = []hookCfgEntry{
	{"verify.commands", "cmdlist", []any{}},
	{"verify.timeout_s", "int", 900},
	{"verify.autodetect", "bool", false},
	{"verify.ignore", "liststr", hgVerifyIgnore},
	{"ladder.mode", "enum:local|managed", "local"},
	{"ladder.freshness_s", "int", 86400},
	{"ladder.R0.source", "enum:commands|verdict", "commands"},
	{"ladder.R0.verdict_file", "str?", nil},
	{"ladder.R0.cmd", "str?", nil},
	{"ladder.R1.source", "enum:seam", "seam"},
	{"ladder.R2.source", "enum:commands|receipt", "commands"},
	{"ladder.R3.source", "enum:commands|receipt", "commands"},
	{"ladder.R2.cmd", "str?", nil},
	{"ladder.R3.cmd", "str?", nil},
	{"ladder.R3.ci_cmd", "str?", nil},
	{"push.policy", "enum:by_depth|r3", "by_depth"},
	{"push.qualification", "enum:local|ci", "local"},
	{"receipt.verify_cmd", "liststr?", nil},
	{"receipt.pins", "obj?", nil},
	{"receipt.glob", "str?", nil},
	{"seam.provider", "enum:manifest|blueprint", "manifest"},
	{"seam.timeout_ms", "int", 2000},
	{"budget.turn_calls", "int", 30},
	{"budget.dedupe", "bool", true},
	{"budget.dedupe_ttl_h", "num", 12.0},
	{"budget.expensive", "liststr", hgExpensive},
	{"budget.dedupe_inputs", "liststr", []string{}},
	{"budget.dedupe_env", "liststr", []string{}},
	{"loops.enabled", "bool", true},
	{"loops.repeat_n", "int", 3},
	{"loops.window", "int", 12},
	{"loops.hard_stop_after", "int", 3},
	{"loops.task_nudge_n", "int", 5},
	{"loops.task_halt_n", "int", 8},
	{"loops.task_ttl_h", "num", 72.0},
	{"checks.enabled", "bool", true},
	{"checks.weakening", "bool", true},
	{"checks.freeze", "bool", true},
	{"checks.gates", "bool", true},
	{"checks.cleanup", "bool", true},
	{"checks.suppressions", "bool", true},
	{"checks.drift", "bool", true},
	{"checks.complexity", "bool", true},
	{"checks.max_new_files", "int", 3},
	{"checks.max_items", "int", 8},
	{"stop_verify.enabled", "bool", true},
	{"stop_verify.require_full", "bool", true},
	{"stop_verify.require_commands", "bool", true},
	{"gate.enabled", "bool", true},
	{"gate.rules", "rulelist", []any{}},
	{"gate.require_verified_delivery", "bool", true},
	{"gate.protected_branches", "liststr", []string{"main", "master", "production", "prod", "release"}},
	{"gate.secret_scan_on_commit", "bool", true},
	{"gate.raw_build_owner", "enum:auto|legion|build-control-policy", "auto"},
	{"gate.use_model", "bool", false},
	{"gate.deny_p", "num", 0.85},
	{"gate.ask_p", "num", 0.55},
	{"edits.protect", "liststr", hgEditsProtect},
	{"edits.note", "liststr", hgEditsNote},
	{"approvals.ttl_s", "int", 900},
	{"interrupt.policy", "enum:minimal|none", "minimal"},
	{"run_halt.scope", "enum:repo_kind", "repo_kind"},
	{"run_halt.enforced_by", "enum:legion|check-app", "legion"},
	{"run_halt.submit", "submitlist", []any{}},
	{"signer.command", "liststr?", nil},
	{"signer.mode", "enum:unsigned|signed", "unsigned"},
	{"blueprint.enabled", "bool", false},
	{"blueprint.command", "liststr?", nil},
	{"blueprint.timeout_ms", "int", 2000},
	{"conditions.source", "enum:blueprint?", nil},
	{"depth.critical_paths", "liststr", hgCriticalPaths},
	{"router.enabled", "bool", true},
	{"router.use_model", "bool", false},
	{"router.shadow", "bool", true},
	{"router.min_p", "num", 0.70},
	{"ports.orders", "bool", true},
	{"ports.named_skill", "bool", true},
	{"ports.progress", "bool", true},
	{"ports.designer", "bool", true},
	{"ports.skill_records", "bool", true},
	{"ports.orders_budget_bytes", "int", 4096},
	{"squeeze.enabled", "bool", true},
	{"squeeze.max_chars", "int", 6000},
	{"squeeze.head", "int", 25},
	{"squeeze.tail", "int", 60},
	{"squeeze.exempt", "liststr", hgSqueezeExempt},
	{"screen.enabled", "bool", true},
	{"screen.min_chars", "int", 400},
	{"screen.flag_p", "num", 0.80},
	{"compact.auto_handoff", "bool", true},
	{"model_switch.warn_over_usd", "num", 0.50},
	{"decide.backend", "enum:" + hgDecideBackends, "off"},
	{"decide.shadow", "bool", true},
	{"decide.local_only", "bool", false},
	{"cognition.enabled", "bool", true},
	{"update.check", "bool", true},
	{"update.auto_apply", "bool", false},
	{"update.channel", "enum:stable|development", "stable"},
	{"update.pin", "str", ""},
	{"update.source", "str", ""},
	{"decide.commit_classifier", "enum:on|off", "off"},
	{"decide.commit_corpus", "str", ""},
	{"decide.long_backend", "str", "subq"},
	{"decide.long_context_chars", "int", 90000},
	{"decide.model", "str?", nil},
	{"decide.timeout_s", "num", 6.0},
	{"decide.hook_timeout_s", "num", 1.5},
	{"decide.cache_ttl_s", "int", 604800},
	{"decide.breaker_failures", "int", 3},
	{"decide.breaker_cooldown_s", "int", 600},
	{"decide.max_items_per_call", "int", 48},
	{"decide.max_chars_per_item", "int", 3500},
	{"land.health_cmd", "str", ""},
}

func hgCopyDefault(v any) any {
	switch t := v.(type) {
	case []string:
		return append([]string{}, t...)
	case []any:
		return append([]any{}, t...)
	}
	return v
}

func hgSetPath(tree map[string]any, dotted string, value any) {
	parts := strings.Split(dotted, ".")
	node := tree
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

func hgGetPath(tree map[string]any, dotted string) (any, bool) {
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

func hgIsInt(v any) (int, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	s := n.String()
	if strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	i, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return int(i), true
}

func hgIsNum(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func hgIsStringList(v any) ([]string, bool) {
	items, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// hgTypeOK ports lg._type_ok over a value decoded with json.Number. It returns
// the value converted to the Go type the accessors expect.
func hgTypeOK(tag string, value any) (any, bool) {
	if strings.HasSuffix(tag, "?") && value == nil {
		return nil, true
	}
	base := strings.TrimSuffix(tag, "?")
	switch {
	case strings.HasPrefix(base, "enum:"):
		s, ok := value.(string)
		if !ok {
			return nil, false
		}
		for _, allowed := range strings.Split(base[5:], "|") {
			if s == allowed {
				return s, true
			}
		}
		return nil, false
	case base == "int":
		n, ok := hgIsInt(value)
		return n, ok
	case base == "num":
		f, ok := hgIsNum(value)
		return f, ok
	case base == "bool":
		b, ok := value.(bool)
		return b, ok
	case base == "str":
		s, ok := value.(string)
		return s, ok
	case base == "liststr":
		list, ok := hgIsStringList(value)
		return list, ok
	case base == "obj":
		m, ok := value.(map[string]any)
		return m, ok
	case base == "cmdlist":
		items, ok := value.([]any)
		if !ok {
			return nil, false
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			if _, ok := m["cmd"].(string); !ok {
				return nil, false
			}
			if v, has := m["name"]; has {
				if _, ok := v.(string); !ok {
					return nil, false
				}
			}
			if v, has := m["rung"]; has && v != nil {
				if n, ok := hgIsInt(v); !ok || n < 0 || n > 3 {
					return nil, false
				}
			}
			if v, has := m["compiles"]; has && v != nil {
				if _, ok := v.(bool); !ok {
					return nil, false
				}
			}
		}
		return items, true
	case base == "rulelist":
		items, ok := value.([]any)
		if !ok {
			return nil, false
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			if _, ok := m["match"].(string); !ok {
				return nil, false
			}
			if d, _ := m["decision"].(string); d != "deny" && d != "ask" {
				return nil, false
			}
			if v, has := m["reason"]; has {
				if _, ok := v.(string); !ok {
					return nil, false
				}
			}
			if v, has := m["owner"]; has && v != nil {
				if s, _ := v.(string); s != "build" {
					return nil, false
				}
			}
		}
		return items, true
	case base == "submitlist":
		items, ok := value.([]any)
		if !ok {
			return nil, false
		}
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, false
			}
			if _, ok := m["match"].(string); !ok {
				return nil, false
			}
			if _, ok := m["kind"].(string); !ok {
				return nil, false
			}
		}
		return items, true
	}
	return nil, false
}

func hgReadConfigLayer(path string) (map[string]any, bool) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]any{}, true
	}
	if err != nil {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var layer any
	if err := dec.Decode(&layer); err != nil {
		return nil, false
	}
	m, _ := layer.(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	return m, true
}

// DefaultHookConfig is the schema's default tree (lg._default_tree).
func DefaultHookConfig() map[string]any {
	cfg := map[string]any{}
	for _, e := range hookCfgSchema {
		hgSetPath(cfg, e.key, hgCopyDefault(e.def))
	}
	return cfg
}

// hgDropInvalidRules checks the pattern of each repository rule as the layer
// loads. A rule whose pattern does not compile is left out, and named with the
// file it came from; the rules after it still load, and the built-in rules do
// not depend on any of them.
func hgDropInvalidRules(value any, source string, warnings *[]string) any {
	items, ok := value.([]any)
	if !ok {
		return value
	}
	kept := make([]any, 0, len(items))
	for i, item := range items {
		rule, _ := item.(map[string]any)
		match, _ := rule["match"].(string)
		if _, err := regexp.Compile(match); err != nil {
			*warnings = append(*warnings, fmt.Sprintf("gate.rules[%d] in %s has a pattern that does not compile (%v); the rule is not applied and the built-in rules stay active.", i, source, err))
			continue
		}
		kept = append(kept, item)
	}
	return kept
}

// LoadHookConfig ports lg.load_config: defaults, then the user layer
// (<home>/.legion/config.json), then the repository layer
// (<project>/.legion/config.json). A layer that does not parse, and any key
// whose value has the wrong type, is ignored, so one bad value never changes
// another. A managed ladder that is not fully configured falls back to local.
func LoadHookConfig(home, project string) map[string]any {
	cfg := DefaultHookConfig()
	var warnings []string
	for _, root := range []string{home, project} {
		if root == "" {
			continue
		}
		source := filepath.Join(root, ".legion", "config.json")
		layer, ok := hgReadConfigLayer(source)
		if !ok {
			continue
		}
		for _, e := range hookCfgSchema {
			raw, found := hgGetPath(layer, e.key)
			if !found {
				continue
			}
			if value, ok := hgTypeOK(e.tag, raw); ok {
				if e.key == "gate.rules" {
					value = hgDropInvalidRules(value, source, &warnings)
				}
				hgSetPath(cfg, e.key, value)
			}
		}
	}
	if len(warnings) > 0 {
		hgSetPath(cfg, "gate.rule_warnings", warnings)
	}
	if cfgString(cfg, "ladder.mode") == "managed" {
		ok := cfgString(cfg, "ladder.R0.source") == "verdict" && cfgString(cfg, "ladder.R0.verdict_file") != "" &&
			cfgString(cfg, "ladder.R2.source") == "receipt" && cfgString(cfg, "ladder.R3.source") == "receipt"
		if !ok {
			hgSetPath(cfg, "ladder.mode", "local")
		}
	}
	return cfg
}

func cfgLookup(cfg map[string]any, dotted string) (any, bool) { return hgGetPath(cfg, dotted) }

func cfgBool(cfg map[string]any, dotted string, def bool) bool {
	if v, ok := hgGetPath(cfg, dotted); ok {
		if b, ok := v.(bool); ok {
			return b
		}
	}
	return def
}

func cfgString(cfg map[string]any, dotted string) string {
	if v, ok := hgGetPath(cfg, dotted); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func cfgStrings(cfg map[string]any, dotted string) []string {
	v, ok := hgGetPath(cfg, dotted)
	if !ok {
		return nil
	}
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func cfgList(cfg map[string]any, dotted string) []any {
	if v, ok := hgGetPath(cfg, dotted); ok {
		if list, ok := v.([]any); ok {
			return list
		}
	}
	return nil
}

func cfgNumber(cfg map[string]any, dotted string, def float64) float64 {
	v, ok := hgGetPath(cfg, dotted)
	if !ok {
		return def
	}
	switch t := v.(type) {
	case int:
		return float64(t)
	case float64:
		return t
	case json.Number:
		if f, err := t.Float64(); err == nil {
			return f
		}
	}
	return def
}
