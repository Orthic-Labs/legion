package legioncli

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/host"

	plugininstall "github.com/bogusyogi/rightkit/plugin-install"
)

type updateProgress struct {
	out     io.Writer
	title   string
	total   int64
	got     int64
	started time.Time
	drawn   time.Time
	now     func() time.Time
	plain   bool
	width   int
	stop    chan struct{}
}

func updateProgressOut(errOut io.Writer) io.Writer {
	file, ok := errOut.(*os.File)
	if !ok {
		return nil
	}
	return plugininstall.ProgressWriter(os.Getenv, host.Product().ProgressVariable, file)
}

func updateMegabytes(n int64) float64 {
	return float64(n) / 1048576
}

func updateProgressLine(title string, got, total int64, spent time.Duration) string {
	line := fmt.Sprintf("Downloading %s: %.1f", title, updateMegabytes(got))
	if total > 0 {
		line += fmt.Sprintf(" of %.1f", updateMegabytes(total))
	}
	line += " MB"
	seconds := float64(int64(spent / time.Second))
	if seconds > 0 && got > 0 {
		rate := float64(got) / seconds
		line += fmt.Sprintf(", %.1f MB/s", rate/1048576)
		if total > got {
			left := int(float64(total-got)/rate + 0.5)
			if left >= 60 {
				line += fmt.Sprintf(", about %d min %d s left", left/60, left%60)
			} else {
				line += fmt.Sprintf(", about %d s left", left)
			}
		}
	}
	return line
}

func newUpdateProgress(out io.Writer, title string, total int64, now func() time.Time, plain bool) *updateProgress {
	started := now()
	progress := &updateProgress{out: out, title: title, total: total, started: started, drawn: started, now: now, plain: plain}
	if !plain {
		fmt.Fprint(out, "\033[?25l")
	}
	progress.draw(updateProgressLine(title, 0, total, 0))
	return progress
}

func (p *updateProgress) watchInterrupt() {
	if p.plain {
		return
	}
	signals := make(chan os.Signal, 1)
	p.stop = make(chan struct{})
	signal.Notify(signals, os.Interrupt)
	go func() {
		select {
		case <-signals:
			fmt.Fprint(p.out, "\r\033[K\033[?25h")
			os.Exit(130)
		case <-p.stop:
			signal.Stop(signals)
		}
	}()
}

func (p *updateProgress) Write(chunk []byte) (int, error) {
	p.got += int64(len(chunk))
	if now := p.now(); now.Sub(p.drawn) >= time.Second {
		p.drawn = now
		p.draw(updateProgressLine(p.title, p.got, p.total, now.Sub(p.started)))
	}
	return len(chunk), nil
}

func (p *updateProgress) draw(line string) {
	if !p.plain {
		fmt.Fprint(p.out, "\r\033[K"+line)
		return
	}
	pad := ""
	if extra := p.width - len(line); extra > 0 {
		pad = strings.Repeat(" ", extra)
	}
	fmt.Fprint(p.out, "\r"+line+pad)
	p.width = len(line)
}

func (p *updateProgress) finish(ok bool) {
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
	}
	if ok {
		p.draw(fmt.Sprintf("Downloaded %s: %.1f MB in %d s", p.title, updateMegabytes(p.got), int64(p.now().Sub(p.started)/time.Second)))
		fmt.Fprint(p.out, "\n")
	} else {
		p.draw("")
		fmt.Fprint(p.out, "\r")
	}
	if !p.plain {
		fmt.Fprint(p.out, "\033[?25h")
	}
}

func updatePlainProgress() bool {
	return runtime.GOOS == "windows"
}
