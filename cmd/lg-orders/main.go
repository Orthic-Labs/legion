// Command lg-orders is the native Go port of the Python lg-orders tool; the logic
// lives in internal/lgtask.
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/lgtask"
	"modernc.org/sqlite"
)

func main() { os.Exit(lgtask.RunOrders(lgtask.DefaultEnv(&sqlite.Driver{}), os.Args[1:])) }
