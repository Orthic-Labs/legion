package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// HostStatus is the read-only state of one host. Nothing here runs a host CLI.
type HostStatus struct {
	ID               string         `json:"id"`
	DisplayName      string         `json:"displayName"`
	Detected         bool           `json:"detected"`
	Binary           string         `json:"binary,omitempty"`
	State            string         `json:"state"`
	Scope            string         `json:"scope,omitempty"`
	InstalledVersion string         `json:"installedVersion,omitempty"`
	RecordedVersion  string         `json:"recordedVersion,omitempty"`
	RecordsVersion   bool           `json:"recordsVersion,omitempty"`
	SourceVersion    string         `json:"sourceVersion,omitempty"`
	Evidence         []string       `json:"evidence,omitempty"`
	Stray            []StrayFinding `json:"stray,omitempty"`
	Reason           string         `json:"reason,omitempty"`
	// Notice is what the user has to do before the harness runs the hooks.
	Notice      string `json:"notice,omitempty"`
	binaryError error
}

type hostProbeResult struct {
	Registered      bool
	Scope           string
	Version         string
	RecordedVersion string
	Stale           bool
	Evidence        []string
	Notice          string
	Err             error
}

type hostProbeFunc func(spec HostSpec, env HostEnv) hostProbeResult

var hostProbes = map[string]hostProbeFunc{
	ProbeClaudePlugins: probeClaudePlugins,
	ProbeCodexConfig:   probeCodexConfig,
	ProbePluginCopy:    probePluginCopy,
	ProbePiPackages:    probePiPackages,
	ProbeOwnedFile:     probeOwnedFile,
}

