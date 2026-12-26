package yqlib

import (
	"errors"
	"fmt"
)

const DefaultMaxAliasExpansionNodes = 1000000
const DefaultMaxExpansionBytes = 128 * 1024 * 1024
const DefaultMaxArrayPaddingNodes = 100000
const DefaultMaxNestingDepth = 10000

const unlimitedNestingDepth = -1

type SecurityPreferences struct {
	DisableEnvOps             bool
	DisableFileOps            bool
	EnableSystemOps           bool
	AllowLoadAnyPath          bool
	AllowWriteAnyPath         bool
	MaxAliasExpansionNodes    int
	MaxAliasExpansionNodesSet bool
	MaxExpansionBytes         int
	MaxExpansionBytesSet      bool
	MaxArrayPaddingNodes      int
	MaxArrayPaddingNodesSet   bool
	// MaxNestingDepth limits how deeply JSON (decoding and encoding), XML (decoding) and HCL (parsing) can be
	// nested. 0 means DefaultMaxNestingDepth, and -1 disables the limit (unsafe for untrusted input).
	MaxNestingDepth int
	// AllowLoadDirs are directories that load operators may read from, as well as the working
	// directory. Relative ones are resolved against the working directory; empty ones are ignored.
	AllowLoadDirs []string
}

var ConfiguredSecurityPreferences = SecurityPreferences{
	DisableEnvOps:             false,
	DisableFileOps:            false,
	EnableSystemOps:           false,
	AllowLoadAnyPath:          false,
	AllowWriteAnyPath:         false,
	MaxAliasExpansionNodes:    DefaultMaxAliasExpansionNodes,
	MaxAliasExpansionNodesSet: true,
	MaxExpansionBytes:         DefaultMaxExpansionBytes,
	MaxExpansionBytesSet:      true,
	MaxArrayPaddingNodes:      DefaultMaxArrayPaddingNodes,
	MaxArrayPaddingNodesSet:   true,
	MaxNestingDepth:           DefaultMaxNestingDepth,
}

func (prefs SecurityPreferences) EffectiveMaxAliasExpansionNodes() int {
	if prefs.MaxAliasExpansionNodes == 0 && !prefs.MaxAliasExpansionNodesSet {
		return DefaultMaxAliasExpansionNodes
	}
	return prefs.MaxAliasExpansionNodes
}

func (prefs SecurityPreferences) EffectiveMaxExpansionBytes() int {
	if prefs.MaxExpansionBytes == 0 && !prefs.MaxExpansionBytesSet {
		return DefaultMaxExpansionBytes
	}
	return prefs.MaxExpansionBytes
}

func (prefs SecurityPreferences) EffectiveMaxArrayPaddingNodes() int {
	if prefs.MaxArrayPaddingNodes == 0 && !prefs.MaxArrayPaddingNodesSet {
		return DefaultMaxArrayPaddingNodes
	}
	return prefs.MaxArrayPaddingNodes
}

func (prefs SecurityPreferences) effectiveMaxNestingDepth() (int, error) {
	if prefs.MaxNestingDepth == 0 {
		return DefaultMaxNestingDepth, nil
	}
	if prefs.MaxNestingDepth < unlimitedNestingDepth {
		return 0, errors.New("maximum nesting depth must be positive, or -1 to disable the limit")
	}
	return prefs.MaxNestingDepth, nil
}

type nestingDepthError struct {
	format   string
	maxDepth int
}

func (e *nestingDepthError) Error() string {
	return fmt.Sprintf("%s nesting exceeds the limit of %d levels; use --max-nesting-depth=-1 to disable the limit (unsafe for untrusted input)", e.format, e.maxDepth)
}
