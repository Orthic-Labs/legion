package lgtask

import (
	"fmt"
	"strconv"
	"strings"
)

// A small argparse: enough of Python's behavior for the Legion CLIs. Errors
// read like argparse's ("the following arguments are required: ...") and the
// caller prints them as "<prog>: <message>" and exits 2.

type argKind int

const (
	kindFlag   argKind = iota // --flag, true when present
	kindValue                 // --opt VALUE
	kindAppend                // --opt VALUE, repeatable
)

type optSpec struct {
	Dest     string
	Flags    []string
	Kind     argKind
	Type     string // "str" (default), "int" or "float"
	Required bool
	Choices  []string
}

type posSpec struct {
	Dest string
	// Many collects one or more values (nargs="+").
	Many bool
}

type cmdSpec struct {
	Opts []optSpec
	Pos  []posSpec
}

type parsedArgs struct {
	values map[string]string
	lists  map[string][]string
	flags  map[string]bool
	Pos    map[string][]string
}

func newParsed() *parsedArgs {
	return &parsedArgs{values: map[string]string{}, lists: map[string][]string{}, flags: map[string]bool{}, Pos: map[string][]string{}}
}

// Str returns a single-valued option or positional ("" when absent).
func (p *parsedArgs) Str(dest string) string {
	if v, ok := p.values[dest]; ok {
		return v
	}
	if v := p.Pos[dest]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// Has reports whether an option was given.
func (p *parsedArgs) Has(dest string) bool {
	_, ok := p.values[dest]
	return ok || len(p.lists[dest]) > 0 || p.flags[dest]
}

// Flag reports whether a flag was given.
func (p *parsedArgs) Flag(dest string) bool { return p.flags[dest] }

// List returns a repeatable option or a nargs="+" positional.
func (p *parsedArgs) List(dest string) []string {
	if v, ok := p.lists[dest]; ok {
		return v
	}
	return p.Pos[dest]
}

// Int returns an integer option (0 when absent); parseArgs already validated it.
func (p *parsedArgs) Int(dest string) int64 {
	n, _ := strconv.ParseInt(p.values[dest], 10, 64)
	return n
}

// Float returns a float option (0 when absent).
func (p *parsedArgs) Float(dest string) float64 {
	f, _ := strconv.ParseFloat(p.values[dest], 64)
	return f
}

func looksNegativeNumber(s string) bool {
	if len(s) < 2 || s[0] != '-' {
		return false
	}
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func isOptionLike(s string) bool {
	return len(s) > 1 && s[0] == '-' && !looksNegativeNumber(s)
}

func validate(opt optSpec, flag, value string) error {
	switch opt.Type {
	case "int":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return fmt.Errorf("argument %s: invalid int value: '%s'", flag, value)
		}
	case "float":
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("argument %s: invalid float value: '%s'", flag, value)
		}
	}
	if len(opt.Choices) > 0 {
		for _, c := range opt.Choices {
			if c == value {
				return nil
			}
		}
		return fmt.Errorf("argument %s: invalid choice: '%s' (choose from %s)", flag, value, quoteList(opt.Choices))
	}
	return nil
}

func quoteList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = "'" + s + "'"
	}
	return strings.Join(q, ", ")
}

// parseArgs parses args against spec. Abbreviations are not accepted.
func parseArgs(args []string, spec cmdSpec) (*parsedArgs, error) {
	out := newParsed()
	byFlag := map[string]optSpec{}
	for _, o := range spec.Opts {
		for _, f := range o.Flags {
			byFlag[f] = o
		}
	}
	var positionals, extras []string
	rest := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if rest || !isOptionLike(a) {
			positionals = append(positionals, a)
			continue
		}
		if a == "--" {
			rest = true
			continue
		}
		name, inline, hasInline := a, "", false
		if strings.HasPrefix(a, "--") {
			if eq := strings.IndexByte(a, '='); eq >= 0 {
				name, inline, hasInline = a[:eq], a[eq+1:], true
			}
		}
		opt, known := byFlag[name]
		if !known {
			extras = append(extras, a)
			continue
		}
		if opt.Kind == kindFlag {
			if hasInline {
				return nil, fmt.Errorf("argument %s: ignored explicit argument '%s'", name, inline)
			}
			out.flags[opt.Dest] = true
			continue
		}
		value := inline
		if !hasInline {
			if i+1 >= len(args) || isOptionLike(args[i+1]) {
				return nil, fmt.Errorf("argument %s: expected one argument", name)
			}
			i++
			value = args[i]
		}
		if err := validate(opt, name, value); err != nil {
			return nil, err
		}
		if opt.Kind == kindAppend {
			out.lists[opt.Dest] = append(out.lists[opt.Dest], value)
		} else {
			out.values[opt.Dest] = value
		}
	}
	// Positionals.
	idx := 0
	var missing []string
	for _, p := range spec.Pos {
		switch {
		case p.Many:
			if idx >= len(positionals) {
				missing = append(missing, p.Dest)
			} else {
				out.Pos[p.Dest] = append([]string(nil), positionals[idx:]...)
				idx = len(positionals)
			}
		case idx < len(positionals):
			out.Pos[p.Dest] = []string{positionals[idx]}
			idx++
		default:
			missing = append(missing, p.Dest)
		}
	}
	for _, o := range spec.Opts {
		if o.Required && !out.Has(o.Dest) {
			missing = append(missing, o.Flags[0])
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("the following arguments are required: %s", strings.Join(missing, ", "))
	}
	extras = append(extras, positionals[idx:]...)
	if len(extras) > 0 {
		return nil, fmt.Errorf("unrecognized arguments: %s", strings.Join(extras, " "))
	}
	return out, nil
}
