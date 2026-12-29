package regression

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Orthic-Labs/legion/internal/delivery"
	"github.com/Orthic-Labs/legion/internal/lifecycle"
)

// A completed check returns one typed result. Only the check receives its fresh
// output path. Observe it before cleanup, never by searching process logs.
func readOutcome(path string, c Case, proof *Measurement) error {
	bad := errors.New("missing or invalid named test result")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16<<10 {
		return bad
	}
	f, err := os.Open(path)
	if err != nil {
		return bad
	}
	defer f.Close()
	dec := json.NewDecoder(io.LimitReader(f, (16<<10)+1))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return bad
	}
	seen := map[string]bool{}
	var schema int
	var id, test, status, reason string
	fields := map[string]any{"schema": &schema, "case": &id, "test": &test, "status": &status, "reason": &reason}
	for dec.More() {
		tok, err := dec.Token()
		key, ok := tok.(string)
		if err != nil || !ok || seen[key] || fields[key] == nil || dec.Decode(fields[key]) != nil {
			return bad
		}
		seen[key] = true
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') || len(seen) != len(fields) {
		return bad
	}
	if _, err := dec.Token(); err != io.EOF {
		return bad
	}
	if schema != 1 || id != c.ID || test == "" || test != c.Check.Test || !slices.Contains([]string{"pass", "fail"}, status) {
		return bad
	}
	proof.Status, proof.Reason = status, digest(reason)
	return nil
}

func checkArgs(argv []string, c Case, path string) []string {
	args := slices.Clone(argv)
	for i, v := range args {
		switch v {
		case "{case}":
			args[i] = c.ID
		case "{test}":
			args[i] = c.Check.Test
		case "{result}":
			args[i] = path
		}
	}
	return args
}

type capture struct {
	data []byte
	err  error
}

// Drain the child even after the evidence limit. No raw combined log ever
// reaches a file. An overrun or a writer still open cannot prove a case.
func capturePipe(reader *os.File, done chan<- capture) {
	var body bytes.Buffer
	_, err := io.Copy(&body, io.LimitReader(reader, maxLog+1))
	if body.Len() > maxLog {
		_, _ = io.Copy(io.Discard, reader)
		err = errors.New("phase output exceeded the evidence limit")
	}
	if err != nil {
		done <- capture{err: err}
		return
	}
	text := delivery.RedactSecrets(strings.ToValidUTF8(body.String(), "?"))
	done <- capture{data: []byte(text)}
}

func (r replayer) phase(c Case, member, name, tree, path string, argv []string, deadline time.Time) (p Phase, err error) {
	p.Name = name
	p.Invocation = digest(argv)
	started := time.Now()
	defer func() { p.Seconds = time.Since(started).Seconds() }()
	program, tool, err := resolveTool(argv[0], tree)
	if err != nil {
		return p, errors.New("could not resolve the phase tool")
	}
	p.Tool = tool
	args := slices.Clone(argv)
	if name == "check" {
		args = checkArgs(argv, c, path)
	}
	args[0] = program
	reader, writer, err := os.Pipe()
	if err != nil {
		return p, errors.New("could not capture output")
	}
	defer reader.Close()
	done := make(chan capture, 1)
	go capturePipe(reader, done)
	p.Exit, err = lifecycle.RunOwnedLogged(args, tree, writer, deadline, func() bool { return r.ctx.Err() != nil })
	closeErr := writer.Close()
	var log capture
	select {
	case log = <-done:
	case <-time.After(2 * time.Second):
		return p, errors.New("phase output did not close")
	}
	if log.err != nil {
		return p, log.err
	}
	if closeErr != nil {
		return p, errors.New("phase writer failed to close")
	}
	p.Output = phasePath(c.ID, member, name)
	if e := os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(p.Output)), log.data, 0600); e != nil {
		return p, errors.New("evidence write failed")
	}
	p.SHA256 = bytesHash(log.data)
	if err != nil {
		if errors.Is(err, lifecycle.ErrWorkerTimeout) || errors.Is(err, lifecycle.ErrWorkerCancelled) {
			return p, err
		}
		return p, errors.New("phase process did not finish normally")
	}
	if _, after, e := resolveTool(argv[0], tree); e != nil || after != tool {
		return p, errors.New("tool changed during execution")
	}
	return p, nil
}

func (r replayer) observeCheck(c Case, name, work, tree string, inputs inventory, deadline time.Time, run *Run) {
	closure, err := measureFiles(tree)
	if err != nil || !inputs.retained(closure) {
		run.Stopped = "setup changed a source or check input"
		return
	}
	run.Measured.Closure = digest(closure)
	dir, err := os.MkdirTemp(work, "observation-")
	if err != nil {
		run.Stopped = "could not create result directory"
		return
	}
	path := filepath.Join(dir, "outcome.json")
	phase, err := r.phase(c, name, "check", tree, path, c.Check.Command, deadline)
	run.Measured.Phases = append(run.Measured.Phases, phase)
	run.Exit, run.Evidence, run.SHA256 = phase.Exit, phase.Output, phase.SHA256
	if err != nil {
		run.Stopped = stopped("the check", phase.Exit, err)
		return
	}
	if err := readOutcome(path, c, run.Measured); err != nil {
		run.Stopped = err.Error()
		return
	}
	after, err := measureFiles(tree)
	if err != nil || !closure.retained(after) {
		run.Stopped = "a source, dependency or check input changed during execution"
	}
}
