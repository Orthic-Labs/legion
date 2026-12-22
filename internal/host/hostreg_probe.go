package host

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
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
	Notice string `json:"notice,omitempty"`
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

// newestProgram is the most recently written file under home that pattern names.
func newestProgram(home, pattern string) (found string) {
	names, _ := fs.Glob(os.DirFS(home), pattern)
	var newest time.Time
	for _, name := range names {
		p := hostPath(home, name)
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() && (found == "" || info.ModTime().After(newest)) {
			found, newest = p, info.ModTime()
		}
	}
	return found
}

func programOffPath(spec HostSpec, home string) string {
	for _, place := range spec.BinaryPlaces {
		if p := newestProgram(home, place); p != "" {
			return p
		}
	}
	return ""
}

// PathWithPrograms is PATH and the folder of each harness program found off it,
// for a release that looks on PATH only: 1.0.18 does, after a rollback to it.
func PathWithPrograms(home string) string {
	path := os.Getenv("PATH")
	for _, spec := range DefaultHosts() {
		if len(spec.BinaryPlaces) == 0 {
			continue
		}
		if _, err := exec.LookPath(spec.Binary); err == nil {
			continue
		}
		if p := programOffPath(spec, home); p != "" {
			path += string(os.PathListSeparator) + filepath.Dir(p)
		}
	}
	return path
}

// ProbeHost reads a host's registration state from its own files.
func ProbeHost(spec HostSpec, env HostEnv) HostStatus {
	st := HostStatus{ID: spec.ID, DisplayName: spec.DisplayName, SourceVersion: env.SourceVersion()}
	if spec.Binary != "" && env.LookPath != nil {
		if p, err := env.LookPath(spec.Binary); err == nil {
			st.Binary = p
		}
	}
	if st.Binary == "" {
		st.Binary = programOffPath(spec, env.Home)
	}
	configPresent := false
	for _, d := range spec.ConfigDirs {
		if info, err := os.Stat(env.ConfigPath(d)); err == nil && info.IsDir() {
			configPresent = true
			st.Evidence = append(st.Evidence, "config directory "+d)
		}
	}
	st.Detected = st.Binary != "" || configPresent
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
