package devcli

import (
	"io"
	"sort"
	"strings"

	"github.com/Orthic-Labs/legion/internal/frozentests"
	"github.com/Orthic-Labs/legion/internal/gatetools"
)

// gateToolCommands maps each ported Python gate or development tool to its
// legion-dev subcommand. The tools take their own arguments and find the
// repository from the working directory (or an explicit --repo DIR).
var gateToolCommands = map[string]gatetools.Tool{
	"check-budgets":     gatetools.CheckBudgets,
	"check-ledger":      gatetools.CheckLedger,
	"contract-tests":    gatetools.ContractTests,
	"generate-adapters": gatetools.GenerateAdapters,
	"python-lint":       gatetools.PythonLint,
	"frozen-paths":      gatetools.FrozenPaths,
	"frozen-tests":      frozentests.Run,
	"skill-manifest":    gatetools.SkillManifest,
	"skill-package":     gatetools.SkillPackage,
	"skill-journey":     gatetools.SkillJourney,
	"board-evidence":    gatetools.BoardEvidence,
}

// GateToolNames lists the gate-tool subcommands in order, for usage text.
func GateToolNames() []string {
	names := make([]string, 0, len(gateToolCommands))
	for name := range gateToolCommands {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// GateToolUsage is the usage fragment for the gate-tool subcommands.
func GateToolUsage() string { return strings.Join(GateToolNames(), "|") }

// RunGateTool runs a ported gate tool when args[0] names one. It reports
// handled=false for any other command so Run can continue its own dispatch.
// Call it before Run parses the optional repository root, because these tools
// accept positional words (for example `check`) that Run would take as a root.
func RunGateTool(args []string, out, errOut io.Writer) (code int, handled bool) {
	if len(args) == 0 {
		return 0, false
	}
	tool, ok := gateToolCommands[args[0]]
	if !ok {
		return 0, false
	}
	repo, rest := gatetools.ExtractRepoFlag(args[1:])
	return tool(repo, rest, out, errOut), true
}
