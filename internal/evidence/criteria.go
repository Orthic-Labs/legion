package evidence

import (
	"context"
	"database/sql"

	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

type OpenCriterion struct {
	ID     string
	Text   string
	Result string
	Manual bool
}

func UnprovenCriteria(ctx context.Context, db *sql.DB, task *lifecycle.Task, tree string) []OpenCriterion {
	if db == nil || task == nil || len(task.Criteria) == 0 {
		return nil
	}
	latest := LatestEntries(ctx, db, EntryCriterion, task.ID, PhaseVerify)
	var out []OpenCriterion
	for _, c := range task.Criteria {
		id, cmd := lifecycle.CritString(c, "id"), lifecycle.CritString(c, "cmd")
		item := OpenCriterion{ID: id, Text: lifecycle.CritString(c, "text"), Result: ResultNotRun}
		if cmd == "" {
			if lifecycle.CritConfirmed(c) {
				continue
			}
			item.Result, item.Manual = "manual, not confirmed", true
			out = append(out, item)
			continue
		}
		if got, ok := latest[id]; ok && tree != "" && got.InputsSHA == tree && got.CommandSHA == CommandSHA(cmd) {
			if got.Result == ResultPass {
				continue
			}
			item.Result = got.Result
		}
		out = append(out, item)
	}
	return out
}

func UnprovenCommands(ctx context.Context, db *sql.DB, task *lifecycle.Task, tree string) []OpenCriterion {
	var out []OpenCriterion
	for _, c := range UnprovenCriteria(ctx, db, task, tree) {
		if !c.Manual {
			out = append(out, c)
		}
	}
	return out
}
