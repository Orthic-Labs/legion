package hooks

import (
	"context"
	"database/sql"
)

func liveSubagentStart(_ context.Context, _ *sql.DB, _ Envelope) (HookResult, error) {
	return HookResult{Context: "Return contract (legion): lead with answer in 250 words or fewer; cite evidence as path:line; report each check pass, fail, blocked or not-run; end with Confidence: high|medium|low."}, nil
}
