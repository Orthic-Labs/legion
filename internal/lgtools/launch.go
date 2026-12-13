package lgtools

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// runChild runs a program with the given environment and standard streams and
// returns its exit status. A program that cannot start returns an error, as
// Python's subprocess.call does.
func runChild(env []string, stdin io.Reader, stdout, stderr io.Writer, name string, args ...string) (int, error) {
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 0, err
}

// envWith returns the current environment with key set to value.
func envWith(key, value string) []string {
	prefix := key + "="
	var out []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return append(out, prefix+value)
}

// isFile reports whether path is an existing regular file (os.path.isfile).
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// splitRelative joins a slash-separated entry path under root.
func splitRelative(root, entry string) string {
	parts := strings.Split(strings.ReplaceAll(entry, `\`, "/"), "/")
	return filepath.Join(append([]string{root}, parts...)...)
}

// venvPython returns the interpreter inside a virtual environment for this OS.
func venvPython(venv string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venv, "Scripts", "python.exe")
	}
	return filepath.Join(venv, "bin", "python")
}
