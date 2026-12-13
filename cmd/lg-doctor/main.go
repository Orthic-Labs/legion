// Command lg-doctor is the native Go port of the Python lg-doctor tool; the logic
// lives in internal/lgtask.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtask"
	"modernc.org/sqlite"
)

func main() { os.Exit(lgtask.RunDoctor(lgtask.DefaultEnv(&sqlite.Driver{}), os.Args[1:])) }
