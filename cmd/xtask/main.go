package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"github.com/Orthic-Labs/legion/internal/qualify"
	"github.com/Orthic-Labs/legion/internal/xtask"
	"os"
)

func main() {
	fs := flag.NewFlagSet("xtask", flag.ContinueOnError)
	manifest := fs.String("manifest", "", "")
	dist := fs.String("dist-dir", "", "")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: xtask verify-release --manifest FILE [--dist-dir DIR] | build-binaries | assemble-native-release | package-windows-installer | package-release | publication-gate | qualify-machine | hook-latency | qualify-scenarios | qualify-live-claude | qualify-report | local-windows-development | release-stage-summary | release-evidence-verification")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "release-evidence-verification", "release-stage-summary":
		if len(os.Args) != 2 {
			fmt.Fprintln(os.Stderr, "unexpected release arguments")
			os.Exit(2)
		}
		result, err := releaseCommand(os.Args[1], releaseEnvironment())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "verify-release":
		if err := fs.Parse(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if fs.NArg() != 0 || *manifest == "" {
			fmt.Fprintln(os.Stderr, "--manifest is required")
			os.Exit(2)
		}
		r, e := xtask.VerifyManifest(*manifest, *dist)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(2)
		}
		json.NewEncoder(os.Stdout).Encode(r)
		if !r.Valid {
			os.Exit(1)
		}
	case "build-binaries":
		os.Exit(runBuildBinaries(os.Args[2:]))
	case "assemble-native-release":
		os.Exit(runAssemble(os.Args[2:]))
	case "local-windows-development":
		os.Exit(runLocalWindowsDevelopment(os.Args[2:]))
	case "package-windows-installer":
		os.Exit(runPackageWindowsInstaller(os.Args[2:]))
	case "qualify-machine":
		os.Exit(runQualifyMachine(os.Args[2:]))
	case "hook-latency":
		os.Exit(qualify.RunHookLatency(os.Args[2:], os.Stdout, os.Stderr))
	case "qualify-scenarios":
		os.Exit(qualify.RunScenarios(os.Args[2:], os.Stdout, os.Stderr))
	case "qualify-live-claude":
		os.Exit(qualify.RunLiveClaude(os.Args[2:], os.Stdout, os.Stderr))
	case "qualify-report":
		os.Exit(qualify.RunReport(os.Args[2:], os.Stdout, os.Stderr))
	case "package-release":
		os.Exit(runPackageRelease(os.Args[2:]))
	case "publication-gate":
		os.Exit(runPublicationGate(os.Args[2:]))
	case "plugin-branch":
		os.Exit(runPluginBranch(os.Args[2:]))
	case "signature-status":
		os.Exit(runSignatureStatus(os.Args[2:]))
	default:
		fmt.Fprintln(os.Stderr, "unknown xtask command")
		os.Exit(2)
	}
}
