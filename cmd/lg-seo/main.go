// Command lg-seo is the Go launcher for bin/lg-seo. It finds the Legion checkout
// as the parent of the directory holding this binary, then forwards the
// arguments to the upstream SEO tool.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Orthic-Labs/legion/internal/lgtools"
)

func main() {
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "lg-seo: %v\n", err)
		os.Exit(1)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	root := filepath.Dir(filepath.Dir(exe))
	os.Exit(lgtools.RunSEO(root, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
