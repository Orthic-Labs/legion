package gatetools

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func sl(items ...string) jl {
	out := make(jl, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

var (
	ctVerifyIgnore = sl("*.md", "*.rst", "docs/**", "LICENSE*", "CHANGELOG*", ".coverage", ".coverage.*", "*.log",
		"node_modules/**", "dist/**", "build/**", "target/**", "coverage/**", "**/__pycache__/**", "*.pyc")
	ctCriticalPaths = sl("**/migrations/**", "**/auth/**", "**/signing/**", "**/entitlements/**",
		"**/*.entitlements", "**/payments/**", "**/billing/**")
	ctEditsProtect = []string{".env", ".env.*", "*.pem", "*.key", "id_rsa*", ".git/*"}
	ctEditsNote    = sl("package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Cargo.lock", "poetry.lock", "uv.lock", "go.sum")
	ctExpensive    = sl(
		`\bcargo\s+(build|test|check|clippy|run|nextest)\b`,
		`\b(npm|pnpm|yarn|bun)\s+(run\s+)?(build|test|typecheck|lint|e2e)\b`,
		`\bnpx\s+(tsc|jest|vitest|playwright|cypress)\b`,
		`(^|[;&|]\s*|\s)(pytest|tox|nox)\b|\bpython3?\s+-m\s+pytest\b`,
		`\b(mvn|gradle|gradlew|bazel|buck2?|xcodebuild|dotnet\s+(build|test))\b`,
		`\bswift\s+(build|test)\b`,
		`\bdocker\s+(build|compose\s+build)\b`,
		`\bmake\b`,
	)
	ctSqueezeExempt = sl(
		`^\s*(cat|bat|less|head|tail|sed\s+-n|awk|jq|yq|git\s+(show|diff|blame)|lg-)\b`,
		`#\s*no-squeeze`,
		"LEGION_NO_SQUEEZE=1",
	)
)

const ctDecideBackends = "off|auto|scaledown|subq|typesafe|openrouter|scaledown-or|cloudflare|systemone"

type ctSchemaEntry struct {
	key, tag string
	def      any
}

var ctSchema = []ctSchemaEntry{
	{"verify.commands", "list", jl{}},
	{"verify.timeout_s", "int", int64(900)},
	{"verify.autodetect", "bool", false},
	{"verify.ignore", "liststr", ctVerifyIgnore},
	{"ladder.mode", "enum:local|managed", "local"},
	{"ladder.freshness_s", "int", int64(86400)},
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
	{"seam.timeout_ms", "int", int64(2000)},
	{"budget.turn_calls", "int", int64(30)},
	{"budget.dedupe", "bool", true},
	{"budget.dedupe_ttl_h", "num", int64(12)},
	{"budget.expensive", "liststr", ctExpensive},
	{"budget.dedupe_inputs", "liststr", jl{}},
	{"budget.dedupe_env", "liststr", jl{}},
	{"loops.enabled", "bool", true},
	{"loops.repeat_n", "int", int64(3)},
	{"loops.window", "int", int64(12)},
	{"loops.hard_stop_after", "int", int64(3)},
	{"loops.task_nudge_n", "int", int64(5)},
	{"loops.task_halt_n", "int", int64(8)},
	{"loops.task_ttl_h", "num", int64(72)},
	{"checks.enabled", "bool", true},
	{"checks.weakening", "bool", true},
	{"checks.freeze", "bool", true},
	{"checks.gates", "bool", true},
	{"checks.cleanup", "bool", true},
	{"checks.suppressions", "bool", true},
	{"checks.drift", "bool", true},
	{"checks.complexity", "bool", true},
	{"checks.max_new_files", "int", int64(3)},
	{"checks.max_items", "int", int64(8)},
	{"stop_nudge.enabled", "bool", true},
	{"stop_verify.enabled", "bool", true},
	{"stop_verify.require_full", "bool", true},
	{"stop_verify.require_commands", "bool", true},
	{"gate.enabled", "bool", true},
	{"gate.rules", "list", jl{}},
	{"gate.require_verified_delivery", "bool", true},
	{"gate.protected_branches", "liststr", sl("main", "master", "production", "prod", "release")},
	{"gate.secret_scan_on_commit", "bool", true},
	{"gate.raw_build_owner", "enum:auto|legion|build-control-policy", "auto"},
	{"gate.use_model", "bool", false},
	{"gate.deny_p", "num", 0.85},
	{"gate.ask_p", "num", 0.55},
	{"edits.protect", "liststr", sl(ctEditsProtect...)},
	{"edits.note", "liststr", ctEditsNote},
	{"approvals.ttl_s", "int", int64(900)},
	{"interrupt.policy", "enum:minimal|none", "minimal"},
	{"run_halt.scope", "enum:repo_kind", "repo_kind"},
	{"run_halt.enforced_by", "enum:legion|check-app", "legion"},
	{"run_halt.submit", "list", jl{}},
	{"signer.command", "liststr?", nil},
	{"signer.mode", "enum:unsigned|signed", "unsigned"},
	{"blueprint.enabled", "bool", false},
	{"blueprint.command", "liststr?", nil},
	{"blueprint.timeout_ms", "int", int64(2000)},
	{"conditions.source", "str?", nil},
	{"depth.critical_paths", "liststr", ctCriticalPaths},
	{"router.enabled", "bool", true},
	{"router.use_model", "bool", false},
	{"router.shadow", "bool", true},
	{"router.min_p", "num", 0.70},
	{"ports.orders", "bool", true},
	{"ports.named_skill", "bool", true},
	{"ports.progress", "bool", true},
	{"ports.designer", "bool", true},
	{"ports.skill_records", "bool", true},
	{"ports.orders_budget_bytes", "int", int64(4096)},
	{"squeeze.enabled", "bool", true},
	{"squeeze.max_chars", "int", int64(6000)},
	{"squeeze.head", "int", int64(25)},
	{"squeeze.tail", "int", int64(60)},
	{"squeeze.exempt", "liststr", ctSqueezeExempt},
	{"screen.enabled", "bool", true},
	{"screen.min_chars", "int", int64(400)},
	{"screen.flag_p", "num", 0.80},
	{"compact.auto_handoff", "bool", true},
	{"model_switch.warn_over_usd", "num", 0.50},
	{"decide.backend", "enum:" + ctDecideBackends, "off"},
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
	{"decide.long_context_chars", "int", int64(90000)},
	{"decide.model", "str?", nil},
	{"decide.timeout_s", "num", 6.0},
	{"decide.hook_timeout_s", "num", 1.5},
	{"decide.cache_ttl_s", "int", int64(604800)},
	{"decide.breaker_failures", "int", int64(3)},
	{"decide.breaker_cooldown_s", "int", int64(600)},
	{"decide.max_items_per_call", "int", int64(48)},
	{"decide.max_chars_per_item", "int", int64(3500)},
	{"land.health_cmd", "str", ""},
}

var ctLeafObjects = []string{"receipt.pins"}

var ctRemovedKeys = []string{
	"verify.receipt", "edits.ask", "decide.mode", "model_switch.ask_over_usd", "stop_verify.use_model",
	"loops.model_every", "squeeze.semantic", "squeeze.semantic_over_chars", "squeeze.semantic_timeout_s",
}

func ctSchemaKeys() map[string]ctSchemaEntry {
	out := map[string]ctSchemaEntry{}
	for _, e := range ctSchema {
		out[e.key] = e
	}
	return out
}

// ctPathCase is one row of PATH_TABLE.
type ctPathCase struct {
	path, proj string
	want       *string
	plats      []string
}

func ps(s string) *string { return &s }

var ctPathTable = []ctPathCase{
	{`C:\Users\a\repo\.legion\state\x.json`, "C:/Users/a/repo", ps(".legion/state/x.json"), []string{"posix", "win32"}},
	{`src\..\.legion\config.json`, "C:/Users/a/repo", ps(".legion/config.json"), []string{"posix", "win32"}},
	{`.\a//b/../c`, "/r", ps("a/c"), []string{"posix"}},
	{`C:\Users\a\repo\.legion.\config.json`, "C:/Users/a/repo", ps(".legion/config.json"), []string{"win32"}},
	{"/c/Users/a/repo/x", "C:/Users/a/repo", ps("x"), []string{"win32"}},
	{"/r/../etc/passwd", "/r", nil, []string{"posix"}},
	{`\\srv\share\repo\x\..\y`, "//srv/share/repo", ps("y"), []string{"win32"}},
	{"//?/UNC/srv/share/repo/y", "//srv/share/repo", ps("y"), []string{"win32"}},
	{`\\SRV\Share\repo\Y`, "//srv/share/repo", ps("Y"), []string{"win32"}},
	{`\\srv\share\other\y`, "C:/Users/a/repo", nil, []string{"win32"}},
	{"//?/C:/Users/a/repo/x", "C:/Users/a/repo", ps("x"), []string{"win32"}},
	{"a/./b/../../c", "/r", ps("c"), []string{"posix"}},
	{"/r", "/r", ps("."), []string{"posix"}},
	{"/r/src/", "/r", ps("src"), []string{"posix"}},
	{`C:\Users\a\repo\x.txt::$DATA`, "C:/Users/a/repo", ps("x.txt"), []string{"win32"}},
}

var ctPolicyPrefixes = []string{".legion/config.json", ".legion/tasks", ".legion/state"}

func ctSlash(v any) string {
	s, _ := v.(string)
	return strings.ReplaceAll(s, `\`, "/")
}

func ctRefKind(name string) string {
	n := strings.ToLower(name)
	switch {
	case n == "":
		return "none"
	case libContains([]string{"bash", "shell", "run_command", "exec_command", "local_shell", "run_shell_command", "powershell", "shell_command"}, n):
		return "shell"
	case n == "apply_patch":
		return "patch"
	case libContains([]string{"edit", "multiedit", "edit_file", "notebookedit", "replace", "str_replace"}, n):
		return "edit"
	case libContains([]string{"write", "write_file", "create_file"}, n):
		return "write"
	case libContains([]string{"webfetch", "websearch", "web_fetch", "web_search", "search_web"}, n):
		return "web"
	case strings.HasPrefix(n, "mcp__") || strings.HasPrefix(n, "mcp_") || n == "call_mcp_tool":
		return "mcp"
	}
	return "other"
}

var ctDriveSlashRE = regexp.MustCompile(`^[A-Za-z]:/`)

func ctRefAbs(path, proj string) string {
	p := ctSlash(path)
	if strings.HasPrefix(p, "/") || ctDriveSlashRE.MatchString(p) {
		return p
	}
	return strings.TrimRight(ctSlash(proj), "/") + "/" + p
}

func ctRefRel(abs, proj string) (string, bool) {
	base := strings.TrimRight(ctSlash(proj), "/") + "/"
	if strings.HasPrefix(abs, base) {
		return abs[len(base):], false
	}
	return "", true
}

var ctPatchHeadRE = regexp.MustCompile(`^\*\*\* (Add|Update|Delete) File: (.+)$`)

func ctRefPatchEdits(text, proj string) jl {
	type cur struct {
		path, op string
		old, new []string
	}
	var all []*cur
	var c *cur
	for _, line := range strings.Split(text, "\n") {
		if m := ctPatchHeadRE.FindStringSubmatch(line); m != nil {
			c = &cur{path: strings.TrimSpace(m[2]), op: strings.ToLower(m[1])}
			all = append(all, c)
			continue
		}
		if c == nil || strings.HasPrefix(line, "*** ") || strings.HasPrefix(line, "@@") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			c.new = append(c.new, line[1:])
		} else if strings.HasPrefix(line, "-") {
			c.old = append(c.old, line[1:])
		}
	}
	items := jl{}
	for _, e := range all {
		full := ctRefAbs(e.path, proj)
		rel, outside := ctRefRel(full, proj)
		items = append(items, jm{
			"path": rel, "abs": full, "outside": outside,
			"old": strings.Join(e.old, "\n"), "new": strings.Join(e.new, "\n"), "op": e.op,
		})
	}
	return items
}

var ctSessionStripRE = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func ctTruthyStr(m jm, keys ...string) any {
	for _, k := range keys {
		if Truthy(m[k]) {
			return m[k]
		}
	}
	return nil
}

func ctRefNormalize(harness, event string, raw jm) jm {
	cwd := ctSlash(raw["cwd"])
	sid := ctSessionStripRE.ReplaceAllString(ctStr(raw["session_id"]), "")
	if len(sid) > 40 {
		sid = sid[:40]
	}
	if sid == "" {
		sid = "default"
	}
	ev := jm{"v": int64(1), "harness": harness, "event": event, "session": sid, "cwd": cwd, "proj": cwd}
	if event == "pre_tool" || event == "post_tool" {
		name := ctStr(raw["tool_name"])
		ti := ctMap(raw["tool_input"])
		if ti == nil {
			ti = jm{}
		}
		kind := ctRefKind(name)
		var command any
		if kind == "shell" {
			command = ctTruthyStr(ti, "command", "cmd")
			if command == nil {
				command = ""
			}
			if l, ok := command.(jl); ok {
				parts := make([]string, len(l))
				for i, c := range l {
					parts[i] = PyStr(c)
				}
				command = strings.Join(parts, " ")
			}
		}
		ev["tool"] = jm{"name": name, "kind": kind, "input": ti, "command": command, "output": nil, "output_obj": nil, "exit_code": nil}
		if kind == "patch" {
			text, _ := ctTruthyStr(ti, "command", "patch", "input").(string)
			ev["edits"] = ctRefPatchEdits(text, cwd)
		}
	}
	if event == "stop" {
		if v, ok := raw["last_assistant_message"]; ok {
			ev["final_message"] = v
		} else {
			ev["final_message"] = nil
		}
	}
	ev["stop_reentry"] = Truthy(raw["stop_hook_active"])
	return ev
}

var ctSessionRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

func ctCheckEvent(evv any) ctViol {
	v := ctViol{}
	ev, ok := evv.(jm)
	if !ok {
		return ctViol{"C04-R01": {"not an object"}}
	}
	allowed := []string{"v", "harness", "event", "session", "cwd", "proj", "prompt", "tool", "calls", "edits",
		"final_message", "stop_reentry", "trigger", "source", "transcript_path", "extra", "stop_results"}
	for _, key := range sortedKeys(ev) {
		if !libContains(allowed, key) {
			v.add("C04-R01", "unknown field "+key)
		}
	}
	if !IsInt(ev["v"]) || ctNumOr(ev["v"], 0) != 1 {
		v.add("C04-R01", "v is not 1")
	}
	if !ctIn(ev["harness"], ctHarnesses) {
		v.add("C04-R01", "harness "+PyRepr(ev["harness"]))
	}
	name := ev["event"]
	if !ctIn(name, ctEvents) {
		v.add("C04-R01", "event "+PyRepr(name))
	}
	nameS := ctStr(name)
	if s, isStr := ev["session"].(string); !isStr || !ctSessionRE.MatchString(s) {
		v.add("C04-R01", "session")
	}
	for _, key := range []string{"cwd", "proj"} {
		s, isStr := ev[key].(string)
		if !isStr || s == "" {
			v.add("C04-R02", key+" missing")
		} else if strings.Contains(s, `\`) {
			v.add("C04-R02", key+" has a backslash")
		}
	}
	cwd, cwdOK := ev["cwd"].(string)
	proj, projOK := ev["proj"].(string)
	if cwdOK && projOK {
		if !(cwd == proj || strings.HasPrefix(cwd, strings.TrimRight(proj, "/")+"/")) {
			v.add("C04-R02", "cwd is not inside proj")
		}
	}
	if _, isBool := ev["stop_reentry"].(bool); !isBool {
		v.add("C04-R01", "stop_reentry is not a boolean")
	}
	if p, has := ev["prompt"]; has {
		if _, isStr := p.(string); nameS != "prompt" || !isStr {
			v.add("C04-R01", "prompt only on the prompt event, as a string")
		}
	}
	if _, isStr := ev["prompt"].(string); nameS == "prompt" && !isStr {
		v.add("C04-R01", "prompt event without prompt")
	}
	if fmv, has := ev["final_message"]; has {
		_, isStr := fmv.(string)
		if nameS != "stop" || !(fmv == nil || isStr) {
			v.add("C04-R01", "final_message only on stop, string or null")
		}
	}
	if t, has := ev["trigger"]; has {
		if (nameS != "pre_compact" && nameS != "post_compact") || !ctIn(t, []string{"manual", "auto"}) {
			v.add("C04-R01", "trigger")
		}
	}
	if s, has := ev["source"]; has {
		if nameS != "session_start" || !ctIn(s, []string{"startup", "resume", "clear", "compact"}) {
			v.add("C04-R01", "source")
		}
	}
	tool, toolOK := ev["tool"].(jm)
	isToolEvent := nameS == "pre_tool" || nameS == "post_tool"
	if isToolEvent && !toolOK {
		v.add("C04-R01", nameS+" without tool")
	}
	if _, has := ev["tool"]; has && !isToolEvent {
		v.add("C04-R01", "tool on "+nameS)
	}
	if toolOK {
		toolKeys := []string{"name", "kind", "input", "command", "output", "output_obj", "exit_code"}
		for _, key := range toolKeys {
			if _, has := tool[key]; !has {
				v.add("C04-R01", "tool."+key+" missing")
			}
		}
		optional := []string{"tool_use_id", "failure", "is_error", "interrupted"}
		for _, key := range sortedKeys(tool) {
			if !libContains(toolKeys, key) && !libContains(optional, key) {
				v.add("C04-R01", "tool."+key+" unknown")
			}
		}
		if _, isStr := tool["name"].(string); !isStr {
			v.add("C04-R01", "tool.name")
		}
		if !ctIn(tool["kind"], ctToolKinds) {
			v.add("C04-R01", "tool.kind "+PyRepr(tool["kind"]))
		}
		if _, isMap := tool["input"].(jm); !isMap {
			v.add("C04-R01", "tool.input")
		}
		_, cmdStr := tool["command"].(string)
		if (tool["kind"] == any("shell")) != cmdStr {
			v.add("C04-R01", "tool.command is a string exactly for shell")
		}
		if _, outStr := tool["output"].(string); !(tool["output"] == nil || outStr) {
			v.add("C04-R01", "tool.output")
		}
		if !(tool["exit_code"] == nil || IsInt(tool["exit_code"])) {
			v.add("C04-R01", "tool.exit_code")
		}
		if ctIn(tool["kind"], []string{"edit", "write", "patch"}) {
			if _, isList := ev["edits"].(jl); !isList {
				v.add("C04-R01", "edit kind without edits")
			}
		}
	}
	if edits, has := ev["edits"]; has {
		list, isList := edits.(jl)
		if !isList {
			v.add("C04-R01", "edits")
		} else {
			itemKeys := []string{"path", "abs", "outside", "old", "new", "op", "append", "moved_to"}
			for _, iv := range list {
				item := ctMap(iv)
				for _, key := range itemKeys[:6] {
					if _, has := item[key]; !has {
						v.add("C04-R01", "edits item missing "+key)
					}
				}
				for _, key := range sortedKeys(item) {
					if !libContains(itemKeys, key) {
						v.add("C04-R01", "edits item key "+key)
					}
				}
				if !ctIn(item["op"], ctEditOps) {
					v.add("C04-R01", "edits op "+PyRepr(item["op"]))
				}
				if outside, isBool := item["outside"].(bool); !isBool {
					v.add("C04-R01", "edits outside")
				} else if outside != (item["path"] == any("")) {
					v.add("C04-R01", "edits path is empty exactly when outside")
				}
				for _, key := range []string{"path", "abs"} {
					s, isStr := item[key].(string)
					if !isStr || strings.Contains(s, `\`) {
						v.add("C04-R01", "edits "+key+" is not a slash path")
					}
				}
			}
		}
	}
	if sr, has := ev["stop_results"]; has {
		list, isList := sr.(jl)
		if nameS != "stop" || !isList {
			v.add("C04-R48", "stop_results only on stop, as a list")
		} else {
			allowedKeys := []string{"module", "reopen", "reason", "kind", "bp_condition"}
			for _, iv := range list {
				item, isMap := iv.(jm)
				bad := !isMap
				if isMap {
					for k := range item {
						if !libContains(allowedKeys, k) {
							bad = true
						}
					}
					for _, k := range allowedKeys[:4] {
						if _, has := item[k]; !has {
							bad = true
						}
					}
				}
				if bad {
					v.add("C04-R48", "stop_results item keys")
					continue
				}
				_, reopenBool := item["reopen"].(bool)
				_, reasonStr := item["reason"].(string)
				if !ctIn(item["module"], ctStopMods) || !reopenBool || !reasonStr || !ctIn(item["kind"], ctStopKinds) {
					v.add("C04-R48", "stop_results item values")
				}
				if bp, has := item["bp_condition"]; has {
					if _, isStr := bp.(string); !isStr {
						v.add("C04-R50", "bp_condition")
					}
				}
			}
		}
	}
	if _, has := ev["calls"]; has && nameS != "post_tool_batch" {
		v.add("C04-R01", "calls only on post_tool_batch")
	}
	return v
}

func ctCheckDecision(dv any, full bool) []string {
	d, ok := dv.(jm)
	if !ok {
		return []string{"not an object"}
	}
	var errs []string
	allowed := []string{"decision", "reason", "context", "user_message", "replace_output", "code"}
	for _, key := range sortedKeys(d) {
		if !libContains(allowed, key) {
			errs = append(errs, "unknown key "+key)
		}
	}
	if full {
		for _, key := range allowed[:5] {
			if _, has := d[key]; !has {
				errs = append(errs, "missing "+key)
			}
		}
	}
	dec := d["decision"]
	if _, has := d["decision"]; has && !ctIn(dec, ctDecisions) {
		errs = append(errs, "decision "+PyRepr(dec))
	}
	for _, key := range []string{"reason", "context", "user_message"} {
		if val, has := d[key]; has {
			if _, isStr := val.(string); !isStr {
				errs = append(errs, key+" is not a string")
			}
		}
	}
	decS := ctStr(dec)
	reason, reasonIsStr := d["reason"].(string)
	if ctIn(dec, []string{"deny", "ask", "halt"}) && !(reasonIsStr && reason != "") {
		errs = append(errs, decS+" without a reason")
	}
	if decS == "allow" && Truthy(d["reason"]) {
		errs = append(errs, "allow with a reason")
	}
	if decS == "ask" && !ctIn(d["code"], ctAskCodes) {
		errs = append(errs, "ask with code "+PyRepr(d["code"]))
	}
	if code, has := d["code"]; has {
		if _, isStr := code.(string); !isStr {
			errs = append(errs, "code is not a string")
		}
	}
	return errs
}

func ctCheckStopResult(dv any) []string {
	d, ok := dv.(jm)
	if !ok {
		return []string{"not an object"}
	}
	var errs []string
	for _, key := range sortedKeys(d) {
		if key != "reopen" && key != "reason" && key != "kind" {
			errs = append(errs, "unknown key "+key)
		}
	}
	if _, isBool := d["reopen"].(bool); !isBool {
		errs = append(errs, "reopen is not a boolean")
	}
	reason, reasonIsStr := d["reason"].(string)
	if Truthy(d["reopen"]) && !(reasonIsStr && reason != "") {
		errs = append(errs, "reopen without a reason")
	}
	if k, has := d["kind"]; has && !ctIn(k, ctStopKinds) {
		errs = append(errs, "kind "+PyRepr(k))
	}
	return errs
}

var ctNotTypedPrefixes = []string{
	"[Pulse Chat", "Another Claude session sent a message", "<cross-session-message",
	"<task-notification>", "<system-reminder>", "<side-sessions-event>", "<scheduled-task",
	"<ci-monitor-event>", "Stop hook feedback:", "[SYSTEM NOTIFICATION",
}
var ctNotTypedMarkers = []string{"Generate 0 to 3 hyperpersonalized suggestions"}
var ctOpeners = []string{"from now on", "always", "never", "no more", "every time", "standing rule", "pass this to all", "all chats"}

func ctRefTyped(prompt string) bool {
	text := trimLeftSpace(prompt)
	if text == "" {
		return false
	}
	for _, p := range ctNotTypedPrefixes {
		if strings.HasPrefix(text, p) {
			return false
		}
	}
	for _, m := range ctNotTypedMarkers {
		if strings.Contains(text, m) {
			return false
		}
	}
	return true
}

var ctEmbeddedTags = []string{"cross-session-message", "pasted_content", "task-notification", "system-reminder", "side-sessions-event", "scheduled-task", "ci-monitor-event"}
var ctPulseHeadRE = regexp.MustCompile(`^\s*\[Pulse Chat\b`)

func ctIsWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// ctEmbeddedAt returns the end of an embedded block that starts at i, or -1.
func ctEmbeddedAt(text string, i int) int {
	if text[i] == '<' {
		for _, tag := range ctEmbeddedTags {
			if !strings.HasPrefix(text[i+1:], tag) {
				continue
			}
			after := i + 1 + len(tag)
			if after < len(text) && ctIsWordByte(text[after]) {
				continue
			}
			gt := strings.IndexByte(text[after:], '>')
			if gt < 0 {
				continue
			}
			bodyStart := after + gt + 1
			end := "</" + tag + ">"
			if k := strings.Index(text[bodyStart:], end); k >= 0 {
				return bodyStart + k + len(end)
			}
			return len(text)
		}
		return -1
	}
	if (i == 0 || text[i-1] == '\n') && ctPulseHeadRE.MatchString(text[i:]) {
		return len(text)
	}
	return -1
}

func ctRefStripEmbedded(prompt string) string {
	var sb strings.Builder
	i := 0
	for i < len(prompt) {
		if end := ctEmbeddedAt(prompt, i); end >= 0 {
			i = end
			continue
		}
		sb.WriteByte(prompt[i])
		i++
	}
	return sb.String()
}

func ctRefStripQuoted(prompt string) string {
	var out []string
	fenced := false
	for _, line := range strings.Split(ctRefStripEmbedded(prompt), "\n") {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "```") {
			fenced = !fenced
			continue
		}
		if fenced || strings.HasPrefix(s, ">") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func ctSplitClauses(text string) []string {
	var parts []string
	start := 0
	for i, r := range text {
		if strings.ContainsRune(".!?\n;:", r) {
			end := i + len(string(r))
			parts = append(parts, text[start:end])
			start = end
		}
	}
	return append(parts, text[start:])
}

func ctFirstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

func ctIsQuote(s string) bool { return s == `"` || s == "\u201c" || s == "'" }

func ctRefIsOrder(prompt string) bool {
	for _, clause := range ctSplitClauses(ctRefStripQuoted(prompt)) {
		c := strings.TrimSpace(clause)
		low := strings.ToLower(c)
		low = strings.TrimPrefix(low, "please ")
		if low == "" || ctIsQuote(ctFirstRune(c)) || ctIsQuote(ctFirstRune(low)) {
			continue
		}
		opener := false
		for _, o := range ctOpeners {
			if strings.HasPrefix(low, o) {
				opener = true
			}
		}
		if opener && !strings.HasSuffix(c, "?") && !strings.HasPrefix(low, "never mind") {
			return true
		}
	}
	return false
}

var ctDropRE = regexp.MustCompile(`(?i)\bdrop\s+(?:standing\s+)?orders?\s+(#?[0-9]+(?:\s*(?:,|and|&)\s*#?[0-9]+)*)`)
var ctDigitsRE = regexp.MustCompile(`[0-9]+`)

func ctRefDrops(prompt string) []int {
	m := ctDropRE.FindStringSubmatch(prompt)
	if m == nil {
		return nil
	}
	var out []int
	for _, d := range ctDigitsRE.FindAllString(m[1], -1) {
		n, _ := strconv.Atoi(d)
		out = append(out, n)
	}
	return out
}

// ctClassify is ref_classify: typed, order (nil or string) and the dropped numbers.
func ctRefClassify(prompt string) (typed bool, order *string, drop []int) {
	if !ctRefTyped(prompt) {
		return false, nil, nil
	}
	if dropped := ctRefDrops(prompt); len(dropped) > 0 {
		return true, nil, dropped
	}
	cut := func(s string) *string {
		if r := []rune(s); len(r) > 2000 {
			s = string(r[:2000])
		}
		return &s
	}
	if lead := trimLeftSpace(prompt); strings.HasPrefix(lead, "/order ") {
		return true, cut(strings.TrimSpace(lead[7:])), nil
	}
	if ctRefIsOrder(prompt) {
		return true, cut(strings.TrimSpace(ctRefStripEmbedded(prompt))), nil
	}
	return true, nil, nil
}

var ctUNCRE = regexp.MustCompile(`^//([^/]+)/([^/]+)(/.*)?$`)
var ctDriveRE = regexp.MustCompile(`^([A-Za-z]:)(/.*)?$`)

func ctRefLexical(p string, unc bool) (string, []string) {
	prefix, rest := "", p
	if m := ctUNCRE.FindStringSubmatch(p); unc && m != nil {
		prefix = "//" + m[1] + "/" + m[2]
		rest = m[3]
		if rest == "" {
			rest = "/"
		}
	} else if m := ctDriveRE.FindStringSubmatch(p); m != nil {
		prefix = m[1]
		rest = m[2]
		if rest == "" {
			rest = "/"
		}
	}
	var segs []string
	for _, s := range strings.Split(rest, "/") {
		if s == "" || s == "." {
			continue
		}
		if s == ".." {
			if len(segs) > 0 {
				segs = segs[:len(segs)-1]
			}
			continue
		}
		segs = append(segs, s)
	}
	return prefix, segs
}

var ctMntRE = regexp.MustCompile(`^/mnt/([A-Za-z])(/.*)?$`)
var ctMsysRE = regexp.MustCompile(`^/([A-Za-z])(/.*)?$`)
var ctDriveColonRE = regexp.MustCompile(`^([A-Za-z]):`)

func ctRefPrep(path, plat string) string {
	p := ctSlash(path)
	if plat == "win32" {
		if strings.HasPrefix(p, "//?/UNC/") {
			p = "//" + p[8:]
		} else if strings.HasPrefix(p, "//?/") {
			p = p[4:]
		}
		m := ctMntRE.FindStringSubmatch(p)
		if m == nil {
			m = ctMsysRE.FindStringSubmatch(p)
		}
		if m != nil {
			rest := m[2]
			if rest == "" {
				rest = "/"
			}
			p = m[1] + ":" + rest
		}
		if m := ctDriveColonRE.FindStringSubmatch(p); m != nil {
			p = strings.ToLower(m[1]) + p[1:]
		}
	}
	return p
}

func ctRefNormPath(path, proj, plat string, real bool) (string, error) {
	p := ctRefPrep(path, plat)
	base := ctRefPrep(proj, plat)
	if !(strings.HasPrefix(p, "/") || ctDriveSlashRE.MatchString(p)) {
		p = strings.TrimRight(base, "/") + "/" + p
	}
	unc := plat == "win32" && strings.HasPrefix(p, "//")
	prefix, segs := ctRefLexical(p, unc)
	bprefix, bsegs := ctRefLexical(base, plat == "win32" && strings.HasPrefix(base, "//"))
	clean := func(in []string) []string {
		var out []string
		for _, s := range in {
			s = strings.TrimRight(strings.SplitN(s, ":", 2)[0], ". ")
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	if plat == "win32" {
		segs = clean(segs)
		var b2 []string
		for _, s := range bsegs {
			b2 = append(b2, strings.TrimRight(strings.SplitN(s, ":", 2)[0], ". "))
		}
		bsegs = b2
	}
	fold := func(s string) string {
		if plat == "win32" || plat == "darwin" {
			return strings.ToLower(s)
		}
		return s
	}
	same := fold(prefix) == fold(bprefix) && len(segs) >= len(bsegs)
	if same {
		for i := range bsegs {
			if fold(segs[i]) != fold(bsegs[i]) {
				same = false
			}
		}
	}
	if !same {
		return "", fmt.Errorf("outside the repository")
	}
	rest := segs[len(bsegs):]
	text := "."
	if len(rest) > 0 {
		text = strings.Join(rest, "/")
	}
	if real && !unc {
		target := prefix + "/" + strings.Join(segs, "/")
		if exists(target) {
			if resolved, err := filepath.EvalSymlinks(target); err == nil {
				return ctRefNormPath(resolved, proj, plat, false)
			}
		}
	}
	return text, nil
}

func ctDeepMerge(base, over jm) jm {
	out := DeepCopy(base).(jm)
	for key, value := range over {
		if vm, ok := value.(jm); ok {
			if om, ok := out[key].(jm); ok {
				out[key] = ctDeepMerge(om, vm)
				continue
			}
		}
		out[key] = DeepCopy(value)
	}
	return out
}

func ctRefPolicyDigest(cfg jm) string {
	receipt := cfg["receipt"]
	if rm, ok := receipt.(jm); ok {
		cp := jm{}
		for k, v := range rm {
			if k != "pins" {
				cp[k] = v
			}
		}
		receipt = cp
	}
	get := func(section, key string) any { return ctMap(cfg[section])[key] }
	obj := jm{
		"depth.critical_paths": get("depth", "critical_paths"),
		"gate.rules":           get("gate", "rules"),
		"ladder":               cfg["ladder"],
		"push":                 cfg["push"],
		"receipt":              receipt,
		"verify.commands":      get("verify", "commands"),
	}
	return ctSha(CanonJSON(obj))
}

func ctRefRepoKey(commonDir, plat string) string {
	p := ctSlash(commonDir)
	if plat == "win32" {
		if m := ctDriveColonRE.FindStringSubmatch(p); m != nil {
			p = strings.ToLower(m[1]) + p[1:]
		}
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		p = "/"
	}
	if plat == "win32" || plat == "darwin" {
		p = strings.ToLower(p)
	}
	return ctSha(p)[:16]
}

func ctRefIsProtected(rel string) bool {
	key := rel
	if PlatformFolds() {
		key = strings.ToLower(rel)
	}
	for _, p := range ctPolicyPrefixes {
		if key == p || strings.HasPrefix(key, p+"/") {
			return true
		}
	}
	last := key
	if i := strings.LastIndex(key, "/"); i >= 0 {
		last = key[i+1:]
	}
	for _, pat := range ctEditsProtect {
		target := last
		if strings.Contains(pat, "/") {
			target = key
		}
		if FnmatchCase(target, pat) {
			return true
		}
	}
	return false
}

func ctRefDedupeKey(kind, inputDigest, envDigest string) string {
	return ctSha(kind + "\x00" + inputDigest + "\x00" + envDigest)[:32]
}

// ctRefR3 returns (result, reason, issuer, verified); reason "" is None.
func ctRefR3(hasReceipt bool, verifyOK, bound, payloadOK, submitted bool) (string, string, string, bool) {
	if !hasReceipt {
		if submitted {
			return "pending", "no-receipt", "self", false
		}
		return "not-run", "no-receipt", "self", false
	}
	if !verifyOK {
		return "not-run", "receipt-unverified", "self", false
	}
	if !bound {
		return "not-run", "unbound", "broker", true
	}
	if payloadOK {
		return "pass", "", "broker", true
	}
	return "fail", "run-failed", "broker", true
}

func ctRefPayloadOK(p any) bool {
	m := ctMap(p)
	res := ctMap(m["result"])
	desc := ctMap(m["descendants"])
	ib := ctMap(m["inputBoundary"])
	return res["status"] == any("SUCCEEDED") && ctNumOr(res["exitCode"], -1) == 0 && res["exitCode"] != nil &&
		desc["status"] == any("tree-contained") && ctIn(ib["status"], []string{"intact", "unrequested"})
}

func ctRefR0(verdict jm, head string, dirty bool) (string, string) {
	if dirty {
		return "not-run", "dirty-tree"
	}
	ok := verdict["status"] == any("pass") && verdict["commit"] == any(head)
	if ok {
		for _, s := range ctList(verdict["scans"]) {
			if ctMap(s)["status"] != any("pass") {
				ok = false
			}
		}
	}
	if ok {
		return "pass", ""
	}
	return "fail", ""
}

var ctStatusRE = regexp.MustCompile(`^verified@R([0-3])(?:, ((?:R[0-3] ?)+) not run)?$`)

func ctCheckEvidence(rec jm) ctViol {
	v := ctViol{}
	fields := []string{"id", "task_id", "revision", "tree", "criteria_digest", "policy_digest", "env_digest", "rungs",
		"ts", "freshness_s", "issuer", "issuer_verified", "artifact_hash", "highest_rung", "status", "invalidated_at"}
	for _, key := range fields {
		if _, has := rec[key]; !has {
			v.add("C05-R08", "missing "+key)
		}
	}
	for _, key := range sortedKeys(rec) {
		if !libContains(fields, key) {
			v.add("C05-R08", "unknown field "+key)
		}
	}
	isBool := func(x any) bool { _, ok := x.(bool); return ok }
	typed := []struct {
		key string
		fn  func(any) bool
	}{
		{"id", IsInt},
		{"task_id", func(x any) bool { s, ok := x.(string); return ok && s != "" }},
		{"revision", func(x any) bool { return ctIsHex(x, 0) }},
		{"tree", func(x any) bool { return ctIsHex(x, 0) }},
		{"criteria_digest", func(x any) bool { return ctIsHex(x, 64) }},
		{"policy_digest", func(x any) bool { return ctIsHex(x, 64) }},
		{"env_digest", func(x any) bool { return ctIsHex(x, 64) }},
		{"ts", IsInt}, {"freshness_s", IsInt}, {"issuer_verified", isBool},
		{"artifact_hash", func(x any) bool { return x == nil || ctIsHex(x, 64) }},
		{"highest_rung", func(x any) bool { n := ctNumOr(x, 99); return IsInt(x) && n >= -1 && n <= 3 }},
		{"status", func(x any) bool { _, ok := x.(string); return ok }},
		{"invalidated_at", func(x any) bool { return x == nil || IsInt(x) }},
	}
	for _, t := range typed {
		if val, has := rec[t.key]; has && !t.fn(val) {
			v.add("C05-R08", t.key+" has the wrong type or value")
		}
	}
	rungs, rungsOK := rec["rungs"].(jm)
	if !ctIn(rec["issuer"], ctIssuers) {
		v.add("C05-R01", "issuer "+PyRepr(rec["issuer"]))
	}
	if !rungsOK || !genSliceEq(sortedKeys(rungs), ctRungs) {
		v.add("C05-R01", "rungs keys")
		return v
	}
	rungKeys := []string{"result", "reason", "source", "issuer", "issuer_verified", "receipt_path", "job_id", "started_at", "ended_at"}
	for _, name := range ctRungs {
		r := ctMap(rungs[name])
		for _, key := range rungKeys {
			if _, has := r[key]; !has {
				v.add("C05-R08", name+"."+key+" missing")
			}
		}
		if !ctIn(r["result"], ctResults) {
			v.add("C05-R01", name+".result "+PyRepr(r["result"]))
		}
		if !ctIn(r["source"], ctRungSrcs) || !ctIn(r["issuer"], ctIssuers) {
			v.add("C05-R01", name+" source or issuer")
		}
		if r["result"] == any("pass") && (r["issuer"] == any("self") || r["issuer_verified"] != any(true)) {
			v.add("C05-R12", fmt.Sprintf("%s passes with issuer %s verified=%s", name, PyStr(r["issuer"]), PyStr(r["issuer_verified"])))
		}
		if r["result"] == any("pending") && r["reason"] != any("no-receipt") {
			v.add("C05-R13", name+" pending without no-receipt")
		}
		if r["result"] == any("not-run") && r["issuer_verified"] == any(true) && r["reason"] != any("unbound") {
			v.add("C05-R12", name+" not-run claims a verified issuer")
		}
	}
	top := -1
	for i, name := range ctRungs {
		if ctMap(rungs[name])["result"] == any("pass") {
			top = i
		}
	}
	if !DeepEqual(rec["highest_rung"], int64(top)) {
		v.add("C05-R01", fmt.Sprintf("highest_rung %s but the highest pass is %d", PyRepr(rec["highest_rung"]), top))
	}
	if top >= 0 {
		topRung := ctMap(rungs[ctRungs[top]])
		if !DeepEqual(rec["issuer"], topRung["issuer"]) || !DeepEqual(rec["issuer_verified"], topRung["issuer_verified"]) {
			v.add("C05-R12", "record issuer is not the issuer of the highest proven rung")
		}
		status, _ := rec["status"].(string)
		m := ctStatusRE.FindStringSubmatch(status)
		var listed []string
		if m != nil && m[2] != "" {
			listed = strings.Fields(m[2])
			sort.Strings(listed)
		}
		r1 := ctMap(rungs["R1"])
		r1NA := r1["result"] == any("not-run") && r1["reason"] == any("unavailable")
		waiting := map[string]bool{}
		for _, n := range ctRungs {
			res := ctMap(rungs[n])["result"]
			idx := int(n[1] - '0')
			if (res == any("not-run") || res == any("pending")) && idx != top && !(n == "R1" && r1NA) {
				waiting[n] = true
			}
		}
		switch {
		case m == nil || strconv.Itoa(top) != m[1]:
			v.add("C05-R01", "status text "+PyRepr(rec["status"]))
		case libContains(listed, "R1") && r1NA:
			v.add("C05-R28", "status lists R1 although it is unavailable and not applicable")
		default:
			for _, l := range listed {
				if !waiting[l] {
					v.add("C05-R01", "status lists a rung that has a result")
					break
				}
			}
		}
	}
	return v
}

func ctSatisfies(rec jm, required []string, needVerified bool) bool {
	rungs := ctMap(rec["rungs"])
	for _, name := range required {
		r := ctMap(rungs[name])
		if r["result"] != any("pass") {
			return false
		}
		if needVerified && !Truthy(r["issuer_verified"]) {
			return false
		}
	}
	return true
}

func ctEvidenceValid(rec, current jm, now float64) bool {
	for _, k := range []string{"revision", "tree", "criteria_digest", "policy_digest", "env_digest"} {
		if !DeepEqual(rec[k], current[k]) {
			return false
		}
	}
	return now <= ctNumOr(rec["ts"], 0)+ctNumOr(rec["freshness_s"], 0)
}

func ctRelevantEdit(path string, inputs []string, hasInputs bool, ignore []string) bool {
	for _, pat := range ignore {
		if FnmatchCase(path, pat) {
			return false
		}
	}
	if hasInputs {
		return libContains(inputs, path)
	}
	return true
}

var ctNoStaticClasses = []string{"JOB_GAP", "STOP", "CACHE_MISS"}

func ctCheckAfterFailure(rec jm) ctViol {
	v := ctViol{}
	for _, key := range []string{"type", "repo_key", "kind", "failure_run_id", "failed_commit", "issue", "root_cause", "class", "status"} {
		if _, has := rec[key]; !has {
			v.add("C05-R20", "missing "+key)
		}
	}
	if rec["type"] != any("after_failure") {
		v.add("C05-R20", "type")
	}
	if !IsInt(rec["failure_run_id"]) {
		v.add("C05-R20", "failure_run_id")
	}
	if issue, isStr := rec["issue"].(string); !isStr || !ctIssueRE.MatchString(issue) {
		v.add("C05-R20", "issue reference")
	}
	if cause, isStr := rec["root_cause"].(string); !isStr || len([]rune(cause)) < 1 || len([]rune(cause)) > 2000 {
		v.add("C05-R20", "root_cause length")
	}
	if !ctIn(rec["status"], []string{"open", "accepted", "rejected"}) {
		v.add("C05-R20", "status")
	}
	cls := rec["class"]
	switch cls {
	case any("static"):
		if !Truthy(rec["static_check_id"]) {
			v.add("C05-R20", "static without static_check_id")
		}
	case any("no-static-check"):
		if !ctIn(rec["no_static_class"], ctNoStaticClasses) {
			v.add("C05-R20", "no_static_class")
		}
		if !IsStrList(rec["receipts"]) || len(ctList(rec["receipts"])) == 0 {
			v.add("C05-R20", "receipts")
		}
		fix, isStr := rec["fix_commit"].(string)
		if !isStr || !ctFixRE.MatchString(fix) || rec["fix_commit"] == rec["failed_commit"] {
			v.add("C05-R20", "fix_commit")
		}
	default:
		v.add("C05-R20", "class "+PyRepr(cls))
	}
	return v
}

func ctRunRecordRow(rec jm) jm {
	row := jm{
		"type": rec["type"], "repo_key": rec["repo_key"], "kind": rec["kind"], "run_id": rec["failure_run_id"],
		"commit_sha": rec["failed_commit"], "issue": rec["issue"], "root_cause": rec["root_cause"],
		"class": rec["class"], "static_check_id": rec["static_check_id"],
		"no_static_class": rec["no_static_class"], "fix_commit": rec["fix_commit"],
		"status": rec["status"], "created_at": int64(1764844800),
	}
	if rec["receipts"] != nil {
		row["receipts_json"] = CanonJSON(rec["receipts"])
	}
	return row
}

func ctFlatten(obj jm, prefix string) jm {
	out := jm{}
	for key, value := range obj {
		dotted := prefix + key
		if vm, ok := value.(jm); ok && !libContains(ctLeafObjects, dotted) && len(vm) > 0 {
			for k, v := range ctFlatten(vm, dotted+".") {
				out[k] = v
			}
		} else {
			out[dotted] = value
		}
	}
	return out
}

func ctTypeOK(tag string, value any) bool {
	switch tag {
	case "bool":
		_, ok := value.(bool)
		return ok
	case "int":
		return IsInt(value)
	case "num":
		return IsNum(value)
	case "str":
		_, ok := value.(string)
		return ok
	case "str?":
		_, ok := value.(string)
		return value == nil || ok
	case "list":
		_, ok := value.(jl)
		return ok
	case "liststr":
		return IsStrList(value)
	case "liststr?":
		return value == nil || IsStrList(value)
	case "obj?":
		_, ok := value.(jm)
		return value == nil || ok
	}
	if strings.HasPrefix(tag, "enum:") {
		s, ok := value.(string)
		return ok && libContains(strings.Split(tag[5:], "|"), s)
	}
	return false
}

var ctPlaceholderRE = regexp.MustCompile(`\{[a-z_]+\}`)

func ctCheckConfig(cfg jm) ctViol {
	v := ctViol{}
	schema := ctSchemaKeys()
	flat := ctFlatten(cfg, "")
	for _, key := range sortedKeys(flat) {
		value := flat[key]
		_, known := schema[key]
		switch {
		case strings.Contains(strings.ToLower(key), "rerun"):
			v.add("C08-R03", "rerun waiver key "+key)
		case libContains(ctRemovedKeys, key) || ctHasRemovedPrefix(key):
			v.add("C08-R03", "removed key "+key)
		case !known:
			if vm, ok := value.(jm); ok && len(vm) == 0 && ctHasSchemaPrefix(schema, key+".") {
				continue
			}
			v.add("C08-R02", "unknown key "+key)
		case !ctTypeOK(schema[key].tag, value):
			v.add("C08-R02", key+" has the wrong type or value")
		}
	}
	if strings.Contains(strings.ToLower(CanonJSON(cfg)), "rerun") {
		v.add("C08-R03", "rerun appears in the config")
	}
	get := func(k string) any {
		if val, ok := flat[k]; ok {
			return val
		}
		return schema[k].def
	}
	if get("ladder.mode") == any("managed") {
		if get("ladder.R0.source") != any("verdict") || !Truthy(get("ladder.R0.verdict_file")) {
			v.add("C08-R04", "managed needs R0 verdict with a verdict_file")
		}
		if get("ladder.R2.source") != any("receipt") || get("ladder.R3.source") != any("receipt") {
			v.add("C08-R04", "managed needs receipt sources for R2 and R3")
		}
		if get("verify.autodetect") != any(false) {
			v.add("C08-R04", "managed has autodetect off")
		}
	}
	if cmd := get("receipt.verify_cmd"); cmd != nil {
		strs := libStrs(cmd)
		used := ctPlaceholderRE.FindAllString(strings.Join(strs, " "), -1)
		var unknown []string
		seen := map[string]bool{}
		for _, u := range used {
			if !libContains(ctPlaceholds, u) && !seen[u] {
				seen[u] = true
				unknown = append(unknown, u)
			}
		}
		sort.Strings(unknown)
		if len(unknown) > 0 {
			v.add("C08-R05", "unknown placeholders "+PyRepr(unknown))
		}
		if len(strs) > 0 && strs[0] != "rustright" {
			v.add("C08-R05", "verify_cmd does not run rustright")
		}
	}
	if get("run_halt.scope") != any("repo_kind") {
		v.add("C08-R07", "run_halt.scope")
	}
	if !ctIn(get("run_halt.enforced_by"), []string{"legion", "check-app"}) {
		v.add("C08-R08", "run_halt.enforced_by")
	}
	if !ctIn(get("signer.mode"), []string{"unsigned", "signed"}) {
		v.add("C08-R09", "signer.mode")
	}
	if pins, ok := get("receipt.pins").(jm); ok {
		allStr := true
		for _, x := range pins {
			if s, isStr := x.(string); !isStr || s == "" {
				allStr = false
			}
		}
		if !ctKeysAre(pins, "public_key", "key_id", "host", "broker_digest") || !allStr {
			v.add("C08-R05", "pins keys")
		} else {
			raw, err := hex.DecodeString(ctStr(pins["public_key"]))
			sum := sha256.Sum256(raw)
			if !ctIsHex(pins["public_key"], 0) || !ctIsHex(pins["broker_digest"], 0) || err != nil || pins["key_id"] != any(hex.EncodeToString(sum[:])) {
				v.add("C05-R12", "key_id is not the sha256 of the public key")
			}
		}
	}
	return v
}

func ctHasRemovedPrefix(key string) bool {
	for _, r := range ctRemovedKeys {
		if strings.HasPrefix(key, r+".") {
			return true
		}
	}
	return false
}

func ctHasSchemaPrefix(schema map[string]ctSchemaEntry, prefix string) bool {
	for k := range schema {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func ctDefaultCfg() jm {
	cfg := jm{}
	for _, e := range ctSchema {
		node := cfg
		parts := strings.Split(e.key, ".")
		for _, part := range parts[:len(parts)-1] {
			child, ok := node[part].(jm)
			if !ok {
				child = jm{}
				node[part] = child
			}
			node = child
		}
		node[parts[len(parts)-1]] = DeepCopy(e.def)
	}
	return cfg
}
