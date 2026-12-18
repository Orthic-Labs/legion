// Package browser runs Legion's own pinned Chrome for Testing, contained and killed when the run ends.
package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strings"

	"github.com/Orthic-Labs/legion/src/config"
)

var (
	// ErrPinEmpty means the pin carries no SHA-256 for this platform, so nothing is downloaded or run.
	ErrPinEmpty = errors.New("browser: the pin has no SHA-256 for this platform")
	// ErrUnsupportedPlatform means Legion pins no Chrome for Testing build for this platform.
	ErrUnsupportedPlatform = errors.New("browser: no Chrome for Testing build is pinned for this platform")
	// ErrNotInstalled means the pinned browser is not in Legion's folder yet.
	ErrNotInstalled = errors.New("browser: the pinned browser is not installed in Legion's folder")
	// ErrHashMismatch means the downloaded archive does not match the pinned SHA-256.
	ErrHashMismatch = errors.New("browser: the downloaded archive does not match the pinned SHA-256")
)

const officialStorage = "https://storage.googleapis.com/chrome-for-testing-public/"

// Artifact is one platform's pinned archive.
type Artifact struct {
	URL        string `json:"url"`
	Bytes      int64  `json:"bytes"`
	SHA256     string `json:"sha256"`
	Executable string `json:"executable"`
}

// Pin is the one Chrome for Testing build Legion runs.
type Pin struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Product       string              `json:"product"`
	Channel       string              `json:"channel"`
	Version       string              `json:"version"`
	Revision      string              `json:"revision"`
	Artifacts     map[string]Artifact `json:"artifacts"`
}

// LoadPin reads and validates the pin embedded in Legion's source.
func LoadPin() (Pin, error) {
	var pin Pin
	if err := json.Unmarshal(config.BrowserPinJSON(), &pin); err != nil {
		return Pin{}, fmt.Errorf("browser: the embedded pin is not valid JSON: %w", err)
	}
	if err := pin.Validate(); err != nil {
		return Pin{}, err
	}
	return pin, nil
}

// PlatformKey names the pin entry for the running platform.
func PlatformKey() string { return runtime.GOOS + "-" + runtime.GOARCH }

// For returns the pinned archive for platform.
func (p Pin) For(platform string) (Artifact, error) {
	art, ok := p.Artifacts[platform]
	if !ok {
		return Artifact{}, fmt.Errorf("%w: %s", ErrUnsupportedPlatform, platform)
	}
	return art, nil
}

// Validate checks the pin's shape. An empty SHA-256 is a valid shape that Verified refuses.
func (p Pin) Validate() error {
	if p.SchemaVersion != 1 || p.Product != "chrome-for-testing" || p.Version == "" {
		return errors.New("browser: the pin is not a schemaVersion 1 chrome-for-testing pin with a version")
	}
	if len(p.Artifacts) == 0 {
		return errors.New("browser: the pin lists no artifacts")
	}
	for platform, art := range p.Artifacts {
		if err := art.validate(p.Version); err != nil {
			return fmt.Errorf("browser: pin %s: %w", platform, err)
		}
	}
	return nil
}

func (a Artifact) validate(version string) error {
	if !strings.HasPrefix(a.URL, officialStorage+version+"/") {
		return fmt.Errorf("url is not on the official Chrome for Testing storage for %s", version)
	}
	if u, err := url.Parse(a.URL); err != nil || u.Scheme != "https" || u.Host != "storage.googleapis.com" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("url is not a plain https address on storage.googleapis.com")
	}
	if a.Bytes <= 0 {
		return errors.New("bytes is not positive")
	}
	if a.SHA256 != "" && !validDigest(a.SHA256) {
		return errors.New("sha256 is not 64 lowercase hex characters")
	}
	if a.Executable == "" || strings.HasPrefix(a.Executable, "/") || strings.Contains(a.Executable, "..") || strings.Contains(a.Executable, `\`) {
		return errors.New("executable is not a relative path inside the archive")
	}
	return nil
}

// Verified returns the artifact only when its pin carries a SHA-256.
func (a Artifact) Verified() (Artifact, error) {
	if a.SHA256 == "" {
		return Artifact{}, ErrPinEmpty
	}
	if !validDigest(a.SHA256) {
		return Artifact{}, errors.New("browser: the pinned sha256 is not 64 lowercase hex characters")
	}
	return a, nil
}

func validDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
