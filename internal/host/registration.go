package host

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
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
		if !safeProjectionPath(path) {
			return RegistrationPlan{}, fmt.Errorf("registration: refusing unsafe path %q", path)
		}
		bytes := projections[path]
		before, exists := existing[path]
		if !owned(bytes, client.ID) {
			return RegistrationPlan{}, fmt.Errorf("registration: unowned projection %q", path)
		}
		if exists && string(before) == string(bytes) {
			continue
		}
		if exists && !owned(before, client.ID) {
			return RegistrationPlan{}, fmt.Errorf("registration: refusing foreign path %q", path)
		}
		m := Mutation{Path: path, After: digest(bytes), Bytes: append([]byte(nil), bytes...)}
		if exists {
			m.Before = digest(before)
			p.Rollback = append(p.Rollback, Mutation{Path: path, After: m.Before, Bytes: append([]byte(nil), before...)})
		} else {
			p.Rollback = append(p.Rollback, Mutation{Path: path})
		}
		p.Mutations = append(p.Mutations, m)
	}
	return p, nil
}

func Rollback(plan RegistrationPlan, current map[string][]byte) error {
	for _, m := range plan.Rollback {
		expected := planDigest(plan, m.Path)
		if expected == "" || !safeProjectionPath(m.Path) || m.Bytes != nil && (digest(m.Bytes) != m.After || !owned(m.Bytes, plan.Client.ID)) {
			return fmt.Errorf("registration: invalid rollback for %q", m.Path)
		}
		now, ok := current[m.Path]
		if !ok {
			if m.Bytes != nil {
				return fmt.Errorf("registration: refusing rollback of missing path %q", m.Path)
			}
			continue
		}
		if digest(now) != expected {
			return fmt.Errorf("registration: refusing rollback of changed path %q", m.Path)
		}
	}
	for _, m := range plan.Rollback {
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

func owned(b []byte, owner string) bool {
	remaining, ok := RemoveOwnedBlock(string(b), owner)
	return ok && remaining == ""
}

func safeProjectionPath(path string) bool {
	if strings.TrimSpace(path) != path || strings.ContainsAny(path, "\\\x00") {
		return false
	}
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, ":") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, " .") != part {
			return false
		}
	}
	return true
}
