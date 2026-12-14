package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ToolNames lists legion and the lg-* programs in the installed bin directory.
func (e Env) ToolNames() ([]string, error) {
	dir := filepath.Join(e.Root, "bin")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("no tools found: %w", err)
	}
	var names []string
	for _, ent := range entries {
		name := ent.Name()
		base := strings.TrimSuffix(strings.ToLower(name), ".exe")
		if (!strings.HasPrefix(name, "lg-") && base != "legion") || ent.IsDir() {
			continue
		}
		if e.GOOS == "windows" {
			if !strings.EqualFold(filepath.Ext(name), ".exe") {
				continue
			}
		} else if strings.HasSuffix(name, ".cmd") {
			continue
		}
		if info, err := ent.Info(); err != nil || !info.Mode().IsRegular() {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// shLauncher execs the installed program. No interpreter lookup: the tools
// are native executables.
func shLauncher(program string) string {
	return strings.Join([]string{"#!/bin/sh", ShimMark, "exec " + shQuote(slash(program)) + ` "$@"`, ""}, "\n")
}

func cmdLauncher(program string) string {
	native := strings.ReplaceAll(slash(program), "/", `\`)
	return strings.Join([]string{"@echo off", "set " + ShimMark, `"` + native + `" %*`, "exit /b %errorlevel%"}, "\r\n") + "\r\n"
}

// PathStyle picks the launcher form: cmd on Windows, sh elsewhere.
func (e Env) PathStyle(style string) string {
	if style != "" {
		return style
	}
	if e.GOOS == "windows" {
		return "cmd"
	}
	return "sh"
}

// PathDir resolves --dir, defaulting to ~/.local/bin.
func (e Env) PathDir(dir string) string {
	if dir == "" {
		return filepath.Join(e.Home, ".local", "bin")
	}
	if strings.HasPrefix(dir, "~") {
		dir = filepath.Join(e.Home, strings.TrimPrefix(strings.TrimPrefix(dir, "~"), string(os.PathSeparator)))
	}
	if abs, err := filepath.Abs(dir); err == nil {
		return abs
	}
	return dir
}

func (e Env) isCheckout() bool {
	_, err := os.Lstat(filepath.Join(e.Root, ".git"))
	return err == nil
}

// PathInstall writes one launcher per installed tool into dir.
func (e *Env) PathInstall(dir, style string, dry bool) error {
	if e.Root == "" {
		return fmt.Errorf("lg-install: not running from an installed release; run <install root>/current/bin/lg-install")
	}
	if e.isCheckout() {
		return fmt.Errorf("lg-install: %s is a git checkout; harnesses bind only to an installed release. Run this command from <install root>/current/bin/lg-install", slash(e.Root))
	}
	names, err := e.ToolNames()
	if err != nil {
		return err
	}
	dir = e.PathDir(dir)
	style = e.PathStyle(style)
	if style != "cmd" && style != "sh" {
		return fmt.Errorf("unknown launcher style %q", style)
	}
	txn := e.NewTxn("path", slash(dir), dry)
	for _, name := range names {
		program := filepath.Join(e.Root, "bin", name)
		if style == "cmd" {
			base := strings.TrimSuffix(name, filepath.Ext(name))
			if err := txn.WriteFile(filepath.Join(dir, base+".cmd"), []byte(cmdLauncher(program)), 0); err != nil {
				return err
			}
			continue
		}
		if err := txn.WriteFile(filepath.Join(dir, strings.TrimSuffix(name, ".exe")), []byte(shLauncher(program)), 0o755); err != nil {
			return err
		}
	}
	if err := txn.Commit(); err != nil {
		return err
	}
	if !dry {
		onPath := false
		for _, p := range filepath.SplitList(e.PATH) {
			if p == dir {
				onPath = true
			}
		}
		note := ""
		if !onPath {
			note = " (add it to your PATH)"
		}
		e.println("wrote %d tools into %s%s", len(names), slash(dir), note)
	}
	return nil
}

// PathUninstall removes the launchers this tool wrote, and only those.
func (e *Env) PathUninstall(dir string, dry bool) error {
	dir = e.PathDir(dir)
	txn := e.NewTxn("uninstall-path", slash(dir), dry)
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, ent := range entries {
			name := ent.Name()
			if !strings.HasPrefix(name, "lg-") || ent.IsDir() {
				continue
			}
			full := filepath.Join(dir, name)
			raw, err := os.ReadFile(full)
			if err != nil {
				continue
			}
			if len(raw) > 4096 {
				raw = raw[:4096]
			}
			if strings.Contains(string(raw), ShimMark) {
				if err := txn.RemoveFile(full); err != nil {
					return err
				}
			}
		}
	}
	return txn.Commit()
}
