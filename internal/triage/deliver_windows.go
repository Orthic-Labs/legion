package triage

import (
	"context"
	"errors"
	"os/exec"
)

func groupCommand(*exec.Cmd) {}

func lockTicket(context.Context, string) (func(), error) {
	return nil, errors.New("triage deliver: supported on macOS and Linux only")
}
