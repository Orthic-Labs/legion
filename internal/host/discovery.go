package host

import "os"

// Discover never infers a client from installation directories. A client is
// discovered only from its session marker or an explicitly supplied selector.
// The client list is the descriptor list (DefaultHosts), so adding a host there
// adds it here.
func Discover(e Evidence) []Client {
	get := func(name string) string {
		if e.Environment != nil {
			return e.Environment[name]
		}
		return ""
	}
	specs := DefaultHosts()
	clients := make([]Client, 0, len(specs))
	for _, s := range specs {
		detected := false
		for _, group := range s.SessionEnv {
			all := len(group) > 0
			for _, name := range group {
				if get(name) == "" {
					all = false
				}
			}
			detected = detected || all
		}
		clients = append(clients, Client{ID: s.ID, DisplayName: s.DisplayName, Mechanism: s.Mechanism, Detected: detected, ExplicitOnly: s.ExplicitOnly})
	}
	return clients
}

// EnvironmentEvidence captures only the session markers the descriptor list
// names.
func EnvironmentEvidence() Evidence {
	e := Evidence{Environment: map[string]string{}}
	for _, s := range DefaultHosts() {
		for _, group := range s.SessionEnv {
			for _, k := range group {
				if v := os.Getenv(k); v != "" {
					e.Environment[k] = v
				}
			}
		}
	}
	return e
}
