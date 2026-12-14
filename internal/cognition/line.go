package cognition

import (
	"fmt"
	"strings"
)

const lineTail = "Read the interface there, or the docs for this version, before the next edit that uses it."

var oneLine = strings.NewReplacer("\r", " ", "\n", " ")

func Line(d Dep, symbol string) string {
	var s string
	switch {
	case d.Version == "":
		s = fmt.Sprintf("legion ground: %s: version not resolved. Find the version in use before the next edit that uses it.", d.Name)
	case d.Source != "" && d.Installed != "":
		s = fmt.Sprintf("legion ground: %s lockfile %s (%s), installed %s; installed source %s. %s", d.Name, d.Version, d.From, d.Installed, d.Source, lineTail)
	case d.Source != "":
		s = fmt.Sprintf("legion ground: %s %s (%s); installed source %s. %s", d.Name, d.Version, d.From, d.Source, lineTail)
	default:
		s = fmt.Sprintf("legion ground: %s %s (%s); its source is not installed on this machine. Read the docs for this version before the next edit that uses it.", d.Name, d.Version, d.From)
	}
	if symbol != "" {
		s += fmt.Sprintf(" The failure names %s; the version or interface in use is a possible cause, not a diagnosis.", symbol)
	}
	return strings.TrimSpace(oneLine.Replace(s))
}
