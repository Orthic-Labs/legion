package xtask

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// LocalWindowsOptions configures LocalWindowsDevelopment.
type LocalWindowsOptions struct {
	RepoRoot string
	// BuildOnly stops after the unsigned installer exists.
	BuildOnly bool
	// SkipBuild reuses <repo>/dist/bin. Use it when the compile ran elsewhere,
	// for example under the gate.
	SkipBuild    bool
	InnoCompiler string
}

// LocalWindowsResult is what the command prints.
type LocalWindowsResult struct {
	Status              string `json:"status"`
	Version             string `json:"version"`
	Payload             string `json:"payload"`
	Installer           string `json:"installer"`
	InstallerSHA256     string `json:"installerSha256"`
	RuntimeSHA256       string `json:"runtimeSha256"`
	InstalledExecutable string `json:"installedExecutable,omitempty"`
	InstalledVersion    string `json:"installedVersion,omitempty"`
	RegistrationStatus  string `json:"registrationStatus,omitempty"`
}

// installerSilentArguments run the Inno installer with no window and no
// prompt; legion.iss disables every wizard page as well.
var installerSilentArguments = []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-"}

// LocalWindowsDevelopment builds, assembles and packages the unsigned
// development installer and, unless BuildOnly, installs it at
// %LOCALAPPDATA%\Orthic Labs\Legion\current and checks what landed. It
// replaces the Rust xtask's release-local-windows-development.
func LocalWindowsDevelopment(opts LocalWindowsOptions, getenv func(string) string, run CommandRunner) (LocalWindowsResult, error) {
	repo, err := filepath.Abs(opts.RepoRoot)
	if err != nil || opts.RepoRoot == "" {
		return LocalWindowsResult{}, fmt.Errorf("local-windows-development: a repository root is required")
	}
	localAppData := getenv("LOCALAPPDATA")
	if !opts.BuildOnly && localAppData == "" {
		return LocalWindowsResult{}, fmt.Errorf("local-windows-development: LOCALAPPDATA is required to install")
	}
	work := filepath.Join(repo, "dist", "local-windows")
	if !opts.SkipBuild {
		if _, err := BuildBinaries(BuildOptions{RepoRoot: repo, GOOS: "windows", GOARCH: "amd64"}, run); err != nil {
			return LocalWindowsResult{}, err
		}
	}
	payload := filepath.Join(work, "payload")
	assembled, err := AssembleNativeRelease(AssembleOptions{RepoRoot: repo, Out: payload, Force: true, Platform: "windows", Architecture: "x86_64"})
	if err != nil {
		return LocalWindowsResult{}, err
	}
	packaged, err := PackageWindowsInstaller(repo, InstallerOptions{InputRoot: payload, OutputRoot: filepath.Join(work, "installer"), Development: true, InnoCompiler: opts.InnoCompiler}, getenv, run)
	if err != nil {
		return LocalWindowsResult{}, err
	}
	result := LocalWindowsResult{Status: "built", Version: assembled.ReleaseVersion, Payload: payload, Installer: packaged.Installer,
		InstallerSHA256: packaged.SHA256, RuntimeSHA256: assembled.RuntimeSHA256}
	if opts.BuildOnly {
		return result, nil
	}

	if text, err := run(filepath.Dir(packaged.Installer), nil, append([]string{packaged.Installer}, installerSilentArguments...)...); err != nil {
		return result, fmt.Errorf("local-windows-development: the installer failed: %w\n%s", err, strings.TrimSpace(text))
	}
	installRoot := filepath.Join(localAppData, "Orthic Labs", "Legion")
	exe := filepath.Join(installRoot, "current", "bin", "legion.exe")
	data, err := os.ReadFile(exe)
	if err != nil {
		return result, fmt.Errorf("local-windows-development: no installed executable after the installer ran: %w", err)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != assembled.RuntimeSHA256 {
		return result, fmt.Errorf("local-windows-development: installed executable digest %s differs from the payload's %s", got, assembled.RuntimeSHA256)
	}
	result.InstalledExecutable = exe
	version, err := run(installRoot, nil, exe, "--version")
	if err != nil {
		return result, fmt.Errorf("local-windows-development: installed --version failed: %w", err)
	}
	if result.InstalledVersion = strings.TrimSpace(version); result.InstalledVersion != assembled.ReleaseVersion {
		return result, fmt.Errorf("local-windows-development: installed version %q is not %q", result.InstalledVersion, assembled.ReleaseVersion)
	}
	statusText, err := run(installRoot, nil, exe, "--json", "setup", "status")
	if err != nil {
		return result, fmt.Errorf("local-windows-development: installed setup status failed: %w", err)
	}
	var status struct {
		Kind               string `json:"kind"`
		RegistrationStatus string `json:"registrationStatus"`
	}
	if err := json.Unmarshal([]byte(statusText), &status); err != nil || status.Kind != "legion-setup-status" {
		return result, fmt.Errorf("local-windows-development: installed setup status is not legion-setup-status JSON")
	}
	result.RegistrationStatus = status.RegistrationStatus
	result.Status = "installed"
	if status.RegistrationStatus == "incomplete" {
		result.Status = "installed-registration-incomplete"
	}
	return result, nil
}
