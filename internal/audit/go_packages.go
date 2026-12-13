package audit

// Pure interpretation of the JSON stream emitted by `go list -json`.
// This parser does not execute Go and package presence never proves a check.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrGoPackagesMalformed = errors.New("go packages: malformed JSON stream")
	ErrGoPackagesIdentity  = errors.New("go packages: missing or duplicate package identity")
	ErrGoPackagesVariant   = errors.New("go packages: invalid variant boundary")
)

// GoPackageError is Go's list.PackageError wire shape. It is retained even
// when Incomplete is true: an incomplete package cannot qualify a variant.
type GoPackageError struct {
	ImportStack []string `json:"ImportStack"`
	Pos         string   `json:"Pos"`
	Err         string   `json:"Err"`
}

type GoPackageModule struct {
	Path       string              `json:"Path"`
	Version    string              `json:"Version"`
	Query      string              `json:"Query"`
	Versions   []string            `json:"Versions"`
	Dir        string              `json:"Dir"`
	GoMod      string              `json:"GoMod"`
	GoVersion  string              `json:"GoVersion"`
	Retracted  []string            `json:"Retracted"`
	Deprecated string              `json:"Deprecated"`
	Sum        string              `json:"Sum"`
	GoModSum   string              `json:"GoModSum"`
	Main       bool                `json:"Main"`
	Indirect   bool                `json:"Indirect"`
	Reuse      bool                `json:"Reuse"`
	Replace    *GoPackageModule    `json:"Replace"`
	Update     *GoPackageModule    `json:"Update"`
	Time       json.RawMessage     `json:"Time"`
	Origin     json.RawMessage     `json:"Origin"`
	Error      *GoPackageModuleErr `json:"Error"`
}

type GoPackageModuleErr struct {
	Err string `json:"Err"`
}

// GoPackage is the bounded, source-first package identity used by Go audit
// reconciliation. Lists are copied from go list so ignored, test, dependency,
// and error evidence cannot be silently lost.
type GoPackage struct {
	// Additional fields preserve extensions for local inspection. Never emit
	// arbitrary package metadata (paths, documentation, or environment).
	Additional map[string]json.RawMessage `json:"-"`
	Variant    GoVariant

	Dir        string
	ImportPath string
	Name       string
	Module     *GoPackageModule
	ForTest    string
	DepOnly    bool

	GoFiles           []string
	CgoFiles          []string
	CompiledGoFiles   []string
	IgnoredGoFiles    []string
	InvalidGoFiles    []string
	IgnoredOtherFiles []string
	CFiles            []string
	CXXFiles          []string
	MFiles            []string
	HFiles            []string
	FFiles            []string
	SFiles            []string
	SwigFiles         []string
	SwigCXXFiles      []string
	SysoFiles         []string

	EmbedPatterns      []string
	EmbedFiles         []string
	TestGoFiles        []string
	TestEmbedPatterns  []string
	TestEmbedFiles     []string
	XTestGoFiles       []string
	XTestEmbedPatterns []string
	XTestEmbedFiles    []string

	Imports      []string
	ImportMap    map[string]string
	Deps         []string
	TestImports  []string
	XTestImports []string

	CgoCFLAGS    []string
	CgoCPPFLAGS  []string
	CgoCXXFLAGS  []string
	CgoFFLAGS    []string
	CgoLDFLAGS   []string
	CgoPkgConfig []string

	Incomplete bool
	Error      *GoPackageError
	DepsErrors []GoPackageError
}

type goListPackage = GoPackage

const (
	goListMaxBytes   = 16 << 20
	goListMaxRecords = 4096
)

