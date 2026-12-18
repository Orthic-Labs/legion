package legioncli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Orthic-Labs/legion/internal/browser"
)

const visualUsage = `Usage: legion audit visual capture --url PAGE --out FILE.png [--viewport WIDTHxHEIGHT] [--timeout DURATION]
       legion audit visual fetch

capture takes one screenshot of PAGE (an http or https address, a file: address
or a local file path) in Legion's own Chrome for Testing: one pinned build that
Legion downloads into its own folder and checks against its pinned SHA-256. The
browser runs headless over a pipe with a throwaway profile; when the command
ends, fails or is interrupted its whole process tree is killed and the profile
is deleted. No installed browser, browser path variable or other cached browser
is ever used. The default viewport is 1440x900 and the default timeout is 90s.
fetch only downloads and verifies the browser.
A capture that did not run prints GAP, the reason and the fetch command, writes
no PNG, and exits 1. The audit never edits the project it reports on.
Exit status: 0 captured, 1 GAP, 2 usage error.
`

var newVisualManager = browser.NewManager

func runAuditVisual(args []string, out, errOut io.Writer, jsonOut bool) int {
	if len(args) == 0 {
		fmt.Fprint(errOut, visualUsage)
		return 2
	}
	switch args[0] {
	case "capture":
		return runVisualCapture(args[1:], out, errOut, jsonOut)
	case "fetch":
		return runVisualFetch(args[1:], out, errOut, jsonOut)
	case "--help", "-h", "help":
		fmt.Fprint(out, visualUsage)
		return 0
	}
	fmt.Fprintf(errOut, "legion audit visual: unknown command %q\n", args[0])
	return 2
}

func visualOptions(command string, args []string, names map[string]bool, errOut io.Writer) (map[string]string, int) {
	values := map[string]string{}
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		if !names[name] {
			fmt.Fprintf(errOut, "legion audit visual %s: unsupported argument %q\n", command, args[i])
			return nil, 2
		}
		if _, seen := values[name]; seen {
			fmt.Fprintf(errOut, "legion audit visual %s: duplicate option %q\n", command, name)
			return nil, 2
		}
		if !hasValue {
			if i+1 >= len(args) {
				fmt.Fprintf(errOut, "legion audit visual %s: %s requires a value\n", command, name)
				return nil, 2
			}
			i++
			value = args[i]
		}
		if value == "" {
			fmt.Fprintf(errOut, "legion audit visual %s: %s requires a value\n", command, name)
			return nil, 2
		}
		values[name] = value
	}
	return values, 0
}

func runVisualCapture(args []string, out, errOut io.Writer, jsonOut bool) int {
	values, code := visualOptions("capture", args, map[string]bool{"--url": true, "--out": true, "--viewport": true, "--timeout": true}, errOut)
	if code != 0 {
		return code
	}
	if values["--url"] == "" || values["--out"] == "" {
		fmt.Fprintln(errOut, "legion audit visual capture: --url and --out are required")
		return 2
	}
	viewport := values["--viewport"]
	if viewport == "" {
		viewport = "1440x900"
	}
	width, height, err := browser.ParseViewport(viewport)
	if err != nil {
		fmt.Fprintln(errOut, "legion audit visual capture:", err)
		return 2
	}
	var timeout time.Duration
	if text := values["--timeout"]; text != "" {
		timeout, err = time.ParseDuration(text)
		if err != nil || timeout <= 0 {
			fmt.Fprintf(errOut, "legion audit visual capture: --timeout %q is not a positive duration\n", text)
			return 2
		}
	}
	target, err := browser.NormalizeTarget(values["--url"])
	if err != nil {
		fmt.Fprintln(errOut, "legion audit visual capture:", err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	manager, err := newVisualManager()
	if err != nil {
		return visualGap(err, out, errOut, jsonOut)
	}
	report, err := browser.CaptureFile(ctx, manager, browser.CaptureRequest{URL: target, Width: width, Height: height, Timeout: timeout}, abs(values["--out"]))
	if err != nil {
		return visualGap(err, out, errOut, jsonOut)
	}
	if jsonOut {
		return writeJSON(out, report)
	}
	fmt.Fprintf(out, "CAPTURED %s (%dx%d, %d bytes, sha256 %s) by %s, pinned %s\n", report.Out, report.Width, report.Height, report.Bytes, report.SHA256, report.Browser, report.Pinned)
	return 0
}

func runVisualFetch(args []string, out, errOut io.Writer, jsonOut bool) int {
	if _, code := visualOptions("fetch", args, map[string]bool{}, errOut); code != 0 {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	manager, err := newVisualManager()
	if err != nil {
		return visualGap(err, out, errOut, jsonOut)
	}
	exe, err := manager.Ensure(ctx)
	if err != nil {
		return visualGap(err, out, errOut, jsonOut)
	}
	if jsonOut {
		return writeJSON(out, map[string]string{"status": "FETCHED", "executable": exe, "pinnedVersion": manager.Version()})
	}
	fmt.Fprintf(out, "FETCHED Chrome for Testing %s at %s\n", manager.Version(), exe)
	return 0
}

func visualGap(err error, out, errOut io.Writer, jsonOut bool) int {
	if jsonOut {
		writeJSON(out, map[string]string{"status": "GAP", "reason": err.Error(), "fetch": browser.FetchCommand})
		return 1
	}
	fmt.Fprintf(errOut, "GAP visual-capture: %v\nFetch the browser with: %s\n", err, browser.FetchCommand)
	return 1
}
