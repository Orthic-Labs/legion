// Package testkit holds the two things Legion's tests would otherwise make
// again for every test: a git repository and the built program. Both cost
// many program starts, which are slow on Windows. Only tests import it.
package testkit

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"
)

type entry struct {
	rel  string
	mode fs.FileMode
	body []byte
}

// slot is one repository on disk and whether a running test holds it.
type slot struct {
	dir  string
	busy bool
}

var (
	mu        sync.Mutex
	snapshots = map[string][]entry{}
	slots     = map[string][]*slot{}
	base      string
	program   string
)

// root is this process's folder. Folders of runs that ended long ago go.
func root(t testing.TB) string {
	t.Helper()
	if base != "" {
		return base
	}
	parent := filepath.Join(os.TempDir(), "legion-testkit")
	if old, err := os.ReadDir(parent); err == nil {
		for _, d := range old {
			if info, err := d.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.RemoveAll(filepath.Join(parent, d.Name()))
			}
		}
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(parent, strconv.Itoa(os.Getpid())+"-")
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		t.Fatal(err)
	}
	base = dir
	return base
}

// Repo returns the repository called name. The first test that asks builds
// it; every later one gets the same folder, put back to the state build left
// it in. A test that asks twice holds two folders until it ends. A folder a
// program still holds open cannot be put back, so it is left and replaced.
func Repo(t testing.TB, name string, build func(dir string)) string {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	for _, s := range slots[name] {
		if s.busy {
			continue
		}
		if restore(s.dir, snapshots[name]) != nil {
			continue
		}
		return hold(t, s)
	}
	dir, err := os.MkdirTemp(root(t), name+"-")
	if err != nil {
		t.Fatal(err)
	}
	if saved, ok := snapshots[name]; ok {
		err = restore(dir, saved)
	} else {
		build(dir)
		if saved, err = snapshot(dir); err == nil {
			snapshots[name] = saved
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	s := &slot{dir: dir}
	slots[name] = append(slots[name], s)
	return hold(t, s)
}

func hold(t testing.TB, s *slot) string {
	s.busy = true
	t.Cleanup(func() {
		mu.Lock()
		s.busy = false
		mu.Unlock()
	})
	return s.dir
}

func snapshot(dir string) ([]entry, error) {
	var out []entry
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := entry{rel: rel, mode: info.Mode()}
		if !d.IsDir() {
			if e.body, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		out = append(out, e)
		return nil
	})
	return out, err
}

func restore(dir string, saved []entry) error {
	left, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, d := range left {
		if err := os.RemoveAll(filepath.Join(dir, d.Name())); err != nil {
			return err
		}
	}
	for _, e := range saved {
		path := filepath.Join(dir, e.rel)
		if e.mode.IsDir() {
			err = os.Mkdir(path, e.mode.Perm())
		} else {
			err = os.WriteFile(path, e.body, e.mode.Perm())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Program returns cmd/legion built from this checkout, once per test process.
// The caller copies it when a test changes or deletes the file.
func Program(t testing.TB) string {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	if program != "" {
		return program
	}
	Inputs()
	dir := os.Getenv(programEnv) // the copies of a sharded package share one build
	if dir == "" {
		dir = root(t)
	}
	out := filepath.Join(dir, "legion-built")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	if os.Mkdir(filepath.Join(dir, "building"), 0o755) == nil {
		fresh := filepath.Join(dir, "building", filepath.Base(out))
		if msg, err := exec.Command("go", "build", "-o", fresh, "github.com/Orthic-Labs/legion/cmd/legion").CombinedOutput(); err != nil {
			t.Fatalf("go build: %v\n%s", err, msg)
		}
		if err := os.Rename(fresh, out); err != nil {
			t.Fatal(err)
		}
	}
	for until := time.Now().Add(3 * time.Minute); ; time.Sleep(50 * time.Millisecond) {
		if _, err := os.Stat(out); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("the copy that builds the program did not finish")
		}
	}
	program = out
	return program
}

// CopyProgram puts the built program at path.
func CopyProgram(t testing.TB, path string) {
	t.Helper()
	raw, err := os.ReadFile(Program(t))
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o755)
	}
	if err == nil {
		err = os.WriteFile(path, raw, 0o755)
	}
	if err != nil {
		t.Fatal(err)
	}
}
