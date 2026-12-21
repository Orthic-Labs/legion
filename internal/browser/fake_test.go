package browser

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	fakeBrowserEnv = "LEGION_FAKE_BROWSER"
	fakePidDirEnv  = "LEGION_FAKE_PIDDIR"
	fakeFaultEnv   = "LEGION_FAKE_FAULT"
	fakeProduct    = "HeadlessChrome/1.2.3.4"
)

func TestMain(m *testing.M) {
	for _, arg := range os.Args[1:] {
		switch arg {
		case "--fake-grandchild":
			fakeGrandchild()
			return
		case "--remote-debugging-pipe":
			fakeBrowser()
			return
		}
	}
	os.Exit(m.Run())
}

func fakeWritePid(name string, pid int) {
	dir := os.Getenv(fakePidDirEnv)
	if dir == "" {
		return
	}
	// The parent treats the file's existence as a readiness signal. Publish
	// only after the entire PID is written, including for the deepest child.
	if err := writeAtomic(filepath.Join(dir, name), []byte(strconv.Itoa(pid))); err != nil {
		fmt.Fprintf(os.Stderr, "publish %s: %v\n", name, err)
		os.Exit(6)
	}
}

func fakeLog(line string) {
	dir := os.Getenv(fakePidDirEnv)
	if dir == "" {
		return
	}
	file, err := os.OpenFile(filepath.Join(dir, "events.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	fmt.Fprintln(file, line)
}

func fakeGrandchild() {
	signal.Ignore(os.Interrupt, syscall.SIGTERM)
	if len(os.Args) > 2 && os.Args[2] == "deep" {
		fakeWritePid("greatgrandchild.pid", os.Getpid())
		time.Sleep(time.Hour)
		return
	}
	exe, _ := os.Executable()
	child := exec.Command(exe, "--fake-grandchild", "deep")
	if err := child.Start(); err != nil {
		os.Exit(3)
	}
	fakeWritePid("grandchild.pid", os.Getpid())
	time.Sleep(time.Hour)
}

func fakeBrowser() {
	fakeSecureFds()
	signal.Ignore(os.Interrupt, syscall.SIGTERM)
	profile := ""
	for _, arg := range os.Args[1:] {
		if value, ok := strings.CutPrefix(arg, "--user-data-dir="); ok {
			profile = value
		}
	}
	if profile == "" {
		os.Exit(4)
	}
	os.WriteFile(filepath.Join(profile, "Local State"), []byte("{}"), 0o600)
	dir := os.Getenv(fakePidDirEnv)
	if dir != "" {
		os.WriteFile(filepath.Join(dir, "args.txt"), []byte(strings.Join(os.Args[1:], "\n")), 0o600)
		exe, _ := os.Executable()
		os.WriteFile(filepath.Join(dir, "exe.txt"), []byte(exe), 0o600)
	}
	fakeWritePid("main.pid", os.Getpid())
	exe, _ := os.Executable()
	grandchild := exec.Command(exe, "--fake-grandchild")
	if err := grandchild.Start(); err != nil {
		os.Exit(5)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, errA := os.Stat(filepath.Join(dir, "grandchild.pid"))
		_, errB := os.Stat(filepath.Join(dir, "greatgrandchild.pid"))
		if errA == nil && errB == nil {
			break
		}
		if !time.Now().Before(deadline) {
			fmt.Fprintf(os.Stderr, "child PID files not ready: %v, %v\n", errA, errB)
			os.Exit(7)
		}
		time.Sleep(25 * time.Millisecond)
	}
	fakeWritePid("ready", os.Getpid())
	switch os.Getenv(fakeBrowserEnv) {
	case "orphan":
		os.Exit(0)
	case "cdp":
		fakeProtocol(os.NewFile(3, "commands"), os.NewFile(4, "replies"))
	}
	time.Sleep(time.Hour)
}

func fakeProtocol(in, out *os.File) {
	reader := bufio.NewReader(in)
	width, height := 0, 0
	var sendMu sync.Mutex
	send := func(value map[string]any) {
		raw, _ := json.Marshal(value)
		sendMu.Lock()
		defer sendMu.Unlock()
		out.Write(append(raw, 0))
	}
	fault := os.Getenv(fakeFaultEnv)
	for {
		raw, err := reader.ReadBytes(0)
		if err != nil {
			return
		}
		var req struct {
			ID        int64           `json:"id"`
			Method    string          `json:"method"`
			Params    json.RawMessage `json:"params"`
			SessionID string          `json:"sessionId"`
		}
		if json.Unmarshal(raw[:len(raw)-1], &req) != nil {
			continue
		}
		reply := func(result any) {
			send(map[string]any{"id": req.ID, "result": result, "sessionId": req.SessionID})
		}
		event := func(name, loader string) {
			send(map[string]any{"method": "Page.lifecycleEvent", "sessionId": "S1", "params": map[string]any{"frameId": "F1", "loaderId": loader, "name": name}})
		}
		switch req.Method {
		case "Browser.getVersion":
			product := fakeProduct
			if fault == "product" {
				product = "HeadlessChrome/9.9.9.9"
			}
			reply(map[string]any{"product": product})
		case "Target.createTarget":
			reply(map[string]any{"targetId": "T1"})
		case "Target.attachToTarget":
			reply(map[string]any{"sessionId": "S1"})
		case "Emulation.setDeviceMetricsOverride":
			var p struct{ Width, Height int }
			json.Unmarshal(req.Params, &p)
			width, height = p.Width, p.Height
			reply(map[string]any{})
		case "Page.navigate":
			if fault == "navigate" {
				reply(map[string]any{"frameId": "F1", "errorText": "net::ERR_CONNECTION_REFUSED"})
				continue
			}
			event("load", "L-about-blank")
			reply(map[string]any{"frameId": "F1", "loaderId": "L-page"})
			go func() {
				time.Sleep(300 * time.Millisecond)
				fakeLog("load-sent")
				event("load", "L-page")
			}()
		case "Runtime.evaluate":
			fakeLog("evaluate")
			reply(map[string]any{"result": map[string]any{"type": "boolean", "value": true}})
		case "Page.captureScreenshot":
			fakeLog("screenshot")
			w, h := width, height
			if fault == "size" {
				w, h = 10, 10
			}
			var buf bytes.Buffer
			png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)))
			reply(map[string]any{"data": base64.StdEncoding.EncodeToString(buf.Bytes())})
		case "Target.closeTarget":
			fakeLog("close")
			reply(map[string]any{"success": true})
		default:
			reply(map[string]any{})
		}
	}
}

