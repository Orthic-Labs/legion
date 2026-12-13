package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

type Mutation struct {
	Path   string `json:"path"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Bytes  []byte `json:"bytes,omitempty"`
}
type RegistrationPlan struct {
	Client    Client     `json:"client"`
	Mutations []Mutation `json:"mutations"`
	Rollback  []Mutation `json:"rollback"`
}

func PlanRegistration(client Client, existing map[string][]byte, projections map[string][]byte) (RegistrationPlan, error) {
	if client.ID == "" {
		return RegistrationPlan{}, fmt.Errorf("registration: client is required")
	}
	p := RegistrationPlan{Client: client}
	paths := make([]string, 0, len(projections))
	for path := range projections {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		bytes := projections[path]
		before, exists := existing[path]
		if exists && string(before) == string(bytes) {
			continue
		}
		if exists && !owned(before) {
			return RegistrationPlan{}, fmt.Errorf("registration: refusing foreign path %q", path)
		}
		m := Mutation{Path: path, After: digest(bytes), Bytes: bytes}
		if exists {
			m.Before = digest(before)
			p.Rollback = append(p.Rollback, Mutation{Path: path, After: m.Before, Bytes: before})
		} else {
			p.Rollback = append(p.Rollback, Mutation{Path: path})
		}
		p.Mutations = append(p.Mutations, m)
	}
	return p, nil
}

func Rollback(plan RegistrationPlan, current map[string][]byte) error {
	for _, m := range plan.Rollback {
		if now, ok := current[m.Path]; ok && digest(now) != planDigest(plan, m.Path) {
			return fmt.Errorf("registration: refusing rollback of changed path %q", m.Path)
		}
		if m.Bytes == nil {
			delete(current, m.Path)
		} else {
			current[m.Path] = append([]byte(nil), m.Bytes...)
		}
	}
	return nil
}

func planDigest(plan RegistrationPlan, path string) string {
	for _, m := range plan.Mutations {
		if m.Path == path {
			return m.After
		}
	}
	return ""
}

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func owned(b []byte) bool    { return len(b) >= 8 && string(b[:8]) == "# legion" }
