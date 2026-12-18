package browser

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxViewportSide = 8192
	maxViewportArea = 16 << 20
	captureTimeout  = 90 * time.Second
)

// FetchCommand is the command that downloads and verifies Legion's own browser.
const FetchCommand = "legion audit visual fetch"

var viewportPattern = regexp.MustCompile(`^([0-9]{1,5})[xX]([0-9]{1,5})$`)

// CaptureRequest is one screenshot: a page, a viewport and the browser version that must have taken it.
type CaptureRequest struct {
	URL           string
	Width, Height int
	Timeout       time.Duration
	ExpectVersion string
}

// CaptureResult is a decoded, size-checked PNG and the browser that took it.
type CaptureResult struct {
	PNG           []byte
	Width, Height int
	Product       string
}

// Report is what a capture that really ran leaves behind.
type Report struct {
	Status   string `json:"status"`
	URL      string `json:"url"`
	Out      string `json:"out"`
	Bytes    int    `json:"bytes"`
	SHA256   string `json:"sha256"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Browser  string `json:"browser"`
	Pinned   string `json:"pinnedVersion"`
	Platform string `json:"platform"`
}

// ParseViewport reads WIDTHxHEIGHT.
func ParseViewport(text string) (int, int, error) {
	match := viewportPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return 0, 0, fmt.Errorf("browser: viewport %q is not WIDTHxHEIGHT, for example 1440x900", text)
	}
	width, _ := strconv.Atoi(match[1])
	height, _ := strconv.Atoi(match[2])
	if width < 1 || height < 1 || width > maxViewportSide || height > maxViewportSide || width*height > maxViewportArea {
		return 0, 0, fmt.Errorf("browser: viewport %dx%d is outside 1..%d per side and %d pixels in all", width, height, maxViewportSide, maxViewportArea)
	}
	return width, height, nil
}

// NormalizeTarget turns an http(s) address, a file: address or a local file path into the address the browser navigates to.
func NormalizeTarget(target string) (string, error) {
	text := strings.TrimSpace(target)
	if text == "" {
		return "", errors.New("browser: the page to capture is empty")
	}
	if filepath.IsAbs(text) {
		return localFileURL(text)
	}
	if parsed, err := url.Parse(text); err == nil && len(parsed.Scheme) > 1 {
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https":
			if parsed.Host == "" {
				return "", fmt.Errorf("browser: %q has no host", text)
			}
			return parsed.String(), nil
		case "file":
			if parsed.Path == "" {
				return "", fmt.Errorf("browser: %q has no path", text)
			}
			return parsed.String(), nil
		}
		return "", fmt.Errorf("browser: %q uses the %s scheme; only http, https and file addresses, or a local file path, can be captured", text, parsed.Scheme)
	}
	abs, err := filepath.Abs(text)
	if err != nil {
		return "", err
	}
	return localFileURL(abs)
}

func localFileURL(abs string) (string, error) {
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		return "", fmt.Errorf("browser: %s is not a file that exists", abs)
	}
	slashed := filepath.ToSlash(abs)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	return (&url.URL{Scheme: "file", Path: slashed}).String(), nil
}

// Capture navigates a fresh tab to the page at the viewport, waits for its load, and returns a checked PNG.
func (b *Browser) Capture(ctx context.Context, req CaptureRequest) (CaptureResult, error) {
	result, err := b.capture(ctx, req)
	if err != nil {
		if note := b.Diagnostics(); note != "" && errors.Is(err, errPipeClosed) {
			err = fmt.Errorf("%w\nbrowser output: %s", err, note)
		}
		return CaptureResult{}, err
	}
	return result, nil
}

func (b *Browser) capture(ctx context.Context, req CaptureRequest) (CaptureResult, error) {
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = captureTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var version struct {
		Product string `json:"product"`
	}
	if err := b.conn.call(ctx, "", "Browser.getVersion", nil, &version); err != nil {
		return CaptureResult{}, err
	}
	if req.ExpectVersion != "" && !strings.Contains(version.Product, req.ExpectVersion) {
		return CaptureResult{}, fmt.Errorf("browser: the running browser reports %q, not the pinned %s", version.Product, req.ExpectVersion)
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := b.conn.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &created); err != nil {
		return CaptureResult{}, err
	}
	defer b.closeTarget(created.TargetID)
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := b.conn.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &attached); err != nil {
		return CaptureResult{}, err
	}
	session := attached.SessionID
	lifecycle, unsubscribe := b.conn.subscribe(session, "Page.lifecycleEvent")
	defer unsubscribe()
	for _, step := range []struct {
		method string
		params any
	}{
		{"Page.enable", nil},
		{"Page.setLifecycleEventsEnabled", map[string]any{"enabled": true}},
		{"Emulation.setDeviceMetricsOverride", map[string]any{"width": req.Width, "height": req.Height, "deviceScaleFactor": 1, "mobile": false}},
	} {
		if err := b.conn.call(ctx, session, step.method, step.params, nil); err != nil {
			return CaptureResult{}, err
		}
	}
	var nav struct {
		FrameID   string `json:"frameId"`
		LoaderID  string `json:"loaderId"`
		ErrorText string `json:"errorText"`
	}
	if err := b.conn.call(ctx, session, "Page.navigate", map[string]any{"url": req.URL}, &nav); err != nil {
		return CaptureResult{}, err
	}
	if nav.ErrorText != "" {
		return CaptureResult{}, fmt.Errorf("browser: navigating to %s failed: %s", req.URL, nav.ErrorText)
	}
	if nav.LoaderID == "" {
		return CaptureResult{}, fmt.Errorf("browser: navigating to %s did not start a page load", req.URL)
	}
	if err := waitForLoad(ctx, b.conn, lifecycle, nav.FrameID, nav.LoaderID); err != nil {
		return CaptureResult{}, err
	}
	settle := map[string]any{"expression": "document.fonts ? document.fonts.ready.then(() => true) : true", "awaitPromise": true, "returnByValue": true}
	if err := b.conn.call(ctx, session, "Runtime.evaluate", settle, nil); err != nil {
		return CaptureResult{}, err
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := b.conn.call(ctx, session, "Page.captureScreenshot", map[string]any{"format": "png", "fromSurface": true}, &shot); err != nil {
		return CaptureResult{}, err
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return CaptureResult{}, fmt.Errorf("browser: the screenshot is not valid base64: %w", err)
	}
	return checkPNG(data, req.Width, req.Height, version.Product)
}

func waitForLoad(ctx context.Context, c *conn, sub *subscription, frameID, loaderID string) error {
	for {
		select {
		case msg := <-sub.events:
			var event struct {
				FrameID  string `json:"frameId"`
				LoaderID string `json:"loaderId"`
				Name     string `json:"name"`
			}
			if json.Unmarshal(msg.Params, &event) == nil && event.Name == "load" && event.FrameID == frameID && event.LoaderID == loaderID {
				return nil
			}
		case <-ctx.Done():
			return fmt.Errorf("browser: the page did not finish loading: %w", ctx.Err())
		case <-c.closed:
			return c.failure()
		}
	}
}

func (b *Browser) closeTarget(targetID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b.conn.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": targetID}, nil)
}

func checkPNG(data []byte, width, height int, product string) (CaptureResult, error) {
	image, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return CaptureResult{}, fmt.Errorf("browser: the screenshot is not a readable PNG: %w", err)
	}
	bounds := image.Bounds()
	if bounds.Dx() != width || bounds.Dy() != height {
		return CaptureResult{}, fmt.Errorf("browser: the screenshot is %dx%d, the viewport asked for %dx%d", bounds.Dx(), bounds.Dy(), width, height)
	}
	return CaptureResult{PNG: data, Width: width, Height: height, Product: product}, nil
}

// CaptureFile makes sure the pinned browser is installed, captures one page inside a contained run, and writes the PNG atomically.
func CaptureFile(ctx context.Context, m *Manager, req CaptureRequest, out string) (Report, error) {
	exe, err := m.Ensure(ctx)
	if err != nil {
		return Report{}, err
	}
	req.ExpectVersion = m.Version()
	var result CaptureResult
	err = Run(ctx, Config{Exe: exe, ProfileRoot: m.ProfileRoot()}, func(runCtx context.Context, b *Browser) error {
		var captureErr error
		result, captureErr = b.Capture(runCtx, req)
		return captureErr
	})
	if err != nil {
		return Report{}, err
	}
	if err := writeAtomic(out, result.PNG); err != nil {
		return Report{}, err
	}
	sum := sha256.Sum256(result.PNG)
	return Report{
		Status: "CAPTURED", URL: req.URL, Out: out, Bytes: len(result.PNG), SHA256: hex.EncodeToString(sum[:]),
		Width: result.Width, Height: result.Height, Browser: result.Product, Pinned: m.Version(), Platform: m.platform,
	}, nil
}

func writeAtomic(out string, data []byte) error {
	dir := filepath.Dir(out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if info, err := os.Lstat(out); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("browser: %s exists and is not a regular file", out)
	}
	tmp, err := os.CreateTemp(dir, ".legion-capture-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, out); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
