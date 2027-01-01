package arcane

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

var errScratchCleanupUnconfirmed = errors.New("scratch command process-tree cleanup unconfirmed")

// scratchOutput is the synchronous proof runner's owned command boundary.
// Preserve actual output, but wait for the command to return after cancellation;
// no unrelated process or caller-owned subprocess may be targeted.
func scratchOutput(ctx context.Context, cmd *exec.Cmd, combined bool) ([]byte, error) {
	var out bytes.Buffer
	cmd.Stdout = &out
	if combined {
		cmd.Stderr = &out
	}
	err := runScratchProcess(ctx, cmd)
	return out.Bytes(), err
}