// releaseVersion reads a stable release folder name, 0.179.0 or
// 0.179.0-x86_64-pc-windows-msvc; releases are ordered numerically.
func releaseVersion(name string) (v [3]uint64, ok bool) {
	number, target, _ := strings.Cut(name, "-")
	if target != "" && !strings.HasPrefix(target, "x86_64-") && !strings.HasPrefix(target, "aarch64-") {
		return v, false
	}
	parts := strings.Split(number, ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func laterRelease(a, b [3]uint64) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func regularProgram(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// reachableProgram is the file path leads to, with its links read one by one.
// Windows does not let a program started over SSH pass through a junction a user
// made, and does let it read where the junction points.
func reachableProgram(path string) string {
	for _, p := range []string{followLinks(path), path} {
		if p != "" && regularProgram(p) {
			return p
		}
	}
	return ""
}

func followLinks(path string) string {
	root := filepath.VolumeName(path) + string(filepath.Separator)
	rest := strings.Split(strings.TrimPrefix(path, root), string(filepath.Separator))
	at := root
	for links := 0; len(rest) > 0; {
		next := filepath.Join(at, rest[0])
		rest = rest[1:]
		target, err := os.Readlink(next)
		if err != nil {
			at = next
			continue
		}
		if links++; links > 40 {
			return ""
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(at, target)
		}
		root = filepath.VolumeName(target) + string(filepath.Separator)
		rest = append(strings.Split(strings.TrimPrefix(filepath.Clean(target), root), string(filepath.Separator)), rest...)
		at = root
	}
	return at
}

// danglingLink reports a link whose target is gone: it still names its family.
func danglingLink(path string) bool {
	_, linkErr := os.Lstat(path)
	_, targetErr := os.Stat(path)
	return linkErr == nil && os.IsNotExist(targetErr)
}

// packageProgram uses one readable current pointer or one versioned package
// family. Filesystem timestamps and versions cannot identify the active family.
func packageProgram(root string) (string, error) {
	families, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	var current, currentFamily string
	for _, family := range families {
		if !family.IsDir() {
			continue
		}
		link := filepath.Join(root, family.Name(), "current")
		p := filepath.Join(link, "bin", "codex.exe")
		if _, err := os.Stat(p); os.IsNotExist(err) && !danglingLink(link) {
			continue
		}
		if currentFamily != "" {
			return "", fmt.Errorf("more than one package family has a current executable or an unreadable current path")
		}
		currentFamily = family.Name()
		current = reachableProgram(p)
	}
	if current != "" {
		return current, nil
	}

	var fallback string
	var familyFound bool
	for _, family := range families {
		if !family.IsDir() || (currentFamily != "" && family.Name() != currentFamily) {
			continue
		}
		releaseRoot := filepath.Join(root, family.Name(), "releases")
		releases, err := os.ReadDir(releaseRoot)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		var bestVersion [3]uint64
		var foundInFamily bool
		for _, release := range releases {
			if !release.IsDir() {
				continue
			}
			p := filepath.Join(releaseRoot, release.Name(), "bin", "codex.exe")
			info, err := os.Stat(p)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return "", err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			if familyFound {
				return "", fmt.Errorf("more than one package family has release executables but no usable current")
			}
			foundInFamily = true
			if v, ok := releaseVersion(release.Name()); ok && (fallback == "" || laterRelease(v, bestVersion)) {
				fallback, bestVersion = p, v
			}
		}
		familyFound = familyFound || foundInFamily
	}
	if (familyFound || currentFamily != "") && fallback == "" {
		return "", fmt.Errorf("no usable current or stable versioned executable in %s", root)
	}
	return fallback, nil
}

// chosenProgram is the program on PATH, or else the installed package in use. A
// program an earlier installer left in one of BinaryPlaces is taken last, also
// when PATH names it.
func chosenProgram(spec HostSpec, env HostEnv) (string, error) {
	onPath := ""
	if spec.Binary != "" && env.LookPath != nil {
		// A program of the working directory comes with an error and is not taken.
		if p, err := env.LookPath(spec.Binary); err == nil {
			onPath = p
		}
	}
	leftover := false
	for _, place := range spec.BinaryPlaces {
		leftover = leftover || strings.EqualFold(filepath.Clean(onPath), filepath.Clean(hostPath(env.Home, place)))
	}
	if onPath != "" && !leftover {
		return onPath, nil
	}
	if spec.BinaryCommand != "" {
		if p := reachableProgram(hostPath(env.Home, spec.BinaryCommand)); p != "" {
			return p, nil
		}
	}
	if spec.BinaryPackageRoot != "" {
		p, err := packageProgram(env.ConfigPath(spec.BinaryPackageRoot))
		if p != "" {
			return p, nil
		}
		if err != nil {
			return "", fmt.Errorf("%s registration cannot select a program: %v; put the intended %s on PATH", spec.DisplayName, err, spec.Binary)
		}
	}
	for _, place := range spec.BinaryPlaces {
		if p := hostPath(env.Home, place); regularProgram(p) {
			return p, nil
		}
	}
	return onPath, nil
}

// RegistrationPath is PATH with the folder of each chosen program that PATH does
// not lead to, for a release that looks on PATH only, as 1.0.18 does. unselected
// are the hosts whose program cannot be told; a leftover of theirs is taken off
// PATH, so such a release passes over them and does not register with it.
func RegistrationPath(env HostEnv) (path string, unselected []HostStatus) {
	path = os.Getenv("PATH")
	for _, spec := range DefaultHosts() {
		if len(spec.BinaryPlaces) == 0 && spec.BinaryPackageRoot == "" {
			continue
		}
		st := ProbeHost(spec, env)
		onPath, err := env.LookPath(spec.Binary)
		if st.binaryError != nil {
			unselected = append(unselected, st)
			if err == nil {
				path = withoutFolder(path, filepath.Dir(onPath))
			}
		}
		if st.Binary == "" || err == nil && st.Binary == onPath {
			continue
		}
		path = strings.TrimSuffix(filepath.Dir(st.Binary)+string(os.PathListSeparator)+path, string(os.PathListSeparator))
	}
	return path, unselected
}

func withoutFolder(path, folder string) string {
	var kept []string
	for _, p := range filepath.SplitList(path) {
		if !strings.EqualFold(filepath.Clean(p), filepath.Clean(folder)) {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, string(os.PathListSeparator))
}

// ProbeHost reads a host's registration state from its own files.
func ProbeHost(spec HostSpec, env HostEnv) HostStatus {
	st := HostStatus{ID: spec.ID, DisplayName: spec.DisplayName, SourceVersion: env.SourceVersion()}
	st.Binary, st.binaryError = chosenProgram(spec, env)
	configPresent := false
	for _, d := range spec.ConfigDirs {
		if info, err := os.Stat(env.ConfigPath(d)); err == nil && info.IsDir() {
			configPresent = true
			st.Evidence = append(st.Evidence, "config directory "+d)
		}
	}
	st.Detected = st.Binary != "" || st.binaryError != nil || configPresent
	if spec.ManualReason != "" {
		st.State, st.Reason = StateUnmanaged, spec.ManualReason
		return st
	}
	if !st.Detected {
		st.State, st.Reason = StateNotDetected, fmt.Sprintf("%s is not on PATH and has no configuration directory", spec.Binary)
		return st
	}
	probe, ok := hostProbes[spec.Probe.Kind]
	if !ok {
		st.State, st.Reason = StateUnmanaged, "no state probe is defined for this host"
		return st
	}
	if len(spec.Stray) > 0 {
		st.Stray = FindStray(spec, env)
	}
	res := probe(spec, env)
	st.Scope, st.InstalledVersion, st.RecordedVersion = res.Scope, res.Version, res.RecordedVersion
	st.RecordsVersion, st.Notice = spec.Probe.RecordsVersion, res.Notice
	st.Evidence = append(st.Evidence, res.Evidence...)
	switch {
	case res.Err != nil:
		st.State, st.Reason = StateUnreadable, res.Err.Error()
	case !res.Registered:
		st.State = StateAbsent
	case res.Stale:
		st.State = StateStale
	default:
		st.State = StateCurrent
	}
	if st.Reason == "" && st.binaryError != nil {
		st.Reason = st.binaryError.Error()
	}
	return st
}

// HostStatuses probes every spec in order.
func HostStatuses(specs []HostSpec, env HostEnv) []HostStatus {
	out := make([]HostStatus, 0, len(specs))
	for _, s := range specs {
		out = append(out, ProbeHost(s, env))
	}
	return out
}

func probeClaudePlugins(spec HostSpec, env HostEnv) hostProbeResult {
	var r hostProbeResult
	path := env.ConfigPath(spec.Probe.File)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return r
		}
		r.Err = err
		return r
	}
	var doc struct {
		Plugins map[string][]struct {
			Scope       string `json:"scope"`
			InstallPath string `json:"installPath"`
			Version     string `json:"version"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		r.Err = fmt.Errorf("%s: %w", path, err)
		return r
	}
	var installPath string
	for _, e := range doc.Plugins[spec.Probe.Key] {
		if e.Scope == "user" {
			r.Registered, r.Scope, r.Version, r.RecordedVersion, installPath = true, "user", e.Version, e.Version, e.InstallPath
			break
		}
	}
	if !r.Registered {
		if n := len(doc.Plugins[spec.Probe.Key]); n > 0 {
			r.Evidence = append(r.Evidence, fmt.Sprintf("%d registration(s) of %s exist, none at user scope", n, spec.Probe.Key))
		}
		return r
	}
	source := env.SourceVersion()
	marketplaceProblem := ""
	if spec.Probe.Marketplace != "" {
		marketplaceProblem = claudeMarketplaceProblem(filepath.Join(filepath.Dir(path), "known_marketplaces.json"), spec.Probe.Marketplace, env.Current)
	}
	inPlace := spec.Probe.InPlace && spec.Probe.Marketplace != "" && marketplaceProblem == ""
	if inPlace && source != "" && r.Version != source {
		r.Evidence = append(r.Evidence, fmt.Sprintf("its own record names %s; it loads %s from current", r.Version, source))
		r.Version = source
	} else if source != "" && r.Version != source {
		r.Stale = true
		r.Evidence = append(r.Evidence, fmt.Sprintf("installed version %s differs from payload %s", r.Version, source))
	}
	if inPlace {
		r.Evidence = append(r.Evidence, "read in place from "+filepath.ToSlash(env.pluginDir()))
	} else if ok, why := fingerprintMatches(env.pluginDir(), installPath, spec.Probe.Fingerprint); !ok {
		r.Stale = true
		r.Evidence = append(r.Evidence, why)
	}
	if marketplaceProblem != "" {
		r.Stale = true
		r.Evidence = append(r.Evidence, marketplaceProblem)
	}
	return r
}

func claudeMarketplaceProblem(path, name, current string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "marketplace list is unreadable: " + err.Error()
	}
	var doc map[string]struct {
		Source struct {
			Path string `json:"path"`
		} `json:"source"`
		InstallLocation string `json:"installLocation"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "marketplace list is invalid: " + err.Error()
	}
	m, ok := doc[name]
	if !ok {
		return "marketplace " + name + " is not registered"
	}
	if current != "" && !hostSamePath(m.Source.Path, current) && !hostSamePath(m.InstallLocation, current) {
		return fmt.Sprintf("marketplace %s points at %s, not %s", name, m.Source.Path, current)
	}
	return ""
}

func probeCodexConfig(spec HostSpec, env HostEnv) hostProbeResult {
	var r hostProbeResult
	path := env.ConfigPath(spec.Probe.File)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return r
		}
		r.Err = err
		return r
	}
	text := string(raw)
	plugin, found := tomlTableScan(text, "plugins", spec.Probe.Key)
	if !found {
		return r
	}
	if strings.EqualFold(plugin["enabled"], "false") {
		r.Evidence = append(r.Evidence, spec.Probe.Key+" is installed but disabled")
		return r
	}
	r.Registered, r.Scope, r.Notice = true, "user", codexHookNotice(text)
	if mp, ok := tomlTableScan(text, "marketplaces", spec.Probe.Marketplace); !ok {
		r.Stale = true
		r.Evidence = append(r.Evidence, "marketplace "+spec.Probe.Marketplace+" is not configured")
	} else if env.Current != "" && !hostSamePath(mp["source"], env.Current) {
		r.Stale = true
		r.Evidence = append(r.Evidence, fmt.Sprintf("marketplace %s points at %s, not %s", spec.Probe.Marketplace, mp["source"], env.Current))
	}
	cache := env.ConfigPath(spec.Probe.Directory)
	source := env.SourceVersion()
	versions := subdirectoryNames(cache)
	if len(versions) == 0 {
		r.Stale = true
		r.Evidence = append(r.Evidence, "no cached plugin copy under "+spec.Probe.Directory)
		return r
	}
	chosen := versions[len(versions)-1]
	for _, v := range versions {
		if v == source {
			chosen = v
		}
	}
	r.Version = chosen
	if source != "" && chosen != source {
		r.Stale = true
		r.Evidence = append(r.Evidence, fmt.Sprintf("cached version %s differs from payload %s", chosen, source))
	}
	if ok, why := fingerprintMatches(env.pluginDir(), filepath.Join(cache, chosen), spec.Probe.Fingerprint); !ok {
		r.Stale = true
		r.Evidence = append(r.Evidence, why)
	}
	return r
}

func probePluginCopy(spec HostSpec, env HostEnv) hostProbeResult {
	var r hostProbeResult
	dir := env.ConfigPath(spec.Probe.Directory)
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return r
		}
		r.Err = err
		return r
	}
	if !info.IsDir() {
		r.Err = fmt.Errorf("%s is not a directory", dir)
		return r
	}
	r.Registered, r.Scope = true, "user"
	if spec.Probe.VersionFile != "" {
		r.Version = manifestVersion(filepath.Join(dir, filepath.FromSlash(spec.Probe.VersionFile)))
	}
	if source := env.SourceVersion(); source != "" && r.Version != source {
		r.Stale = true
		r.Evidence = append(r.Evidence, fmt.Sprintf("copied version %q differs from payload %s", r.Version, source))
	}
	if ok, why := fingerprintMatches(env.pluginDir(), dir, spec.Probe.Fingerprint); !ok {
		r.Stale = true
		r.Evidence = append(r.Evidence, why)
	}
	return r
}

