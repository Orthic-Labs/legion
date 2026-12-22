package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

const dataSuiteProvider = "data.internal-suite"

var dataSuiteRules = []struct{ id, level, message, pattern string }{
	{"data.destructive-migration", "warning", "Migration contains a destructive DROP operation; require backup, rollback, and compatibility evidence.", `(?i)\bDROP\s+(TABLE|COLUMN|DATABASE|INDEX)\b`},
	{"data.sqlite-foreign-keys-off", "error", "SQLite foreign-key enforcement is disabled.", `(?i)PRAGMA\s+foreign_keys\s*=\s*(OFF|0)`},
	{"data.redis-keys", "warning", "Redis KEYS can block the server; use bounded SCAN for production paths.", `\.(keys|KEYS)\s*\(\s*['"][^'"]*['"]\s*\)`},
	{"data.mongo-javascript", "error", "MongoDB server-side JavaScript evaluation is used.", `(?i)\$(where|function)\b|mapReduce\s*\(`},
}

var dataSuiteExtensions = map[string]bool{"sql": true, "ts": true, "tsx": true, "js": true, "mjs": true, "cjs": true, "py": true, "php": true, "rb": true, "go": true, "rs": true, "java": true, "kt": true, "cs": true}

func dataSuiteSeverity(level string) string {
	if level == "error" {
		return "high"
	}
	if level == "warning" {
		return "medium"
	}
	return "low"
}

func dataSuiteLine(s string, off int) int { return 1 + strings.Count(s[:off], "\n") }

func dataSuiteID(rule, file string, line int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%d", rule, file, line)))
	return "sha256:" + hex.EncodeToString(h[:])
}

func dataSuiteCandidate(rule, level, claim, file string, line int) map[string]any {
	return map[string]any{"id": dataSuiteID(rule, file, line), "ruleId": rule, "severityHint": dataSuiteSeverity(level), "claim": claim, "file": file, "line": line, "evidence": []any{map[string]any{"file": file, "line": line, "endLine": line}}}
}

func dataSuiteCallArgs(text string, open int) ([]string, int, bool) {
	depth, start := 0, open+1
	args := []string{}
	var quote byte
	escaped := false
	for i := open; i < len(text); i++ {
		c := text[i]
		if quote != 0 {
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote = c
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')':
			if depth == 1 {
				args = append(args, strings.TrimSpace(text[start:i]))
				return args, i + 1, true
			}
		case ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 1 {
				args = append(args, strings.TrimSpace(text[start:i]))
				start = i + 1
			}
		}
	}
	return nil, 0, false
}

func dataSuiteAssignInstances(candidates []any) {
	counts := map[string]int{}
	for _, raw := range candidates {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		original, ok := row["id"].(string)
		if !ok {
			continue
		}
		i := counts[original]
		row["sourceCandidateId"], row["sourceInstance"] = original, i
		if i > 0 {
			sum := sha256.Sum256([]byte(original + "\x00" + fmt.Sprint(i)))
			row["id"] = "sha256:" + hex.EncodeToString(sum[:])
		}
		counts[original] = i + 1
	}
}

var (
	sqlStatementRe   = regexp.MustCompile(`(?i)\b(?:SELECT\s|(?:INSERT|REPLACE)\b[^\n;]{0,40}?\bINTO\b|UPDATE\s+[^\n;]{1,80}?\sSET\b|DELETE\s+FROM\b|TRUNCATE\s+TABLE\b|(?:ALTER|DROP|CREATE)\s+(?:(?:OR\s+REPLACE|TEMP|TEMPORARY|UNIQUE|MATERIALIZED)\s+)*(?:TABLE|COLUMN|DATABASE|INDEX|VIEW|SCHEMA|TRIGGER|FUNCTION|PROCEDURE|SEQUENCE|TYPE|USER|ROLE|POLICY|EXTENSION|CONSTRAINT)\b)[^\n;]*`)
	sqlFromRe        = regexp.MustCompile(`(?i)\bFROM\b`)
	sqlInterpolateRe = regexp.MustCompile(`(?i)\$\{|\+\s*(?:req|request|input|user|params|query)|\bformat!?\s*\(|(?:^|[\s(,+])f['"]`)
	sqlFStringRe     = regexp.MustCompile(`(?i)\bf(?:"""|'''|"|')[^"'\n]*$`)
	sqliteOpenRe     = regexp.MustCompile(`(?i)\bsqlite\w*(?:\.|::)(?:\w+(?:\.|::))?(?:connect|open)\w*\s*\(|\b(?:connect|open)\s*\(\s*(?:['"]sqlite|\{[^}]{0,200}sqlite)|\bfrom\s+sqlite3\s+import\s+[^\n]*\bconnect\b`)
	redisTextRe      = regexp.MustCompile("(?i)redis|\\.keys\\s*\\(\\s*['\"][^'\"]*[*]")
)

