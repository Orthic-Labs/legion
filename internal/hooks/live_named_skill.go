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

// liveNamedSkill is the live callback for the named_skill module on prompt: it records the skill names a typed prompt names.
func liveNamedSkill(ctx context.Context, db *sql.DB, env Envelope) error {
	if db == nil || env.Event != "prompt" || env.Prompt == nil || !livePromptTyped(*env.Prompt) {
		return nil
	}
	names := liveNamed(*env.Prompt, env.Host)
	b, _ := json.Marshal(map[string]any{"session": liveSession(env), "harness": env.Host, "skills": names})
	_, err := db.ExecContext(ctx, "INSERT INTO events (ts, kind, session, harness, task_id, data_json) VALUES (strftime('%s','now'), 'skill_named', ?, ?, NULL, ?)", liveSession(env), env.Host, string(b))
	return err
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
