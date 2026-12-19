package host

import (
	"encoding/json"
	"strings"
	"testing"
)

// A host registered by 1.0.8 or 1.0.9 holds a path to the plugin's old hook
// launcher. Nothing Legion registers is meant to keep such a path: every host is
// registered by handing it the plugin directory, and it reads the hook commands
// from that copy's own files. If a descriptor ever carried a launcher path of its
// own, `legion update` would leave it pointing at the old name after a rename.
func TestNoHostDescriptorCarriesALauncherPath(t *testing.T) {
	for _, spec := range DefaultHosts() {
		raw, err := json.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		for _, needle := range []string{"lg" + "-hook", "legion-hook"} {
			if strings.Contains(string(raw), needle) {
				t.Errorf("%s carries %q; a host takes the plugin directory and reads its own hook files, so an update replaces the launcher path with the copy", spec.ID, needle)
			}
		}
	}
}