var goListFields = map[string]bool{
	"Dir": true, "ImportPath": true, "Name": true, "ForTest": true, "Module": true,
	"DepOnly": true, "GoFiles": true, "CgoFiles": true, "CompiledGoFiles": true,
	"IgnoredGoFiles": true, "InvalidGoFiles": true, "IgnoredOtherFiles": true,
	"CFiles": true, "CXXFiles": true, "MFiles": true, "HFiles": true, "FFiles": true,
	"SFiles": true, "SwigFiles": true, "SwigCXXFiles": true, "SysoFiles": true,
	"EmbedPatterns": true, "EmbedFiles": true, "TestGoFiles": true,
	"TestEmbedPatterns": true, "TestEmbedFiles": true, "XTestGoFiles": true,
	"XTestEmbedPatterns": true, "XTestEmbedFiles": true, "Imports": true,
	"ImportMap": true, "Deps": true, "TestImports": true, "XTestImports": true,
	"CgoCFLAGS": true, "CgoCPPFLAGS": true, "CgoCXXFLAGS": true, "CgoFFLAGS": true,
	"CgoLDFLAGS": true, "CgoPkgConfig": true, "Incomplete": true, "Error": true,
	"DepsErrors": true,
}

func goListPath(s string, absolute bool) error {
	if s == "" || !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
		return errors.New("malformed path")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return errors.New("malformed path")
		}
	}
	normalized := strings.ReplaceAll(s, `\`, "/")
	drive := len(normalized) >= 2 && ((normalized[0] >= 'A' && normalized[0] <= 'Z') || (normalized[0] >= 'a' && normalized[0] <= 'z')) && normalized[1] == ':'
	winAbs := drive && len(normalized) >= 3 && normalized[2] == '/' || strings.HasPrefix(normalized, `//`)
	if drive && !winAbs {
		return errors.New("malformed drive-relative path")
	}
	for _, part := range strings.Split(normalized, "/") {
		if part == ".." {
			return errors.New("path traversal")
		}
	}
	if absolute {
		if path.IsAbs(normalized) || winAbs {
			return nil
		}
		return errors.New("expected absolute path")
	}
	if strings.ContainsRune(s, '\\') || path.IsAbs(normalized) || winAbs || s == "." || s == ".." || strings.HasPrefix(s, "../") || path.Clean(s) != s {
		return errors.New("malformed path")
	}
	return nil
}

func goListImport(s string) error {
	if s == "" {
		return errors.New("malformed import")
	}
	if i := strings.Index(s, "["); i >= 0 {
		if i < 2 || s[i-1] != ' ' || !strings.HasSuffix(s, ".test]") || strings.Contains(s[i+1:len(s)-1], "[") || strings.Contains(s[:i-1], "]") || goListImport(s[:i-1]) != nil || goListImport(s[i+1:len(s)-1]) != nil {
			return errors.New("malformed import")
		}
		return nil
	}
	// Match cmd/go's module import path alphabet, not the broader
	// filesystem alphabet. Test qualifiers have already been split above.
	if strings.HasPrefix(s, "-") || strings.HasSuffix(s, ".") || strings.Contains(s, "./") {
		return errors.New("malformed import")
	}
	for _, r := range s {
		if r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("/-._~+", r)) {
			return errors.New("malformed import")
		}
	}
	for _, elem := range strings.Split(s, "/") {
		short := elem
		if i := strings.IndexByte(short, '.'); i >= 0 {
			short = short[:i]
		}
		if reservedDevice(short) {
			return errors.New("malformed import")
		}
		if tilde := strings.LastIndexByte(short, '~'); tilde >= 0 && tilde < len(short)-1 {
			suffix := short[tilde+1:]
			if suffix != "" && strings.Trim(suffix, "0123456789") == "" {
				return errors.New("malformed import")
			}
		}
	}
	return goListPath(s, false)
}

