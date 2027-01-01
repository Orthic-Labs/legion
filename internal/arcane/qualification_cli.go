package arcane

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const QualificationCLIUsage = `legion qualification check|transition|replace [--input FILE]

Reads a JSON policy request and writes a JSON decision. This route is read-only:
it never builds, tests, invokes Gate, changes a checkout, cancels CI, or sends
an external effect.`

func qualificationInput(args []string) ([]byte, string, error) {
	f := flag.NewFlagSet("qualification", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	input := ""
	f.StringVar(&input, "input", "", "JSON input file; stdin when omitted")
	if err := f.Parse(args); err != nil {
		return nil, "", err
	}
	if f.NArg() != 0 {
		return nil, "", errors.New("unexpected qualification arguments")
	}
	if input == "" {
		data, err := io.ReadAll(os.Stdin)
		return data, "stdin", err
	}
	data, err := os.ReadFile(input)
	return data, input, err
}

func decodeQualification[T any](data []byte, out *T) error {
	dec := json.NewDecoder(bytesReader(data))
	if err := dec.Decode(out); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("input must contain one JSON value")
	}
	return nil
}

// bytesReader avoids accepting a second JSON document while keeping this
// command independent of any filesystem or provider mutation.
func bytesReader(data []byte) io.Reader { return &qualificationReader{data: data} }

type qualificationReader struct {
	data []byte
	at   int
}

func (r *qualificationReader) Read(p []byte) (int, error) {
	if r.at >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.at:])
	r.at += n
	return n, nil
}

// QualificationCLI is deliberately a policy-only JSON route. A syntactically
// valid but disallowed request still returns a decision with exit code zero;
// callers must inspect allowed/status rather than treating process success as
// qualification success.
func QualificationCLI(args []string, out, diag io.Writer) int {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		_, _ = io.WriteString(out, QualificationCLIUsage+"\n")
		return 0
	}
	command := args[0]
	if command != "check" && command != "transition" && command != "replace" {
		_, _ = fmt.Fprintln(diag, QualificationCLIUsage)
		return 2
	}
	data, source, err := qualificationInput(args[1:])
	if err != nil {
		_, _ = fmt.Fprintf(diag, "qualification input: %v\n", err)
		return 2
	}
	var result any
	switch command {
	case "check":
		var request QualificationRequest
		if err = decodeQualification(data, &request); err == nil {
			result = QualifyScope(request)
		}
	case "transition":
		var request QualificationRequest
		if err = decodeQualification(data, &request); err == nil {
			result = ValidateQualificationTransition(request)
		}
	case "replace":
		var request CIReplacementInput
		if err = decodeQualification(data, &request); err == nil {
			result = DecideCIReplacement(request.Prior, request.Candidate)
		}
	}
	if err != nil {
		_, _ = fmt.Fprintf(diag, "qualification %s (%s): %v\n", command, source, err)
		return 2
	}
	if err = json.NewEncoder(out).Encode(result); err != nil {
		_, _ = fmt.Fprintf(diag, "qualification output: %v\n", err)
		return 1
	}
	return 0
}
