package legioncli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"slices"

	"github.com/Orthic-Labs/legion/internal/telemetrydb"
)

// runTrace reads transcripts from the folders of the harnesses that Legion is
// installed for, and from those that this shell names.
func runTrace(args []string, out, errOut io.Writer) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errOut, "legion trace:", err)
		return 1
	}
	root := ""
	if exe, err := os.Executable(); err == nil {
		root = updateRootOfProgram(exe)
	}
	where := telemetrydb.Harnesses{Claude: []string{filepath.Join(home, ".claude")}, Codex: []string{filepath.Join(home, ".codex")}}
	if who, err := user.Current(); err == nil {
		where.Claude = append(where.Claude, filepath.Join(who.HomeDir, ".claude"))
		where.Codex = append(where.Codex, filepath.Join(who.HomeDir, ".codex"))
	}
	for _, dir := range append(updateProfilesRead(root), os.Getenv("CLAUDE_CONFIG_DIR")) {
		if dir != "" {
			where.Claude = append(where.Claude, dir)
		}
	}
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		where.Codex = append(where.Codex, dir)
	}
	return telemetrydb.RunTrace(context.Background(), home, where, args, out, errOut)
}

func runTelemetry(args []string, out, errOut io.Writer) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errOut, "legion telemetry:", err)
		return 1
	}
	account, root := "", ""
	if who, err := user.Current(); err == nil {
		account = who.HomeDir
	}
	if exe, err := os.Executable(); err == nil {
		root = updateRootOfProgram(exe)
	}
	return telemetrydb.Run(context.Background(), telemetryHomes(home, account, updateProfilesRead(root)), args, out, errOut)
}

// telemetryHomes are the homes of the account whose hooks Legion runs, taken
// from the recorded Claude profiles: a profile in <home>/.claude has that home,
// and "" is the account's own. A home that is not among them stands alone.
func telemetryHomes(home, account string, profiles []string) telemetrydb.Homes {
	var all telemetrydb.Homes
	if account != "" && slices.Contains(profiles, "") {
		all = append(all, filepath.Clean(account))
	}
	for _, dir := range profiles {
		if at := filepath.Dir(dir); filepath.Base(dir) == ".claude" && !slices.Contains(all, at) {
			all = append(all, at)
		}
	}
	if home = filepath.Clean(home); !slices.Contains(all, home) {
		return telemetrydb.Homes{home}
	}
	return all
}