func goListString(fields map[string]json.RawMessage, name string, dst *string, pathValue, absolute bool) error {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		return fmt.Errorf("%s must be a string", name)
	}
	if pathValue {
		if err := goListPath(*dst, absolute); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func goListStrings(fields map[string]json.RawMessage, name string, dst *[]string) error {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		return fmt.Errorf("%s must be an array", name)
	}
	for _, s := range *dst {
		if err := goListImport(s); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func goListFileStrings(fields map[string]json.RawMessage, name string, dst *[]string) error {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		return fmt.Errorf("%s must be an array", name)
	}
	for _, s := range *dst {
		if err := goListPath(s, false); err != nil && goListPath(s, true) != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

func goListTextStrings(fields map[string]json.RawMessage, name string, dst *[]string) error {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
		return fmt.Errorf("%s must be an array", name)
	}
	for _, s := range *dst {
		if !utf8.ValidString(s) || strings.IndexByte(s, 0) >= 0 {
			return fmt.Errorf("%s contains malformed string", name)
		}
	}
	return nil
}

func goListImportMap(fields map[string]json.RawMessage, dst *map[string]string) error {
	raw, ok := fields["ImportMap"]
	if !ok {
		return nil
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil || *dst == nil {
		return errors.New("ImportMap must be an object")
	}
	for k, v := range *dst {
		if err := goListImport(k); err != nil {
			return fmt.Errorf("ImportMap key: %w", err)
		}
		if err := goListImport(v); err != nil {
			return fmt.Errorf("ImportMap value: %w", err)
		}
	}
	return nil
}

func decodeGoListPackage(raw json.RawMessage) (goListPackage, error) {
	if err := ValidateEvidenceJSON(raw); err != nil {
		return goListPackage{}, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return goListPackage{}, ErrGoPackagesMalformed
	}
	for key := range fields {
		if !goListFields[key] {
			for known := range goListFields {
				if key != known && strings.EqualFold(key, known) {
					return goListPackage{}, fmt.Errorf("%w: mis-cased field %q", ErrGoPackagesMalformed, key)
				}
			}
		}
	}
	var out goListPackage
	for key, v := range fields {
		if !goListFields[key] {
			if out.Additional == nil {
				out.Additional = map[string]json.RawMessage{}
			}
			out.Additional[key] = v
		}
	}
	if err := goListString(fields, "Dir", &out.Dir, true, true); err != nil {
		return out, err
	}
	if err := goListString(fields, "ImportPath", &out.ImportPath, false, false); err != nil || goListImport(out.ImportPath) != nil {
		if err == nil {
			err = errors.New("ImportPath: malformed path")
		}
		return out, err
	}
	if err := goListString(fields, "Name", &out.Name, false, false); err != nil {
		return out, err
	}
	if err := goListString(fields, "ForTest", &out.ForTest, false, false); err != nil {
		return out, err
	}
	if out.ForTest != "" && (strings.Contains(out.ForTest, "[") || goListImport(out.ForTest) != nil) {
		return out, errors.New("ForTest: malformed import")
	}
	for _, field := range []struct {
		name string
		dst  *[]string
	}{
		{"GoFiles", &out.GoFiles},
		{"CgoFiles", &out.CgoFiles},
		{"CompiledGoFiles", &out.CompiledGoFiles},
		{"IgnoredGoFiles", &out.IgnoredGoFiles},
		{"InvalidGoFiles", &out.InvalidGoFiles},
		{"IgnoredOtherFiles", &out.IgnoredOtherFiles},
		{"CFiles", &out.CFiles},
		{"CXXFiles", &out.CXXFiles},
		{"MFiles", &out.MFiles},
		{"HFiles", &out.HFiles},
		{"FFiles", &out.FFiles},
		{"SFiles", &out.SFiles},
		{"SwigFiles", &out.SwigFiles},
		{"SwigCXXFiles", &out.SwigCXXFiles},
		{"SysoFiles", &out.SysoFiles},
		{"EmbedPatterns", &out.EmbedPatterns},
		{"EmbedFiles", &out.EmbedFiles},
		{"TestGoFiles", &out.TestGoFiles},
		{"TestEmbedPatterns", &out.TestEmbedPatterns},
		{"TestEmbedFiles", &out.TestEmbedFiles},
		{"XTestGoFiles", &out.XTestGoFiles},
		{"XTestEmbedPatterns", &out.XTestEmbedPatterns},
		{"XTestEmbedFiles", &out.XTestEmbedFiles},
		{"Imports", &out.Imports},
		{"Deps", &out.Deps},
		{"TestImports", &out.TestImports},
		{"XTestImports", &out.XTestImports},
	} {
		name, dst := field.name, field.dst
		var err error
		if strings.HasSuffix(name, "Files") || strings.HasSuffix(name, "Patterns") {
			err = goListFileStrings(fields, name, dst)
		} else {
			err = goListStrings(fields, name, dst)
		}
		if err != nil {
			return out, err
		}
	}
	if err := goListImportMap(fields, &out.ImportMap); err != nil {
		return out, err
	}
	for _, field := range []struct {
		name string
		dst  *[]string
	}{
		{"CgoCFLAGS", &out.CgoCFLAGS},
		{"CgoCPPFLAGS", &out.CgoCPPFLAGS},
		{"CgoCXXFLAGS", &out.CgoCXXFLAGS},
		{"CgoFFLAGS", &out.CgoFFLAGS},
		{"CgoLDFLAGS", &out.CgoLDFLAGS},
		{"CgoPkgConfig", &out.CgoPkgConfig},
	} {
		name, dst := field.name, field.dst
		if err := goListTextStrings(fields, name, dst); err != nil {
			return out, err
		}
	}
	for name, dst := range map[string]*bool{"DepOnly": &out.DepOnly, "Incomplete": &out.Incomplete} {
		if raw, ok := fields[name]; ok {
			if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, dst) != nil {
				return out, fmt.Errorf("%s must be boolean", name)
			}
		}
	}
	if raw, ok := fields["Module"]; ok {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &out.Module) != nil {
			return out, errors.New("Module must be an object")
		}
		if err := validateGoListModule(raw); err != nil {
			return out, err
		}
	}
	if raw, ok := fields["Error"]; ok {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &out.Error) != nil {
			return out, errors.New("Error must be an object")
		}
		if err := validateGoListError(raw); err != nil {
			return out, err
		}
	}
	if raw, ok := fields["DepsErrors"]; ok {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &out.DepsErrors) != nil {
			return out, errors.New("DepsErrors must be an array")
		}
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil {
			return out, errors.New("DepsErrors must be an array")
		}
		for _, item := range items {
			if err := validateGoListError(item); err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

func validateGoListModule(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return errors.New("Module must be an object")
	}
	for key, value := range fields {
		known := map[string]bool{"Path": true, "Version": true, "Query": true, "Versions": true, "Replace": true, "Time": true, "Update": true, "Main": true, "Indirect": true, "Dir": true, "GoMod": true, "GoVersion": true, "Retracted": true, "Deprecated": true, "Error": true, "Sum": true, "GoModSum": true, "Origin": true, "Reuse": true}
		if known[key] && bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("Module.%s must not be null", key)
		}
		switch key {
		case "Path", "Version", "Dir", "GoMod":
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("Module.%s must not be null", key)
			}
			var s string
			if json.Unmarshal(value, &s) != nil {
				return fmt.Errorf("Module.%s must be a string", key)
			}
			if key == "Dir" || key == "GoMod" {
				if err := goListPath(s, true); err != nil {
					return fmt.Errorf("Module.%s: %w", key, err)
				}
			}
		case "Replace":
			if err := validateGoListModule(value); err != nil {
				return fmt.Errorf("Module.Replace: %w", err)
			}
		case "Error":
			if !bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				var e map[string]json.RawMessage
				if json.Unmarshal(value, &e) != nil || e == nil {
					return errors.New("Module.Error must be an object")
				}
				for k, v := range e {
					if k != "Err" {
						if strings.EqualFold(k, "Err") {
							return fmt.Errorf("mis-cased field %q", k)
						}
						continue
					}
					if bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
						return errors.New("Module.Error.Err must not be null")
					}
					var s string
					if json.Unmarshal(v, &s) != nil {
						return errors.New("Module.Error.Err must be a string")
					}
				}
			}
		case "Update":
			if err := validateGoListModule(value); err != nil {
				return fmt.Errorf("Module.Update: %w", err)
			}
		default:
			for _, known := range []string{"Path", "Version", "Query", "Versions", "Replace", "Time", "Update", "Main", "Indirect", "Dir", "GoMod", "GoVersion", "Retracted", "Deprecated", "Error", "Sum", "GoModSum", "Origin", "Reuse"} {
				if key != known && strings.EqualFold(key, known) {
					return fmt.Errorf("mis-cased field %q", key)
				}
			}
		}
	}
	return nil
}

