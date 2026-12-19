package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ToolNames lists the programs of the installed bin directory that get a
// launcher on PATH: the one executable, legion. Every other tool of Legion is a
// subcommand of it, so a stale lg-* file left in bin gets no launcher.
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
		if base != "legion" || ent.IsDir() {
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
		return fmt.Errorf("legion install: not running from an installed release; run <install root>/current/bin/legion install")
	}
	if e.isCheckout() {
		return fmt.Errorf("legion install: %s is a git checkout; harnesses bind only to an installed release. Run this command from <install root>/current/bin/legion install", slash(e.Root))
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
	// A launcher an earlier release wrote for a program that no longer exists
	// would name a file that is gone, so it goes first.
	if err := removeOwnLaunchers(txn, dir, isLegacyLauncher); err != nil {
		return err
	}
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
		e.println("wrote %d launcher into %s%s", len(names), slash(dir), note)
	}
	return nil
}

// isLegacyLauncher reports whether name is the launcher an earlier release wrote
// for one of its lg-* programs.
func isLegacyLauncher(name string) bool { return strings.HasPrefix(name, "lg-") }

// isLauncher reports whether name is a launcher this tool writes today or wrote
// before: legion, or an lg-* program, with or without the .cmd of Windows.
func isLauncher(name string) bool {
	base := strings.TrimSuffix(name, ".cmd")
	return base == "legion" || isLegacyLauncher(name)
}

// removeOwnLaunchers removes through txn every file of dir that match accepts by
// name and that carries ShimMark: a file of the user's own is never touched.
func removeOwnLaunchers(txn *Txn, dir string, match func(name string) bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, ent := range entries {
		name := ent.Name()
		if !match(name) || ent.IsDir() {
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
	return nil
}

// PathUninstall removes the launchers this tool wrote, and only those.
func (e *Env) PathUninstall(dir string, dry bool) error {
	dir = e.PathDir(dir)
	txn := e.NewTxn("uninstall-path", slash(dir), dry)
	if err := removeOwnLaunchers(txn, dir, isLauncher); err != nil {
		return err
	}
	return txn.Commit()
}
