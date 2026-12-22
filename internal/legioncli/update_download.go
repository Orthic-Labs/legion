package legioncli

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/updatecheck"
	"github.com/ulikunitz/xz"
)

var (
	updateDefaultBase = "https://github.com/Orthic-Labs/legion/releases"
	updateDefaultAPI  = "https://api.github.com/repos/Orthic-Labs/legion/releases"
)

const (
	updateRecordName   = "release-archives.json"
	updateRecordLimit  = 4 << 20
	updateArchiveLimit = 2 << 30
)

type updateRecordArchive struct {
	File   string `json:"file"`
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

type updateRecord struct {
	Kind     string                `json:"kind"`
	Version  string                `json:"releaseVersion"`
	Revision string                `json:"sourceRevision"`
	Archives []updateRecordArchive `json:"archives"`
	Compact  []updateRecordArchive `json:"compact"`
}

type updateOrigin struct {
	base, api, token string
}

func updateOriginFor(background bool, settings updatecheck.Settings) (updateOrigin, error) {
	origin := updateOrigin{base: updateDefaultBase}
	if settings.Source != "" {
		origin.base = settings.Source
	}
	if !background {
		for name, into := range map[string]*string{"LEGION_RELEASE_BASE": &origin.base, "LEGION_RELEASE_API": &origin.api} {
			address := strings.TrimRight(strings.TrimSpace(os.Getenv(name)), "/")
			if address == "" {
				continue
			}
			if !updatecheck.SourceOK(address) {
				return origin, fmt.Errorf("%s is not an https address (plain http is read from this machine's own loopback address only): %s", name, address)
			}
			*into = address
		}
		origin.token = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}
	if origin.api == "" && origin.base == updateDefaultBase {
		origin.api = updateDefaultAPI
	}
	return origin, nil
}

func updateReleaseURL(base, release string) (string, error) {
	if release == "" || release == "latest" {
		return base + "/latest/download", nil
	}
	if strings.ContainsAny(release, "/\\?#% ") {
		return "", fmt.Errorf("%q is not a release tag", release)
	}
	return base + "/download/" + release, nil
}

func updateFetch(address string, into io.Writer, limit int64) error {
	return updateFetchWith(address, nil, into, limit)
}

func updateFetchWith(address string, headers map[string]string, into io.Writer, limit int64) error {
	client := &http.Client{Timeout: 30 * time.Minute, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if next.URL.Host != via[0].URL.Host {
			next.Header.Del("Authorization")
		}
		return nil
	}}
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "legion-update")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", address, response.Status)
	}
	written, err := io.Copy(into, io.LimitReader(response.Body, limit+1))
	if err != nil {
		return err
	}
	if written > limit {
		return fmt.Errorf("%s is larger than %d bytes", address, limit)
	}
	return nil
}

type updateSource struct {
	base   string
	token  string
	assets map[string]string
	note   string
}

func updateTag(flag string, background bool) string {
	if flag != "" || background {
		return flag
	}
	if version := strings.TrimSpace(os.Getenv("LEGION_VERSION")); version != "" {
		if strings.HasPrefix(version, "v") || version == "latest" {
			return version
		}
		return "v" + version
	}
	return os.Getenv("LEGION_RELEASE")
}

func updateOpenSource(origin updateOrigin, release string) (updateSource, error) {
	base, err := updateReleaseURL(origin.base, release)
	if err != nil {
		return updateSource{}, err
	}
	src := updateSource{base: base}
	token, api := origin.token, origin.api
	if token == "" || api == "" {
		return src, nil
	}
	listing := api + "/latest"
	if release != "" && release != "latest" {
		listing = api + "/tags/" + release
	}
	var raw strings.Builder
	headers := map[string]string{"Authorization": "Bearer " + token, "Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
	if err := updateFetchWith(listing, headers, &raw, updateRecordLimit); err != nil {
		src.note = fmt.Sprintf("GITHUB_TOKEN did not read the release (%v); the public address was used", err)
		return src, nil
	}
	var got struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(raw.String()), &got); err != nil {
		src.note = fmt.Sprintf("GITHUB_TOKEN read no release listing (%v); the public address was used", err)
		return src, nil
	}
	src.token, src.assets = token, map[string]string{}
	for _, asset := range got.Assets {
		if strings.HasPrefix(asset.URL, api+"/assets/") {
			src.assets[asset.Name] = asset.URL
		}
	}
	return src, nil
}

func (s updateSource) fetch(name string, into io.Writer, limit int64) error {
	if s.assets == nil {
		return updateFetch(s.base+"/"+name, into, limit)
	}
	address, ok := s.assets[name]
	if !ok {
		return fmt.Errorf("the release has no file named %s", name)
	}
	return updateFetchWith(address, map[string]string{"Authorization": "Bearer " + s.token, "Accept": "application/octet-stream", "X-GitHub-Api-Version": "2022-11-28"}, into, limit)
}