func validateGoListError(raw json.RawMessage) error {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return errors.New("Error must be an object")
	}
	for key, value := range fields {
		switch key {
		case "ImportStack":
			// cmd/go can emit a nil stack when the failure has no importer.
			// Preserve the enclosing error even when this slice is null.
			var paths []string
			if json.Unmarshal(value, &paths) != nil {
				return errors.New("Error.ImportStack must be an array")
			}
			for _, p := range paths {
				if err := goListImport(p); err != nil {
					return fmt.Errorf("Error.ImportStack: %w", err)
				}
			}
		case "Pos", "Err":
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("Error.%s must not be null", key)
			}
		default:
			for _, known := range []string{"ImportStack", "Pos", "Err"} {
				if key != known && strings.EqualFold(key, known) {
					return fmt.Errorf("mis-cased field %q", key)
				}
			}
		}
	}
	return nil
}

// ParseGoList parses one or more whitespace-separated go list -json objects.
// It binds no execution result: callers must reconcile returned records with
// expected GoVariants through ReconcileGoModules.
func ParseGoList(raw []byte) ([]GoPackage, error) {
	return parseGoList(raw, GoVariant{})
}

// ParseGoListVariant parses a stream and binds every package to one explicit
// variant. A zero or unsupported variant is rejected, preventing observations
// from crossing GOOS/GOARCH, tags, CGO, or check boundaries.
func ParseGoListVariant(raw []byte, variant GoVariant) ([]GoPackage, error) {
	if variant.Module == "" || path.Base(variant.Module) != "go.mod" || goListPath(variant.Module, false) != nil {
		return nil, fmt.Errorf("%w: invalid module path", ErrGoPackagesVariant)
	}
	key, bad := variant.key()
	if bad != "" || variant.Check == "unsupported" {
		if bad == "" {
			bad = "unsupported check"
		}
		return nil, fmt.Errorf("%w: %s", ErrGoPackagesVariant, bad)
	}
	variant.Tags = strings.Split(key.tags, ",")
	if len(variant.Tags) == 1 && variant.Tags[0] == "" {
		variant.Tags = nil
	}
	return parseGoList(raw, variant)
}

func parseGoList(raw []byte, variant GoVariant) ([]GoPackage, error) {
	if len(raw) > goListMaxBytes {
		return nil, fmt.Errorf("%w: stream exceeds %d bytes", ErrGoPackagesMalformed, goListMaxBytes)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, ErrGoPackagesMalformed
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	seen := make(map[string]struct{})
	out := make([]GoPackage, 0, 4)
	for {
		var item json.RawMessage
		err := dec.Decode(&item)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrGoPackagesMalformed, err)
		}
		if len(out) >= goListMaxRecords {
			return nil, fmt.Errorf("%w: too many records", ErrGoPackagesMalformed)
		}
		wire, err := decodeGoListPackage(item)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrGoPackagesMalformed, err)
		}
		if wire.ImportPath == "" {
			return nil, ErrGoPackagesIdentity
		}
		if _, dup := seen[wire.ImportPath]; dup {
			return nil, ErrGoPackagesIdentity
		}
		seen[wire.ImportPath] = struct{}{}
		wire.Variant = variant
		out = append(out, wire)
	}
	if len(out) == 0 {
		return nil, ErrGoPackagesMalformed
	}
	return out, nil
}
