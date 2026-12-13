package host

import "fmt"

func Negotiate(client Client, descriptor Descriptor, requested []string) ([]Capability, error) {
	if err := descriptor.Validate(); err != nil {
		return nil, err
	}
	if !client.Detected {
		return nil, fmt.Errorf("client %q is not detected", client.ID)
	}
	if requested == nil {
		requested = Surfaces
	}
	result := make([]Capability, 0, len(requested))
	for _, name := range requested {
		s, ok := descriptor.Surfaces[name]
		if !ok {
			result = append(result, Capability{Client: client.ID, Surface: name, Fidelity: Unsupported, Mechanism: "none"})
			continue
		}
		result = append(result, Capability{Client: client.ID, Surface: name, Fidelity: s.Fidelity, Mechanism: s.Mechanism.Kind, Path: s.Mechanism.Path})
	}
	return result, nil
}
