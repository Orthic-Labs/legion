// Command lg-foundation is the Go replacement for bin/lg-foundation. It only
// forwards the arguments, the standard streams and the exit status to the
// foundation package.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/foundation"
)

func main() {
	os.Exit(foundation.Run(os.Args[1:], os.Stdout, os.Stderr))
}
