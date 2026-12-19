package council

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Orthic-Labs/legion/internal/state"
)

// recordIDRE is a safe record id: lowercase letters and digits in hyphen-separated runs.
var recordIDRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// recordFolders maps a --mode to its folder under <legion home>/council.
var recordFolders = map[string]string{"DEBATE": "debates", "IDEATE": "ideas"}

// councilHomeDir is <legion home>/council, empty when no home directory is known.
func (d *Deps) councilHomeDir() (string, error) {
	home := d.Home
	if home == "" {
		h, err := os.UserHomeDir()
		if err != nil || h == "" {
			return "", nil
		}
		home = h
	}
	userDB, err := state.UserDBPath(state.HostPlatform(), home)
	if err != nil {
		return "", fmt.Errorf("council folder: %s", err)
	}
	return filepath.Join(filepath.Dir(userDB), "council"), nil
}

// cmdRecordDir prints, and creates, the folder of one debate or ideas record: the one place the Prana hub watches.
func (d *Deps) cmdRecordDir(args []string) int {
	specs := []flagSpec{
		{name: "mode", required: true, choices: []string{"DEBATE", "IDEATE"}},
		{name: "id", required: true},
	}
	usage := "usage: legion council record-dir --mode DEBATE|IDEATE --id <id>"
	values, code, done := d.parseFlags("legion council record-dir", usage, specs, args)
	if done {
		return code
	}
	if len(values["id"]) > 64 || !recordIDRE.MatchString(values["id"]) {
		return d.usageError(fmt.Sprintf("--id %q is not a safe slug: lowercase letters and digits in hyphen-separated runs, at most 64 characters", values["id"]))
	}
	root, err := d.councilHomeDir()
	if err != nil {
		return d.usageError(err.Error())
	}
	if root == "" {
		return d.usageError("no home directory is known; set HOME")
	}
	dir, err := filepath.Abs(filepath.Join(root, recordFolders[values["mode"]], values["id"]))
	if err != nil {
		return d.usageError(err.Error())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(d.Stderr, "error: %s\n", pyError(err, dir))
		return 1
	}
	fmt.Fprintln(d.Stdout, dir)
	return 0
}
