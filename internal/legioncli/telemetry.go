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
