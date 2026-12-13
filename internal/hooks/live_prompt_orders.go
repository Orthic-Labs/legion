package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var liveOrderDrop = regexp.MustCompile(`(?i)\bdrop\s+(?:standing\s+)?orders?\s+(#?[0-9]+(?:\s*(?:,|and|&)\s*#?[0-9]+)*)`)

// livePromptOrders ports orders._prompt/deliver against caller-owned user DB.
// budget is bytes; zero selects Python's 4096-byte default.
func livePromptOrders(ctx context.Context, db *sql.DB, env Envelope, budget int) (HookResult, error) {
	if db == nil || env.Prompt == nil || !livePromptTyped(*env.Prompt) {
		return HookResult{}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if budget <= 0 {
		budget = 4096
	}
	session := env.Session
	if session == "" {
		session = "default"
	}
	prompt := *env.Prompt
	stamp := time.Now().Unix()
	drops := liveOrderDrop.FindStringSubmatch(prompt)
	var dropJSON string
	if len(drops) > 1 {
		ids := []int{}
		for _, part := range strings.FieldsFunc(drops[1], func(r rune) bool {
			return r == '#' || r == ',' || r == '&' || r == ' ' || r == 'a' || r == 'n' || r == 'd'
		}) {
			var id int
			if _, err := fmt.Sscanf(part, "%d", &id); err == nil && id > 0 {
				ids = append(ids, id)
			}
		}
		encoded, _ := json.Marshal(ids)
		dropJSON = string(encoded)
	}
	order := ""
	trimmed := strings.TrimSpace(prompt)
	if strings.HasPrefix(trimmed, "/order ") {
		order = strings.TrimSpace(trimmed[7:])
	} else if livePromptLooksLikeOrder(prompt) {
		order = strings.TrimSpace(prompt)
	}
	if len(order) > 2000 {
		order = truncatePrompt(order, 2000)
	}
	if dropJSON == "" {
		dropJSON = "[]"
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return HookResult{}, nil
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "INSERT INTO prompts (t, session, cwd, prompt) VALUES (?, ?, ?, ?)", stamp, session, env.Cwd, prompt); err != nil {
		return HookResult{}, nil
	}
	if len(drops) > 1 || order != "" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO orders (t, session, text, drop_json) VALUES (?, ?, ?, ?)", stamp, session, orderOrPrompt(order, prompt), dropJSON); err != nil {
			return HookResult{}, nil
		}
	}
	if err := tx.Commit(); err != nil {
		return HookResult{}, err
	}
	return livePromptDeliver(ctx, db, session, false, budget), nil
}

func livePromptLooksLikeOrder(prompt string) bool {
	low := strings.ToLower(strings.TrimSpace(prompt))
	for _, opener := range []string{"from now on", "always", "never", "no more", "every time", "standing rule", "pass this to all", "all chats"} {
		if strings.HasPrefix(low, opener) && !strings.HasSuffix(low, "?") {
			return true
		}
	}
	return false
}

func orderOrPrompt(order, prompt string) string {
	if order != "" {
		return order
	}
	return strings.TrimSpace(prompt)[:minInt(2000, len(strings.TrimSpace(prompt)))]
}

func livePromptDeliver(ctx context.Context, db *sql.DB, session string, startup bool, budget int) HookResult {
	rows, err := db.QueryContext(ctx, "SELECT id, session, text, drop_json FROM orders ORDER BY id")
	if err != nil {
		return HookResult{}
	}
	defer rows.Close()
	type row struct {
		id                   int64
		session, text, drops string
	}
	var all []row
	for rows.Next() {
		var r row
		if rows.Scan(&r.id, &r.session, &r.text, &r.drops) == nil {
			all = append(all, r)
		}
	}
	if len(all) == 0 {
		return HookResult{}
	}
	var seen int64
	_ = db.QueryRowContext(ctx, "SELECT last_id FROM orders_seen WHERE session = ?", session).Scan(&seen)
	newest := all[len(all)-1].id
	_, _ = db.ExecContext(ctx, "INSERT OR REPLACE INTO orders_seen (session, last_id, ts) VALUES (?, ?, ?)", session, newest, time.Now().Unix())
	dropped := map[int64]bool{}
	for _, r := range all {
		var ids []int64
		if json.Unmarshal([]byte(r.drops), &ids) != nil {
			return HookResult{}
		}
		for _, id := range ids {
			if id < r.id {
				dropped[id] = true
			}
		}
	}
	lines := []string{}
	for i := len(all) - 1; i >= 0; i-- {
		r := all[i]
		if dropped[r.id] || r.drops != "[]" || (!startup && (r.id <= seen || r.session == session)) {
			continue
		}
		lines = append(lines, fmt.Sprintf("#%d: %s", r.id, r.text))
	}
	if len(lines) == 0 {
		return HookResult{}
	}
	header := "New standing orders Adrian typed in another chat, his own words; follow them from now on:"
	if startup {
		header = "Adrian's standing orders, his own words recorded by the hook, each holding until he drops it:"
	}
	text := header + "\n" + strings.Join(lines, "\n")
	if len([]byte(text)) > budget {
		text += fmt.Sprintf("\nStanding orders are over the %d byte budget; consolidate them.", budget)
	}
	return HookResult{Context: text}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
