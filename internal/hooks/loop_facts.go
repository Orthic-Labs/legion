package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

const (
	loopInfraPrefix  = "infra-"
	liveLoopIDMark   = "\x1fid="
	liveLoopPassMark = "\x1fok"
	liveLoopCommandN = 200
	liveLoopEditsMax = 8
)

type loopQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func liveLoopSeen(ctx context.Context, q loopQuerier, session, id string) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, "SELECT 1 FROM loop_calls WHERE session = ? AND instr(descr, ?) > 0 LIMIT 1", session, liveLoopIDMark+id).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func liveLoopRawCommand(input string) string {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(input), &in) != nil {
		return ""
	}
	return strings.TrimSpace(shellCommand(in))
}

func liveLoopCommand(input string) string {
	command := strings.Join(strings.Fields(liveLoopRawCommand(input)), " ")
	if r := []rune(command); len(r) > liveLoopCommandN {
		command = string(r[:liveLoopCommandN])
	}
	return command
}

func liveLoopEditPaths(c liveLoopCall, root string) []string {
	var in map[string]json.RawMessage
	if root == "" || json.Unmarshal([]byte(c.input), &in) != nil {
		return nil
	}
	paths, err := NormalizedEditPaths(Envelope{Tool: &Tool{Name: c.name, Kind: c.kind, Input: in}}, root)
	if err != nil {
		return nil
	}
	return paths
}

func liveLoopDescBody(descr string) string {
	body, _, _ := strings.Cut(descr, "\x1f")
	return body
}

func liveLoopFailureNote(ctx context.Context, q loopQuerier, session, sig string, n int, recent []liveLoopRow, scanned int, floor int64, latest *liveLoopCall) (liveLoopNote, error) {
	note := liveLoopNote{trigger: "repeat_failure", signature: sig}
	if strings.HasPrefix(sig, "refusal-") {
		note.trigger = "repeat_refusal"
		note.reason = fmt.Sprintf("%d attempts hit the same failure (error signature %s)", n, sig)
		return note, nil
	}
	var hits []liveLoopRow
	for _, r := range recent {
		if base, _, _ := ParseErrSig(r.sig); base == sig && (floor < 0 || r.seq > floor) {
			hits = append(hits, r)
		}
	}
	if len(hits) == 0 {
		return note, nil
	}
	subject := fmt.Sprintf("%d of the last %d calls", n, scanned)
	switch {
	case floor >= 0 && len(hits) == n:
		subject = fmt.Sprintf("%d attempts in this turn", n)
	case floor >= 0:
		subject = fmt.Sprintf("%d of the last %d calls, %d of them in this turn,", n, scanned, len(hits))
	}
	if strings.HasPrefix(sig, loopInfraPrefix) {
		note.reason = fmt.Sprintf("%s hit the same infrastructure failure (run outcome infrastructure, error signature %s)", subject, sig)
	} else {
		note.reason = fmt.Sprintf("%s hit the same failure (error signature %s)", subject, sig)
	}
	newest := liveLoopDescBody(hits[0].descr)
	command := ""
	if strings.HasPrefix(newest, "$ ") {
		command = strings.TrimPrefix(newest, "$ ")
		note.facts = " Command: " + command + "."
	} else {
		note.facts = " Tool: " + hits[0].tool + "."
	}
	if len(hits) > 1 {
		lo, hi := hits[len(hits)-1].seq, hits[0].seq
		rows, err := q.QueryContext(ctx, "SELECT descr FROM loop_calls WHERE session = ? AND seq > ? AND seq < ? ORDER BY seq", session, lo, hi)
		if err != nil {
			return note, err
		}
		defer rows.Close()
		var files []string
		seen := map[string]bool{}
		for rows.Next() {
			var d sql.NullString
			if err := rows.Scan(&d); err != nil {
				return note, err
			}
			body := liveLoopDescBody(d.String)
			if !strings.HasPrefix(body, "edit ") {
				continue
			}
			for _, p := range strings.Split(strings.TrimPrefix(body, "edit "), "\t") {
				if p != "" && !seen[p] {
					seen[p] = true
					files = append(files, p)
				}
			}
		}
		if err := rows.Err(); err != nil {
			return note, err
		}
		switch {
		case len(files) == 0:
			note.facts += " No file was edited between them."
		case len(files) > liveLoopEditsMax:
			note.facts += fmt.Sprintf(" Edited between them: %s and %d more.", strings.Join(files[:liveLoopEditsMax], ", "), len(files)-liveLoopEditsMax)
		default:
			note.facts += " Edited between them: " + strings.Join(files, ", ") + "."
		}
	}
	if command != "" && latest != nil && latest.exitCode != nil && liveLoopCommand(latest.input) == command {
		note.facts += loopCriterionNote(ctx, q, liveLoopRawCommand(latest.input), *latest.exitCode)
	}
	return note, nil
}
