package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	treeGoneWait = 10 * time.Second
	exitWait     = 15 * time.Second
	removeWait   = 10 * time.Second
	stderrTail   = 4096
	stderrName   = "legion-browser-stderr.log"
)

// Config says which browser binary to start and where its throwaway profiles live.
type Config struct {
	Exe         string
	ProfileRoot string
}

// Browser is one running contained browser. Close kills its whole process tree and deletes its profile.
type Browser struct {
	conn    *conn
	cmd     *exec.Cmd
	tree    *tree
	profile string
	logFile *os.File

	exited chan struct{}
	done   chan struct{}
	once   sync.Once
	closeE error
}

// Launch starts the browser headless over a DevTools pipe with a throwaway profile.
func Launch(ctx context.Context, cfg Config) (*Browser, error) {
	if cfg.Exe == "" || cfg.ProfileRoot == "" {
		return nil, errors.New("browser: Launch needs the browser path and a profile folder")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.ProfileRoot, 0o700); err != nil {
		return nil, err
	}
	profile, err := os.MkdirTemp(cfg.ProfileRoot, "run-")
	if err != nil {
		return nil, err
	}
	b := &Browser{profile: profile, exited: make(chan struct{}), done: make(chan struct{})}
	if err := b.start(cfg.Exe); err != nil {
		b.teardown()
		return nil, err
	}
	go func() {
		select {
		case <-ctx.Done():
			b.Close()
		case <-b.done:
		}
	}()
	return b, nil
}

func browserArgs(profile string) []string {
	args := []string{
		"--remote-debugging-pipe",
		"--user-data-dir=" + profile,
		"--headless",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-default-apps",
		"--disable-extensions",
		"--metrics-recording-only",
		"--disable-breakpad",
		"--disable-crash-reporter",
		"--noerrdialogs",
		"--mute-audio",
		"--hide-scrollbars",
		"--password-store=basic",
		"--use-mock-keychain",
	}
	if runtime.GOOS == "linux" {
		args = append(args, "--disable-dev-shm-usage")
		if os.Geteuid() == 0 {
			args = append(args, "--no-sandbox")
		}
	}
	return append(args, "about:blank")
}

func (b *Browser) start(exe string) error {
	logFile, err := os.OpenFile(filepath.Join(b.profile, stderrName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	b.logFile = logFile
	toChildRead, toChildWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	fromChildRead, fromChildWrite, err := os.Pipe()
	if err != nil {
		toChildRead.Close()
		toChildWrite.Close()
		return err
	}
	closeAll := func() {
		toChildRead.Close()
		toChildWrite.Close()
		fromChildRead.Close()
		fromChildWrite.Close()
	}
	args := browserArgs(b.profile)
	cmd := exec.Command(exe, args...)
	cmd.Dir = b.profile
	cmd.Stderr = logFile
	cmd.WaitDelay = 2 * time.Second
	configureTree(cmd)
	extra, err := wirePipes(cmd, toChildRead, fromChildWrite)
	if err != nil {
		closeAll()
		return err
	}
	cmd.Args = append(append(cmd.Args[:1:1], extra...), cmd.Args[1:]...)
	if err := cmd.Start(); err != nil {
		closeAll()
		return fmt.Errorf("browser: the browser did not start: %w", err)
	}
	toChildRead.Close()
	fromChildWrite.Close()
	b.cmd = cmd
	go func() {
		cmd.Wait()
		close(b.exited)
	}()
	guard, err := attachTree(cmd)
	if err != nil {
		cmd.Process.Kill()
		toChildWrite.Close()
		fromChildRead.Close()
		<-b.exited
		return fmt.Errorf("browser: the browser's process tree could not be put under Legion's control: %w", err)
	}
	b.tree = guard
	b.conn = newConn(fromChildRead, toChildWrite)
	return nil
}

// Done is closed once the browser tree is gone and the profile is deleted.
func (b *Browser) Done() <-chan struct{} { return b.done }

// Exited is closed when the browser's own process has ended.
func (b *Browser) Exited() <-chan struct{} { return b.exited }

// Close kills the whole browser process tree and deletes the profile. It is safe to call more than once.
func (b *Browser) Close() error {
	b.once.Do(func() {
		b.closeE = b.teardown()
		close(b.done)
	})
	<-b.done
	return b.closeE
}

func (b *Browser) teardown() error {
	var failures []error
	if b.tree != nil {
		if err := b.tree.kill(); err != nil {
			failures = append(failures, fmt.Errorf("browser: killing the process tree failed: %w", err))
		}
	}
	if b.cmd != nil && b.cmd.Process != nil {
		b.cmd.Process.Kill()
	}
	if b.conn != nil {
		b.conn.shutdown()
	}
	if b.cmd != nil {
		select {
		case <-b.exited:
		case <-time.After(exitWait):
			failures = append(failures, errors.New("browser: the browser's main process did not end"))
		}
	}
	if b.tree != nil {
		if !b.tree.gone(treeGoneWait) {
			failures = append(failures, errors.New("browser: part of the browser's process tree is still running"))
		}
		b.tree.release()
	}
	if b.logFile != nil {
		b.logFile.Close()
	}
	if err := removeAllWithin(b.profile, removeWait); err != nil {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

func removeAllWithin(path string, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		err := os.RemoveAll(path)
		if _, statErr := os.Lstat(path); err == nil && os.IsNotExist(statErr) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("browser: the throwaway profile %s could not be deleted: %v", path, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Diagnostics returns the end of the browser's own error output, for a failed run's message.
func (b *Browser) Diagnostics() string {
	data, err := os.ReadFile(filepath.Join(b.profile, stderrName))
	if err != nil {
		return ""
	}
	if len(data) > stderrTail {
		data = data[len(data)-stderrTail:]
	}
	return strings.TrimSpace(string(data))
}

// Run launches the browser, runs fn, and always ends with the tree killed and the profile deleted.
func Run(ctx context.Context, cfg Config, fn func(context.Context, *Browser) error) (err error) {
	b, err := Launch(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := b.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
	}()
	return fn(ctx, b)
}
