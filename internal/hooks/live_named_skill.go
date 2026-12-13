package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
)

const liveMaxNamedSkills = 4

var liveSkillEdge = regexp.MustCompile(`^[^[:alnum:]_/: -]+|[^[:alnum:]_/: -]+$`)

// liveNamedSkill is the live callback for the named_skill module. On prompt it
// records names; on stop it returns one reopen result per unacknowledged marker.
func liveNamedSkill(ctx context.Context, db *sql.DB, env Envelope) ([]StopResult, error) {
	if db == nil {
		return nil, nil
	}
	if env.Event == "prompt" && env.Prompt != nil && livePromptTyped(*env.Prompt) {
		names := liveNamed(*env.Prompt, env.Host)
		b, _ := json.Marshal(map[string]any{"session": liveSession(env), "harness": env.Host, "skills": names})
		_, err := db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (strftime('%s','now'), 'skill_named', ?, ?, NULL, ?)", liveSession(env), env.Host, string(b))
		return nil, err
	}
	if env.Event != "stop" || env.StopReentry {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT id, kind, data_json FROM events WHERE kind IN ('skill_named','skill_named_checked','skill_call') AND session = ? ORDER BY id DESC LIMIT 400", liveSession(env))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var calls []string
	checked := map[int64]bool{}
	var markerID int64
	var skills []string
	for rows.Next() {
		var id int64
		var kind, raw string
		if err := rows.Scan(&id, &kind, &raw); err != nil {
			return nil, err
		}
		var data map[string]any
		if json.Unmarshal([]byte(raw), &data) != nil {
			continue
		}
		switch kind {
		case "skill_call":
			if s, ok := data["skill"].(string); ok {
				calls = append(calls, s)
			}
		case "skill_named_checked":
			if v, ok := data["named_id"].(float64); ok {
				checked[int64(v)] = true
			}
		case "skill_named":
			markerID = id
			if a, ok := data["skills"].([]any); ok {
				for _, v := range a {
					if s, ok := v.(string); ok {
						skills = append(skills, s)
					}
				}
			}
			goto done
		}
	}
done:
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if markerID == 0 || checked[markerID] || len(skills) == 0 {
		return nil, nil
	}
	b, _ := json.Marshal(map[string]any{"session": liveSession(env), "named_id": markerID})
	if _, err = db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (strftime('%s','now'), 'skill_named_checked', ?, ?, NULL, ?)", liveSession(env), env.Host, string(b)); err != nil {
		return nil, err
	}
	missing := []string{}
	for _, s := range skills {
		found := false
		for _, c := range calls {
			c = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(c)), "/")
			if c == s || strings.HasSuffix(s, ":"+c) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, s)
		}
	}
	if len(missing) == 0 {
		return nil, nil
	}
	return []StopResult{{Reopen: true, Reason: "You named skill " + strings.Join(missing, ", ") + ". If Adrian asked for it, call it with the Skill tool; if he only mentioned it, say so and finish.", Kind: "named_skill"}}, nil
}

func liveNamed(prompt, harness string) []string {
	if harness != "claude" || (!strings.Contains(strings.ToLower(prompt), "skill") && !strings.Contains(prompt, "/") && !strings.Contains(prompt, ":")) {
		return nil
	}
	words := strings.Fields(prompt)
	found := []string{}
	catalog := liveCatalogSkills()
	for i, w := range words {
		w = liveSkillEdge.ReplaceAllString(strings.ToLower(w), "")
		spec := ""
		if strings.HasPrefix(w, "/") {
			spec = strings.TrimPrefix(w, "/")
		} else if strings.HasPrefix(w, "legion:") || strings.HasPrefix(w, "pulse:") || strings.HasPrefix(w, "egm:") {
			spec = w
		} else if i+1 < len(words) && strings.ToLower(words[i+1]) == "skill" {
			spec = w
		} else {
			continue
		}
		if spec == "" {
			continue
		}
		neg := false
		for _, p := range words[max(0, i-3):i] {
			p = strings.ToLower(p)
			if p == "no" || p == "not" || p == "never" || p == "without" || p == "skip" || p == "stop" || p == "avoid" {
				neg = true
			}
		}
		if neg {
			continue
		}
		hit := ""
		for _, n := range catalog {
			if n == spec {
				hit = n
				break
			}
			if strings.HasSuffix(n, ":"+spec) && hit == "" {
				hit = n
			}
		}
		if hit != "" && !containsString(found, hit) {
			found = append(found, hit)
		}
		if len(found) >= liveMaxNamedSkills {
			break
		}
	}
	return found
}
func containsString(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
