package hooks

import (
	"time"

	"github.com/Orthic-Labs/legion/internal/ladder"
)

// The hooks use the ladder package only to read git. No hook works out a depth,
// a rung, a working-tree fingerprint or the state of the evidence; legion verify
// does when someone runs it (owner decision L7, C04 22D-2).

// hgBaseBranch is the branch changes are measured against. ladder.Env does not
// carry it; GitEnv does. An environment without it measures against HEAD, as
// lgtask's handoff does.
func hgBaseBranch(lenv ladder.Env, proj string) string {
	if b, ok := lenv.(interface{ BaseBranch(proj string) string }); ok {
		return b.BaseBranch(proj)
	}
	return "HEAD"
}

// hgLadderEnvFor builds the production git environment for one hook call.
// Tests replace it to point it at a scratch home.
var hgLadderEnvFor = func(cfg map[string]any) ladder.Env {
	return ladder.GitEnv{
		Config:  func(string) map[string]any { return cfg },
		Timeout: 8 * time.Second,
	}
}

func hgSplitLines(text string) []string { return ladder.SplitLines(text) }
