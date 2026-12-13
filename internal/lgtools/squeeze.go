package lgtools

import (
	"fmt"
	"io"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

// defaultSqueezeMax is the squeeze.max_chars default of lg.py's schema. The
// user and repository configuration is not read by this port yet.
const defaultSqueezeMax = 6000

// RunSqueeze is bin/lg-squeeze: squeeze stdin to a size limit, keeping the
// full text in .legion/logs when it is shortened.
func RunSqueeze(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	limit, err := intFlag(args, "--max", defaultSqueezeMax)
	if err != nil {
		return fail(stderr, "lg-squeeze", err.Error())
	}
	proj, err := repoctx.ProjectRoot()
	if err != nil {
		return fail(stderr, "lg-squeeze", err.Error())
	}
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return fail(stderr, "lg-squeeze", err.Error())
	}
	text := repoctx.NormalizeText(string(raw))
	out, stats := repoctx.Squeeze(text, limit, 25, 60)
	fmt.Fprint(stdout, out)
	if stats.Squeezed {
		path, err := repoctx.SaveFullLog(text, proj, "squeeze")
		if err != nil {
			return fail(stderr, "lg-squeeze", err.Error())
		}
		fmt.Fprintf(stdout, "\n[legion: squeezed %d to %d chars; full output: %s]\n", stats.Raw, stats.Out, path)
	}
	return 0
}
