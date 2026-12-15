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
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	updateDefaultBase  = "https://github.com/Orthic-Labs/legion/releases"
	updateDefaultAPI   = "https://api.github.com/repos/Orthic-Labs/legion/releases"
	updateRecordName   = "release-archives.json"
	updateRecordLimit  = 4 << 20
	updateArchiveLimit = 2 << 30
)

type updateRecordArchive struct {
	File   string `json:"file"`
	GOOS   string `json:"goos"`
	GOARCH string `json:"goarch"`
	SHA256 string `json:"sha256"`
}

type updateRecord struct {
	Kind     string                `json:"kind"`
	Version  string                `json:"releaseVersion"`
	Revision string                `json:"sourceRevision"`
	Archives []updateRecordArchive `json:"archives"`
}

func updateReleaseURL(release string) (string, error) {
	base := strings.TrimRight(os.Getenv("LEGION_RELEASE_BASE"), "/")
	if base == "" {
		base = updateDefaultBase
	}
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", fmt.Errorf("LEGION_RELEASE_BASE is not an http or https address: %s", base)
	}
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

func updateTag(flag string) string {
	if flag != "" {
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

func updateOpenSource(release string) (updateSource, error) {
	base, err := updateReleaseURL(release)
	if err != nil {
		return updateSource{}, err
	}
	src := updateSource{base: base}
	token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	api := strings.TrimRight(os.Getenv("LEGION_RELEASE_API"), "/")
	if token == "" || (os.Getenv("LEGION_RELEASE_BASE") != "" && api == "") {
		return src, nil
	}
	if api == "" {
		api = updateDefaultAPI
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
	if record.Kind != "legion-release-archives" || record.Version == "" {
		return record, fmt.Errorf("%s/%s is not a Legion release record", src.base, updateRecordName)
	}
	return record, nil
}

func updateRecordPick(record updateRecord) (updateRecordArchive, error) {
	for _, archive := range record.Archives {
		if archive.GOOS != runtime.GOOS || archive.GOARCH != runtime.GOARCH {
			continue
		}
		if archive.File == "" || archive.File != path.Base(archive.File) || strings.ContainsAny(archive.File, "/\\") || strings.HasPrefix(archive.File, ".") {
			return archive, fmt.Errorf("the release lists an archive name this program will not use: %q", archive.File)
		}
		if len(archive.SHA256) != 64 {
			return archive, fmt.Errorf("the release gives no SHA-256 for %s", archive.File)
		}
		return archive, nil
	}
	return updateRecordArchive{}, fmt.Errorf("release %s has no archive for %s/%s", record.Version, runtime.GOOS, runtime.GOARCH)
}

func updateDownload(src updateSource, archive updateRecordArchive, dir string) (string, error) {
	target := filepath.Join(dir, archive.File)
	file, err := os.Create(target)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	err = src.fetch(archive.File, io.MultiWriter(file, sum), updateArchiveLimit)
	if closeErr := file.Close(); err == nil {
		err = closeErr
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
	zipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	reader := tar.NewReader(zipped)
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

type updateCheck struct {
	SchemaVersion int            `json:"schemaVersion"`
	Kind          string         `json:"kind"`
	CheckedAt     string         `json:"checkedAt"`
	Source        string         `json:"source"`
	Available     updateIdentity `json:"available"`
}

func updateCheckPath(root string) string { return filepath.Join(root, "update-check.json") }

func updateWriteCheck(root, source string, record updateRecord, now time.Time) (updateCheck, error) {
	check := updateCheck{SchemaVersion: 1, Kind: "legion-update-check", CheckedAt: now.UTC().Format(time.RFC3339), Source: source, Available: updateIdentity{Version: record.Version, Revision: record.Revision}}
	raw, err := json.MarshalIndent(check, "", "  ")
	if err != nil {
		return check, err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return check, err
	}
	temp := updateCheckPath(root) + ".tmp"
	if err := os.WriteFile(temp, append(raw, '\n'), 0o644); err != nil {
		return check, err
	}
	return check, os.Rename(temp, updateCheckPath(root))
}

func updateReadCheck(root string) (updateCheck, bool) {
	var check updateCheck
	raw, err := os.ReadFile(updateCheckPath(root))
	if err != nil || json.Unmarshal(raw, &check) != nil || check.Kind != "legion-update-check" || check.Available.Version == "" {
		return check, false
	}
	return check, true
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
	if installed, err := updateReadIdentity(filepath.Join(root, "current")); err == nil {
		out["updateAvailable"] = !updateSameRelease(installed, updateRecord{Version: check.Available.Version, Revision: check.Available.Revision})
	}
	return out
}
