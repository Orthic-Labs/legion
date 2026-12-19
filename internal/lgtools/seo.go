package lgtools

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func seoFail(stderr io.Writer, message string) int {
	fmt.Fprintf(stderr, "legion seo: %s\n", message)
	return 2
}

// seoSkillDirs are where the seo skill, and with it the UPSTREAM record, sits
// under root. An installed release carries it as share/legion/assets/skills/seo
// (the release build flattens skill-library/library/<domain>/<skill> into
// assets/skills/<skill>) and in the plugin as plugin/skills/seo; a checkout
// holds it in the skill library.
func seoSkillDirs(root string) []string {
	return []string{
		filepath.Join(root, "share", "legion", "assets", "skills", "seo"),
		filepath.Join(root, "plugin", "skills", "seo"),
		filepath.Join(root, "skill-library", "library", "marketing", "seo"),
	}
}

// RunSEO is `legion seo`. It forwards the arguments to the upstream SEO tool's
// own interpreter in ~/.legion/tools/seo/<pin>. root is the directory that
// holds bin/legion: the install root of a release, or a Legion checkout. The
// UPSTREAM record is found under it by seoSkillDirs. The upstream tool is
// Python and stays outside this port; only the launcher is in Go.
func RunSEO(root string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var data []byte
	skillDir := ""
	var tried []string
	for _, dir := range seoSkillDirs(root) {
		raw, err := os.ReadFile(filepath.Join(dir, "UPSTREAM"))
		if err == nil {
			data, skillDir = raw, dir
			break
		}
		tried = append(tried, filepath.Join(dir, "UPSTREAM"))
	}
	if skillDir == "" {
		return seoFail(stderr, "cannot find the seo skill's UPSTREAM record; looked for "+strings.Join(tried, ", ")+
			". A release carries it, so this installation is incomplete: reinstall the release (`legion update` shows what is available; the owner applies it with `legion update --confirm`). In a source checkout it is skill-library/library/marketing/seo: check the skill library is checked out and run the checkout's bin/legion")
	}
	setup := filepath.Join(skillDir, "references", "setup.md")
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
		return seoFail(stderr, "upstream entry is not recorded; follow "+setup)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return seoFail(stderr, err.Error())
	}
	checkout := filepath.Join(home, ".legion", "tools", "seo", pin)
	venv := filepath.Join(checkout, "venv")
	python := venvPython(venv)
	if !isFile(python) {
		return seoFail(stderr, fmt.Sprintf("environment missing at %s; follow %s", venv, setup))
	}
	script := splitRelative(checkout, entry)
	if !isFile(script) {
		return seoFail(stderr, fmt.Sprintf("entry missing at %s", script))
	}
	code, err := runChild(os.Environ(), stdin, stdout, stderr, python, append([]string{script}, args...)...)
	if err != nil {
		fmt.Fprintf(stderr, "legion seo: %v\n", err)
		return 1
	}
	return code
}
