// Command lg-council is the Go port of bin/lg-council: the helper commands of the
// Council skill (digest, validate-record, validate-packet, nim-seat, lens, mix,
// seats, seat-payload, check-isolation, boundaries and the DEBATE mode's cruxes,
// debate-payload, debate-result, debate-events and validate-debate).
package main

import (
	"os"

	"github.com/Orthic-Labs/legion/internal/council"
)

func main() { os.Exit(council.Run(os.Args[1:], council.Deps{})) }
