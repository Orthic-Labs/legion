package hooks

import (
	"context"
	"database/sql"
)

// subagentContract is core/hooks/subagent_start.py's CONTRACT, word for word.
const subagentContract = "Return contract (legion): lead with the answer in 250 words or fewer. Cite evidence as path:line. " +
	"Never paste whole files, long diffs or raw logs; give paths and the 1 to 3 decisive lines. If you ran " +
	"commands, report the exit status and the decisive output line only, and report each check as pass, fail, " +
	"blocked or not-run. End with 'Confidence: high|medium|low' and anything you could not verify."

func liveSubagentStart(_ context.Context, _ *sql.DB, _ Envelope) (HookResult, error) {
	return HookResult{Context: subagentContract}, nil
}