func probePiPackages(spec HostSpec, env HostEnv) hostProbeResult {
	var r hostProbeResult
	path := env.ConfigPath(spec.Probe.File)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return r
		}
		r.Err = err
		return r
	}
	var doc struct {
		Packages []json.RawMessage `json:"packages"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		r.Err = fmt.Errorf("%s: %w", path, err)
		return r
	}
	base := filepath.Dir(path)
	plugin, current := env.pluginDir(), env.Current
	for _, item := range doc.Packages {
		var source string
		if json.Unmarshal(item, &source) != nil {
			var obj struct {
				Source string `json:"source"`
			}
			if json.Unmarshal(item, &obj) != nil {
				continue
			}
			source = obj.Source
		}
		if source == "" || strings.Contains(source, ":") && !filepath.IsAbs(source) && !strings.HasPrefix(source, `\\?\`) {
			continue // npm:, git: and other non-path sources
		}
		resolved := filepath.FromSlash(source)
		if !filepath.IsAbs(resolved) {
			resolved = filepath.Join(base, resolved)
		}
		switch {
		case plugin != "" && hostSamePath(resolved, plugin):
			r.Registered, r.Scope = true, "user"
			r.Version = env.SourceVersion()
			r.Evidence = append(r.Evidence, "package entry "+source)
			return r
		case current != "" && hostSamePath(resolved, current):
			r.Registered, r.Scope, r.Stale = true, "user", true
			r.Evidence = append(r.Evidence, "package entry "+source+" points at the payload root, not its plugin directory")
		}
	}
	return r
}

// tomlTableScan finds [section."name"] (or bare / single-quoted forms) and
// returns its single-line key = value pairs with surrounding quotes removed.
// It is a line scanner on purpose: a user's Codex config may hold syntax a
// strict parser refuses, and a registration probe must never fail on that.
func tomlTableScan(text, section, name string) (map[string]string, bool) {
	wanted := map[string]bool{
		"[" + section + `."` + name + `"]`: true,
		"[" + section + `.'` + name + `']`: true,
		"[" + section + "." + name + "]":   true,
	}
	values := map[string]string{}
	found, inside := false, false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			header := strings.Join(strings.Fields(t), "")
			if i := strings.Index(header, "]#"); i >= 0 {
				header = header[:i+1]
			}
			inside = wanted[header] || wanted[t]
			found = found || inside
			continue
		}
		if !inside || t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		eq := strings.Index(t, "=")
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(t[:eq])
		val := strings.TrimSpace(t[eq+1:])
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') {
			if end := strings.LastIndexByte(val, val[0]); end > 0 {
				val = val[1:end]
			}
		} else if i := strings.Index(val, " #"); i >= 0 {
			val = strings.TrimSpace(val[:i])
		}
		values[key] = val
	}
	return values, found
}

func subdirectoryNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names
}

// fingerprintMatches checks that every listed file the source plugin ships is
// present and byte-identical in the installed copy. With no list it checks
// every source file. A copy that is missing is stale, never matching.
func fingerprintMatches(sourceDir, installedDir string, files []string) (bool, string) {
	if sourceDir == "" {
		return true, ""
	}
	if installedDir == "" {
		return false, "installed copy location is unknown"
	}
	if info, err := os.Stat(installedDir); err != nil || !info.IsDir() {
		return false, "installed copy is missing: " + installedDir
	}
	if len(files) == 0 {
		var err error
		if files, err = listRegularFiles(sourceDir); err != nil {
			return false, err.Error()
		}
	}
	for _, rel := range files {
		want, err := os.ReadFile(filepath.Join(sourceDir, filepath.FromSlash(rel)))
		if err != nil {
			continue // the payload does not ship this file
		}
		got, err := os.ReadFile(filepath.Join(installedDir, filepath.FromSlash(rel)))
		if err != nil {
			return false, "installed copy lacks " + rel
		}
		if !bytes.Equal(want, got) {
			return false, "installed copy differs from payload at " + rel
		}
	}
	return true, ""
}

func listRegularFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
