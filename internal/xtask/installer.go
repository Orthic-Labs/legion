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

// InstallerOptions configures PackageWindowsInstaller.
type InstallerOptions struct {
	InputRoot  string // assembled payload (AssembleNativeRelease output)
	OutputRoot string // where the setup program is written
	// Development builds the unsigned development installer: it replaces the
	// installed copy in place and keeps no previous copy.
	Development      bool
	InnoCompiler     string // ISCC.exe override; default FindInnoCompiler
	Template         string // default <repo>/scripts/release/windows/legion.iss
	ActivationScript string // default <repo>/scripts/release/windows/activate.ps1
}

// InstallerResult is what the command prints.
type InstallerResult struct {
	Status      string `json:"status"`
	Installer   string `json:"installer"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"sizeBytes"`
	Version     string `json:"version"`
	Platform    string `json:"platform"`
	Arch        string `json:"architecture"`
	Development bool   `json:"development"`
}

// installerRequired lists what the Inno script copies; all of it must exist
// before ISCC is asked to package it.
var installerRequiredDirs = []string{"bin", "plugin", "share", ".claude-plugin", ".agents/plugins"}

// InstallerName is the setup program's file name for a release.
func InstallerName(version, architecture string) string {
	return fmt.Sprintf("Legion-%s-windows-%s-setup.exe", version, architecture)
}

// RenderInnoTemplate substitutes the @@...@@ placeholders of legion.iss.
func RenderInnoTemplate(template, activationScript, sourceRoot, outputRoot, version, architecture string, development bool) (string, error) {
	for label, value := range map[string]string{"source": sourceRoot, "output": outputRoot, "activation script": activationScript} {
		if !filepath.IsAbs(value) {
			return "", fmt.Errorf("installer: %s root must be absolute", label)
		}
		if strings.ContainsAny(value, "\r\n\"") {
			return "", fmt.Errorf("installer: %s path contains characters unsafe in an Inno directive", label)
		}
	}
	if !releaseSemver(version) {
		return "", fmt.Errorf("installer: invalid release version %q", version)
	}
	if architecture == "" || strings.ContainsAny(architecture, " \"\\/") {
		return "", fmt.Errorf("installer: invalid architecture %q", architecture)
	}
	flag := "0"
	if development {
		flag = "1"
	}
	setupName := strings.TrimSuffix(InstallerName(version, architecture), ".exe")
	out := strings.NewReplacer(
		"@@VERSION@@", version,
		"@@ACTIVATION_SCRIPT@@", activationScript,
		"@@SOURCE_ROOT@@", sourceRoot,
		"@@OUTPUT_ROOT@@", outputRoot,
		"@@SETUP_NAME@@", setupName,
		"@@DEVELOPMENT_INSTALL@@", flag,
	).Replace(template)
	if strings.Contains(out, "@@") {
		return "", fmt.Errorf("installer: template has an unreplaced placeholder")
	}
	return out, nil
}

// FindInnoCompiler looks for ISCC.exe in the places Inno Setup 6 installs to.
// getenv and exists are injected so the search is testable.
func FindInnoCompiler(getenv func(string) string, exists func(string) bool, lookPath func(string) (string, error)) (string, error) {
	var candidates []string
	if v := getenv("INNO_SETUP_PATH"); v != "" {
		candidates = append(candidates, v)
	}
	if v := getenv("ChocolateyInstall"); v != "" {
		candidates = append(candidates, filepath.Join(v, "bin", "iscc.exe"))
	}
	if v := getenv("LOCALAPPDATA"); v != "" {
		candidates = append(candidates,
			filepath.Join(v, "Programs", "Inno", "ISCC.exe"),
			filepath.Join(v, "Programs", "Inno Setup 6", "ISCC.exe"))
	}
	for _, name := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
		if v := getenv(name); v != "" {
			candidates = append(candidates, filepath.Join(v, "Inno Setup 6", "ISCC.exe"))
		}
	}
	for _, c := range candidates {
		if exists(c) {
			return c, nil
		}
	}
	if lookPath != nil {
		if p, err := lookPath("iscc.exe"); err == nil && p != "" {
			return p, nil
		}
	}
	return "", fmt.Errorf("installer: Inno Setup 6 compiler (ISCC.exe) not found; install it or set INNO_SETUP_PATH")
}

