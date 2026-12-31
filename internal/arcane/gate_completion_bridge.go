package arcane

import (
	"errors"

	"github.com/Orthic-Labs/legion/internal/gatecompletion"
)

// GateCompletion returns the request-bound Gate completion store on the same
// durable database as Delivery. Gate remains the producer; Arcane only
// consumes the receipt/event and may forward it to its own or Pulse's outbox.
// The bridge deliberately exposes no Ledger-derived proof path.
func (c *Coordinator) GateCompletion() (*gatecompletion.Store, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("arcane: coordinator is closed")
	}
	return gatecompletion.NewStore(c.db)
}
