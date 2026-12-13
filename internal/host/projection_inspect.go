package host

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const setupOwnershipMarker = "legion-host-setup-registry-v1"

var projectionMechanisms = map[string]string{
	"claude-code": "claude-native-plugin", "codex": "codex-agent-plugins", "cursor": "cursor-agent-plugins",
	"pi": "pi-skills-only", "antigravity": "antigravity-agent-plugins-portable-core", "devin": "devin-user-surfaces",
}

// readProjectionFile never follows an unverified child link. Rechecking
// identity after opening also rejects replacement between inspection & read.
func readProjectionFile(root, name string) ([]byte, error) {
	if !safeProjectionPath(name) {
		return nil, fmt.Errorf("unsafe projection path")
	}
	path := root
	var info os.FileInfo
	var err error
	for _, part := range strings.Split(name, "/") {
		path = filepath.Join(path, part)
		info, err = os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("projection path contains a link")
		}
	}
	const limit = 64 << 20
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("invalid projection file")
	}
	f, err := os.OpenInRoot(root, filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, fmt.Errorf("projection identity changed")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != info.Size() {
		return nil, fmt.Errorf("projection size changed")
	}
	return b, nil
}

func projectionOptional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func inspectProjectionRoots(in ClientProjectionInput) error {
	if in.Origin == "installed" {
		if err := verifyProjectionReleasePaths(in.InstallRoot, in.Executable); err != nil {
			return err
		}
		for _, path := range []string{in.StateRoot, in.TargetRoot, in.SourceRoot} {
			if projectionCheckout(path) {
				return fmt.Errorf("projection references source checkout")
			}
		}
	}
	for _, root := range []string{in.SourceRoot, in.StateRoot, in.TargetRoot} {
		for current := filepath.Clean(root); ; current = filepath.Dir(current) {
			entry, err := os.Lstat(current)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err == nil && entry.Mode()&os.ModeSymlink != 0 {
				if in.Origin != "installed" || root != in.SourceRoot || current != filepath.Join(in.InstallRoot, "current") {
					return fmt.Errorf("projection parent link is unproven")
				}
				resolved, err := filepath.EvalSymlinks(current)
				if err != nil || !pathWithin(resolved, in.InstallRoot) {
					return fmt.Errorf("installed release link outside installation")
				}
			} else if err == nil && !entry.IsDir() {
				return fmt.Errorf("projection root is not a directory")
			}
			if filepath.Dir(current) == current {
				break
			}
		}
	}
	marker, err := readProjectionFile(in.StateRoot, ".legion-owned")
	if err != nil || string(marker) != setupOwnershipMarker {
		return fmt.Errorf("projection state root ownership unproven")
	}
	return nil
}

// InspectClientProjection observes only the selected release paths, never
// reading unrelated host content or adopting a target without its ledger.
func InspectClientProjection(in ClientProjectionInput) (map[string]any, error) {
	if in.Origin == "" {
		in.Origin = "installed"
	}
	if err := ValidateProjectionInput(in); err != nil {
		return nil, err
	}
	if err := inspectProjectionRoots(in); err != nil {
		return nil, err
	}
	files, _, err := ProjectionSource(in.SourceRoot, in.ClientID, in.SkillIDs...)
	if err != nil {
		return nil, err
	}
	ledgerName := "integrations/projections/" + in.ClientID + ".json"
	raw, err := readProjectionFile(in.StateRoot, ledgerName)
	hasLedger := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	_, targetErr := os.Lstat(in.TargetRoot)
	if targetErr != nil && !errors.Is(targetErr, os.ErrNotExist) {
		return nil, targetErr
	}
	ownership := "available"
	conflicts := []string{}
	preserved := []string{}
	stale := targetErr != nil
	var ledger ProjectionLedger
	if hasLedger {
		ledger, err = DecodeProjectionLedger(raw)
		if err != nil {
			return nil, err
		}
		// An older generation can prove ownership while still requiring refresh.
		binding := ProjectionLedgerMetadata{ClientID: in.ClientID, Origin: in.Origin, Projection: in.Projection, Generation: ledger.Generation, TargetRoot: in.TargetRoot, Executable: projectionOptional(in.Executable), InstallRoot: projectionOptional(in.InstallRoot)}
		if !ledger.ClaimMatches(binding) {
			ownership = "invalid"
			conflicts = append(conflicts, filepath.Join(in.StateRoot, filepath.FromSlash(ledgerName)))
		} else {
			ownership = "legion"
		}
		stale = stale || ledger.Generation != in.Generation
	} else if targetErr == nil {
		ownership = "unproven"
		stale = true
	}
	paths := make([]string, 0, len(files))
	for path, expected := range files {
		paths = append(paths, path)
		got, err := readProjectionFile(in.TargetRoot, path)
		if errors.Is(err, os.ErrNotExist) {
			stale = true
			continue
		}
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(got, expected) {
			if ownership == "legion" && (ledger.Files[path] != "" || in.Projection != "skills-only") {
				stale = true
			} else {
				conflicts = append(conflicts, filepath.Join(in.TargetRoot, filepath.FromSlash(path)))
			}
		} else if ownership == "legion" && ledger.Files[path] != DigestBytes(got) {
			stale = true
		}
	}
	for path := range ledger.Files {
		if _, exists := files[path]; !exists {
			stale = true
		}
	}
	if targetErr == nil {
		err = filepath.WalkDir(in.TargetRoot, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == in.TargetRoot {
				return nil
			}
			rel, err := filepath.Rel(in.TargetRoot, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			unit, _, _ := strings.Cut(rel, "/")
			if in.Projection == "skills-only" {
				selected := false
				for _, id := range in.SkillIDs {
					if id == unit {
						selected = true
						break
					}
				}
				if !selected {
					if entry.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
			}
			if in.Projection == "devin-user" && unit != "agents" && unit != "skills" {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.IsDir() {
				if _, ok := files[rel]; !ok && ledger.Files[rel] == "" {
					preserved = append(preserved, path)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(paths)
	sort.Strings(conflicts)
	sort.Strings(preserved)
	missing := ProjectionMissingSurfaces(in.ClientID, files)
	if in.ExecutableRegistration && ProjectionRegistrationAbsent(in.ClientID, in.HostConfigRoot) {
		missing = append(missing, "host-registration")
	}
	state := "current"
	switch {
	case len(files) == 0:
		state = "unavailable"
	case len(conflicts) > 0:
		state = "foreign"
	case stale:
		state = "stale"
	case len(missing) > 0:
		state = "degraded"
	}
	remediation := []string{}
	if state != "current" {
		remediation = append(remediation, "legion setup repair --confirm")
		if in.Projection == "skills-only" {
			remediation = append(remediation, "Pi remains Baseline; no executable Legion registration is created")
		}
	}
	return map[string]any{"clientId": in.ClientID, "selectedMechanism": projectionMechanisms[in.ClientID], "projection": in.Projection, "sourceRoot": in.SourceRoot, "targetRoot": in.TargetRoot, "origin": in.Origin, "executable": projectionOptional(in.Executable), "installRoot": projectionOptional(in.InstallRoot), "state": state, "ownership": ownership, "generation": projectionOptional(ledger.Generation), "expectedGeneration": in.Generation, "executableRegistration": in.ExecutableRegistration, "explicitOnly": in.ExplicitOnly, "files": paths, "missingSurfaces": missing, "preserved": preserved, "conflicts": conflicts, "remediation": remediation}, nil
}
