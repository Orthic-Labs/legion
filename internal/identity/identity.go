// Package identity owns Legion's fixed product identity.
package identity

import "sync"

// Identity is Legion's registration with shared RightKit services.
type Identity struct {
	StateEnvVar          string
	VendorDir            string
	AppDir               string
	XDGDir               string
	KeyEnvVar            string
	KeyHomeRelativeDir   []string
	KeyInitCommand       string
	HandoffProgram       string
	HandoffScriptVerb    string
	HandoffProduct       string
	ReportToolName       string
	ReportInformationURI string
	ReportTitle          string
}

var (
	once    sync.Once
	current Identity
)

// Declare installs Legion's identity. First call wins, matching Rust's
// process-global registration semantics.
func Declare() {
	once.Do(func() {
		current = Identity{
			StateEnvVar: "LEGION_STATE_ROOT", VendorDir: "Orthic Labs", AppDir: "Legion", XDGDir: "legion",
			KeyEnvVar: "ARCANE_KEY_DIR", KeyHomeRelativeDir: []string{".codex", "arcane-keys"}, KeyInitCommand: "legion keys init",
			HandoffProgram: "legion", HandoffScriptVerb: "script", HandoffProduct: "Legion",
			ReportToolName: "Legion", ReportInformationURI: "https://github.com/Orthic-Labs/legion", ReportTitle: "Legion Report",
		}
	})
}

// Current returns registered identity, declaring it first when necessary.
func Current() Identity {
	Declare()
	v := current
	v.KeyHomeRelativeDir = append([]string(nil), current.KeyHomeRelativeDir...)
	return v
}
