// Package sysdeflang holds the one version shared by the language and its toolchain.
package sysdeflang

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var raw string

// Version is the version of the language (SPEC.md) and of the sysdef binary.
// They are released together; the VERSION file is the single place it is set.
var Version = strings.TrimSpace(raw)
