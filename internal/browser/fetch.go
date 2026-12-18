package browser

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/env"
)

const (
	verifiedMarker = ".legion-verified-sha256"
	staleAfter     = time.Hour
)

// Manager owns the pinned browser's place in Legion's own folder.
type Manager struct {
	root     string
	pin      Pin
	platform string
	client   *http.Client
}

// NewManager reads the embedded pin and roots the browser under the user's Legion home.
func NewManager() (*Manager, error) {
	home, ok := env.Home()
	if !ok || !filepath.IsAbs(home) {
		return nil, errors.New("browser: the user's home folder is unknown, so Legion's own folder cannot be found")
	}
	pin, err := LoadPin()
	if err != nil {
		return nil, err
	}
	return NewManagerWith(filepath.Join(home, ".legion", "browser"), pin, PlatformKey()), nil
}

// NewManagerWith roots a manager at root with an explicit pin and platform.
func NewManagerWith(root string, pin Pin, platform string) *Manager {
	return &Manager{root: root, pin: pin, platform: platform, client: newDownloadClient()}
}

func newDownloadClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 60 * time.Second, TLSHandshakeTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("browser: the download address redirected, which the pin does not allow")
		},
	}
}

// Version is the pinned Chrome for Testing version.
func (m *Manager) Version() string { return m.pin.Version }

// Root is the folder that holds the unpacked browser and the throwaway profiles.
func (m *Manager) Root() string { return m.root }

// ProfileRoot is the folder under which each run's throwaway profile is made.
func (m *Manager) ProfileRoot() string { return filepath.Join(m.root, "profiles") }

func (m *Manager) artifact() (Artifact, error) {
	art, err := m.pin.For(m.platform)
	if err != nil {
		return Artifact{}, err
	}
	return art.Verified()
}

func (m *Manager) installDir() string {
	return filepath.Join(m.root, "cft-"+m.pin.Version+"-"+m.platform)
}

// Executable returns the verified browser inside Legion's folder, or ErrNotInstalled.
func (m *Manager) Executable() (string, error) {
	art, err := m.artifact()
	if err != nil {
		return "", err
	}
	dir := m.installDir()
	marker, err := os.ReadFile(filepath.Join(dir, verifiedMarker))
	if err != nil || strings.TrimSpace(string(marker)) != art.SHA256 {
		return "", ErrNotInstalled
	}
	exe := filepath.Join(dir, filepath.FromSlash(art.Executable))
	info, err := os.Lstat(exe)
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrNotInstalled
	}
	return exe, nil
}

// Ensure returns the verified browser, downloading and unpacking it first when it is missing.
func (m *Manager) Ensure(ctx context.Context) (string, error) {
	art, err := m.artifact()
	if err != nil {
		return "", err
	}
	if exe, err := m.Executable(); err == nil {
		return exe, nil
	}
	if err := os.MkdirAll(m.root, 0o700); err != nil {
		return "", err
	}
	m.sweepStale()
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	archive := filepath.Join(m.root, "download-"+token+".zip")
	staging := filepath.Join(m.root, "staging-"+token)
	defer os.Remove(archive)
	defer os.RemoveAll(staging)
	if err := m.download(ctx, art, archive); err != nil {
		return "", err
	}
	if err := unzipInto(archive, staging); err != nil {
		return "", err
	}
	exe := filepath.Join(staging, filepath.FromSlash(art.Executable))
	if info, err := os.Lstat(exe); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("browser: the verified archive does not contain %s", art.Executable)
	}
	if err := os.WriteFile(filepath.Join(staging, verifiedMarker), []byte(art.SHA256+"\n"), 0o600); err != nil {
		return "", err
	}
	if err := m.promote(staging); err != nil {
		return "", err
	}
	return m.Executable()
}

func (m *Manager) promote(staging string) error {
	dir := m.installDir()
	if _, err := m.Executable(); err == nil {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Rename(staging, dir); err != nil {
		if _, again := m.Executable(); again == nil {
			return nil
		}
		return err
	}
	return nil
}

func (m *Manager) download(ctx context.Context, art Artifact, into string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, art.URL, nil)
	if err != nil {
		return err
	}
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("browser: the download is unavailable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("browser: the download is unavailable: %s answered %s", art.URL, resp.Status)
	}
	if resp.ContentLength >= 0 && resp.ContentLength != art.Bytes {
		return fmt.Errorf("browser: the download is %d bytes, the pin says %d", resp.ContentLength, art.Bytes)
	}
	file, err := os.OpenFile(into, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	sum := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(file, sum), io.LimitReader(resp.Body, art.Bytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		os.Remove(into)
		return fmt.Errorf("browser: the download was interrupted: %w", copyErr)
	}
	if closeErr != nil {
		os.Remove(into)
		return closeErr
	}
	got := hex.EncodeToString(sum.Sum(nil))
	if n != art.Bytes || got != art.SHA256 {
		os.Remove(into)
		return fmt.Errorf("%w: pinned %s, downloaded %s (%d bytes)", ErrHashMismatch, art.SHA256, got, n)
	}
	return nil
}

func (m *Manager) sweepStale() {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "download-") && !strings.HasPrefix(name, "staging-") {
			continue
		}
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > staleAfter {
			os.RemoveAll(filepath.Join(m.root, name))
		}
	}
}

func randomToken() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
