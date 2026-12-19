package lgtools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func seoFail(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "lg-seo: %s\n", message)
	return 2
}

// RunSEO is bin/lg-seo. It forwards the arguments to the upstream SEO tool's
// own interpreter in ~/.legion/tools/seo/<pin>. root is the Legion checkout,
// whose library/ holds the UPSTREAM record. The upstream tool is Python and
// stays outside this port; only the launcher is in Go.
func RunSEO(root string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	data, err := os.ReadFile(filepath.Join(root, "library", "marketing", "seo", "UPSTREAM"))
	if err != nil {
		return seoFail(stderr, fmt.Sprintf("cannot read UPSTREAM: %v. The seo skill lives in the shared skill library; run `legion install library` to install and link it", err))
	}
	values := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if idx := strings.Index(line, ":"); idx >= 0 {
			values[strings.TrimSpace(line[:idx])] = strings.TrimSpace(line[idx+1:])
		}
	}
	pin := values["pin"]
	entry := values["entry"]
	if pin == "" {
		return seoFail(stderr, "UPSTREAM has no pin")
	}
	if entry == "" || strings.HasPrefix(entry, "unrecorded") {
		return seoFail(stderr, "upstream entry is not recorded; follow library/marketing/seo/references/setup.md")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return seoFail(stderr, err.Error())
	}
	checkout := filepath.Join(home, ".legion", "tools", "seo", pin)
	venv := filepath.Join(checkout, "venv")
	python := venvPython(venv)
	if !isFile(python) {
		return seoFail(stderr, fmt.Sprintf("environment missing at %s; follow library/marketing/seo/references/setup.md", venv))
	}
	script := splitRelative(checkout, entry)
	if !isFile(script) {
		return seoFail(stderr, fmt.Sprintf("entry missing at %s", script))
	}
	code, err := runChild(os.Environ(), stdin, stdout, stderr, python, append([]string{script}, args...)...)
	if err != nil {
		fmt.Fprintf(stderr, "lg-seo: %v\n", err)
		return 1
	}
	return code
}
