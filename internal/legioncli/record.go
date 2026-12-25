package legioncli

import (
	"io"
	"os"
	"slices"
	"time"

	"github.com/Orthic-Labs/legion/internal/env"
	"github.com/Orthic-Labs/legion/internal/hooks"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// commands are the names Run knows beside the tools.
var commands = []string{"status", "inspect", "targets", "components", "stacks", "controls", "languages", "providers", "rules", "audit", "report", "explain", "fix", "quality", "setup", "update", "keys"}

// RunRecorded is Run with a record of the command. A hook makes its own record,
// and a telemetry query must change no file.
func RunRecorded(args []string, out, errOut io.Writer) int {
	run := commandRun(args)
	telemetry.OfCommand(run)
	code := Run(args, out, errOut)
	run.End(telemetry.None, "", code, nil)
	return code
}

func commandRun(args []string) *telemetry.Run {
	name := ""
	for _, a := range args {
		if a != "--json" {
			name = a
			break
		}
	}
	if _, tool := tools[name]; !tool && !slices.Contains(commands, name) || name == "hook" || name == "telemetry" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	who := telemetry.Who{Source: "cli", Name: name}
	if os.Getenv("GIT_INDEX_FILE") != "" || os.Getenv("GIT_DIR") != "" { // git sets them for its hooks
		who.Source = "git-hook"
	}
	who.Session, _ = env.SessionID()
	if dir, err := os.Getwd(); err == nil {
		who.Repo = hooks.CheckoutRoot(dir)
	}
	run := telemetry.New(home, time.Now())
	run.Start(who)
	return run
}
