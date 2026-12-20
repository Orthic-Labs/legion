// Package registrydata carries Legion's release-owned command inputs.
// Inspected repositories must never supply their own provider composition.
package registrydata

import (
	"embed"
	"io/fs"
)

//go:embed providers.json security-lenses.json native-lint-pins.json controls/packs rules
var registry embed.FS

func Files() fs.FS { return registry }
