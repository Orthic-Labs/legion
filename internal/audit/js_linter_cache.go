package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// LinterFetchCommand downloads the two pinned JavaScript linters into Legion's cache.
const LinterFetchCommand = "legion audit tools fetch"

type cachedLinter struct{ url, digest, path string }

func jsLinterCache(linter JSLinter) (cachedLinter, error) {
	pins, err := loadJSDistributionPins()
	if err != nil {
		return cachedLinter{}, err
	}
	asset, ok := pins.Linters[string(linter)].Assets[jsDistributionPlatform(runtime.GOOS, runtime.GOARCH)]
	if !ok || !jsIsSha256Digest(asset.Digest) || asset.Name == "" || filepath.Base(asset.Name) != asset.Name {
		return cachedLinter{}, fmt.Errorf("no pinned %s for this platform", linter)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return cachedLinter{}, err
	}
	return cachedLinter{asset.URL, asset.Digest, filepath.Join(cache, "legion", "linters", strings.TrimPrefix(asset.Digest, "sha256:"), asset.Name)}, nil
}

// CachedJSDistribution names the fetched distribution, or "" when there is none. ResolveJSDistribution still checks
// its digest against the pin before anything in it runs.
func CachedJSDistribution(linter JSLinter) string {
	c, err := jsLinterCache(linter)
	if err != nil {
		return ""
	}
	if info, err := os.Lstat(c.path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return c.path
}

// FetchJSDistribution downloads the pinned distribution and keeps it only when its digest matches the pin.
func FetchJSDistribution(ctx context.Context, linter JSLinter, client *http.Client) (string, error) {
	c, err := jsLinterCache(linter)
	if err != nil {
		return "", err
	}
	if data, err := readJSDistributionAsset(c.path); err == nil && jsDistributionDigest(data) == c.digest {
		return c.path, nil
	}
	if !strings.HasPrefix(c.url, "https://") {
		return "", errors.New("the pinned address is not https")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if next.URL.Scheme != "https" || len(via) >= 5 {
				return errors.New("redirect refused")
			}
			return nil
		}}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, jsDistributionMaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > jsDistributionMaxBytes || jsDistributionDigest(data) != c.digest {
		return "", fmt.Errorf("the downloaded %s does not match its pin", linter)
	}
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".fetch-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return "", err
	}
	return c.path, os.Rename(tmp.Name(), c.path)
}
