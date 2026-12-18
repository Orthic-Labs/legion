//go:build !windows

package browser

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type tree struct{ pgid int }

func configureTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func wirePipes(cmd *exec.Cmd, childRead, childWrite *os.File) ([]string, error) {
	cmd.ExtraFiles = []*os.File{childRead, childWrite}
	return nil, nil
}

func attachTree(cmd *exec.Cmd) (*tree, error) {
	if cmd.Process == nil {
		return nil, errors.New("browser: the browser did not start")
	}
	return &tree{pgid: cmd.Process.Pid}, nil
}

func (t *tree) kill() error {
	err := syscall.Kill(-t.pgid, syscall.SIGKILL)
	if err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil
}

func (t *tree) gone(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		if err := syscall.Kill(-t.pgid, 0); errors.Is(err, syscall.ESRCH) {
			return true
		}
		if !t.hasLiveMember() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func (t *tree) hasLiveMember() bool {
	rows, err := processRows()
	if err != nil || len(rows) == 0 {
		return true
	}
	for _, row := range rows {
		if row.pgid == t.pgid && !strings.HasPrefix(row.stat, "Z") {
			return true
		}
	}
	return false
}

func (t *tree) release() {}

type processRow struct {
	pid, pgid int
	stat      string
}

func processRows() ([]processRow, error) {
	psPath := "/bin/ps"
	if _, err := os.Stat(psPath); err != nil {
		psPath = "/usr/bin/ps"
	}
	out, err := exec.Command(psPath, "-ax", "-o", "pid=", "-o", "pgid=", "-o", "stat=").Output()
	if err != nil {
		return nil, err
	}
	var rows []processRow
	for _, line := range bytes.Split(out, []byte("\n")) {
		fields := strings.Fields(string(line))
		if len(fields) < 3 {
			continue
		}
		pid, errPid := strconv.Atoi(fields[0])
		pgid, errGroup := strconv.Atoi(fields[1])
		if errPid != nil || errGroup != nil {
			continue
		}
		rows = append(rows, processRow{pid: pid, pgid: pgid, stat: fields[2]})
	}
	return rows, nil
}