// dataSuiteSQL reports a SQL statement whose own line carries interpolation or concatenation. The statement must have
// SQL's shape: a word such as "selection" or "updated" beside a template literal is not a query.
func dataSuiteSQL(text, file string, out *[]any) {
	for _, m := range sqlStatementRe.FindAllStringIndex(text, -1) {
		statement := text[m[0]:m[1]]
		if strings.EqualFold(statement[:6], "select") && !sqlFromRe.MatchString(text[m[0]:min(len(text), m[1]+400)]) {
			continue
		}
		before := text[strings.LastIndexByte(text[:m[0]], '\n')+1 : m[0]]
		if sqlInterpolateRe.MatchString(statement) || strings.Contains(statement, "{") && sqlFStringRe.MatchString(before) {
			*out = append(*out, dataSuiteCandidate("data.sql-interpolation", "error", "SQL text appears to interpolate or concatenate variable input.", file, dataSuiteLine(text, m[0])))
		}
	}
}

// sampleOrBundle reports a file nobody here wrote as source: a test fixture or a minified third-party bundle.
func sampleOrBundle(p string) bool { return fixturePath(p) || strings.Contains(path.Base(p), ".min.") }

// suiteSample adds test code. The candidate suites ask about shipped queries, pages and releases; a test only quotes them.
func suiteSample(p string) bool { return sampleOrBundle(p) || testCodePathRe.MatchString(p) }

func dataSuiteNotNull(text, file string, out *[]any) {
	re := regexp.MustCompile(`(?i)\bADD\s+(COLUMN\s+)?[A-Za-z0-9_"` + "`" + `]+[^;\n]*\bNOT\s+NULL\b`)
	for _, m := range re.FindAllStringIndex(text, -1) {
		end := m[1]
		if n := strings.IndexAny(text[end:], ";\n"); n >= 0 {
			end += n
		} else {
			end = len(text)
		}
		if !strings.Contains(strings.ToLower(text[m[1]:end]), "default") {
			line := dataSuiteLine(text, m[0])
			*out = append(*out, dataSuiteCandidate("data.not-null-migration", "warning", "Migration adds NOT NULL without a visible default/backfill sequence.", file, line))
		}
	}
}

func dataSuiteSQLiteTimeout(text, file string, out *[]any) {
	for _, m := range sqliteOpenRe.FindAllStringIndex(text, -1) {
		end := m[1] + 300
		if end > len(text) {
			end = len(text)
		}
		// Nothing else can open a private in-memory database, so it never waits for a lock. Only this call's own line counts.
		call, _, _ := strings.Cut(text[m[0]:end], "\n")
		if strings.Contains(call, ":memory:") {
			continue
		}
		if !regexp.MustCompile(`(?i)busy_timeout|timeout`).MatchString(text[m[1]:end]) {
			*out = append(*out, dataSuiteCandidate("data.sqlite-no-busy-timeout", "note", "SQLite connection is configured without a visible busy timeout; assess lock contention.", file, dataSuiteLine(text, m[0])))
		}
	}
}

