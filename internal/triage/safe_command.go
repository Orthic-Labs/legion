package triage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// safeCommand is intentionally narrow: scratch checks and verdict adapters
// accept an executable plus plain arguments, never shell syntax. This keeps
// issue text from becoming a command or bypassing host hooks/permissions.
func safeCommand(ctx context.Context, line string) (*exec.Cmd, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.ContainsAny(line, ";&|$><`\n\r") {
		return nil, errors.New("command contains empty input or shell syntax")
	}
	argv := strings.Fields(line)
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return nil, errors.New("command has no executable")
	}
	return exec.CommandContext(ctx, argv[0], argv[1:]...), nil
}

func digestTicket(ticket Ticket) string {
	raw, _ := json.Marshal(ticket)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func digestText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func (d deliverer) validateSavedResult(ctx context.Context, tree string, ticket Ticket, saved deliveryResult) error {
	if saved.TicketID != ticket.ID || saved.TicketHash != digestTicket(ticket) || saved.Branch != "legion/"+ticket.ID || saved.Base != d.base || saved.CheckHash != digestText(ticket.Check) || saved.PlanRevision != d.planRevision || saved.OrderRevision != d.orderRevision || saved.Commit == "" {
		return fmt.Errorf("saved delivery result for %s is not bound to current ticket, check, or base", ticket.ID)
	}
	head, err := git(ctx, tree, "rev-parse", "HEAD")
	if err != nil || head != saved.Commit {
		return fmt.Errorf("saved delivery result for %s is not the current worktree head", ticket.ID)
	}
	commit, err := git(ctx, tree, "rev-parse", saved.Commit+"^{commit}")
	if err != nil || commit != saved.Commit {
		return fmt.Errorf("saved delivery result for %s names an unreadable candidate", ticket.ID)
	}
	if _, err := git(ctx, tree, "merge-base", "--is-ancestor", d.base, saved.Commit); err != nil {
		return fmt.Errorf("saved delivery result for %s is not based on requested revision", ticket.ID)
	}
	return nil
}
