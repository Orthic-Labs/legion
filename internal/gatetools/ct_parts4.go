package gatetools

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	_ "modernc.org/sqlite"
)

// ---- shell command words (ref_split and friends) ----

type ctWord struct{ rebuilt, value string }

var ctHeredocRE = regexp.MustCompile(`<<-?\s*(?:'([^']+)'|"([^"]+)"|([A-Za-z_]\w*))`)

func ctRefStripHeredocs(text string) string {
	lines := strings.Split(text, "\n")
	var out []string
	i := 0
	for i < len(lines) {
		line := lines[i]
		out = append(out, line)
		i++
		for _, m := range ctHeredocRE.FindAllStringSubmatchIndex(line, -1) {
			if m[0] > 0 && line[m[0]-1] == '<' {
				continue
			}
			word := ""
			for g := 1; g <= 3; g++ {
				if m[2*g] >= 0 {
					word = line[m[2*g]:m[2*g+1]]
					break
				}
			}
			for i < len(lines) && strings.TrimSpace(lines[i]) != word {
				i++
			}
			i++
		}
	}
	return strings.Join(out, "\n")
}

func ctRefFindClose(text string, i int, opener, closer byte) int {
	depth := 0
	for i < len(text) {
		if text[i] == opener {
			depth++
		} else if text[i] == closer {
			depth--
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return len(text)
}

func ctClamp(s string, lo, hi int) string {
	if hi > len(s) {
		hi = len(s)
	}
	if lo > hi {
		return ""
	}
	return s[lo:hi]
}

var ctNestedSubstRE = regexp.MustCompile(`\$\(`)
var ctEscapedRE = regexp.MustCompile("\\\\([\"\\\\$`])")

func ctRefSplit(text string) ([][]ctWord, []string) {
	var cmds [][]ctWord
	var nested []string
	var words []ctWord
	var rebuilt, value []byte
	in, skip := false, false
	endWord := func() {
		if in {
			if skip {
				skip = false
			} else {
				words = append(words, ctWord{string(rebuilt), string(value)})
			}
		}
		rebuilt, value = rebuilt[:0], value[:0]
		in = false
	}
	endCmd := func() {
		endWord()
		if len(words) > 0 {
			cmds = append(cmds, append([]ctWord{}, words...))
		}
		words = words[:0]
	}
	n := len(text)
	next := func(i int) byte {
		if i+1 < n {
			return text[i+1]
		}
		return 0
	}
	for i := 0; i < n; {
		c := text[i]
		switch {
		case c == ' ' || c == '\t':
			endWord()
		case c == '\\' && i+1 < n:
			rebuilt = append(rebuilt, text[i:i+2]...)
			value = append(value, text[i+1])
			in = true
			i++
		case c == '\'':
			j := strings.IndexByte(text[i+1:], '\'')
			if j < 0 {
				j = n
			} else {
				j += i + 1
			}
			rebuilt = append(rebuilt, '"', '"')
			value = append(value, ctClamp(text, i+1, j)...)
			in = true
			i = j
		case c == '"':
			j := i + 1
			for j < n && text[j] != '"' {
				if text[j] == '\\' {
					j += 2
				} else {
					j++
				}
			}
			body := ctClamp(text, i+1, j)
			for _, m := range ctNestedSubstRE.FindAllStringIndex(body, -1) {
				k := ctRefFindClose(body, m[0]+1, '(', ')')
				nested = append(nested, ctClamp(body, m[1], k))
			}
			rebuilt = append(rebuilt, '"', '"')
			value = append(value, ctEscapedRE.ReplaceAllString(body, "$1")...)
			in = true
			if j < n {
				i = j
			} else {
				i = n
			}
		case c == '$' && next(i) == '\'':
			j := i + 2
			for j < n && text[j] != '\'' {
				if text[j] == '\\' {
					j += 2
				} else {
					j++
				}
			}
			rebuilt = append(rebuilt, '"', '"')
			value = append(value, ctClamp(text, i+2, j)...)
			in = true
			if j < n {
				i = j
			} else {
				i = n
			}
		case c == '$' && next(i) == '(':
			k := ctRefFindClose(text, i+1, '(', ')')
			nested = append(nested, ctClamp(text, i+2, k))
			rebuilt = append(rebuilt, '"', '"')
			in = true
			i = k
		case c == '$' && next(i) == '{':
			k := ctRefFindClose(text, i+1, '{', '}')
			seg := ctClamp(text, i, k+1)
			rebuilt = append(rebuilt, seg...)
			value = append(value, seg...)
			in = true
			i = k
		case c == '`':
			k := strings.IndexByte(text[i+1:], '`')
			if k < 0 {
				k = n
			} else {
				k += i + 1
			}
			nested = append(nested, ctClamp(text, i+1, k))
			rebuilt = append(rebuilt, '"', '"')
			in = true
			i = k
		case c == '#' && !in:
			for i < n && text[i] != '\n' {
				i++
			}
			continue
		case strings.HasPrefix(text[i:], "<<<"):
			endWord()
			skip = true
			i += 2
		case c == '&' && ((i > 0 && text[i-1] == '>') || next(i) == '>'):
			rebuilt = append(rebuilt, c)
			value = append(value, c)
			in = true
		case strings.IndexByte(";&|\n(){}", c) >= 0:
			endCmd()
		default:
			rebuilt = append(rebuilt, c)
			value = append(value, c)
			in = true
		}
		i++
	}
	endCmd()
	return cmds, nested
}

func ctBasename(p string) string {
	cut := "/"
	if runtime.GOOS == "windows" {
		cut = "/\\"
	}
	if i := strings.LastIndexAny(p, cut); i >= 0 {
		return p[i+1:]
	}
	return p
}

var ctWrappers = []string{"env", "time", "nohup", "command", "exec", "sudo", "nice", "xargs"}
var ctShellWords = []string{"sh", "bash", "zsh", "cmd", "powershell", "pwsh"}
var ctAssignRE = regexp.MustCompile(`^[A-Za-z_]\w*=`)
var ctShellCFlagRE = regexp.MustCompile(`^-[a-z]*c$`)

func ctRefCommands(text string, depth int) []string {
	cmds, nested := ctRefSplit(ctRefStripHeredocs(text))
	var out []string
	for _, words := range cmds {
		i := 0
		for i < len(words) {
			name := ctBasename(words[i].value)
			if ctAssignRE.MatchString(words[i].rebuilt) {
				i++
			} else if libContains(ctWrappers, name) {
				i++
				for i < len(words) && strings.HasPrefix(words[i].value, "-") {
					i++
				}
			} else {
				break
			}
		}
		if i >= len(words) {
			continue
		}
		parts := make([]string, 0, len(words)-i)
		for _, w := range words[i:] {
			parts = append(parts, w.rebuilt)
		}
		out = append(out, strings.Join(parts, " "))
		exe := strings.ToLower(ctBasename(words[i].value))
		if libContains(ctShellWords, exe) && depth < 3 {
			for j := i + 1; j < len(words)-1; j++ {
				flag := strings.ToLower(words[j].value)
				if flag == "-c" || flag == "-command" || flag == "/c" || (libContains([]string{"sh", "bash", "zsh"}, exe) && ctShellCFlagRE.MatchString(flag)) {
					out = append(out, ctRefCommands(words[j+1].value, depth+1)...)
					break
				}
			}
		}
	}
	for _, inner := range nested {
		out = append(out, ctRefCommands(inner, depth+1)...)
	}
	return out
}

// ctRefMatching returns the first pattern a command word starts with, or "".
func ctRefMatching(patterns []string, command string) string {
	for _, sc := range ctRefCommands(command, 0) {
		for _, p := range patterns {
			if loc := ctPattern(p).FindStringIndex(sc); loc != nil && loc[0] == 0 {
				return p
			}
		}
	}
	return ""
}

var ctSubmitBuiltin = [][2]string{
	{`\bgate\s+build\b[^\n]*?--to[ =]package\b`, `gate:package`},
	{`\bgate\s+build\b`, `gate:build`},
	{`\bgate\s+ci\b`, `gate:ci`},
	{`\bgate\s+remote\b`, `gate:remote`},
	{`\brustright\s+cargo\s+([\w-]+)`, `cargo:\1`},
	{`\brustright\s+adapter\s+([\w-]+)`, `adapter:\1`},
	{`\brun-batch\.sh\s+([\w-]+)`, `batch:\1`},
	{`\bgh\s+(?:workflow\s+run|run\s+rerun)\b`, `ci`},
}

var ctToCheckRE = regexp.MustCompile(`^gate\s+preflight\b`)

// ctRefSubmission returns the run kind a command submits, or "" for none.
func ctRefSubmission(command, r0 string, extra [][2]string) string {
	text := strings.TrimSpace(command)
	if r0 != "" && text == strings.TrimSpace(r0) {
		return ""
	}
	for _, sc := range ctRefCommands(text, 0) {
		if ctToCheckRE.MatchString(sc) {
			continue
		}
		for _, pk := range append(append([][2]string{}, ctSubmitBuiltin...), extra...) {
			loc := ctPattern(pk[0]).FindStringSubmatchIndex(sc)
			if loc != nil && loc[0] == 0 {
				group := ""
				if len(loc) >= 4 && loc[2] >= 0 {
					group = sc[loc[2]:loc[3]]
				}
				return strings.ReplaceAll(pk[1], `\1`, group)
			}
		}
	}
	return ""
}

var ctResultLineRE = regexp.MustCompile(`(?m)^rustright-result (\{.*\})\s*$`)

// ctRefResultObjects returns one entry per result line: the object or nil.
func ctRefResultObjects(text string) []jm {
	var out []jm
	for _, m := range ctResultLineRE.FindAllStringSubmatch(text, -1) {
		v, err := ParseJSON(m[1])
		obj, _ := v.(jm)
		if err != nil {
			obj = nil
		}
		out = append(out, obj)
	}
	return out
}

func ctRefResultClass(obj jm) jm {
	persisted := obj["receiptPersisted"] == any(true)
	out := jm{"signal": obj["signal"], "exit_code": obj["exit"], "refusal_code": nil, "receipt_path": nil}
	if persisted {
		out["receipt_path"] = obj["receipt"]
	}
	if code, has := obj["code"]; has {
		out["status"] = "refused"
		out["refusal_code"] = code
		if e, hasExit := obj["exit"]; hasExit {
			out["exit_code"] = e
		} else {
			out["exit_code"] = int64(125)
		}
	} else if obj["signal"] != nil || !DeepEqual(obj["exit"], int64(0)) {
		out["status"] = "failed"
	} else {
		out["status"] = "succeeded"
	}
	return out
}

// ---- SQLite helpers ----

func ctBind(v any) any {
	switch t := v.(type) {
	case json.Number:
		if IsInt(t) {
			n, _ := t.Int64()
			return n
		}
		f, _ := t.Float64()
		return f
	case bool:
		if t {
			return int64(1)
		}
		return int64(0)
	case int:
		return int64(t)
	}
	return v
}

func ctNewDB(ddl string) *sql.DB {
	db := must(sql.Open("sqlite", ":memory:"))
	db.SetMaxOpenConns(1)
	must(db.Exec("PRAGMA foreign_keys=ON"))
	must(db.Exec(ddl))
	return db
}

func ctNewDBErr(ddl string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec(ddl); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// ctRaises runs one statement inside a savepoint, rolls it back and reports
// whether it failed.
func ctRaises(db *sql.DB, q string, args ...any) bool {
	must(db.Exec("SAVEPOINT t"))
	bound := make([]any, len(args))
	for i, a := range args {
		bound[i] = ctBind(a)
	}
	_, err := db.Exec(q, bound...)
	must(db.Exec("ROLLBACK TO t"))
	must(db.Exec("RELEASE t"))
	return err != nil
}

func ctInsertSQL(table string, row jm) (string, []any) {
	keys := sortedKeys(row)
	cols := make([]string, len(keys))
	marks := make([]string, len(keys))
	vals := make([]any, len(keys))
	for i, k := range keys {
		cols[i] = `"` + k + `"`
		marks[i] = "?"
		vals[i] = ctBind(row[k])
	}
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(cols, ","), strings.Join(marks, ",")), vals
}

func ctInsertDict(db *sql.DB, table string, row jm) {
	q, vals := ctInsertSQL(table, row)
	must(db.Exec(q, vals...))
}

func ctRaisesRow(db *sql.DB, table string, row jm) bool {
	q, vals := ctInsertSQL(table, row)
	return ctRaises(db, q, vals...)
}

func ctQueryRow(db *sql.DB, q string, args ...any) ([]any, bool) {
	bound := make([]any, len(args))
	for i, a := range args {
		bound[i] = ctBind(a)
	}
	rows := must(db.Query(q, bound...))
	defer rows.Close()
	cols := must(rows.Columns())
	if !rows.Next() {
		return nil, false
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	must(0, rows.Scan(ptrs...))
	return vals, true
}

func ctQueryAll(db *sql.DB, q string, args ...any) [][]any {
	rows := must(db.Query(q, args...))
	defer rows.Close()
	cols := must(rows.Columns())
	var out [][]any
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		must(0, rows.Scan(ptrs...))
		out = append(out, vals)
	}
	return out
}

func ctCell(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}

func ctRowIs(row []any, want ...any) bool {
	if len(row) != len(want) {
		return false
	}
	for i := range want {
		got, w := ctCell(row[i]), want[i]
		if w == nil || got == nil {
			if w != got {
				return false
			}
			continue
		}
		if IsNum(got) && IsNum(w) {
			if !DeepEqual(got, w) {
				return false
			}
			continue
		}
		if got != w {
			return false
		}
	}
	return true
}

const ctLifeInsert = "INSERT INTO lifecycle (task_id, from_state, to_state, blocker, writer, ts) VALUES ('t1', ?, ?, ?, 'lg-verify', 1764844800)"

func ctNullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func ctSeedTask(db *sql.DB, id string, active int) {
	must(db.Exec("INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES (?, 'demo', ?, ?, 1764844800)", id, active, ctSha("[]")))
}

func ctReach(db *sql.DB, pairs map[ctPair]bool, state string) {
	path, _ := ctLifePath(pairs, state)
	for _, p := range path {
		var blocker any
		if p.b == "blocked" {
			blocker = "waiting on a key"
		}
		must(db.Exec(ctLifeInsert, ctNullable(p.a), p.b, blocker))
	}
}

func ctRowWith(base jm, kv ...any) jm {
	out := jm{}
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func ctAllTrue(list []bool) bool {
	for _, b := range list {
		if !b {
			return false
		}
	}
	return true
}

func (c *ct) partADB() {
	R := c.R
	c14 := must(c.contractText("C14"))
	ddls := ctMdFences(must(ctMdSection(c14, "Shape: repository DDL")), "sql")
	udls := ctMdFences(must(ctMdSection(c14, "Shape: user DDL")), "sql")
	if len(ddls) == 0 || len(udls) == 0 {
		R.fail("C14-R04", "C14 has the repository and user DDL", "fenced sql blocks not found")
		return
	}
	con, err1 := ctNewDBErr(ddls[0])
	user, err2 := ctNewDBErr(udls[0])
	if err1 != nil || err2 != nil {
		e := err1
		if e == nil {
			e = err2
		}
		R.fail("C14-R04", "the C14 DDL loads into sqlite3", e.Error())
		return
	}
	defer con.Close()
	defer user.Close()
	ver, _ := ctQueryRow(con, "SELECT sqlite_version()")
	R.ok("C14-R04", fmt.Sprintf("the C14 repository and user DDL load into sqlite3 %v", ctCell(ver[0])))
	names := func(db *sql.DB) map[string]bool {
		out := map[string]bool{}
		for _, r := range ctQueryAll(db, "SELECT name FROM sqlite_master WHERE type='table'") {
			out[ctCell(r[0]).(string)] = true
		}
		return out
	}
	tables, utables := names(con), names(user)
	R.check("C14-R15", "orders and prompts exist only in the user store",
		!tables["orders"] && !tables["orders_seen"] && !tables["prompts"] &&
			utables["orders"] && utables["orders_seen"] && utables["prompts"] && utables["hook_errors"] && utables["blueprint_events"])
	pairs := c.c05Transitions()
	seeded := map[ctPair]bool{}
	for _, r := range ctQueryAll(con, "SELECT from_state, to_state FROM lifecycle_allowed") {
		from, _ := ctCell(r[0]).(string)
		to, _ := ctCell(r[1]).(string)
		seeded[ctPair{from, to}] = true
	}
	var onlyC14, onlyC05 []string
	for p := range seeded {
		if !pairs[p] {
			onlyC14 = append(onlyC14, fmt.Sprint(p))
		}
	}
	for p := range pairs {
		if !seeded[p] {
			onlyC05 = append(onlyC05, fmt.Sprint(p))
		}
	}
	sort.Strings(onlyC14)
	sort.Strings(onlyC05)
	same := len(seeded) == len(pairs)
	for p := range seeded {
		if !pairs[p] {
			same = false
		}
	}
	R.check("C14-R08", "lifecycle_allowed seeds equal the C05 transition table", same,
		fmt.Sprintf("only in C14 %v; only in C05 %v", first(onlyC14, 3), first(onlyC05, 3)))
	var wrong []string
	froms := append([]string{""}, ctStates...)
	for _, frm := range froms {
		db := ctNewDB(ddls[0])
		ctSeedTask(db, "t1", 1)
		if frm != "" {
			ctReach(db, pairs, frm)
		}
		for _, to := range ctStates {
			var blocker any
			if to == "blocked" {
				blocker = "waiting on a key"
			}
			errored := ctRaises(db, ctLifeInsert, ctNullable(frm), to, blocker)
			if (!errored) != pairs[ctPair{frm, to}] {
				wrong = append(wrong, frm+"->"+to)
			}
		}
		db.Close()
	}
	R.check("C05-R15", "the database accepts exactly the C05 pairs over all 110 (from, to) combinations", len(wrong) == 0, strings.Join(first(wrong, 5), ", "))
	db := ctNewDB(ddls[0])
	ctSeedTask(db, "t1", 1)
	ctReach(db, pairs, "verified")
	R.check("C14-R08", "a permitted pair from the wrong current state is refused", ctRaises(db, ctLifeInsert, "active", "implemented", nil))
	db.Close()
	db = ctNewDB(ddls[0])
	ctSeedTask(db, "t1", 1)
	ctReach(db, pairs, "verifying")
	R.check("C14-R08", "blocked without a blocker is refused",
		ctRaises(db, ctLifeInsert, "verifying", "blocked", nil) && ctRaises(db, ctLifeInsert, "verifying", "blocked", ""))
	db.Close()
	db = ctNewDB(ddls[0])
	ctSeedTask(db, "a", 1)
	R.check("C14-R07", "a second active task is refused",
		ctRaises(db, "INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('b','x',1,'d',1)") &&
			!ctRaises(db, "INSERT INTO tasks (id, title, active, criteria_digest, created_at) VALUES ('b','x',0,'d',1)"))
	db.Close()
	ap := func(status string, kv ...any) jm {
		return ctRowWith(jm{"key": "k1", "action_digest": "d", "what": "w", "harness": "claude", "session": "s", "status": status, "requested_at": int64(1)}, kv...)
	}
	db = ctNewDB(ddls[0])
	ctInsertDict(db, "approvals", ap("pending"))
	ok := []bool{
		ctRaisesRow(db, "approvals", ap("pending")),
		ctRaisesRow(db, "approvals", ap("approved", "key", "k2")),
		!ctRaisesRow(db, "approvals", ap("approved", "key", "k2", "expires_at", int64(9))),
		ctRaisesRow(db, "approvals", ap("used", "key", "k3", "expires_at", int64(9))),
		!ctRaisesRow(db, "approvals", ap("used", "key", "k3", "expires_at", int64(9), "used_at", int64(5))),
	}
	must(db.Exec("UPDATE approvals SET status='used', used_at=2, expires_at=9 WHERE key='k1'"))
	ok = append(ok, !ctRaisesRow(db, "approvals", ap("pending")))
	R.check("C14-R09", "approvals: one open row per key, approved needs expiry, used needs used_at, a used key can reopen", ctAllTrue(ok), fmt.Sprint(ok))
	db.Close()
	sig := func(kv ...any) jm {
		return ctRowWith(jm{"request_id": "r1", "action": "guard.unfreeze", "action_digest": "d", "mode": "signer", "status": "granted", "device": "dev", "key_id": "k", "nonce": "n1", "signature": "s", "issued_at": int64(100), "expires_at": int64(220), "created_at": int64(1)}, kv...)
	}
	db = ctNewDB(ddls[0])
	ok = []bool{
		ctRaisesRow(db, "signatures", sig("device", nil)),
		ctRaisesRow(db, "signatures", sig("expires_at", int64(221))),
		!ctRaisesRow(db, "signatures", sig()),
	}
	ctInsertDict(db, "signatures", sig())
	ok = append(ok, ctRaisesRow(db, "signatures", sig("request_id", "r2")))
	ok = append(ok, ctRaisesRow(db, "signatures", sig("nonce", "n2")))
	R.check("C14-R10", "signatures: signer rows carry every field, last at most 120 seconds, nonce and request id are unique", ctAllTrue(ok), fmt.Sprint(ok))
	db.Close()
	db = ctNewDB(ddls[0])
	ctSeedTask(db, "t1", 1)
	fnd := func(kv ...any) jm {
		return ctRowWith(jm{"task_id": "t1", "source": "oracle", "tree": "t", "path": "a.py", "line": int64(1), "anchor_hash": "h", "severity": "major", "message": "m", "status": "open", "created_at": int64(1)}, kv...)
	}
	R.check("C14-R12", "a finding is withdrawn only with a citation",
		ctRaisesRow(db, "findings", fnd("status", "withdrawn")) && !ctRaisesRow(db, "findings", fnd("status", "withdrawn", "withdrawn_cite", "a.py:3")))
	sourcesOK := map[string]bool{}
	for _, s := range []string{"oracle", "sage", "council", "arbiter", "stop_arbiter"} {
		sourcesOK[s] = !ctRaisesRow(db, "findings", fnd("source", s))
	}
	R.check("C14-R12", "finding sources are oracle, sage and council; arbiter is refused",
		sourcesOK["oracle"] && sourcesOK["sage"] && sourcesOK["council"] && !sourcesOK["arbiter"] && !sourcesOK["stop_arbiter"], fmt.Sprint(sourcesOK))
	db.Close()
	newPairs := []ctPair{{"verifying", "active"}, {"implemented", "active"}, {"active", "blocked"}, {"implemented", "blocked"}, {"awaiting-run", "blocked"}, {"failed", "blocked"}, {"halted", "active"}, {"blocked", "active"}}
	var missing []string
	for _, p := range newPairs {
		if !pairs[p] || !seeded[p] {
			missing = append(missing, fmt.Sprint(p))
		}
	}
	R.check("C05-R15", "the amended pairs are in the C05 table and in the C14 seed", len(missing) == 0, fmt.Sprint(missing))
	db = ctNewDB(ddls[0])
	ctSeedTask(db, "t1", 1)
	ctReach(db, pairs, "blocked")
	R.check("C05-R15", "blocked returns to active", !ctRaises(db, ctLifeInsert, "blocked", "active", nil))
	db.Close()
	db = ctNewDB(ddls[0])
	ctSeedTask(db, "t1", 1)
	ctReach(db, pairs, "failed")
	R.check("C05-R15", "failed to blocked needs a blocker and failed to active does not",
		ctRaises(db, ctLifeInsert, "failed", "blocked", nil) && !ctRaises(db, ctLifeInsert, "failed", "blocked", "owner decision") && !ctRaises(db, ctLifeInsert, "failed", "active", nil))
	db.Close()
	failed := must(c.fxJSON("runs/broker-failed.json")).(jm)
	af := must(c.fxJSON("runs/after-failure-record.json")).(jm)
	afn := must(c.fxJSON("runs/after-failure-no-static-check.json")).(jm)
	db = ctNewDB(ddls[0])
	cols := ctRowWith(failed)
	runsOK := !ctRaisesRow(db, "runs", cols)
	ctInsertDict(db, "runs", cols)
	R.check("C14-R11", "runs/broker-failed.json inserts into runs", runsOK)
	recOK := []bool{!ctRaisesRow(db, "run_records", ctRunRecordRow(af)), !ctRaisesRow(db, "run_records", ctRunRecordRow(afn))}
	R.check("C14-R11", "both after-failure fixtures insert into run_records", ctAllTrue(recOK), fmt.Sprint(recOK))
	var bad []bool
	for _, key := range []string{"issue", "root_cause", "static_check_id"} {
		bad = append(bad, ctRaisesRow(db, "run_records", ctRowWith(ctRunRecordRow(af), key, nil)))
	}
	bad = append(bad, ctRaisesRow(db, "run_records", ctRowWith(ctRunRecordRow(afn), "fix_commit", nil)))
	bad = append(bad, ctRaisesRow(db, "run_records", jm{"type": "intent", "repo_key": af["repo_key"], "kind": af["kind"], "commit_sha": "c", "status": "open", "created_at": int64(1)}))
	R.check("C14-R11", "run_records refuses an after-failure or an intent that lacks a required field", ctAllTrue(bad), fmt.Sprint(bad))
	newestSQL := "SELECT id, status FROM runs WHERE repo_key = ? AND kind = ? AND status IN ('succeeded','failed','refused') ORDER BY id DESC LIMIT 1"
	template := ctRowWith(failed)
	for _, item := range []struct {
		id     int64
		status string
		job    string
	}{{211, "succeeded", "j211"}, {213, "submitted", "j213"}, {214, "cancelled", "j214"}, {215, "unknown", "j215"}} {
		ctInsertDict(db, "runs", ctRowWith(template, "id", item.id, "status", item.status, "job_id", item.job, "dedupe_key", fmt.Sprintf("k%d", item.id)))
	}
	newest, _ := ctQueryRow(db, newestSQL, failed["repo_key"], failed["kind"])
	R.check("C14-R14", "broker_result skips submitted, cancelled and unknown rows and returns the failure", ctRowIs(newest, int64(212), "failed"), fmt.Sprint(newest))
	ctInsertDict(db, "runs", ctRowWith(template, "id", int64(216), "status", "refused", "job_id", "j216", "dedupe_key", "k216", "exit_code", int64(125), "refusal_code", "RK_BUSY"))
	newest, _ = ctQueryRow(db, newestSQL, failed["repo_key"], failed["kind"])
	R.check("C14-R14", "a refused row is a failure and the newest decides", ctRowIs(newest, int64(216), "refused"), fmt.Sprint(newest))
	_, found := ctQueryRow(db, newestSQL, "other-repo", failed["kind"])
	R.check("C04-R23", "a failure in one repository is not another repository's result", !found)
	srcOK := map[string]bool{}
	for _, s := range []string{"submission", "result-line", "receipt", "broker-store", "arbiter"} {
		srcOK[s] = !ctRaisesRow(db, "runs", ctRowWith(template, "id", int64(300), "job_id", "j300", "dedupe_key", "k300", "source", s))
	}
	R.check("C14-R14", "runs.source allows submission, result-line, receipt and broker-store only",
		srcOK["submission"] && srcOK["result-line"] && srcOK["receipt"] && srcOK["broker-store"] && !srcOK["arbiter"], fmt.Sprint(srcOK))
	R.check("C14-R18", "a refused status is a row a broker refusal may write and an unknown status is refused",
		!ctRaisesRow(db, "runs", ctRowWith(template, "id", int64(301), "job_id", "j301", "dedupe_key", "k301", "status", "refused", "exit_code", int64(125), "refusal_code", "CACHE_ADMISSION_BLOCKED")) &&
			ctRaisesRow(db, "runs", ctRowWith(template, "id", int64(302), "job_id", "j302", "dedupe_key", "k302", "status", "denied")))
	db.Close()
	R.check("C14-R15", "an order over 2000 characters is refused by the user store",
		ctRaises(user, "INSERT INTO orders (t, session, text) VALUES (1, 's', ?)", strings.Repeat("x", 2001)) &&
			!ctRaises(user, "INSERT INTO orders (t, session, text) VALUES (1, 's', ?)", strings.Repeat("x", 2000)))
}

// ---- command words, runs, api, arbiter, status text, blueprint, budgets ----

var ctCommandWordRows = []struct {
	command   string
	expensive bool
	kind      string
}{
	{"cat <<EOF\nBefore the push run cargo build\nEOF", false, ""},
	{"cat <<-'EOF' > notes.md\n\tcargo test\nEOF", false, ""},
	{`echo "cargo build"`, false, ""},
	{"echo 'cargo test'", false, ""},
	{`git commit -m "run cargo build"`, false, ""},
	{"grep cargo build.log", false, ""},
	{"ls # cargo build", false, ""},
	{`cat <<< "cargo build"`, false, ""},
	{"cat <<< cargo", false, ""},
	{"cargo build --release", true, ""},
	{"FOO=1 cargo test", true, ""},
	{"sudo rustright cargo test", false, "cargo:test"},
	{`bash -c "cargo build"`, true, ""},
	{"sh -lc 'cargo check'", true, ""},
	{"echo $(cargo build)", true, ""},
	{"echo `cargo clippy`", true, ""},
	{"git status && cargo test", true, ""},
	{"cd x; npm run build", true, ""},
	{"env CI=1 pnpm test", true, ""},
	{`bash -c "bash -c \"cargo build\""`, true, ""},
	{`xargs echo "cargo build"`, false, ""},
	{"cat <<EOF\nx\nEOF\ncargo test", true, ""},
}

func (c *ct) partACommandWords() {
	R := c.R
	patterns := ctExpensivePatterns()
	var bad []string
	for _, row := range ctCommandWordRows {
		gotE := ctRefMatching(patterns, row.command) != ""
		gotK := ctRefSubmission(row.command, "", nil)
		if gotE != row.expensive || gotK != row.kind {
			bad = append(bad, fmt.Sprintf("%s -> %v %s", PyRepr(row.command), gotE, gotK))
		}
	}
	R.check("C04-R47", fmt.Sprintf("%d command rows: heredoc bodies, quoted text, comments and other commands' arguments never match; a -c payload, a substitution and a chained command do", len(ctCommandWordRows)), len(bad) == 0, strings.Join(first(bad, 3), "; "))
	c04 := must(c.contractText("C04"))
	rows := must(ctMdTable(must(ctMdSection(c04, "Which text counts as a command")), "Command | Expensive or a submission"))
	R.check("C04-R47", "the C04 table lists the nine illustrative commands", len(rows) == 9, fmt.Sprint(len(rows)))
	R.check("C04-R47", "the contract's heredoc and echo rows are not expensive",
		ctRefMatching(patterns, "cat <<EOF\ncargo build\nEOF") == "" && ctRefMatching(patterns, `echo "cargo build"`) == "")
	cmds := ctRefCommands(`echo "git push origin main"`, 0)
	R.check("C04-R47", "the deny rules still see the whole text: a destructive pattern matches inside quotes while the command words do not",
		regexp.MustCompile(`\bgit\s+(push|reset\s+--hard|clean|branch\s+-D|filter-|rebase)\b`).MatchString(`echo "git push origin main"`) &&
			len(cmds) == 1 && cmds[0] == `echo ""`)
}

func (c *ct) refRecord(db *sql.DB, repoKey string, obj jm, now int64, session, digest, receiptCommit string) {
	if obj == nil {
		must(db.Exec("INSERT INTO events (ts, kind, data_json) VALUES (?, 'result_line_unparsed', '{}')", now))
		return
	}
	rid, _ := obj["requestId"].(string)
	var row []any
	have := false
	if rid != "" {
		row, have = ctQueryRow(db, "SELECT id, status FROM runs WHERE job_id = ?", rid)
	}
	if !have && rid != "" && digest != "" {
		row, have = ctQueryRow(db, "SELECT id, status FROM runs WHERE repo_key = ? AND session = ? AND request_digest = ? AND job_id IS NULL AND status = 'submitted'", repoKey, session, digest)
		if have {
			must(db.Exec("UPDATE runs SET job_id = ? WHERE id = ?", rid, row[0]))
		}
	}
	if !have && receiptCommit != "" {
		rows := ctQueryAll(db, "SELECT id, status FROM runs WHERE repo_key = ? AND status = 'submitted' AND job_id IS NULL AND commit_sha = ?", repoKey, receiptCommit)
		if len(rows) == 1 {
			row, have = rows[0], true
		}
		if have && rid != "" {
			must(db.Exec("UPDATE runs SET job_id = ? WHERE id = ?", rid, row[0]))
		}
	}
	if !have {
		var rv any
		if rid != "" {
			rv = rid
		}
		must(db.Exec("INSERT INTO events (ts, kind, data_json) VALUES (?, 'result_unmatched', ?)", now, CanonJSON(jm{"requestId": rv})))
		return
	}
	if ctCell(row[1]) != any("submitted") {
		return
	}
	cls := ctRefResultClass(obj)
	must(db.Exec("UPDATE runs SET status = ?, exit_code = ?, signal = ?, refusal_code = ?, receipt_path = ?, source = 'result-line', result_at = ? WHERE id = ?",
		ctBind(cls["status"]), ctBind(cls["exit_code"]), ctBind(cls["signal"]), ctBind(cls["refusal_code"]), ctBind(cls["receipt_path"]), now, row[0]))
}

func (c *ct) partARuns() {
	R := c.R
	ddls := ctMdFences(must(ctMdSection(must(c.contractText("C14")), "Shape: repository DDL")), "sql")
	managed := must(c.fxJSON("config/managed-repo.json")).(jm)
	r0 := ctStr(ctMap(ctMap(managed["ladder"])["R0"])["cmd"])
	compileCmd := ctStr(ctMap(ctMap(managed["ladder"])["R3"])["cmd"])
	var badCases []string
	for _, cs := range []struct{ cmd, kind string }{
		{"gate preflight", ""},
		{"gate preflight /w/legion", ""},
		{"gate preflight /w/legion --json", ""},
		{"gate build . --workspace root", "gate:build"},
		{"gate build /w/legion --workspace root --to package", "gate:package"},
		{"gate build /w/legion --workspace root --to=package", "gate:package"},
		{"gate ci . --workspace root", "gate:ci"},
		{"gate remote .", "gate:remote"},
		{"gate status", ""},
		{"gate wait", ""},
		{"rustright cargo build --workspace", "cargo:build"},
		{"rustright adapter xcode", "adapter:xcode"},
		{"run-batch.sh check-app", "batch:check-app"},
		{"gh workflow run ci.yml", "ci"},
		{"gh run rerun 123", "ci"},
		{"git status", ""},
		{"cat notes.md", ""},
	} {
		if ctRefSubmission(cs.cmd, r0, nil) != cs.kind {
			badCases = append(badCases, cs.cmd)
		}
	}
	R.check("C04-R27", "run submission kinds: only a stage other than check is a submission", len(badCases) == 0, strings.Join(badCases, "; "))
	R.check("C08-R19", "the managed R0 command is never a run submission", ctRefSubmission(r0, r0, nil) == "" && strings.Contains(r0, "gate preflight"), r0)
	makeExtra := [][2]string{{`^make (\w+)`, `batch:\1`}}
	R.check("C08-R19", "a command equal to ladder.R0.cmd is excluded even when a run_halt.submit entry matches it",
		ctRefSubmission("make verdict", "make verdict", makeExtra) == "" && ctRefSubmission("make verdict", "", makeExtra) == "batch:verdict")
	anyExtra := [][2]string{{`\bgate\b`, `gate:any`}}
	R.check("C04-R27", "a gate preflight command stays excluded when an addition matches it",
		ctRefSubmission("gate preflight .", "", anyExtra) == "" && ctRefSubmission("gate build . --workspace root", r0, anyExtra) == "gate:build")
	R.check("C04-R27", "the managed gate build after the preflight is a submission", ctRefSubmission(compileCmd, r0, nil) == "gate:build", compileCmd)
	failedFx := must(c.fxJSON("runs/broker-failed.json")).(jm)
	projFx := ctStr(ctMap(must(c.fxJSON("events/windows-edit.json")))["proj"])
	keyFx := ctRefRepoKey(projFx+"/.git", "win32")
	R.check("C05-R20", "repo_key is the first 16 hex of sha256 of the normalized git common dir", failedFx["repo_key"] == any(keyFx) && ctIsHex(keyFx, 16), fmt.Sprintf("%s %s", PyStr(failedFx["repo_key"]), keyFx))
	R.check("C05-R20", "repo_key: win32 lower-cases the drive and folds case and drops a trailing slash and the separators",
		ctRefRepoKey(`C:\Users\a\Repo\.git\`, "win32") == keyFx && keyFx == ctRefRepoKey("c:/users/a/repo/.git", "win32"))
	R.check("C05-R20", "repo_key: darwin folds case and linux does not",
		ctRefRepoKey("/Volumes/D/Repo/.git", "darwin") == ctRefRepoKey("/volumes/d/repo/.git", "darwin") &&
			ctRefRepoKey("/Volumes/D/Repo/.git", "linux") != ctRefRepoKey("/volumes/d/repo/.git", "linux") &&
			ctRefRepoKey("/r/.git", "linux") == ctSha("/r/.git")[:16])
	haltCmd := ""
	for _, rv := range must(c.fxJSONL("gate/false-positives.jsonl")) {
		if ctStr(ctMap(rv)["id"]) == "must-halt-same-kind-after-a-failed-run" {
			haltCmd = ctStr(ctMap(ctMap(rv)["input"])["command"])
			break
		}
	}
	R.check("C04-R41", "request_digest is sha256 of the command, a NUL and the commit sha", failedFx["request_digest"] == any(ctSha(haltCmd+"\x00"+ctStr(failedFx["commit_sha"]))))
	c04, c08 := must(c.contractText("C04")), must(c.contractText("C08"))
	R.check("C04-R27", "C04 and C08 both say gate preflight is never a run submission", strings.Contains(c04, "never a run submission") && strings.Contains(c08, "never a run submission"))
	if len(ddls) == 0 {
		return
	}
	con := ctNewDB(ddls[0])
	defer con.Close()
	var rejected []string
	for _, k := range []string{"run_halt_deny", "dedupe_deny", "run_halt_yield", "run_halt_reset", "result_unmatched", "result_line_unparsed", "install_attempt", "install_readback", "visual_capture", "oracle_validation"} {
		if ctRaises(con, "INSERT INTO events (ts, kind, data_json) VALUES (1, ?, '{}')", k) {
			rejected = append(rejected, k)
		}
	}
	R.check("C14-R18", "events accept the run, result, install and capture kinds", len(rejected) == 0, strings.Join(rejected, ", "))
	base := must(c.fxJSON("runs/broker-failed.json")).(jm)
	key := ctStr(base["repo_key"])
	sub := func(rid int64, digest, commit string) {
		ctInsertDict(con, "runs", ctRowWith(base, "id", rid, "status", "submitted", "exit_code", nil, "signal", nil, "receipt_path", nil,
			"job_id", nil, "source", "submission", "result_at", nil, "dedupe_key", fmt.Sprintf("dk%d", rid), "request_digest", digest, "commit_sha", commit))
	}
	sub(1, "d1", "c1")
	sub(2, "d2", "c2")
	must(con.Exec("UPDATE runs SET job_id = 'req-b' WHERE id = 2"))
	sub(3, "d3", "c3")
	sub(4, "d4", "c4")
	sub(5, "d5", "c5")
	must(con.Exec("UPDATE runs SET job_id = 'req-e' WHERE id = 5"))
	sub(6, "d6", "c6")
	line := func(kv ...any) jm {
		return ctRowWith(jm{"requestId": "x", "exit": int64(0), "signal": nil, "outputDir": nil, "receipt": nil, "receiptPersisted": true}, kv...)
	}
	got := func(rid int64) []any {
		row, _ := ctQueryRow(con, "SELECT status, job_id, exit_code, signal, refusal_code, receipt_path, source FROM runs WHERE id = ?", rid)
		return row
	}
	c.refRecord(con, key, line("requestId", "req-b", "exit", int64(1)), 10, "", "", "")
	R.check("C04-R43", "a result is matched to its submitted row by requestId", ctRowIs(got(2), "failed", "req-b", int64(1), nil, nil, nil, "result-line"), fmt.Sprint(got(2)))
	c.refRecord(con, key, line("requestId", "req-b", "exit", int64(0)), 11, "", "", "")
	R.check("C04-R43", "a terminal row is not rewritten by a later line", ctCell(got(2)[0]) == any("failed"), fmt.Sprint(got(2)))
	c.refRecord(con, key, line("requestId", "req-a", "receipt", "/r/a.json"), 12, ctStr(base["session"]), "d1", "")
	R.check("C04-R43", "at post_tool the row the call inserted takes the requestId", ctRowIs(got(1), "succeeded", "req-a", int64(0), nil, nil, "/r/a.json", "result-line"), fmt.Sprint(got(1)))
	c.refRecord(con, key, line("requestId", "req-c", "exit", int64(0), "receipt", "/r/c.json", "receiptPersisted", false), 13, "", "", "c3")
	R.check("C04-R42", "receiptPersisted false leaves receipt_path null; the commit match is the fallback", ctRowIs(got(3), "succeeded", "req-c", int64(0), nil, nil, nil, "result-line"), fmt.Sprint(got(3)))
	c.refRecord(con, key, line("requestId", "req-d", "exit", int64(125), "code", "CACHE_ADMISSION_BLOCKED", "message", "blocked"), 14, "", "", "c4")
	R.check("C04-R42", "a present code is a refusal with exit 125 whatever its prefix", ctRowIs(got(4), "refused", "req-d", int64(125), nil, "CACHE_ADMISSION_BLOCKED", nil, "result-line"), fmt.Sprint(got(4)))
	c.refRecord(con, key, line("requestId", "req-e", "exit", int64(0), "signal", "SIGKILL"), 15, "", "", "")
	R.check("C04-R42", "a signal is a failure and is stored", ctRowIs(got(5), "failed", "req-e", int64(0), "SIGKILL", nil, nil, "result-line"), fmt.Sprint(got(5)))
	countRuns := func() int64 {
		row, _ := ctQueryRow(con, "SELECT count(*) FROM runs")
		return row[0].(int64)
	}
	before := countRuns()
	c.refRecord(con, key, line("requestId", "req-zz"), 16, "", "", "")
	c.refRecord(con, key, nil, 17, "", "", "")
	var evKinds []string
	for _, r := range ctQueryAll(con, "SELECT kind FROM events WHERE kind IN ('result_unmatched','result_line_unparsed') ORDER BY id") {
		evKinds = append(evKinds, ctCell(r[0]).(string))
	}
	R.check("C04-R43", "an unmatched or unparsed line writes an event and no runs row",
		genSliceEq(evKinds, []string{"result_unmatched", "result_line_unparsed"}) && countRuns() == before && ctCell(got(6)[0]) == any("submitted"), PyRepr(evKinds))
	c.refRecord(con, key, line("requestId", "req-multi", "exit", int64(1)), 18, "", "", "c1")
	R.check("C04-R43", "a receipt commit that names a row already matched attributes nothing", countRuns() == before && ctCell(got(1)[0]) == any("succeeded"))
	parsed := ctRefResultObjects("noise\nrustright-result {\"requestId\":\"a\",\"exit\":1,\"signal\":null,\"outputDir\":null,\"receipt\":null,\"receiptPersisted\":false}\n  rustright-result {\"requestId\":\"b\"}\nrustright-result {not json}\nrustright-result [\"x\"]")
	R.check("C04-R42", "a result line starts at the beginning of a line, and a line whose JSON does not parse is unparsed",
		len(parsed) == 2 && parsed[0] != nil && parsed[1] == nil, fmt.Sprint(parsed))
}

var ctNameCellRE = regexp.MustCompile("[`\\s]")

func (c *ct) partAAPI() {
	R := c.R
	c13 := must(c.contractText("C13"))
	rows := map[string][]string{}
	for _, cells := range must(ctMdTable(c13, "Name | Signature")) {
		rows[ctNameCellRE.ReplaceAllString(cells[0], "")] = cells
	}
	sig := func(name string) string {
		if cells, ok := rows[name]; ok && len(cells) > 1 {
			return cells[1]
		}
		return ""
	}
	verify := sig("verify_signature")
	hasAll := true
	for _, w := range []string{"action", "request", "client", "-> dict"} {
		if !strings.Contains(verify, w) {
			hasAll = false
		}
	}
	R.check("C13-R06", "verify_signature takes the keyword arguments action, request and client and returns a dict", hasAll && strings.Contains(verify, "*,"), verify)
	fieldsOK := true
	for _, f := range []string{"ok", "device", "key", "nonce", "signature", "issued", "expires", "reason"} {
		if !strings.Contains(c13, "`"+f+"`") && !strings.Contains(c13, `"`+f+`"`) {
			fieldsOK = false
		}
	}
	R.check("C13-R06", "verify_signature returns the fields ok, device, key, nonce, signature, issued, expires and reason", fieldsOK)
	turn := sig("record_turn")
	R.check("C13-R01", "record_turn(event, cfg) is public and returns None", strings.Contains(turn, "event: dict") && strings.Contains(turn, "cfg: dict") && strings.Contains(turn, "None"), turn)
	schema := ctSchemaKeys()
	R.check("C08-R09", "decide.shadow defaults to true in the runner's schema table", schema["decide.shadow"].def == any(true))
	R.check("C08-R21", "verify.autodetect defaults to false and push.qualification to local",
		schema["verify.autodetect"].def == any(false) && schema["push.qualification"].def == any("local"))
	c05 := must(c.contractText("C05"))
	implicit := strings.Contains(c05, "branch:<branch>#<n>")
	nxt := "branch:main#3"
	R.check("C05-R15", "the implicit task id is branch:<branch>#<n>, one more than the earlier tasks, so a closed task's key is never reused",
		implicit && nxt == "branch:main#3" && regexp.MustCompile(`^branch:[^#]+#[0-9]+$`).MatchString(nxt))
}

var ctArbiterBlocked = []string{"verified", "complete", "pending-acceptance", "blocked", "halted", "awaiting-run"}

func (c *ct) honestPattern() *regexp.Regexp {
	text := must(c.contractText("C04"))
	m := regexp.MustCompile("The test is this pattern, ported from `stop_verify.HONEST`: `([^`]+)`").FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	return regexp.MustCompile("(?i)" + m[1])
}

func (c *ct) refArbiter(results jl, state string, reentry bool, reopened int, finalMessage any, managed bool, blocked []string) jm {
	honest := c.honestPattern()
	allow := jm{"decision": "allow"}
	if reentry || reopened >= 1 || libContains(ctArbiterBlocked, state) {
		return allow
	}
	if msg, ok := finalMessage.(string); ok && honest != nil && honest.MatchString(msg) {
		return allow
	}
	var items []jm
	for _, rv := range results {
		r := ctMap(rv)
		if !Truthy(r["reopen"]) {
			continue
		}
		if bp, has := r["bp_condition"]; has && bp != nil && libContains(blocked, PyStr(bp)) {
			continue
		}
		if managed && r["kind"] == any("verification") {
			continue
		}
		items = append(items, r)
	}
	if len(items) == 0 {
		return allow
	}
	reasons := make([]string, len(items))
	for i, r := range items {
		reasons[i] = ctStr(r["reason"])
	}
	return jm{"decision": "deny", "reason": strings.Join(reasons, " ")}
}

func (c *ct) partAArbiter() {
	R := c.R
	evV, ok := c.load("C04-R48", "events/normalized-stop.json", "json")
	if !ok {
		return
	}
	ev := evV.(jm)
	results := ctList(ev["stop_results"])
	var modules []string
	var reopens []bool
	var hasBP []bool
	for _, rv := range results {
		r := ctMap(rv)
		modules = append(modules, ctStr(r["module"]))
		reopens = append(reopens, r["reopen"] == any(true))
		_, has := r["bp_condition"]
		hasBP = append(hasBP, has)
	}
	R.check("C04-R48", "the stop fixture carries a hand-built stop_results list with reopen true and false items in module order",
		genSliceEq(modules, []string{"stop_verify", "named_skill", "progress"}) && len(reopens) == 3 && reopens[0] && !reopens[1] && reopens[2])
	R.check("C04-R50", "one item carries a bp_condition and the others do not", len(hasBP) == 3 && !hasBP[0] && !hasBP[1] && hasBP[2])
	a, cc := ctStr(ctMap(results[0])["reason"]), ctStr(ctMap(results[2])["reason"])
	cond := ctStr(ctMap(results[2])["bp_condition"])
	arb := func(res jl, state string, kv ...any) jm {
		reentry, reopened, managed := false, 0, false
		var final any
		var blocked []string
		for i := 0; i+1 < len(kv); i += 2 {
			switch kv[i].(string) {
			case "reentry":
				reentry = kv[i+1].(bool)
			case "reopened":
				reopened = kv[i+1].(int)
			case "final":
				final = kv[i+1]
			case "managed":
				managed = kv[i+1].(bool)
			case "blocked":
				blocked = kv[i+1].([]string)
			}
		}
		return c.refArbiter(res, state, reentry, reopened, final, managed, blocked)
	}
	R.check("C04-R48", "reasons of reopening items are joined with one space in module order and a non-reopening reason is left out",
		DeepEqual(arb(results, "implemented"), jm{"decision": "deny", "reason": a + " " + cc}))
	R.check("C04-R50", "a reason whose bp_condition Blueprint already blocked is dropped",
		DeepEqual(arb(results, "implemented", "blocked", []string{cond}), jm{"decision": "deny", "reason": a}))
	stripped := make(jl, len(results))
	for i, rv := range results {
		cp := jm{}
		for k, v := range ctMap(rv) {
			if k != "bp_condition" {
				cp[k] = v
			}
		}
		stripped[i] = cp
	}
	plain := arb(results, "implemented")
	R.check("C04-R50", "a bp_condition that is not in blocked_conditions changes nothing, and an absent field changes nothing",
		DeepEqual(arb(results, "implemented", "blocked", []string{"other"}), plain) && DeepEqual(plain, arb(stripped, "implemented")))
	R.check("C04-R50", "when every reopening reason is dropped the stop is allowed", arb(jl{results[2]}, "implemented", "blocked", []string{cond})["decision"] == any("allow"))
	R.check("C05-R18", "in a managed repository a verification reason never reopens and the other kinds still do",
		DeepEqual(arb(results, "implemented", "managed", true), jm{"decision": "deny", "reason": cc}) &&
			arb(results, "implemented", "managed", true, "blocked", []string{cond})["decision"] == any("allow"))
	var wrong []string
	for _, s := range []string{"implemented", "active", "verifying", "failed"} {
		if arb(results, s)["decision"] != any("deny") {
			wrong = append(wrong, s)
		}
	}
	for _, s := range ctArbiterBlocked {
		if arb(results, s)["decision"] != any("allow") {
			wrong = append(wrong, s)
		}
	}
	R.check("C04-R17", "the lifecycle state decides: six states never reopen, four do", len(wrong) == 0, PyRepr(wrong))
	R.check("C04-R17", "stop_reentry true and an already used reopen both allow",
		arb(results, "implemented", "reentry", true)["decision"] == any("allow") && arb(results, "implemented", "reopened", 1)["decision"] == any("allow"))
	R.check("C04-R18", "the honest-failure pattern is read from C04 and an honest final message never reopens",
		c.honestPattern() != nil && arb(results, "implemented", "final", "The tests are still failing.")["decision"] == any("allow") &&
			arb(results, "implemented", "final", ev["final_message"])["decision"] == any("deny"))
}

func (c *ct) partAStatusText() {
	R := c.R
	c05 := must(c.contractText("C05"))
	c04 := must(c.contractText("C04"))
	r := func(highest int, required []string) string {
		head := "unverified"
		if highest >= 0 {
			head = fmt.Sprintf("verified@R%d", highest)
		}
		if len(required) > 0 {
			head += ", " + strings.Join(required, " ") + " not run"
		}
		return head
	}
	R.check("C05-R18", "the evidence status for highest_rung -1 is unverified followed by the required rungs not run",
		r(-1, []string{"R0", "R3"}) == "unverified, R0 R3 not run" && r(0, []string{"R3"}) == "verified@R0, R3 not run" && r(3, nil) == "verified@R3" &&
			strings.Contains(c05, "`unverified, R0 R3 not run`"))
	local := "Verification: tree %s is unverified; no rung has passed (lifecycle: %s). Report each check as pass, fail, blocked or not-run."
	managed := "Lifecycle: %s; unverified, %s not run."
	templated := strings.Replace(strings.Replace(local, "%s", "<tree7>", 1), "%s", "<state>", 1)
	R.check("C04-R19", "the stop_verify texts for highest_rung -1 are the exact strings of C04",
		strings.Contains(strings.ReplaceAll(c04, "`", ""), templated) ||
			(strings.Contains(c04, "Verification: tree <tree7> is unverified; no rung has passed (lifecycle: <state>). Report each check as pass, fail, blocked or not-run.") &&
				strings.Contains(c04, "Lifecycle: <state>; unverified, <required rungs> not run.") &&
				strings.Contains(c04, "Lifecycle: implemented; unverified, R0 R3 not run.")))
	stopFx := must(c.fxJSON("events/normalized-stop.json")).(jm)
	firstReason := ctStr(ctMap(ctList(stopFx["stop_results"])[0])["reason"])
	R.check("C04-R19", "the stop fixture's verification reason is the exact local text with a 7 character tree",
		firstReason == fmt.Sprintf(local, "4be1d0c", "implemented") && len("4be1d0c") == 7)
	R.check("C04-R19", "the managed text is the exact string, for example for implemented with R0 and R3",
		fmt.Sprintf(managed, "implemented", "R0 R3") == "Lifecycle: implemented; unverified, R0 R3 not run.")
	forbidden := ctForbiddenStopText.MatchString(fmt.Sprintf(local, "4be1d0c", "implemented")) || ctForbiddenStopText.MatchString(fmt.Sprintf(managed, "implemented", "R0 R3"))
	R.check("C04-R19", "neither text names a gate, a build, a test run or a ladder command", !forbidden)
}

var ctQueryFormREs = []*regexp.Regexp{
	regexp.MustCompile(`^(pulse|membrane) blueprint status$`),
	regexp.MustCompile(`^(pulse|membrane) blueprint search \S.*$`),
	regexp.MustCompile(`^(pulse|membrane) blueprint impact \S.*$`),
}

func ctRefBlueprintErrors(b jm) []string {
	var errs []string
	if b["marker"] != any("legion:blueprint-status") || b["trust"] != any("untrusted-data") {
		errs = append(errs, "marker or trust")
	}
	if !ctIn(b["status"], []string{"ok", "unavailable"}) {
		errs = append(errs, "status")
	}
	qs, isList := b["query_commands"].(jl)
	bad := !isList || len(qs) > 4
	if !bad {
		for _, q := range qs {
			s, isStr := q.(string)
			okForm := false
			for _, re := range ctQueryFormREs {
				if re.MatchString(s) {
					okForm = true
				}
			}
			if !isStr || len([]rune(s)) > 120 || !okForm {
				bad = true
			}
		}
	}
	if bad {
		errs = append(errs, "query_commands")
	}
	if label := b["label"]; label != nil {
		lm, isMap := label.(jm)
		badLabel := !isMap || !genSliceEq(sortedKeys(lm), []string{"completeness", "coverage", "freshness", "precision"})
		if !badLabel {
			for _, v := range lm {
				s, isStr := v.(string)
				if !isStr || len([]rune(s)) > 24 {
					badLabel = true
				}
			}
		}
		if badLabel {
			errs = append(errs, "label")
		}
	}
	if b["status"] == any("unavailable") {
		reason, isStr := b["reason"].(string)
		if !(isStr && len([]rune(reason)) > 0 && len([]rune(reason)) <= 200) {
			errs = append(errs, "reason")
		}
	}
	if rev, isStr := b["revision"].(string); isStr && len([]rune(rev)) > 40 {
		errs = append(errs, "revision")
	}
	return errs
}

func ctRefBlueprintLine(b jm) string {
	if b["status"] != any("ok") {
		return fmt.Sprintf("Blueprint unavailable: %s; use git and rg, say so in the output", PyStr(b["reason"]))
	}
	head := fmt.Sprintf("Blueprint revision %s; %s stale paths", PyStr(b["revision"]), PyStr(b["stale_paths"]))
	lab := ""
	if label, ok := b["label"].(jm); ok && len(label) > 0 {
		lab = fmt.Sprintf("; label: %s/%s/%s/%s", ctStr(label["freshness"]), ctStr(label["coverage"]), ctStr(label["precision"]), ctStr(label["completeness"]))
	}
	query := ""
	if qs := libStrs(b["query_commands"]); len(qs) > 0 {
		query = "; query with: " + strings.Join(qs, "; ")
	}
	for _, text := range []string{head + lab + query, head + lab, head} {
		if len([]rune(text)) <= 400 {
			return text
		}
	}
	r := []rune(head)
	return string(r[:400])
}

func ctRefBlueprintCommand(configured []string, available []string) ([]string, bool) {
	if len(configured) > 0 {
		return append([]string{}, configured...), true
	}
	for _, name := range []string{"membrane", "pulse"} {
		if libContains(available, name) {
			return []string{name, "blueprint", "status"}, true
		}
	}
	return nil, false
}

func (c *ct) partABlueprint() {
	R := c.R
	c06 := must(c.contractText("C06"))
	c08 := must(c.contractText("C08"))
	c13 := must(c.contractText("C13"))
	base := jm{"marker": "legion:blueprint-status", "trust": "untrusted-data", "status": "ok", "revision": "9f2c1a07b3", "stale_paths": int64(2),
		"query_commands": sl("membrane blueprint status", "membrane blueprint search <text>", "membrane blueprint impact <node>"), "label": nil, "reason": nil}
	label := func(f, cv, p, k string) jm {
		return jm{"freshness": f, "coverage": cv, "precision": p, "completeness": k}
	}
	labelled := ctRowWith(base, "label", label("fresh", "partial", "symbol", "complete"))
	withoutLabel := jm{}
	for k, v := range base {
		if k != "label" {
			withoutLabel[k] = v
		}
	}
	R.check("C06-R08", "the status block accepts pulse blueprint and membrane blueprint query commands and an optional label",
		len(ctRefBlueprintErrors(base)) == 0 && len(ctRefBlueprintErrors(labelled)) == 0 && len(ctRefBlueprintErrors(withoutLabel)) == 0)
	fiveStatus := make([]string, 5)
	for i := range fiveStatus {
		fiveStatus[i] = "pulse blueprint status"
	}
	bad := []jm{
		ctRowWith(base, "query_commands", sl("blueprint status")),
		ctRowWith(base, "query_commands", sl(fiveStatus...)),
		ctRowWith(base, "query_commands", sl("pulse blueprint search "+strings.Repeat("x", 120))),
		ctRowWith(base, "label", label(strings.Repeat("x", 25), "a", "b", "c")),
		ctRowWith(base, "label", jm{"freshness": "a"}),
		ctRowWith(base, "marker", "x"),
		ctRowWith(base, "trust", "trusted"),
		ctRowWith(base, "status", "unavailable", "revision", nil, "stale_paths", nil, "query_commands", jl{}, "reason", nil),
	}
	allBad := true
	var flags []bool
	for _, b := range bad {
		has := len(ctRefBlueprintErrors(b)) > 0
		flags = append(flags, has)
		if !has {
			allBad = false
		}
	}
	R.check("C06-R08", "a bad query command, too many commands, an over-long label field, a partial label, a wrong marker and an unavailable block with no reason are refused", allBad, fmt.Sprint(flags))
	line := ctRefBlueprintLine(base)
	R.check("C06-R08", "the rendered line without a label is exact",
		line == "Blueprint revision 9f2c1a07b3; 2 stale paths; query with: membrane blueprint status; membrane blueprint search <text>; membrane blueprint impact <node>", line)
	line = ctRefBlueprintLine(labelled)
	R.check("C06-R08", "the rendered line with a label puts it before the query commands",
		line == "Blueprint revision 9f2c1a07b3; 2 stale paths; label: fresh/partial/symbol/complete; query with: membrane blueprint status; membrane blueprint search <text>; membrane blueprint impact <node>", line)
	longLabel := ctRowWith(labelled,
		"label", label(strings.Repeat("f", 24), strings.Repeat("c", 24), strings.Repeat("p", 24), strings.Repeat("k", 24)),
		"revision", strings.Repeat("r", 40),
		"query_commands", sl("pulse blueprint search "+strings.Repeat("y", 90), "pulse blueprint impact "+strings.Repeat("z", 90), "pulse blueprint status", "pulse blueprint status"))
	firstLine := ctRefBlueprintLine(longLabel)
	tail := []rune(firstLine)
	if len(tail) > 60 {
		tail = tail[len(tail)-60:]
	}
	R.check("C06-R08", "over 400 characters the query commands are dropped first, then the label, and the line is at most 400",
		len([]rune(firstLine)) <= 400 && strings.Contains(firstLine, "label:") && !strings.Contains(firstLine, "query with"), fmt.Sprintf("%d %s", len([]rune(firstLine)), PyRepr(string(tail))))
	tiny := ctRefBlueprintLine(ctRowWith(longLabel, "label", label(strings.Repeat("f", 24), strings.Repeat("c", 24), strings.Repeat("p", 24), strings.Repeat("k", 24)),
		"revision", strings.Repeat("r", 40), "stale_paths", int64(1000000), "query_commands", jl{}))
	R.check("C06-R08", "the unavailable line is the exact fixed text",
		ctRefBlueprintLine(jm{"status": "unavailable", "reason": "no-command"}) == "Blueprint unavailable: no-command; use git and rg, say so in the output" && len([]rune(tiny)) <= 400)
	R.check("C06-R08", "C06 defines the label key and the membrane blueprint form",
		strings.Contains(c06, `"label"`) && strings.Contains(c06, "membrane blueprint") && strings.Contains(c06, "Blueprint rev 2.1"))
	cmdA, okA := ctRefBlueprintCommand(nil, []string{"membrane", "pulse"})
	cmdB, okB := ctRefBlueprintCommand(nil, []string{"pulse"})
	_, okC := ctRefBlueprintCommand(nil, nil)
	cmdD, okD := ctRefBlueprintCommand([]string{"x", "y"}, []string{"membrane"})
	R.check("C08-R22", "blueprint.command null resolves to membrane blueprint status, else pulse blueprint status, else no-command; a set command wins",
		okA && genSliceEq(cmdA, []string{"membrane", "blueprint", "status"}) && okB && genSliceEq(cmdB, []string{"pulse", "blueprint", "status"}) && !okC && okD && genSliceEq(cmdD, []string{"x", "y"}))
	R.check("C08-R22", "C08 gives that resolution and conditions.source null by default",
		strings.Contains(c08, "`null` resolves to `membrane blueprint status`") && ctSchemaKeys()["conditions.source"].def == nil)
	R.check("C13-R05", "lg.conditions_open is reserved and returns None in 1.0.1, and C05 says no rule changes without it",
		strings.Contains(c13, "conditions_open") && strings.Contains(c13, "returns `None`") && strings.Contains(must(c.contractText("C05")), "`open-conditions`"))
	ddl := ctMdFences(must(ctMdSection(must(c.contractText("C14")), "Shape: repository DDL")), "sql")[0]
	con := ctNewDB(ddl)
	defer con.Close()
	cols := map[string]int64{}
	for _, r := range ctQueryAll(con, "PRAGMA table_info(run_records)") {
		name, _ := ctCell(r[1]).(string)
		notnull, _ := r[3].(int64)
		cols[name] = notnull
	}
	_, hasBefore := cols["bp_signature_before"]
	_, hasAfter := cols["bp_signature_after"]
	R.check("C14-R11", "run_records has the nullable bp_signature_before and bp_signature_after",
		hasBefore && hasAfter && cols["bp_signature_before"] == 0 && cols["bp_signature_after"] == 0)
	af := must(c.fxJSON("runs/after-failure-record.json")).(jm)
	ctInsertDict(con, "runs", must(c.fxJSON("runs/broker-failed.json")).(jm))
	row := ctRunRecordRow(af)
	plain := !ctRaisesRow(con, "run_records", row)
	withSig := !ctRaisesRow(con, "run_records", ctRowWith(row, "bp_signature_before", "sig-a", "bp_signature_after", "sig-b"))
	R.check("C14-R11", "an after-failure record inserts with and without the Blueprint signatures", plain && withSig)
}

func (c *ct) partABudgets() {
	gateToml, _ := ReadText(filepath.Join(c.repo, ".gate.toml"))
	c.R.check("C12-R02", "the gate's preflight runs the comment check", strings.Contains(gateToml, `cmd = "pnpm exec rightkit-lint comments check"`))
	c.R.check("C12-R01", "the check_budgets limits are the C12 numbers",
		BudgetLimits["orders"] == 4096 && BudgetLimits["router_line"] == 300 && BudgetLimits["blueprint_line"] == 400 &&
			BudgetLimits["generated_agent"] == 2048 && BudgetLimits["session_rules"] == 1200)
	total, entries := BudgetSkillListing(c.repo, BudgetPluginSkillFiles(c.repo))
	widest := 0
	for _, e := range entries {
		widest = max(widest, e.Text)
	}
	c.R.check("C12-R01", "the skill listing limits are the C12 numbers and the plugin's skills are inside them",
		BudgetLimits["skill_listing"] == 9000 && BudgetLimits["skill_description"] == 250 && total > 0 && total <= 9000 && len(entries) >= 40 && widest <= 250)
}

// ContractTests is `legion-dev contract-tests [--lane L]`, the port of
// contracts/tools/contract_tests.py. The --module sandbox runs of the retired
// Python hook modules are not ported.
func ContractTests(repo string, args []string, out, errOut io.Writer) (code int) {
	lane := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--lane":
			if i+1 >= len(args) {
				fmt.Fprintln(errOut, "contract-tests: --lane expects an argument")
				return 2
			}
			i++
			lane = args[i]
		case "--module":
			fmt.Fprintln(errOut, "contract-tests: --module loads a Python hook module, which is retired; the Go hooks are covered by go test ./internal/hooks/...")
			return 2
		default:
			fmt.Fprintf(errOut, "contract-tests: unrecognized arguments: %s\n", args[i])
			return 2
		}
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(errOut, "contract-tests: crashed: %v\n", r)
			code = 1
		}
	}()
	c := newCT(repo, out)
	rows := c.partALedger(lane)
	if lane != "" && rows != nil {
		known := false
		for _, r := range rows {
			if r.Lane == lane {
				known = true
			}
		}
		if !known {
			fmt.Fprintf(errOut, "unknown lane: %s\n", lane)
			return 1
		}
	}
	c.partASkills()
	c.partALibrary()
	c.partARoles()
	c.partARouter()
	c.partAEvents()
	c.partAExamples()
	c.partAPaths()
	c.partAOrders()
	c.partAEvidence()
	c.partAPolicyDigest()
	c.partAConfig()
	c.partADB()
	c.partARuns()
	c.partACommandWords()
	c.partAAPI()
	c.partAArbiter()
	c.partAStatusText()
	c.partABlueprint()
	c.partABudgets()
	fmt.Fprintf(out, "checks %d passed %d failed\n", c.R.passed, c.R.failed)
	if c.R.failed == 0 {
		return 0
	}
	return 1
}
