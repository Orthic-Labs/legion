package hooks

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
)

type loopFailureClass int

const (
	loopFailureActual loopFailureClass = iota
	loopFailureExpected
	loopFailurePending
	loopFailureInfrastructure
)

func loopCommandSHA(command string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(command)))
	return hex.EncodeToString(sum[:])
}

func loopExpectedRed(ctx context.Context, q loopQuerier, command string, exitCode *int) bool {
	if exitCode == nil || *exitCode == 0 || *exitCode == 126 || *exitCode == 127 {
		return false
	}
	var declared sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT exit_code FROM evidence_entries WHERE phase = 'baseline' AND expected_fail = 1 AND result = 'fail' AND command_sha = ? ORDER BY id DESC LIMIT 1", loopCommandSHA(command)).Scan(&declared)
	if err != nil {
		return false
	}
	return !declared.Valid || declared.Int64 == int64(*exitCode)
}

func loopCriterionNote(ctx context.Context, q loopQuerier, command string, exitCode int) string {
	var entry string
	var expectedFail int
	var declared sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT entry, expected_fail, exit_code FROM evidence_entries WHERE kind = 'criterion' AND command_sha = ? ORDER BY id DESC LIMIT 1", loopCommandSHA(command)).Scan(&entry, &expectedFail, &declared)
	if err != nil {
		return ""
	}
	switch {
	case expectedFail == 0:
		return fmt.Sprintf(" Expected against observed: criterion %s expects a pass; observed exit code %d.", entry, exitCode)
	case declared.Valid:
		return fmt.Sprintf(" Expected against observed: criterion %s expects exit code %d; observed exit code %d.", entry, declared.Int64, exitCode)
	}
	return ""
}

func classifyLoopFailure(ctx context.Context, q loopQuerier, session, root string, c liveLoopCall) loopFailureClass {
	if c.kind != "shell" {
		return loopFailureActual
	}
	command := liveLoopRawCommand(c.input)
	if command == "" {
		return loopFailureActual
	}
	if loopExpectedRed(ctx, q, command, c.exitCode) {
		return loopFailureExpected
	}
	var pending int
	if q.QueryRowContext(ctx, "SELECT 1 FROM runs WHERE session = ? LIMIT 1", session).Scan(&pending) != nil {
		return loopFailureActual
	}
	identity, err := readLiveRunIdentity(ctx, root)
	if err != nil {
		return loopFailureActual
	}
	digest := sha256.Sum256([]byte(command + "\x00" + identity.commit))
	var status string
	var outcome sql.NullString
	err = q.QueryRowContext(ctx, "SELECT status, outcome FROM runs WHERE repo_key = ? AND request_digest = ? AND commit_sha = ? ORDER BY id DESC LIMIT 1", identity.repoKey, hex.EncodeToString(digest[:]), identity.commit).Scan(&status, &outcome)
	switch {
	case err != nil:
		return loopFailureActual
	case status == "submitted":
		return loopFailurePending
	case outcome.Valid && outcome.String == "infrastructure":
		return loopFailureInfrastructure
	}
	return loopFailureActual
}
