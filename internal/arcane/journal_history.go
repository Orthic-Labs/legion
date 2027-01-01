package arcane

import (
	"context"

	"github.com/bogusyogi/rightkit/rundb"

	"github.com/Orthic-Labs/legion/internal/arcanehistory"
	"github.com/Orthic-Labs/legion/internal/telemetry"
)

// CaptureHistory exposes Legion's existing local telemetry journal as a
// typed, privacy-filtered hand-off. It does not alter the recorder or write
// Ledger, archive, or sync state.
func CaptureHistory(ctx context.Context, home, generation string, from *arcanehistory.Cursor, policy arcanehistory.Policy) (arcanehistory.Batch, error) {
	return arcanehistory.Snapshot(ctx, telemetry.Journal(home), generation, from, policy)
}

// ExportHistory uses RightKit's rundb export format for an authorized local
// hand-off. No network or remote archive action occurs here.
func ExportHistory(ctx context.Context, home, folder, generation string, from *arcanehistory.Cursor, policy arcanehistory.Policy) (rundb.Manifest, error) {
	return arcanehistory.ExportRundb(ctx, telemetry.Journal(home), folder, generation, from, policy)
}
