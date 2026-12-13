// Package lgtools holds the command logic of the lg-* repository CLIs. Each
// Run function is the body of one Python bin script; the cmd/ mains only
// forward arguments, standard streams and the exit status.
package lgtools

import (
	"fmt"
	"strconv"
)

// indexOf returns the first index of flag in args, or -1 (argv.index).
func indexOf(args []string, flag string) int {
	for i, a := range args {
		if a == flag {
			return i
		}
	}
	return -1
}

// hasFlag reports whether flag appears in args.
func hasFlag(args []string, flag string) bool {
	return indexOf(args, flag) >= 0
}

// strFlag returns the argument after flag. ok is false when flag is absent and
// an error is returned when flag has no value.
func strFlag(args []string, flag string) (string, bool, error) {
	i := indexOf(args, flag)
	if i < 0 {
		return "", false, nil
	}
	if i+1 >= len(args) {
		return "", false, fmt.Errorf("missing value for %s", flag)
	}
	return args[i+1], true, nil
}

// intFlag returns the integer after flag, or def when flag is absent.
func intFlag(args []string, flag string, def int) (int, error) {
	raw, ok, err := strFlag(args, flag)
	if err != nil {
		return 0, err
	}
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s: %q", flag, raw)
	}
	return n, nil
}

// flagValues returns the arguments after flag that do not start with "--".
func flagValues(args []string, flag string) []string {
	i := indexOf(args, flag)
	if i < 0 {
		return nil
	}
	var out []string
	for _, a := range args[i+1:] {
		if len(a) < 2 || a[:2] != "--" {
			out = append(out, a)
		}
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// clampSlice returns the first n items of items, as Python items[:n].
func clampSlice(items []string, n int) []string {
	if n < 0 {
		n = 0
	}
	return items[:minInt(n, len(items))]
}

func fail(stderr interface{ Write([]byte) (int, error) }, tool, message string) int {
	fmt.Fprintf(stderr, "%s: %s\n", tool, message)
	return 1
}
