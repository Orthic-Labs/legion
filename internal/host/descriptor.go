package host

import (
	"encoding/json"
	"fmt"
	"os"
)

func LoadDescriptor(path string) (Descriptor, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Descriptor{}, err
	}
	var d Descriptor
	if err := json.Unmarshal(b, &d); err != nil {
		return d, fmt.Errorf("host descriptor: %w", err)
	}
	if err := d.Validate(); err != nil {
		return d, err
	}
	return d, nil
}

func (d Descriptor) Validate() error {
	if d.SchemaVersion != SchemaVersion {
		return fmt.Errorf("host descriptor: unsupported schemaVersion %d", d.SchemaVersion)
	}
	if d.Kind != "legion-host-descriptor" || d.ID == "" || d.DisplayName == "" {
		return fmt.Errorf("host descriptor: invalid identity")
	}
	if d.InstallOwner != "adapter" && d.InstallOwner != "plugin" && d.InstallOwner != "external" {
		return fmt.Errorf("host descriptor: invalid installOwner")
	}
	for name, s := range d.Surfaces {
		if !contains(Surfaces, name) {
			return fmt.Errorf("host descriptor: unknown surface %q", name)
		}
		if s.Fidelity != Strong && s.Fidelity != Degraded && s.Fidelity != Unsupported {
			return fmt.Errorf("host descriptor: invalid fidelity for %s", name)
		}
		if s.Mechanism.Kind == "" {
			return fmt.Errorf("host descriptor: empty mechanism for %s", name)
		}
	}
	return nil
}

func Detect(d Descriptor, e Evidence) (bool, error) {
	if err := d.Validate(); err != nil {
		return false, err
	}
	for _, p := range d.Detect.AnyOf {
		if e.Files[p] {
			return true, nil
		}
	}
	for _, n := range d.Detect.Env {
		if e.Environment[n] != "" {
			return true, nil
		}
	}
	return false, nil
}

func contains(xs []string, value string) bool {
	for _, x := range xs {
		if x == value {
			return true
		}
	}
	return false
}
