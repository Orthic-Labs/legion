package updatecheck

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	Kind            = "legion-update-check"
	Every           = 24 * time.Hour
	ChannelStable   = "stable"
	ChannelDevelop  = "development"
	AutoApplied     = "applied"
	AutoHandedOff   = "handed-off"
	AutoFailed      = "failed"
	checkFile       = "update-check.json"
	startedFile     = "update-check.started"
	claimLock       = "update-check.lock"
	InstallLock     = "update.lock"
	releaseIdentity = "share/legion/release.json"
)

type Identity struct {
	Version  string `json:"releaseVersion"`
	Revision string `json:"sourceRevision"`
}

type Automatic struct {
	At      string `json:"at"`
	Release string `json:"release"`
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
}

type Check struct {
	SchemaVersion int        `json:"schemaVersion"`
	Kind          string     `json:"kind"`
	CheckedAt     string     `json:"checkedAt"`
	Source        string     `json:"source"`
	Channel       string     `json:"channel,omitempty"`
	Pin           string     `json:"pin,omitempty"`
	Available     Identity   `json:"available"`
	Automatic     *Automatic `json:"automatic,omitempty"`
}

type Settings struct {
	Check   bool
	Auto    bool
	Channel string
	Pin     string
	Source  string
}

func Path(root string) string { return filepath.Join(root, checkFile) }

func Write(root string, check Check) error {
	check.SchemaVersion, check.Kind = 1, Kind
	raw, err := json.MarshalIndent(check, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	temp := Path(root) + ".tmp" + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(temp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(temp, Path(root)); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func Read(root string) (Check, bool) {
	var check Check
	raw, err := os.ReadFile(Path(root))
	if err != nil || json.Unmarshal(raw, &check) != nil || check.Kind != Kind || !ValidIdentity(check.Available) {
		return Check{}, false
	}
	return check, true
}

func plain(text, marks string, limit int) bool {
	if text == "" || len(text) > limit {
		return false
	}
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case strings.ContainsRune(marks, r):
		default:
			return false
		}
	}
	return true
}

func ValidIdentity(id Identity) bool {
	if !plain(id.Version, ".+-", 64) || !Valid(id.Version) {
		return false
	}
	return id.Revision == "" || plain(id.Revision, "._-", 64)
}

func SourceOK(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	switch parsed.Scheme {
	case "https":
		return true
	case "http":
		host := parsed.Hostname()
		ip := net.ParseIP(host)
		return host == "localhost" || (ip != nil && ip.IsLoopback())
	}
	return false
}

func Lock(root, name string) (func(), bool) {
	if os.MkdirAll(root, 0o755) != nil {
		return nil, false
	}
	path := filepath.Join(root, name)
	file, err := lockOpen(path)
	if err != nil {
		return nil, false
	}
	return func() { lockClose(file, path) }, true
}

func Installed(root string) (Identity, bool) {
	var found Identity
	raw, err := os.ReadFile(filepath.Join(root, "current", filepath.FromSlash(releaseIdentity)))
	if err != nil || json.Unmarshal(raw, &found) != nil || found.Version == "" {
		return Identity{}, false
	}
	return found, true
}

func RootOf(exe string) (string, bool) {
	slot := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(filepath.Dir(exe)) != "bin" {
		return "", false
	}
	switch filepath.Base(slot) {
	case "current", "previous", "older":
	default:
		return "", false
	}
	root := filepath.Dir(slot)
	if _, ok := Installed(root); !ok {
		return "", false
	}
	return root, true
}

func versionParts(version string) ([3]int, []string, bool) {
	var core [3]int
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if !plain(version, ".+-", 64) {
		return core, nil, false
	}
	if at := strings.IndexByte(version, '+'); at >= 0 {
		version = version[:at]
	}
	main, pre, hasPre := strings.Cut(version, "-")
	fields := strings.Split(main, ".")
	if len(fields) != 3 {
		return core, nil, false
	}
	for i, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 {
			return core, nil, false
		}
		core[i] = n
	}
	if !hasPre {
		return core, nil, true
	}
	parts := strings.Split(pre, ".")
	for _, part := range parts {
		if part == "" {
			return core, nil, false
		}
	}
	return core, parts, true
}

