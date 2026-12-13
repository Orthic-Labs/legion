package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Orthic-Labs/legion/internal/xtask"
)

func releaseEnvironment() map[string]string {
	env := map[string]string{}
	for _, k := range []string{"STAGE_ACTION", "STAGE", "STAGE_ROOT", "STAGE_EVIDENCE_ROOT", "STAGE_SUMMARY_ROOT", "STAGE_PRODUCER", "STAGE_STATUS", "STAGE_EXIT_CODE", "RELEASE_VERSION", "SOURCE_REVISION", "RELEASE_PLATFORM", "RELEASE_ARCHITECTURE", "RUN_ID", "RUN_ATTEMPT"} {
		key := "RIGHT_GIT_" + k
		env[key] = os.Getenv(key)
	}
	return env
}

func releaseCommand(command string, env map[string]string) (any, error) {
	switch command {
	case "release-evidence-verification":
		return xtask.VerifyEvidence(env, env["RIGHT_GIT_STAGE_SUMMARY_ROOT"])
	case "release-stage-summary":
		dir := env["RIGHT_GIT_STAGE_ROOT"]
		if dir == "" {
			return nil, errors.New("RIGHT_GIT_STAGE_ROOT is required")
		}
		summary, err := xtask.BuildStageSummary(env, env["RIGHT_GIT_STAGE_EVIDENCE_ROOT"], time.Now())
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		b, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			return nil, err
		}
		tmp, err := os.CreateTemp(dir, ".stage-summary-*")
		if err != nil {
			return nil, err
		}
		name := tmp.Name()
		defer os.Remove(name)
		_, writeErr := tmp.Write(append(b, 10))
		if err := errors.Join(writeErr, tmp.Close()); err != nil {
			return nil, err
		}
		if err := os.Rename(name, filepath.Join(dir, "stage-summary.json")); err != nil {
			return nil, err
		}
		return summary, nil
	default:
		return nil, fmt.Errorf("unknown release command %q", command)
	}
}
