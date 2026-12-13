// Command lg-install wires Legion into git and the shell and reverses it. It is
// the Go port of bin/lg-install; harness registration is `legion setup`.
package main

import (
	"os"
	"path/filepath"

	"github.com/Orthic-Labs/legion/internal/install"
)

func main() {
	root := ""
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		if dir := filepath.Dir(exe); filepath.Base(dir) == "bin" {
			root = filepath.Dir(dir)
		}
	}
	env, err := install.NewEnv(root, os.Stdout, os.Stderr)
	if err != nil {
		os.Stderr.WriteString("lg-install: " + err.Error() + "\n")
		os.Exit(1)
	}
	os.Exit(install.Main(os.Args[1:], &env))
}
