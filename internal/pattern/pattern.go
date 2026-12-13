// Package pattern is the sole owner of fixed regular expressions.
package pattern

import "regexp"

// Regex compiles a source-code literal. Invalid literals panic at initialization
// time, so they cannot become an unhandled runtime error.
func Regex(literal string) *regexp.Regexp { return regexp.MustCompile(literal) }
