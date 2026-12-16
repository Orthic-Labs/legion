package hooks

import "strings"

// hgGoQAProblem ports checks.go_qa_problem (G20). Go commands run directly.
// One that hands the run to another program (-exec, -toolexec) is refused,
// because that program could start work this shell does not admit.
func hgGoQAProblem(entries []ShellEntry) string {
	for _, e := range entries {
		if e.Exe != "go" {
			continue
		}
		for _, a := range e.Argv {
			for _, prefix := range []string{"-exec", "--exec", "-toolexec", "--toolexec"} {
				if strings.HasPrefix(a, prefix) {
					return "A Go command that runs through another program (-exec, -toolexec) is refused here: that program could start work this shell does not admit. Run the Go command without it."
				}
			}
		}
	}
	return ""
}