func updateFetchRecord(src updateSource) (updateRecord, error) {
	var record updateRecord
	var raw strings.Builder
	if err := src.fetch(updateRecordName, &raw, updateRecordLimit); err != nil {
		return record, err
	}
	if err := json.Unmarshal([]byte(raw.String()), &record); err != nil {
		return record, fmt.Errorf("%s/%s is not a release record: %v", src.base, updateRecordName, err)
	}
	if record.Kind != "legion-release-archives" || !updatecheck.ValidIdentity(updatecheck.Identity{Version: record.Version, Revision: record.Revision}) {
		return record, fmt.Errorf("%s/%s is not a Legion release record", src.base, updateRecordName)
	}
	return record, nil
}

func updateRecordPick(record updateRecord) (updateRecordArchive, error) {
	for _, archive := range record.Compact {
		if archive.GOOS == runtime.GOOS && archive.GOARCH == runtime.GOARCH && strings.HasSuffix(archive.File, ".tar.xz") {
			return updateRecordCheck(archive)
		}
	}
	for _, archive := range record.Archives {
		if archive.GOOS == runtime.GOOS && archive.GOARCH == runtime.GOARCH {
			return updateRecordCheck(archive)
		}
	}
	return updateRecordArchive{}, fmt.Errorf("release %s has no archive for %s/%s", record.Version, runtime.GOOS, runtime.GOARCH)
}

func updateRecordCheck(archive updateRecordArchive) (updateRecordArchive, error) {
	if archive.File == "" || archive.File != path.Base(archive.File) || strings.ContainsAny(archive.File, "/\\") || strings.HasPrefix(archive.File, ".") {
		return archive, fmt.Errorf("the release lists an archive name this program will not use: %q", archive.File)
	}
	if len(archive.SHA256) != 64 {
		return archive, fmt.Errorf("the release gives no SHA-256 for %s", archive.File)
	}
	return archive, nil
}

func updateDownload(src updateSource, archive updateRecordArchive, dir string, progress *updateProgress) (string, error) {
	target := filepath.Join(dir, archive.File)
	file, err := os.Create(target)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	into := io.MultiWriter(file, sum)
	if progress != nil {
		progress.watchInterrupt()
		into = io.MultiWriter(file, sum, progress)
	}
	err = src.fetch(archive.File, into, updateArchiveLimit)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if progress != nil {
		progress.finish(err == nil)
	}
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, archive.SHA256) {
		_ = os.Remove(target)
		return "", fmt.Errorf("%s does not have the SHA-256 the release records (got %s, want %s)", archive.File, got, strings.ToLower(archive.SHA256))
	}
	return target, nil
}

func updateEntryPath(dest, name string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(name, "\\", "/"))
	if clean == "." || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, ":") {
		return "", fmt.Errorf("the archive holds an entry outside its folder: %q", name)
	}
	return filepath.Join(dest, filepath.FromSlash(clean)), nil
}

func updateWriteEntry(target string, mode os.FileMode, from io.Reader, left *int64) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if mode&0o111 != 0 {
		perm = 0o755
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	written, err := io.Copy(file, io.LimitReader(from, *left+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	*left -= written
	if err == nil && *left < 0 {
		err = errors.New("the archive unpacks to more than this program accepts")
	}
	return err
}

func updateUnpackTar(archive, dest string, left *int64) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	var stream io.Reader
	if strings.HasSuffix(archive, ".tar.xz") {
		stream, err = xz.NewReader(file)
	} else {
		stream, err = gzip.NewReader(file)
	}
	if err != nil {
		return err
	}
	reader := tar.NewReader(stream)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target, err := updateEntryPath(dest, header.Name)
		if err != nil {
			return err
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := updateWriteEntry(target, os.FileMode(header.Mode), reader, left); err != nil {
				return err
			}
		default:
			return fmt.Errorf("the archive holds %q, which is not a regular file", header.Name)
		}
	}
}

func updateUnpackZip(archive, dest string, left *int64) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, entry := range reader.File {
		target, err := updateEntryPath(dest, entry.Name)
		if err != nil {
			return err
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if !entry.Mode().IsRegular() {
			return fmt.Errorf("the archive holds %q, which is not a regular file", entry.Name)
		}
		body, err := entry.Open()
		if err != nil {
			return err
		}
		err = updateWriteEntry(target, 0o755, body, left)
		_ = body.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func updateUnpack(archive, dest string) (string, error) {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", err
	}
	left := int64(updateArchiveLimit)
	var err error
	if strings.HasSuffix(archive, ".zip") {
		err = updateUnpackZip(archive, dest, &left)
	} else {
		err = updateUnpackTar(archive, dest, &left)
	}
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dest, "bin")); err == nil {
		return dest, nil
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		return "", err
	}
	if len(entries) != 1 || !entries[0].IsDir() {
		return "", errors.New("the archive does not hold one release folder")
	}
	return filepath.Join(dest, entries[0].Name()), nil
}

