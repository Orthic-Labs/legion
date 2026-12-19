package productstatus

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/Orthic-Labs/legion/internal/env"
)

// versionProbeTimeout bounds one `<command> --version`. The call prints one line
// and returns; a program that does not is reported unavailable, not waited for.
const versionProbeTimeout = 3 * time.Second

var versionNumbers = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// versionProbeCache holds one answer per program file as it stood (path, size,
// modification time), so a report that asks for forty tools starts the program
// once and a replaced program is asked again.
var versionProbeCache sync.Map

type versionProbeKey struct {
	path string
	size int64
	mod  int64
}

// commandVersionAtLeast is the probe kind "command-version". It finds the
// command as a shell would, runs `<command> --version`, reads the first
// dotted number of the output and compares it with min. It answers for the
// program that would run, which presence on PATH does not: an older `legion`
// is on PATH and has none of the subcommands a newer one gained. A pre-release
// suffix is ignored, so 1.0.10-rc1 counts as 1.0.10.
func commandVersionAtLeast(command, min string, environment *env.Env) bool {
	want, ok := parseVersion(min)
	if !ok {
		return false
	}
	path, ok := commandPath(command, environment)
	if !ok {
		return false
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	key := versionProbeKey{path, info.Size(), info.ModTime().UnixNano()}
	if cached, hit := versionProbeCache.Load(key); hit {
		have, _ := cached.([3]int)
		return versionAtLeast(have, want)
	}
	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if cmd.Run() != nil {
		return false
	}
	text := stdout.String()
	if len(text) > 512 {
		text = text[:512]
	}
	have, ok := parseVersion(text)
	if !ok {
		return false
	}
	versionProbeCache.Store(key, have)
	return versionAtLeast(have, want)
}

func parseVersion(text string) ([3]int, bool) {
	m := versionNumbers.FindStringSubmatch(text)
	if m == nil {
		return [3]int{}, false
	}
	var v [3]int
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return [3]int{}, false
		}
		v[i] = n
	}
	return v, true
}

func versionAtLeast(have, want [3]int) bool {
	for i := range have {
		if have[i] != want[i] {
			return have[i] > want[i]
		}
	}
	return true
}

// commandCompanionPresent is the probe kind "command-companion". The command
// must be on PATH and the directory named by companion, taken relative to the
// directory the command really sits in (links followed), must exist. A helper
// that is a launcher for files kept beside it is present only when those files
// are: a launcher left on PATH by an install that no longer ships them is not.
func commandCompanionPresent(command, companion string, environment *env.Env) bool {
	if companion == "" || filepath.IsAbs(companion) {
		return false
	}
	path, ok := commandPath(command, environment)
	if !ok {
		return false
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	st, err := os.Stat(filepath.Join(filepath.Dir(real), filepath.FromSlash(companion)))
	return err == nil && st.IsDir()
}