type fakeRun struct {
	cfg    Config
	pidDir string
}

func newFakeRun(t *testing.T, mode, fault string) fakeRun {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pidDir := filepath.Join(dir, "pids")
	if err := os.MkdirAll(pidDir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeBrowserEnv, mode)
	t.Setenv(fakePidDirEnv, pidDir)
	t.Setenv(fakeFaultEnv, fault)
	return fakeRun{cfg: Config{Exe: exe, ProfileRoot: filepath.Join(dir, "profiles")}, pidDir: pidDir}
}

func (f fakeRun) waitReady(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(f.pidDir, "ready")); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the fake browser never became ready")
}

func (f fakeRun) pids(t *testing.T) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, name := range []string{"main", "grandchild", "greatgrandchild"} {
		raw, err := os.ReadFile(filepath.Join(f.pidDir, name+".pid"))
		if err != nil {
			t.Fatalf("no pid recorded for %s: %v", name, err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = pid
	}
	return out
}

func (f fakeRun) assertNothingRemains(t *testing.T, pids map[string]int) {
	t.Helper()
	for name, pid := range pids {
		deadline := time.Now().Add(10 * time.Second)
		for processAlive(pid) && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if processAlive(pid) {
			t.Errorf("the %s process %d of the browser tree is still running", name, pid)
		}
	}
	entries, err := os.ReadDir(f.cfg.ProfileRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("profile folder left behind: %d entries, first %s", len(entries), entries[0].Name())
	}
}
