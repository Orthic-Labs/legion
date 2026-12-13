// Package host contains the host boundary. It discovers only explicitly
// declared clients, negotiates their declared surfaces, and plans reversible
// registrations without executing client-owned code.
package host

const SchemaVersion = 1

var Surfaces = []string{"instructions", "skills", "agents", "mcp", "hooks"}

type Fidelity string

const (
	Strong      Fidelity = "strong"
	Degraded    Fidelity = "degraded"
	Unsupported Fidelity = "unsupported"
)

type Surface struct {
	Fidelity  Fidelity  `json:"fidelity"`
	Mechanism Mechanism `json:"mechanism"`
	Note      string    `json:"note,omitempty"`
}

// Mechanism mirrors legion-host's descriptor contract. Keeping path, table
// & key separate prevents losing registration scope during JSON round trips.
type Mechanism struct {
	Kind  string `json:"kind"`
	Path  string `json:"path,omitempty"`
	Table string `json:"table,omitempty"`
	Key   string `json:"key,omitempty"`
}

type Descriptor struct {
	SchemaVersion int                `json:"schemaVersion"`
	Kind          string             `json:"kind"`
	ID            string             `json:"id"`
	DisplayName   string             `json:"displayName"`
	InstallOwner  string             `json:"installOwner"`
	Detect        DetectionRule      `json:"detect"`
	Surfaces      map[string]Surface `json:"surfaces"`
}

type DetectionRule struct {
	AnyOf []string `json:"anyOf,omitempty"`
	Env   []string `json:"env,omitempty"`
}

type Evidence struct {
	Files       map[string]bool
	Environment map[string]string
}

type Client struct {
	ID           string `json:"id"`
	DisplayName  string `json:"displayName"`
	Mechanism    string `json:"mechanism"`
	Detected     bool   `json:"detected"`
	ExplicitOnly bool   `json:"explicitOnly"`
}

type Capability struct {
	Client    string   `json:"client"`
	Surface   string   `json:"surface"`
	Fidelity  Fidelity `json:"fidelity"`
	Mechanism string   `json:"mechanism"`
	Path      string   `json:"path,omitempty"`
}