func Compare(a, b string) (int, bool) {
	coreA, preA, okA := versionParts(a)
	coreB, preB, okB := versionParts(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range coreA {
		if coreA[i] != coreB[i] {
			if coreA[i] < coreB[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case len(preA) == 0 && len(preB) == 0:
		return 0, true
	case len(preA) == 0:
		return 1, true
	case len(preB) == 0:
		return -1, true
	}
	for i := 0; i < len(preA) && i < len(preB); i++ {
		numA, errA := strconv.Atoi(preA[i])
		numB, errB := strconv.Atoi(preB[i])
		switch {
		case errA == nil && errB == nil:
			if numA != numB {
				if numA < numB {
					return -1, true
				}
				return 1, true
			}
		case errA == nil:
			return -1, true
		case errB == nil:
			return 1, true
		case preA[i] != preB[i]:
			if preA[i] < preB[i] {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case len(preA) < len(preB):
		return -1, true
	case len(preA) > len(preB):
		return 1, true
	}
	return 0, true
}

func Worth(installed, available Identity, pinned bool) bool {
	if available.Version == "" {
		return false
	}
	if installed.Version == available.Version {
		return installed.Revision != "" && available.Revision != "" && installed.Revision != available.Revision
	}
	if pinned {
		return true
	}
	order, ok := Compare(available.Version, installed.Version)
	return ok && order > 0
}

func stamp(text string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339, text)
	return at, err == nil
}

func short(revision string) string {
	if len(revision) > 12 {
		return revision[:12]
	}
	return revision
}

func Line(root string, now time.Time) string {
	check, ok := Read(root)
	if !ok {
		return ""
	}
	installed, ok := Installed(root)
	if !ok {
		return ""
	}
	worth := Worth(installed, check.Available, check.Pin != "")
	if auto := check.Automatic; auto != nil {
		at, dated := stamp(auto.At)
		recent := dated && now.Sub(at) < Every
		switch {
		case !worth && recent && (auto.Status == AutoApplied || auto.Status == AutoHandedOff) && auto.Release == installed.Version:
			return fmt.Sprintf("legion update: release %s was installed automatically on %s (update.auto_apply is on). A session that was already open keeps the release it started with.", installed.Version, at.UTC().Format("2 January 2006"))
		case worth && auto.Status == AutoFailed:
			return fmt.Sprintf("legion update: the automatic update to release %s failed; `legion setup status` gives the reason. Release %s stays installed; the user runs `legion update --confirm`.", check.Available.Version, installed.Version)
		}
	}
	if !worth {
		return ""
	}
	if check.Available.Version == installed.Version {
		return fmt.Sprintf("legion update: release %s has been published again (installed: %s, published: %s). The user runs `legion update --confirm`; nothing is installed by itself.", installed.Version, short(installed.Revision), short(check.Available.Revision))
	}
	return fmt.Sprintf("legion update: release %s is available (installed: %s). The user runs `legion update --confirm`; nothing is installed by itself.", check.Available.Version, installed.Version)
}

func Claim(root string, now time.Time) bool {
	release, held := Lock(root, claimLock)
	if !held {
		return false
	}
	defer release()
	if check, ok := Read(root); ok {
		if at, dated := stamp(check.CheckedAt); dated && now.Sub(at) < Every && !at.After(now.Add(time.Hour)) {
			return false
		}
	}
	marker := filepath.Join(root, startedFile)
	if info, err := os.Stat(marker); err == nil {
		began := info.ModTime()
		if started, _, ok := Attempt(root); ok {
			if at, dated := stamp(started); dated {
				began = at
			}
		}
		if age := now.Sub(began); age < Every && age > -time.Hour {
			return false
		}
		if os.Remove(marker) != nil {
			return false
		}
	}
	file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return false
	}
	_, _ = file.WriteString(now.UTC().Format(time.RFC3339) + "\n")
	_ = file.Close()
	return true
}

func Program(root string) string {
	name := "legion"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(root, "current", "bin", name)
}

func Start(root string) error {
	program := Program(root)
	if info, err := os.Stat(program); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not installed", program)
	}
	cmd := exec.Command(program, "update", "--check", "--background", "--root", root)
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(name) {
		case "GITHUB_TOKEN", "LEGION_RELEASE_BASE", "LEGION_RELEASE_API", "LEGION_RELEASE", "LEGION_VERSION":
		default:
			cmd.Env = append(cmd.Env, pair)
		}
	}
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func ReadSettings(home string) Settings {
	settings := Settings{Check: true, Channel: ChannelStable}
	if home != "" {
		var file struct {
			Update map[string]json.RawMessage `json:"update"`
		}
		if raw, err := os.ReadFile(filepath.Join(home, ".legion", "config.json")); err == nil && json.Unmarshal(raw, &file) == nil {
			var flag bool
			var text string
			if json.Unmarshal(file.Update["check"], &flag) == nil && file.Update["check"] != nil {
				settings.Check = flag
			}
			if json.Unmarshal(file.Update["auto_apply"], &flag) == nil && file.Update["auto_apply"] != nil {
				settings.Auto = flag
			}
			if json.Unmarshal(file.Update["channel"], &text) == nil && (text == ChannelStable || text == ChannelDevelop) {
				settings.Channel = text
			}
			if json.Unmarshal(file.Update["pin"], &text) == nil {
				text = strings.TrimPrefix(strings.TrimSpace(text), "v")
				if _, _, ok := versionParts(text); ok {
					settings.Pin = text
				}
			}
			if json.Unmarshal(file.Update["source"], &text) == nil {
				if text = strings.TrimRight(strings.TrimSpace(text), "/"); SourceOK(text) {
					settings.Source = text
				}
			}
		}
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("LEGION_UPDATE_CHECK"))) {
	case "0", "off", "false", "no":
		settings.Check = false
	}
	return settings
}

func NoteFailure(root, text string) {
	file, err := os.OpenFile(filepath.Join(root, startedFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer file.Close()
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 300 {
		text = text[:300]
	}
	_, _ = file.WriteString("failed: " + text + "\n")
}

func Attempt(root string) (string, string, bool) {
	raw, err := os.ReadFile(filepath.Join(root, startedFile))
	if err != nil {
		return "", "", false
	}
	started, note := "", ""
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if rest, ok := strings.CutPrefix(line, "failed: "); ok {
			note = rest
		} else if started == "" {
			started = strings.TrimSpace(line)
		}
	}
	return started, note, true
}

func Valid(version string) bool {
	_, _, ok := versionParts(version)
	return ok
}
