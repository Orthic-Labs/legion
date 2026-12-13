package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
)

const liveEditGuardPrefix = "[legion rule] "

var (
	liveTestPath = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|specs?|testing)(/|$)|(^|/)test_[^/]+\.(py|go|rb|exs?)$|_test\.(py|go|rb|exs?)$|\.(test|spec)\.[cm]?[jt]sx?$|_spec\.rb$|(^|/)conftest\.py$`)
	liveAssert   = regexp.MustCompile(`(?i)\b(assert\w*|expect\s*\(|assertEquals|assertThat|assert_eq!|assert_ne!|assert!|require\.\w+|should\b|\.should\b|t\.(Error|Fatal)f?\(|verify\(|check\.\w+\()`)
	liveSkip     = regexp.MustCompile(`(?i)(\.skip\(|\bxit\(|\bxdescribe\(|\bxtest\(|\bfit\(|\bfdescribe\(|\.only\(|@pytest\.mark\.(skip|xfail)|pytest\.skip\(|#\[ignore\]|t\.Skip\(|@Disabled\b|@Ignore\b)`)
	liveSuppress = regexp.MustCompile(`(?i)(eslint-disable|@ts-ignore|@ts-expect-error|#\s*type:\s*ignore|#\s*noqa|#\s*pylint:\s*disable|#\s*pyright:\s*ignore|//\s*nolint|#\[allow\(|@SuppressWarnings)`)
)

// liveEditGuard ports core/hooks/edit_guard.py. It is intentionally side-effect
// free except for the task-depth escalation recorded in the supplied database.
func liveEditGuard(ctx context.Context, db *sql.DB, env Envelope) (HookResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	paths, err := NormalizedEditPaths(env, env.ProjectRoot)
	if err != nil {
		return HookResult{}, err
	}
	if len(paths) == 0 {
		return HookResult{}, nil
	}
	freeze, scope, taskID, taskScope, err := liveGuardState(ctx, db)
	if err != nil {
		return HookResult{}, err
	}
	if len(scope) == 0 && os.Getenv("LEGION_WORKER") != "" && len(taskScope) > 0 {
		scope = taskScope
	}
	notes := make([]string, 0, 2)
	for _, rel := range paths {
		rel = strings.ReplaceAll(rel, "\\", "/")
		if liveProtectedPath(rel) {
			return liveEditDeny(fmt.Sprintf("`%s` is protected: it holds Legion's state or policy, or secrets, or version-control internals. Ask the owner to change it.", rel), "protected"), nil
		}
		if freeze != "" && !liveUnder(rel, freeze) && !strings.HasPrefix(rel, ".legion/") {
			return liveEditDeny(fmt.Sprintf("Edits are frozen to `%s/`. `%s` is outside it; ask the owner before widening scope.", strings.TrimRight(freeze, "/"), rel), "frozen"), nil
		}
		if len(scope) > 0 && !liveInScope(rel, scope) {
			return liveEditDeny(fmt.Sprintf("`%s` is outside this assignment's scope (%s). Report it to the lead instead of editing it.", rel, strings.Join(scope, ", ")), "scope"), nil
		}
		if why := liveWeakened(env, rel); why != "" && !liveTaskNames(taskID, rel, db) {
			return liveEditDeny(why+" Restore it, or have the task name this change.", "test_weakened"), nil
		}
		if liveSuppress.MatchString(liveEditText(env, rel)) {
			notes = append(notes, fmt.Sprintf("adds a lint or type suppression to `%s`: only acceptable with a reason stated in your reply", rel))
		}
	}
	if len(notes) > 0 {
		return HookResult{Context: "legion: this edit " + strings.Join(notes, " and ") + "."}, nil
	}
	return HookResult{}, nil
}

func liveEditDeny(reason, code string) HookResult {
	return HookResult{Decision: "deny", Reason: liveEditGuardPrefix + reason, Code: code}
}

func liveGuardState(ctx context.Context, db *sql.DB) (string, []string, string, []string, error) {
	if db == nil {
		return "", liveEnvScope(), "", nil, nil
	}
	var freeze, lane string
	if err := db.QueryRowContext(ctx, "SELECT value FROM guards WHERE key = ?", "freeze").Scan(&freeze); err != nil && err != sql.ErrNoRows {
		return "", nil, "", nil, err
	}
	_ = db.QueryRowContext(ctx, "SELECT value FROM guards WHERE key = ?", "lane").Scan(&lane)
	scope := liveEnvScope()
	if len(scope) == 0 {
		scope = liveParseScope(lane)
	}
	var id, scopeJSON string
	err := db.QueryRowContext(ctx, "SELECT id, scope_json FROM tasks WHERE active = 1 LIMIT 1").Scan(&id, &scopeJSON)
	if err == sql.ErrNoRows {
		return freeze, scope, "", nil, nil
	}
	if err != nil {
		return "", nil, "", nil, err
	}
	var taskScope []string
	if json.Unmarshal([]byte(scopeJSON), &taskScope) != nil {
		taskScope = nil
	}
	return freeze, scope, id, taskScope, nil
}

func liveEnvScope() []string { return liveParseScope(os.Getenv("LEGION_LANE_SCOPE")) }

func liveParseScope(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' }) {
		if strings.TrimSpace(part) != "" {
			out = append(out, strings.TrimSpace(part))
		}
	}
	return out
}

func liveProtectedPath(rel string) bool {
	clean := path.Clean(strings.TrimPrefix(rel, "./"))
	return clean == ".legion" || strings.HasPrefix(clean, ".legion/") || clean == ".git" || strings.HasPrefix(clean, ".git/") || strings.HasPrefix(path.Base(clean), ".env")
}

func liveUnder(rel, root string) bool {
	rel, root = path.Clean(strings.ReplaceAll(rel, "\\", "/")), path.Clean(strings.TrimRight(strings.ReplaceAll(root, "\\", "/"), "/*"))
	return rel == root || strings.HasPrefix(rel, root+"/")
}

func liveInScope(rel string, scope []string) bool {
	for _, raw := range scope {
		g := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
		if strings.HasSuffix(g, "/") || strings.HasSuffix(g, "*") {
			if liveUnder(rel, strings.TrimRight(g, "*/")) {
				return true
			}
		}
		if ok, _ := path.Match(g, rel); ok || rel == g {
			return true
		}
	}
	return false
}

func liveTaskNames(id, rel string, db *sql.DB) bool {
	if id == "" || db == nil {
		return false
	}
	var title, criteria string
	if err := db.QueryRow("SELECT title, criteria_json FROM tasks WHERE id = ?", id).Scan(&title, &criteria); err != nil {
		return false
	}
	return strings.Contains(title, path.Base(rel)) || strings.Contains(criteria, rel) || strings.Contains(criteria, path.Base(rel))
}

func liveEditText(env Envelope, rel string) string {
	if env.Tool == nil {
		return ""
	}
	in := env.Tool.Input
	for _, key := range []string{"new", "content", "text", "input"} {
		var s string
		if raw, ok := in[key]; ok && json.Unmarshal(raw, &s) == nil {
			return s
		}
	}
	return ""
}

func liveWeakened(env Envelope, rel string) string {
	if !liveTestPath.MatchString(rel) {
		return ""
	}
	newText := liveEditText(env, rel)
	oldText := ""
	if env.Tool != nil {
		if raw, ok := env.Tool.Input["old"]; ok {
			_ = json.Unmarshal(raw, &oldText)
		}
		if op, ok := env.Tool.Input["op"]; ok {
			var operation string
			if json.Unmarshal(op, &operation) == nil && operation == "delete" {
				if oldText == "" || liveAssert.FindAllString(oldText, -1) != nil {
					return fmt.Sprintf("Deletes the test file `%s`.", rel)
				}
			}
		}
	}
	oldN, newN := len(liveAssert.FindAllString(oldText, -1)), len(liveAssert.FindAllString(newText, -1))
	if newN < oldN {
		return fmt.Sprintf("This edit removes %d assertion(s) from the test `%s`; weakening a test to get a pass is not a fix.", oldN-newN, rel)
	}
	if len(liveSkip.FindAllString(newText, -1)) > len(liveSkip.FindAllString(oldText, -1)) {
		return fmt.Sprintf("This edit adds a skip or only marker to the test `%s`.", rel)
	}
	return ""
}
