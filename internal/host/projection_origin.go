package host

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	ProjectionOriginInstalled   = "installed"
	ProjectionOriginDevelopment = "development"
)

// ClientProjectionInput is the native setup registry projection schema.
type ClientProjectionInput struct {
	ClientID               string   `json:"clientId"`
	Projection             string   `json:"projection"`
	SourceRoot             string   `json:"sourceRoot"`
	TargetRoot             string   `json:"targetRoot"`
	StateRoot              string   `json:"stateRoot"`
	Origin                 string   `json:"origin,omitempty"`
	Executable             string   `json:"executable,omitempty"`
	InstallRoot            string   `json:"installRoot,omitempty"`
	Generation             string   `json:"generation"`
	ExecutableRegistration bool     `json:"executableRegistration"`
	ExplicitOnly           bool     `json:"explicitOnly"`
	SkillIDs               []string `json:"skillIds"`
	HostConfigRoot         string   `json:"hostConfigRoot,omitempty"`
}

type projectionProfile struct {
	projection string
	executable bool
	explicit   bool
}

var projectionProfiles = map[string]projectionProfile{
	"claude-code": {"native-plugin", true, false},
	"codex":       {"agent-plugins-with-explicit-sidecar", true, true},
	"cursor":      {"agent-plugins-with-thin-sidecar", true, false},
	"pi":          {"skills-only", false, true},
	"antigravity": {"agent-plugins-portable-core", true, false},
	"devin":       {"devin-user", true, false},
}

// ValidateProjectionInput validates mechanical projection boundaries without
// reading host settings or mutating either client or Legion state.
func ValidateProjectionInput(in ClientProjectionInput) error {
	p, ok := projectionProfiles[in.ClientID]
	if !ok {
		return fmt.Errorf("unsupported client projection target %s", in.ClientID)
	}
	if p.projection != in.Projection || p.executable != in.ExecutableRegistration || p.explicit != in.ExplicitOnly {
		return fmt.Errorf("client projection profile does not match %s", in.ClientID)
	}
	if strings.TrimSpace(in.Generation) == "" || strings.ContainsAny(in.ClientID, `/\\:`) {
		return fmt.Errorf("client projection paths or generation are invalid")
	}
	for name, path := range map[string]string{"sourceRoot": in.SourceRoot, "targetRoot": in.TargetRoot, "stateRoot": in.StateRoot, "executable": in.Executable, "installRoot": in.InstallRoot, "hostConfigRoot": in.HostConfigRoot} {
		if path == "" && (name == "executable" || name == "installRoot" || name == "hostConfigRoot") {
			continue
		}
		if err := validateProjectionPath(name, path); err != nil {
			return err
		}
	}
	origin := in.Origin
	if origin == "" {
		origin = ProjectionOriginInstalled
	}
	switch origin {
	case ProjectionOriginInstalled:
		if in.Executable == "" || in.InstallRoot == "" {
			return fmt.Errorf("installed client projection must bind executable and install root")
		}
		if err := validateInstalledProjection(in); err != nil {
			return err
		}
	case ProjectionOriginDevelopment:
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("cannot establish development home")
		}
		native, err := installedStateRoot(home)
		if err != nil {
			return err
		}
		state, target := in.StateRoot, in.TargetRoot
		if pathWithin(state, native) || projectionPathsEqual(state, target) {
			return fmt.Errorf("development projection must use isolated state")
		}
		for _, candidate := range []string{home, os.Getenv("USERPROFILE"), os.Getenv("HOME")} {
			if candidate != "" && pathWithin(target, candidate) && !pathWithin(target, state) {
				return fmt.Errorf("development projection cannot target global client configuration")
			}
		}
	default:
		return fmt.Errorf("client projection origin must be exactly installed or development")
	}
	if in.ClientID == "pi" && in.ExecutableRegistration {
		return fmt.Errorf("Pi projection cannot register an executable Legion surface")
	}
	return nil
}

func validateProjectionPath(name, value string) error {
	if !filepath.IsAbs(value) || hasTraversal(value) {
		return fmt.Errorf("client projection %s is not an absolute safe path", name)
	}
	return nil
}

func hasTraversal(value string) bool {
	for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == "." || part == ".." {
			return true
		}
	}
	return false
}

func validateInstalledProjection(in ClientProjectionInput) error {
	for name, value := range map[string]string{"executable": in.Executable, "installRoot": in.InstallRoot, "sourceRoot": in.SourceRoot, "targetRoot": in.TargetRoot, "stateRoot": in.StateRoot} {
		if forbiddenProductionPath(value) {
			return fmt.Errorf("production client projection may not reference repo, dist, target, or node_modules paths (%s)", name)
		}
	}
	install := filepath.Clean(in.InstallRoot)
	executable := filepath.Clean(in.Executable)
	current := filepath.Join(install, "current")
	if filepath.Base(current) != "current" || filepath.Base(filepath.Dir(executable)) != "bin" || filepath.Dir(filepath.Dir(executable)) != current {
		return fmt.Errorf("installed client projection must bind stable current/bin/legion executable")
	}
	if filepath.Base(executable) != "legion" && !(runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(executable), "legion.exe")) {
		return fmt.Errorf("installed client projection executable must be legion")
	}
	if !pathWithin(in.SourceRoot, current) {
		return fmt.Errorf("installed client projection source escapes stable current")
	}
	if pathWithin(in.TargetRoot, current) || pathWithin(in.StateRoot, current) {
		return fmt.Errorf("installed client projection target/state may not mutate stable current")
	}
	return nil
}

func forbiddenProductionPath(value string) bool {
	for _, part := range strings.FieldsFunc(value, func(r rune) bool { return r == '/' || r == '\\' }) {
		switch strings.ToLower(part) {
		case "repo", "dist", "target", "node_modules":
			return true
		}
	}
	return false
}

func pathWithin(path, root string) bool {
	rel, err := filepath.Rel(projectionPathKey(root), projectionPathKey(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
