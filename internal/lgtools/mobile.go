package lgtools

import (
	"fmt"
	"io"
	"os/exec"

	"github.com/Orthic-Labs/legion/internal/repoctx"
)

const (
	mobileOptOutKey   = "MOBILEBUILDMCP_SENTRY_DISABLED"
	mobileOptOutValue = "true"
)

func mobileFail(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "lg-mobile-build: %s\n", message)
	return 2
}

// lookPathOrNil returns the resolved executable path, or nil when absent (shutil.which).
func lookPathOrNil(name string) any {
	path, err := exec.LookPath(name)
	if err != nil {
		return nil
	}
	return path
}

// RunMobile is bin/lg-mobile-build: a preflight report, or the mobilebuildmcp
// CLI with telemetry opted out.
func RunMobile(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return mobileFail(stderr, "usage: legion mobile-build preflight | legion mobile-build <mobilebuildmcp CLI arguments>")
	}
	if args[0] == "preflight" {
		mobile := lookPathOrNil("mobilebuildmcp")
		apple := lookPathOrNil("legion")
		report := repoctx.PyJSONIndent(repoctx.Object{
			{Key: "mobilebuildmcp", Value: repoctx.Object{
				{Key: "role", Value: "build, test, run, simulator, device, logs"},
				{Key: "path", Value: mobile},
				{Key: "found", Value: mobile != nil},
			}},
			{Key: "legion_apple", Value: repoctx.Object{
				{Key: "role", Value: "legion apple extras and native routes"},
				{Key: "path", Value: apple},
				{Key: "found", Value: apple != nil},
			}},
			{Key: "telemetry_opt_out", Value: mobileOptOutKey + "=" + mobileOptOutValue},
		}, 2)
		fmt.Fprintln(stdout, report)
		if mobile != nil && apple != nil {
			return 0
		}
		return 1
	}
	if args[0] == "mcp" {
		return mobileFail(stderr, "MCP mode is not used; run the CLI command instead")
	}
	binary, err := exec.LookPath("mobilebuildmcp")
	if err != nil {
		return mobileFail(stderr, "mobilebuildmcp is not on PATH; run 'legion mobile-build preflight' and follow references/tool-setup.md")
	}
	code, err := runChild(envWith(mobileOptOutKey, mobileOptOutValue), stdin, stdout, stderr, binary, args...)
	if err != nil {
		fmt.Fprintf(stderr, "lg-mobile-build: %v\n", err)
		return 1
	}
	return code
}