func updateSameRelease(installed updateIdentity, record updateRecord) bool {
	if installed.Version != record.Version {
		return false
	}
	return record.Revision == "" || installed.Revision == record.Revision
}

func updateWaitFor(pid int, limit time.Duration) {
	process, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_, _ = process.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
}

func updateRename(from, to string, patient bool) error {
	err := os.Rename(from, to)
	for attempt := 0; err != nil && patient && attempt < 40; attempt++ {
		time.Sleep(250 * time.Millisecond)
		err = os.Rename(from, to)
	}
	return err
}

func updateCheckPath(root string) string { return updatecheck.Path(root) }

func updateWriteCheck(root, source string, record updateRecord, now time.Time, channel, pin string) (updatecheck.Check, error) {
	check := updatecheck.Check{CheckedAt: now.UTC().Format(time.RFC3339), Source: source, Channel: channel, Pin: pin, Available: updatecheck.Identity{Version: record.Version, Revision: record.Revision}}
	return check, updatecheck.Write(root, check)
}

func updateReadCheck(root string) (updatecheck.Check, bool) { return updatecheck.Read(root) }

func updateNewestTag(origin updateOrigin) (string, error) {
	api := origin.api
	if api == "" {
		return "", fmt.Errorf("the development channel reads the list of releases, and %s has none; name the release with --release", origin.base)
	}
	headers := map[string]string{"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28"}
	if origin.token != "" {
		headers["Authorization"] = "Bearer " + origin.token
	}
	var raw strings.Builder
	if err := updateFetchWith(api+"?per_page=30", headers, &raw, updateRecordLimit); err != nil {
		return "", fmt.Errorf("the list of releases could not be read at %s: %v", api, err)
	}
	var listed []struct {
		Tag   string `json:"tag_name"`
		Draft bool   `json:"draft"`
	}
	if err := json.Unmarshal([]byte(raw.String()), &listed); err != nil {
		return "", fmt.Errorf("%s did not answer with a list of releases: %v", api, err)
	}
	newest := ""
	for _, release := range listed {
		if release.Draft || strings.ContainsAny(release.Tag, "/\\?#% ") {
			continue
		}
		if !updatecheck.Valid(release.Tag) {
			continue
		}
		if order, _ := updatecheck.Compare(release.Tag, newest); newest == "" || order > 0 {
			newest = release.Tag
		}
	}
	if newest == "" {
		return "", fmt.Errorf("%s lists no release", api)
	}
	return newest, nil
}

func updateRootOfProgram(exe string) string {
	release := filepath.Dir(filepath.Dir(exe))
	if filepath.Base(release) == "current" {
		return filepath.Dir(release)
	}
	root, err := updateInstallRoot("")
	if err != nil {
		return ""
	}
	return root
}

func updateAvailableRelease(root string) map[string]any {
	check, ok := updateReadCheck(root)
	if !ok {
		return map[string]any{"status": "not-checked", "check": "legion update --check"}
	}
	out := map[string]any{"status": "checked", "releaseVersion": check.Available.Version, "sourceRevision": check.Available.Revision, "checkedAt": check.CheckedAt, "source": check.Source}
	if check.Channel != "" {
		out["channel"] = check.Channel
	}
	if check.Pin != "" {
		out["pin"] = check.Pin
	}
	if check.Automatic != nil {
		out["automatic"] = check.Automatic
	}
	if installed, err := updateReadIdentity(filepath.Join(root, "current")); err == nil {
		out["updateAvailable"] = updatecheck.Worth(updatecheck.Identity{Version: installed.Version, Revision: installed.Revision}, check.Available, check.Pin != "")
	}
	return out
}

func updateSettingsReport(root string) map[string]any {
	home, _ := os.UserHomeDir()
	settings := updatecheck.ReadSettings(home)
	out := map[string]any{"check": settings.Check, "autoApply": settings.Auto, "channel": settings.Channel, "pin": settings.Pin, "every": "24h", "file": "~/.legion/config.json"}
	if settings.Source != "" {
		out["source"] = settings.Source
	}
	if started, note, ok := updatecheck.Attempt(root); ok {
		last := map[string]any{"startedAt": started}
		if note != "" {
			last["error"] = note
		}
		out["lastBackgroundCheck"] = last
	}
	return out
}
