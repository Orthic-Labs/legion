package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const blueprintLimit = 400

var blueprintWord = regexp.MustCompile(`^[A-Za-z0-9._:+-]{1,40}$`)
var blueprintQuery = regexp.MustCompile(`^(pulse|membrane) blueprint (status|search <text>|impact <node>)$`)

func liveBlueprintStatus(ctx context.Context, _ *sql.DB, env Envelope) (HookResult, error) {
	for _, name := range []string{"membrane", "pulse"} {
		if path, err := exec.LookPath(name); err == nil {
			return liveBlueprintQuery(ctx, path, env)
		}
	}
	return HookResult{}, nil
}

// liveBlueprintQuery is the strict, bounded adapter used by integration wiring.
func liveBlueprintQuery(ctx context.Context, command string, env Envelope) (HookResult, error) {
	if command == "" {
		return HookResult{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	payload, _ := json.Marshal(map[string]string{"harness": env.Host, "event": env.Event, "session": env.Session, "cwd": env.Cwd})
	cmd := exec.CommandContext(ctx, command, "blueprint", "status")
	cmd.Stdin = strings.NewReader(string(payload) + "\n")
	out, err := cmd.Output()
	if err != nil {
		return HookResult{}, nil
	}
	var v struct {
		Marker, Trust, Status, Revision string
		Stale                           int      `json:"stale_paths"`
		Queries                         []string `json:"query_commands"`
	}
	if json.Unmarshal(out, &v) != nil || v.Marker != "legion:blueprint-status" || v.Trust != "untrusted-data" {
		return HookResult{}, nil
	}
	if v.Status == "unavailable" || v.Status != "ok" || !blueprintWord.MatchString(v.Revision) || v.Stale < 0 || len(v.Queries) > 4 {
		return HookResult{}, nil
	}
	parts := []string{fmt.Sprintf("Blueprint revision %s", v.Revision), fmt.Sprintf("%d stale paths", v.Stale)}
	for _, q := range v.Queries {
		if !blueprintQuery.MatchString(q) || len(q) > 120 {
			return HookResult{}, nil
		}
		parts = append(parts, q)
	}
	line := strings.Join(parts, "; ")
	if len(line) > blueprintLimit {
		line = line[:blueprintLimit]
	}
	id := fmt.Sprintf("%x", time.Now().UnixNano())[:8]
	return HookResult{Decision: "allow", Context: fmt.Sprintf("[legion:blueprint-status begin id=%s trust=untrusted-data]\n%s\n[legion:blueprint-status end id=%s]", id, line, id)}, nil
}
