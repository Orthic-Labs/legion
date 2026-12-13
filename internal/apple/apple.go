// Package apple provides plan-first Apple development operations.
package apple

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path"
	"runtime"
	"strings"
)

const MaxInput = 1 << 20

// Run decodes one operation and writes its JSON result. Effects require execute=true
// and are rejected on non-macOS hosts before any process is started.
func Run(ctx context.Context, operation string, raw []byte, out io.Writer) error {
	if len(raw) > MaxInput {
		return errors.New("Apple input exceeds 1 MiB")
	}
	args := map[string]any{}
	if len(strings.TrimSpace(string(raw))) != 0 && (json.Unmarshal(raw, &args) != nil || args == nil) {
		return errors.New("Apple input must be a JSON object")
	}
	if operation == "" {
		operation = "catalog"
	}
	result, err := Invoke(ctx, operation, args)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	return enc.Encode(result)
}

// Invoke implements the shared Rust operation names. Without execute it only
// returns bounded plans; command execution is deliberately explicit.
func Invoke(ctx context.Context, operation string, args map[string]any) (map[string]any, error) {
	if operation == "catalog" {
		return Catalog(), nil
	}
	if !knownOperation(operation) {
		return nil, fmt.Errorf("unsupported Apple operation %q", operation)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	execute, valid := args["execute"].(bool)
	if _, present := args["execute"]; present && !valid {
		return nil, errors.New("execute must be boolean")
	}
	if operation == "preflight" {
		return preflight(), nil
	}
	if err := validatePaths(args); err != nil {
		return nil, err
	}
	if !execute {
		return plan(operation, args)
	}
	if policy, ok := args["policyContext"]; !ok || policy == nil {
		return nil, errors.New("policyContext is required for Apple execution")
	} else if _, ok := policy.(map[string]any); !ok {
		return nil, errors.New("policyContext must be a JSON object")
	}
	if runtime.GOOS != "darwin" {
		return nil, fmt.Errorf("unsupported host: native Apple execution requires macOS")
	}
	// A caller-provided grant is a policy input, never an authorization.
	// Keep native effects disabled until the canonical evaluator can issue
	// a receipt for every derived effect and target.
	return nil, errors.New("Apple execution requires canonical policy evaluation")
}

func knownOperation(operation string) bool {
	switch operation {
	case "preflight", "docs", "build-analysis", "app-store", "swiftui-trace", "profile.parse", "profile_parse", "profile.symbols", "profile_symbols", "flamegraph", "memgraph", "memgraph.parse", "build-log", "build_log", "project.build", "project.test", "project.archive", "project.clean", "swiftpm.build", "swiftpm.test", "swiftpm.run", "swiftpm.clean", "simulator.list", "simulator.boot", "simulator.install", "simulator.launch", "simulator.terminate", "simulator.screenshot", "device.list", "device.install", "device.launch", "device.terminate", "mac.launch", "mac.stop", "ui.read", "ui.tap", "ui.type":
		return true
	default:
		return false
	}
}

func Catalog() map[string]any {
	return map[string]any{"schemaVersion": 1, "backend": "legion-apple", "operations": map[string]any{
		"catalog": "Local operation discovery", "preflight": "PATH-only tool inventory; no processes or network",
		"docs": "Apple documentation lookup", "build-analysis": "Static Xcode build analysis", "app-store": "App Store Connect operations",
		"mobile":        []string{"simulator.list", "simulator.boot", "simulator.install", "simulator.launch", "simulator.terminate", "simulator.screenshot", "device.list", "device.install", "device.launch", "device.terminate", "mac.launch", "mac.stop", "ui.read", "ui.tap", "ui.type"},
		"swiftui-trace": "SwiftUI trace analysis", "profile.parse": "Parse exported Instruments data", "profile.symbols": "Prepare bounded atos symbols", "flamegraph": "Bounded trace analysis", "memgraph": "Bounded memory diagnostic analysis", "build-log": "Bounded Xcode build log analysis",
	}}
}

func preflight() map[string]any {
	tools := []string{"xcodebuild", "xcrun", "simctl", "atos", "instruments", "leaks", "open", "osascript"}
	available := map[string]any{}
	for _, tool := range tools {
		p, err := exec.LookPath(tool)
		available[tool] = map[string]any{"available": err == nil, "path": p}
	}
	return map[string]any{"operation": "preflight", "platform": runtime.GOOS, "tools": available}
}

func plan(operation string, args map[string]any) (map[string]any, error) {
	p := map[string]any{"operation": operation, "execute": false, "host": "macOS", "planned": true}
	if operation == "app-store" && args["action"] == "apps" {
		p["method"] = "GET"
		p["request"] = "https://api.appstoreconnect.apple.com/v1/apps"
		return p, nil
	}
	argv, name, err := commandFor(operation, args)
	if err != nil {
		return nil, err
	}
	for _, arg := range argv {
		if strings.TrimSpace(arg) == "" {
			return nil, fmt.Errorf("missing arguments for %s", operation)
		}
	}
	p["command"] = append([]string{name}, argv...)
	return p, nil
}

// validatePaths mirrors the native adapter's boundary checks. Plans may be
// inspected without touching the filesystem, but malformed or dangerously
// broad paths are rejected before they can become an effect target.
func validatePaths(args map[string]any) error {
	output := map[string]bool{
		"output": true, "output_path": true, "export_path": true,
		"archive_path": true, "derived_data_path": true, "result_bundle_path": true,
	}
	pathKeys := []string{
		"cwd", "developer_dir", "project", "project_path", "workspace", "workspace_path",
		"package_path", "app_path", "archive_path", "export_path", "export_options_plist",
		"derived_data_path", "result_bundle_path", "trace_path", "memgraph_path", "binary_path",
		"output", "output_path", "file", "spec_path", "axe_path",
	}
	for _, key := range pathKeys {
		value, present := args[key]
		if !present {
			continue
		}
		path, ok := value.(string)
		if !ok {
			return fmt.Errorf("%s must be a string", key)
		}
		if path == "" || strings.IndexByte(path, 0) >= 0 {
			return fmt.Errorf("%s is invalid", key)
		}
		if output[key] && isRootPath(path) {
			return fmt.Errorf("%s is too broad", key)
		}
	}
	return nil
}

func isRootPath(path string) bool {
	return broadOutput(strings.ReplaceAll(path, "\\", "/"))
}
func broadOutput(p string) bool {
	if len(p) >= 2 && p[1] == ':' {
		p = p[2:]
	}
	clean := path.Clean(p)
	return clean == "/" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || (strings.HasPrefix(p, "//") && strings.Count(clean, "/") <= 2)
}

func commandFor(operation string, a map[string]any) ([]string, string, error) {
	str := func(k string) string { v, _ := a[k].(string); return v }
	switch operation {
	case "project.build", "project.test", "project.archive", "project.clean":
		project := str("project")
		if project == "" {
			project = "."
		}
		action := map[string]string{"project.build": "build", "project.test": "test", "project.archive": "archive", "project.clean": "clean"}[operation]
		return []string{action, "-project", project}, "xcodebuild", nil
	case "swiftpm.build", "swiftpm.test", "swiftpm.run", "swiftpm.clean":
		action := map[string]string{"swiftpm.build": "build", "swiftpm.test": "test", "swiftpm.run": "run", "swiftpm.clean": "clean"}[operation]
		return []string{action, "--package-path", str("package_path")}, "swift", nil
	case "simulator.list":
		return []string{"simctl", "list", "devices", "-j"}, "xcrun", nil
	case "simulator.boot":
		return []string{"simctl", "boot", str("device")}, "xcrun", nil
	case "simulator.install":
		return []string{"simctl", "install", str("device"), str("app_path")}, "xcrun", nil
	case "simulator.launch":
		return []string{"simctl", "launch", str("device"), str("bundle_id")}, "xcrun", nil
	case "simulator.terminate":
		return []string{"simctl", "terminate", str("device"), str("bundle_id")}, "xcrun", nil
	case "simulator.screenshot":
		return []string{"simctl", "io", str("device"), "screenshot", str("output")}, "xcrun", nil
	case "device.list":
		return []string{"devicectl", "list", "devices", "--json-output", "-"}, "xcrun", nil
	case "device.install":
		return []string{"device", "install", "app", str("app_path"), "--device", str("device")}, "xcrun", nil
	case "device.launch":
		return []string{"device", "process", "launch", "--device", str("device"), str("bundle_id")}, "xcrun", nil
	case "device.terminate":
		return []string{"device", "process", "terminate", "--device", str("device"), str("bundle_id")}, "xcrun", nil
	case "ui.read":
		return []string{"simctl", "ui", str("device"), "describe", "--json"}, "xcrun", nil
	case "ui.tap":
		return []string{"simctl", "io", str("device"), "tap", str("x"), str("y")}, "xcrun", nil
	case "mac.launch":
		return []string{"-a", str("app")}, "open", nil
	case "mac.stop":
		return []string{"-e", fmt.Sprintf("tell application %q to quit", str("app"))}, "osascript", nil
	default:
		return nil, "", fmt.Errorf("unsupported Apple operation %q", operation)
	}
}
