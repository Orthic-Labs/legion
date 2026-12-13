package audit

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ReviewHostOptions contains only host selection. Resolution never starts a
// process; callers must validate before any later probe or launch.
type ReviewHostOptions struct {
	Claude string
}

var ErrReviewHostUnavailable = errors.New("incomplete:host-unavailable")

func invalidReviewHost(reason string) error {
	return fmt.Errorf("%w: %s", ErrReviewHostUnavailable, reason)
}

// AdmitReviewHost permits only Claude Code's controlled native transport.
func AdmitReviewHost(host string) error {
	switch host {
	case "claude-code":
		return nil
	case "codex":
		return errors.New("incomplete:host-capability:codex-controlled-generation-unavailable:required tool-less/schema/hard-output-token boundary unsupported by locked transport")
	default:
		return errors.New("incomplete:host-capability:unsupported harness")
	}
}

func nativeMagic(head []byte) bool {
	if len(head) >= 4 && string(head[:4]) == "\x7fELF" || len(head) >= 2 && string(head[:2]) == "MZ" {
		return true
	}
	for _, magic := range [][]byte{{0xfe, 0xed, 0xfa, 0xce}, {0xfe, 0xed, 0xfa, 0xcf}, {0xce, 0xfa, 0xed, 0xfe}, {0xcf, 0xfa, 0xed, 0xfe}, {0xca, 0xfe, 0xba, 0xbe}, {0xbe, 0xba, 0xfe, 0xca}} {
		if len(head) >= len(magic) && string(head[:len(magic)]) == string(magic) {
			return true
		}
	}
	return false
}

func interpreterLocation(path string) bool {
	lower := strings.ToLower(filepath.ToSlash(path))
	for _, prefix := range []string{"/opt/homebrew/opt/node", "/opt/homebrew/opt/python", "/opt/homebrew/cellar/node", "/opt/homebrew/cellar/python", "/usr/local/opt/node", "/usr/local/opt/python", "/usr/local/cellar/node", "/usr/local/cellar/python", "/usr/local/lib/node_modules", "/opt/homebrew/lib/node_modules", "/usr/bin/python"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	for _, part := range strings.Split(lower, "/") {
		for _, dir := range []string{".pyenv", "pyenv", ".nvm", "nvm", ".volta", "volta", ".fnm", "fnm", ".asdf", "asdf", ".bun", ".deno", "shims"} {
			if part == dir {
				return true
			}
		}
	}
	return false
}

func interpreterName(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	if interpreterLocation(path) {
		return true
	}
	for _, bad := range []string{"node", "nodejs", "bun", "python", "python3", "python3.11", "python3.12", "deno"} {
		if name == bad || strings.HasPrefix(name, bad+".") {
			return true
		}
	}
	return false
}

func rejectInterpreter(path string) error {
	current := path
	for range 40 {
		if interpreterName(current) {
			return errors.New("Claude executable is a Node/Python-class runtime (no-node-python)")
		}
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			break
		}
		target, err := os.Readlink(current)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(current), target)
		}
		current = target
	}
	if canonical, err := filepath.EvalSymlinks(path); err == nil && interpreterName(canonical) {
		return errors.New("Claude executable is a Node/Python-class runtime (no-node-python)")
	}
	return nil
}

func pathWithin(path, root string) bool {
	p, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	r, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(r, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func tempRoots() []string {
	roots := []string{os.TempDir(), os.Getenv("TMPDIR"), os.Getenv("TEMP"), os.Getenv("TMP")}
	if filepath.Separator == '/' {
		roots = append(roots, "/tmp", "/var/tmp", "/private/tmp", "/private/var/folders", "/var/folders", "/dev/shm")
	}
	return roots
}

// ValidateReviewExecutable rejects scripts, non-native files, interpreter
// runtimes, forbidden roots and temp/scratch paths before any host spawn.
func ValidateReviewExecutable(requested string, forbidden []string) (string, error) {
	if strings.TrimSpace(requested) == "" {
		return "", invalidReviewHost("invalid Claude executable")
	}
	absolute, err := filepath.Abs(requested)
	if err != nil {
		return "", invalidReviewHost("invalid Claude executable")
	}
	if interpreterErr := rejectInterpreter(absolute); interpreterErr != nil {
		return "", invalidReviewHost(interpreterErr.Error())
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", invalidReviewHost("invalid Claude executable")
	}
	for _, root := range forbidden {
		if pathWithin(absolute, root) || pathWithin(canonical, root) {
			return "", invalidReviewHost("Claude executable cannot come from the audited source, snapshot or run directory")
		}
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.Mode().IsRegular() {
		return "", invalidReviewHost("Claude executable must be a regular file")
	}
	file, err := os.Open(canonical)
	if err != nil {
		return "", invalidReviewHost("Claude executable unreadable")
	}
	head := make([]byte, 8)
	n, readErr := file.Read(head)
	_ = file.Close()
	if readErr != nil && readErr != io.EOF {
		return "", invalidReviewHost("Claude executable unreadable")
	}
	head = head[:n]
	if strings.HasPrefix(string(head), "#!") {
		return "", invalidReviewHost("Claude executable is a script, not a native executable")
	}
	if !nativeMagic(head) {
		return "", invalidReviewHost("Claude executable is not a native executable (Mach-O/ELF/PE)")
	}
	for _, root := range tempRoots() {
		if root != "" && (pathWithin(absolute, root) || pathWithin(canonical, root)) {
			return "", invalidReviewHost("Claude executable cannot come from a temp or scratch directory")
		}
	}
	if marker := embeddedInterpreterMarker(canonical); marker != "" {
		return "", invalidReviewHost("Claude executable embeds a Node/Python runtime (" + marker + ") (no-node-python)")
	}
	return canonical, nil
}

func embeddedInterpreterMarker(path string) string {
	markers := []string{"Py_Initialize", "PyBytesMain", "node::Start", "v8::Isolate"}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	const chunk, limit = 1 << 20, int64(1 << 30)
	window := make([]byte, 0, chunk+32)
	var total int64
	buf := make([]byte, chunk)
	for {
		n, err := file.Read(buf)
		if n > 0 {
			if total >= limit {
				return "unscannable-size"
			}
			total += int64(n)
			window = append(window, buf[:n]...)
			for _, marker := range markers {
				if strings.Contains(string(window), marker) {
					return marker
				}
			}
			if len(window) > 32 {
				window = append([]byte(nil), window[len(window)-32:]...)
			}
		}
		if err == io.EOF {
			return ""
		}
		if err != nil {
			return "unscannable"
		}
	}
}

// ResolveReviewHost selects an explicit Claude path or an absolute PATH
// candidate, then applies all pre-spawn validation. It performs no probing.
func ResolveReviewHost(options ReviewHostOptions, forbidden []string) (string, error) {
	if options.Claude != "" {
		return ValidateReviewExecutable(options.Claude, forbidden)
	}
	names := []string{"claude"}
	if filepath.Ext(os.Getenv("COMSPEC")) != "" || os.PathSeparator == '\\' {
		names = []string{"claude.exe"}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, name := range names {
			candidate := filepath.Join(dir, name)
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				return ValidateReviewExecutable(candidate, forbidden)
			}
		}
	}
	return "", invalidReviewHost("native Claude executable missing")
}
