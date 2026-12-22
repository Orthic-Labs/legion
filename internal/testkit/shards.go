package testkit

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/Orthic-Labs/legion/internal/state"
)

// InputsTest is the test a package that calls Main must have; it calls Inputs.
const InputsTest = "TestInputs"

const (
	shardEnv   = "LEGION_TEST_SHARD"
	programEnv = "LEGION_TEST_PROGRAM_DIR"
)

// Main runs a package's tests in several copies of its test program at once.
// The tests of such a package change the process environment, so they cannot
// run side by side in one process, and each mostly waits for the programs it
// starts. Every test runs once, in one copy. With -run, -list or -v the tests
// run here as usual.
func Main(m *testing.M, shards int) int {
	set := func(name string) bool {
		f := flag.Lookup("test." + name)
		// go test -json asks for -v in its own form; it does not ask to run here.
		return f != nil && f.Value.String() != f.DefValue && f.Value.String() != "test2json"
	}
	flag.Parse()
	state.FullSpeed()
	directGit()
	// Commits in throwaway repositories need none of git's background upkeep.
	_ = os.Setenv("GIT_CONFIG_COUNT", "1")
	_ = os.Setenv("GIT_CONFIG_KEY_0", "maintenance.auto")
	_ = os.Setenv("GIT_CONFIG_VALUE_0", "false")
	defer func() { _ = os.RemoveAll(base) }()
	if os.Getenv(shardEnv) != "" || set("run") || set("list") || set("v") || set("skip") || set("bench") {
		return m.Run()
	}
	shared, err := os.MkdirTemp("", "legion-program-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testkit:", err)
		return 1
	}
	defer os.RemoveAll(shared)
	exe, err := os.Executable()
	if err != nil {
		return m.Run()
	}
	listed, err := exec.Command(exe, "-test.list", ".").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testkit: cannot list the tests:", err)
		return 1
	}
	var names []string
	for _, name := range strings.Fields(string(listed)) {
		if name != InputsTest && !strings.HasPrefix(name, "Benchmark") {
			names = append(names, name)
		}
	}
	// Small batches from one queue keep a slow test from holding up the rest.
	size := max(1, len(names)/(shards*4))
	queue := make(chan []string, len(names))
	for len(names) > 0 {
		n := min(size, len(names))
		queue <- names[:n]
		names = names[n:]
	}
	close(queue)
	timeout := flag.Lookup("test.timeout").Value.String()
	var wg sync.WaitGroup
	var print sync.Mutex
	failed := false
	for shard := range shards {
		wg.Go(func() {
			for batch := range queue {
				log := filepath.Join(shared, fmt.Sprintf("%d-%s.log", shard, batch[0]))
				cmd := exec.Command(exe, "-test.testlogfile", log, "-test.run", "^("+strings.Join(batch, "|")+")$", "-test.v", "-test.timeout", timeout)
				cmd.Env = append(os.Environ(), shardEnv+"=1", programEnv+"="+shared)
				out, err := cmd.CombinedOutput()
				missed := missing(string(out), batch)
				raw, logErr := os.ReadFile(log)
				if err == nil {
					err = logErr
				}
				print.Lock()
				looked = append(looked, string(raw))
				print.Unlock()
				if err != nil || len(missed) > 0 {
					print.Lock()
					failed = true
					fmt.Printf("%s\ntestkit: %v; tests that did not end: %v\n", out, err, missed)
					print.Unlock()
				}
			}
		})
	}
	// This process runs only the test that names the inputs, for Go's cache.
	// It waits for the copies, whose logs say what they looked at.
	copies = &wg
	_ = flag.Set("test.run", "^"+InputsTest+"$")
	code := m.Run()
	wg.Wait()
	if failed {
		return 1
	}
	return code
}

// directGit puts git itself on PATH where Git for Windows puts a launcher that
// starts it. Windows checks every program start, one after another, and the
// launcher makes each git call two starts.
func directGit() {
	if runtime.GOOS != "windows" {
		return
	}
	dirs := filepath.SplitList(os.Getenv("PATH"))
	for i, dir := range dirs {
		direct := filepath.Join(filepath.Dir(dir), "mingw64", "bin")
		if strings.EqualFold(filepath.Base(dir), "cmd") {
			if _, err := os.Stat(filepath.Join(direct, "git.exe")); err == nil {
				dirs[i] = direct
			}
		}
	}
	_ = os.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
}

var ended = regexp.MustCompile(`(?m)^--- (?:PASS|FAIL|SKIP): (\S+) \(`)

// missing lists the tests of a batch whose end the output does not show.
func missing(out string, batch []string) []string {
	seen := map[string]bool{}
	for _, m := range ended.FindAllStringSubmatch(out, -1) {
		seen[m[1]] = true
	}
	var left []string
	for _, name := range batch {
		if !seen[name] {
			left = append(left, name)
		}
	}
	return left
}

var (
	copies *sync.WaitGroup
	looked []string // the test logs of the copies
)

// Inputs looks at the files and variables the tests' child processes read. Go
// reuses an earlier pass when nothing the test itself looked at has changed,
// and it cannot see what a child process reads: what the copies looked at, and
// the sources of the program they start.
func Inputs() {
	if copies != nil {
		copies.Wait()
	}
	start, _ := os.Getwd()
	for _, log := range looked {
		at := start
		for _, line := range strings.Split(log, "\n") {
			op, name, _ := strings.Cut(line, " ")
			path := name
			if !filepath.IsAbs(path) {
				path = filepath.Join(at, path)
			}
			switch op {
			case "getenv":
				_ = os.Getenv(name)
			case "chdir":
				at = path
			case "stat":
				_, _ = os.Stat(path)
			case "open":
				if f, err := os.Open(path); err == nil {
					_ = f.Close()
				}
			}
		}
	}
	for _, dir := range []string{"cmd", "internal", "core", "src", "packaging", "go.mod", "go.sum"} {
		_ = filepath.WalkDir(filepath.Join("..", "..", dir), func(path string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				_, _ = os.Stat(path)
			}
			return nil
		})
	}
}
