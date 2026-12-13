package legioncli

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/Orthic-Labs/legion/internal/host"
)

// runSetup implements the setup operations that can be completed from the Go
// host boundary without changing durable state or invoking a client. Lifecycle
// mutations remain owned by the Rust setup registry and fail explicitly.
func runSetup(args []string, out, errOut io.Writer, jsonOut bool) int {
	op := "status"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		op, args = args[0], args[1:]
	}
	if op == "check" {
		op = "status"
	}
	switch op {
	case "status", "capabilities":
	default:
		fmt.Fprintf(errOut, "legion setup %s: unsupported effect; Go runtime supports status, check, capabilities only\n", op)
		return 2
	}
	fs := flag.NewFlagSet("legion setup "+op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	clientID := fs.String("client", "", "restrict output to one supported client")
	descriptorPath := fs.String("descriptor", "", "host descriptor JSON for capability negotiation")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		fmt.Fprintf(errOut, "Usage: legion setup %s [--client CLIENT] [--descriptor FILE]\n", op)
		return 2
	}

	clients := host.Discover(host.EnvironmentEvidence())
	if *clientID != "" {
		found := false
		filtered := make([]host.Client, 0, 1)
		for _, client := range clients {
			if client.ID == *clientID {
				found = true
				filtered = append(filtered, client)
			}
		}
		if !found {
			fmt.Fprintf(errOut, "legion setup: unsupported client %q\n", *clientID)
			return 2
		}
		clients = filtered
	}
	result := map[string]any{
		"schemaVersion": 1,
		"kind":          "legion-setup-status",
		"status":        setupStatus(clients),
		"clients":       clients,
		"effects":       "read-only",
	}
	if op == "capabilities" {
		if *descriptorPath == "" {
			fmt.Fprintln(errOut, "legion setup capabilities: --descriptor is required")
			return 2
		}
		descriptor, err := host.LoadDescriptor(*descriptorPath)
		if err != nil {
			fmt.Fprintf(errOut, "legion setup capabilities: %v\n", err)
			return 1
		}
		caps := make([]host.Capability, 0)
		for _, client := range clients {
			if client.ID != descriptor.ID {
				continue
			}
			negotiated, err := host.Negotiate(client, descriptor, nil)
			if err != nil {
				fmt.Fprintf(errOut, "legion setup capabilities: %v\n", err)
				return 1
			}
			caps = append(caps, negotiated...)
		}
		if len(caps) == 0 {
			fmt.Fprintln(errOut, "legion setup capabilities: descriptor does not match selected client")
			return 2
		}
		result["kind"] = "legion-setup-capabilities"
		result["descriptor"] = descriptor
		result["capabilities"] = caps
	}
	if jsonOut {
		return writeJSON(out, result)
	}
	return writeText(out, result)
}

func setupStatus(clients []host.Client) string {
	for _, client := range clients {
		if client.Detected {
			return "detected"
		}
	}
	return "unavailable"
}