func dataSuiteRedis(text, file string, out *[]any) {
	if !regexp.MustCompile(`(?i)(from\s*['"](redis|ioredis)['"]|require\s*\(\s*['"](redis|ioredis)['"]|import\s+redis\b|from\s+redis\b)`).MatchString(text) {
		return
	}
	bindings := regexp.MustCompile(`(?m)\b([A-Za-z_$][\w$]*)\s*=\s*(new\s+)?(Redis|redis\.Redis|redis\.StrictRedis|createClient|redis\.createClient)\s*\(`)
	clients := redisReceivers(text, bindings.FindAllStringSubmatchIndex(text, -1))
	call := regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\.(set|hset)\s*\(`)
	ephemeral := regexp.MustCompile(`(?i)session|cache|token|temp|ephemeral|lock|nonce|otp`)
	for _, m := range call.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		if !clients[m[2]] {
			continue
		}
		args, end, ok := dataSuiteCallArgs(text, m[1]-1)
		if !ok || len(args) < 2 {
			continue
		}
		options := strings.Join(args[2:], ",")
		if redisPositiveTTL(options) {
			continue
		}
		tailEnd := end + 300
		if tailEnd > len(text) {
			tailEnd = len(text)
		}
		expire := regexp.MustCompile(`(?is)^\s*;?\s*(await\s+)?` + regexp.QuoteMeta(name) + `\.(expire|pexpire)\s*\(`)
		if em := expire.FindStringIndex(text[end:tailEnd]); em != nil {
			expArgs, _, ok := dataSuiteCallArgs(text[end:tailEnd], em[1]-1)
			if ok && len(expArgs) > 1 && strings.TrimSpace(expArgs[0]) == strings.TrimSpace(args[0]) && regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(strings.TrimSpace(expArgs[1])) {
				continue
			}
		}
		required := ephemeral.MatchString(args[0])
		claim, policy := "Redis write retention policy is unknown; establish durable-key intent or bind expiration.", "unknown-durable-intent"
		if required {
			claim, policy = "Redis ephemeral key write has no bound positive expiration.", "ephemeral-ttl-required"
		}
		row := dataSuiteCandidate("data.redis-unbounded-value", "warning", claim, file, dataSuiteLine(text, m[0]))
		row["applicability"] = map[string]any{"library": "redis", "receiver": name, "retentionPolicy": policy, "status": map[bool]string{true: "applicable", false: "unknown"}[required]}
		*out = append(*out, row)
	}
}

func dataSuiteTransactions(text, file string, out *[]any) {
	if !regexp.MustCompile(`(?i)(from\s*['"](@prisma/client|knex|sequelize|better-sqlite3|typeorm|mongoose)['"]|require\s*\(\s*['"](knex|sequelize|better-sqlite3|mongoose)['"])`).MatchString(text) {
		return
	}
	bindings := regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*=\s*(new\s+)?(PrismaClient|Sequelize|Database|knex|createConnection|createDataSource)\s*\(`)
	writes := regexp.MustCompile(`\b([A-Za-z_$][\w$]*)(\.[A-Za-z_$][\w$]*)?\.(insert|update|delete|save|create|insertOne|updateOne|deleteOne)\s*\(`)
	atomic := regexp.MustCompile(`(?i)\b(atomic|atomically|transfer|debit|credit|all\.or\.nothing)\b`)
	for _, b := range bindings.FindAllStringSubmatchIndex(text, -1) {
		name := text[b[2]:b[3]]
		var ws [][2]int
		for _, w := range writes.FindAllStringSubmatchIndex(text, -1) {
			if text[w[2]:w[3]] == name {
				ws = append(ws, [2]int{w[0], w[1]})
			}
		}
		for i := 1; i < len(ws); i++ {
			if ws[i][0]-ws[i-1][0] > 500 {
				continue
			}
			start := strings.LastIndex(text[:ws[i-1][0]], "{")
			end := strings.Index(text[ws[i][1]:], "}")
			if start < 0 || end < 0 {
				continue
			}
			end += ws[i][1]
			context := text[start:end]
			tr := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\.(\$?transaction|beginTransaction)\s*\(`)
			if tr.MatchString(context) {
				continue
			}
			required := atomic.MatchString(context)
			claim := "Multiple database writes have unknown atomicity requirements; verify transaction scope."
			policy := "unknown"
			if required {
				claim, policy = "Related database writes require atomicity but have no visible transaction boundary.", "required"
			}
			row := dataSuiteCandidate("data.transaction-missing", "warning", claim, file, dataSuiteLine(text, ws[i-1][0]))
			row["applicability"] = map[string]any{"library": "database", "receiver": name, "atomicity": policy, "status": map[bool]string{true: "applicable", false: "unknown"}[required]}
			*out = append(*out, row)
			break
		}
	}
}

// RunDataSuite evaluates digest-bound source inventory. Unreadable or invalid
// inventory members become coverage gaps; they never produce a clean result.
func RunDataSuite(root string, inventory []byte, digest string) (map[string]any, error) {
	if err := verifyInventoryDigest(inventory, digest); err != nil {
		return nil, err
	}
	var inv inventoryDoc
	if err := json.Unmarshal(inventory, &inv); err != nil {
		return nil, err
	}
	findings, gaps := []any{}, []string{}
	expected, examined := 0, 0
	for _, entry := range inv.Entries {
		b, err := readSealedInput(root, entry, inventoryReadLimit)
		if err != nil || !utf8.Valid(b) {
			gaps = append(gaps, "data-input-unverified:"+entry.Path)
			continue
		}
		examined++
		ext := strings.ToLower(path.Ext(entry.Path))
		if len(ext) <= 1 || !dataSuiteExtensions[ext[1:]] || suiteSample(entry.Path) {
			continue
		}
		expected++
		text := string(b)
		dataSuiteSQL(text, entry.Path, &findings)
		for _, rule := range dataSuiteRules {
			if rule.id == "data.redis-keys" && !redisTextRe.MatchString(text) {
				continue
			}
			re, e := regexp.Compile(rule.pattern)
			if e != nil {
				gaps = append(gaps, "data-suite-pattern-invalid:"+rule.id)
				continue
			}
			for _, m := range re.FindAllStringIndex(text, -1) {
				line := dataSuiteLine(text, m[0])
				findings = append(findings, dataSuiteCandidate(rule.id, rule.level, rule.message, entry.Path, line))
			}
		}
		dataSuiteNotNull(text, entry.Path, &findings)
		dataSuiteSQLiteTimeout(text, entry.Path, &findings)
		dataSuiteRedis(text, entry.Path, &findings)
		dataSuiteTransactions(text, entry.Path, &findings)
	}
	dataSuiteAssignInstances(findings)
	status := "pass"
	if len(findings) > 0 {
		status = "candidates"
	}

	return map[string]any{"schemaVersion": 1, "provider": dataSuiteProvider, "providerVersion": "1.0.0", "ownerProvider": dataSuiteProvider, "phase": "runtime", "role": "candidate-generator", "status": status, "complete": len(gaps) == 0, "applicable": true, "required": true, "coverage": map[string]any{"pathCount": expected, "examined": examined, "rules": len(dataSuiteRules) + 5}, "candidates": findings, "findings": []any{}, "receipts": []any{}, "coverageGaps": gaps, "degradation": []any{}}, nil
}