// PackageWindowsInstaller renders legion.iss for an assembled payload and runs
// ISCC. It does not sign or run the installer.
func PackageWindowsInstaller(repoRoot string, opts InstallerOptions, getenv func(string) string, run CommandRunner) (InstallerResult, error) {
	repo, err := filepath.Abs(repoRoot)
	if err != nil || repoRoot == "" {
		return InstallerResult{}, fmt.Errorf("installer: a repository root is required")
	}
	if opts.InputRoot == "" || opts.OutputRoot == "" {
		return InstallerResult{}, fmt.Errorf("installer: --input-root and --output are required")
	}
	input, err := installerRealDir(opts.InputRoot)
	if err != nil {
		return InstallerResult{}, err
	}
	output, err := filepath.Abs(opts.OutputRoot)
	if err != nil {
		return InstallerResult{}, err
	}
	if rel, err := filepath.Rel(input, output); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return InstallerResult{}, fmt.Errorf("installer: the output must not be inside the payload root")
	}
	for _, dir := range installerRequiredDirs {
		info, err := os.Lstat(filepath.Join(input, filepath.FromSlash(dir)))
		if err != nil || !info.IsDir() {
			return InstallerResult{}, fmt.Errorf("installer: payload directory missing or unsafe: %s", dir)
		}
	}
	if info, err := os.Lstat(filepath.Join(input, "bin", "legion.exe")); err != nil || !info.Mode().IsRegular() {
		return InstallerResult{}, fmt.Errorf("installer: payload lacks bin/legion.exe")
	}
	raw, err := os.ReadFile(filepath.Join(input, "share", "legion", "release.json"))
	if err != nil {
		return InstallerResult{}, fmt.Errorf("installer: %w", err)
	}
	var release struct {
		ReleaseVersion string `json:"releaseVersion"`
		Runtime        struct {
			Platform     string `json:"platform"`
			Architecture string `json:"architecture"`
		} `json:"runtime"`
	}
	if err := json.Unmarshal(raw, &release); err != nil || release.Runtime.Platform != "windows" {
		return InstallerResult{}, fmt.Errorf("installer: the payload is not a Windows release")
	}
	templatePath := opts.Template
	if templatePath == "" {
		templatePath = filepath.Join(repo, "scripts", "release", "windows", "legion.iss")
	}
	activation := opts.ActivationScript
	if activation == "" {
		activation = filepath.Join(repo, "scripts", "release", "windows", "activate.ps1")
	}
	if activation, err = filepath.Abs(activation); err != nil {
		return InstallerResult{}, err
	}
	for _, p := range []string{templatePath, activation} {
		if info, err := os.Stat(p); err != nil || !info.Mode().IsRegular() {
			return InstallerResult{}, fmt.Errorf("installer: required file missing: %s", p)
		}
	}
	template, err := os.ReadFile(templatePath)
	if err != nil {
		return InstallerResult{}, err
	}
	rendered, err := RenderInnoTemplate(string(template), activation, input, output, release.ReleaseVersion, release.Runtime.Architecture, opts.Development)
	if err != nil {
		return InstallerResult{}, err
	}
	compiler := opts.InnoCompiler
	if compiler == "" {
		exists := func(p string) bool { info, err := os.Stat(p); return err == nil && info.Mode().IsRegular() }
		if compiler, err = FindInnoCompiler(getenv, exists, nil); err != nil {
			return InstallerResult{}, err
		}
	}
	if err := os.MkdirAll(output, 0o755); err != nil {
		return InstallerResult{}, err
	}
	script := filepath.Join(output, "legion-"+release.ReleaseVersion+".iss")
	if err := os.WriteFile(script, []byte(rendered), 0o644); err != nil {
		return InstallerResult{}, err
	}
	if text, err := run(output, nil, compiler, "/Qp", script); err != nil {
		return InstallerResult{}, fmt.Errorf("installer: ISCC failed: %w\n%s", err, strings.TrimSpace(text))
	}
	installer := filepath.Join(output, InstallerName(release.ReleaseVersion, release.Runtime.Architecture))
	info, err := os.Lstat(installer)
	if err != nil || !info.Mode().IsRegular() {
		return InstallerResult{}, fmt.Errorf("installer: ISCC did not produce %s", installer)
	}
	data, err := os.ReadFile(installer)
	if err != nil {
		return InstallerResult{}, err
	}
	sum := sha256.Sum256(data)
	result := InstallerResult{Status: "unsigned", Installer: installer, SHA256: hex.EncodeToString(sum[:]), SizeBytes: info.Size(),
		Version: release.ReleaseVersion, Platform: release.Runtime.Platform, Arch: release.Runtime.Architecture, Development: opts.Development}
	return result, nil
}

// installerRealDir resolves path to an absolute, non-symlink directory. Inno
// Setup rejects the \\?\ prefix, so none is added or kept.
func installerRealDir(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = strings.TrimPrefix(abs, `\\?\`)
	info, err := os.Lstat(abs)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("installer: input root must be a real directory: %s", path)
	}
	return abs, nil
}
