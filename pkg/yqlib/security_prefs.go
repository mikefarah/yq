package yqlib

const DefaultMaxAliasExpansionNodes = 1000000
const DefaultMaxAliasExpansionBytes = 128 * 1024 * 1024

type SecurityPreferences struct {
	DisableEnvOps             bool
	DisableFileOps            bool
	EnableSystemOps           bool
	AllowLoadAnyPath          bool
	AllowWriteAnyPath         bool
	MaxAliasExpansionNodes    int
	MaxAliasExpansionNodesSet bool
	MaxAliasExpansionBytes    int
	MaxAliasExpansionBytesSet bool
}

var ConfiguredSecurityPreferences = SecurityPreferences{
	DisableEnvOps:             false,
	DisableFileOps:            false,
	EnableSystemOps:           false,
	AllowLoadAnyPath:          false,
	AllowWriteAnyPath:         false,
	MaxAliasExpansionNodes:    DefaultMaxAliasExpansionNodes,
	MaxAliasExpansionNodesSet: true,
	MaxAliasExpansionBytes:    DefaultMaxAliasExpansionBytes,
	MaxAliasExpansionBytesSet: true,
}

func (prefs SecurityPreferences) EffectiveMaxAliasExpansionNodes() int {
	if prefs.MaxAliasExpansionNodes == 0 && !prefs.MaxAliasExpansionNodesSet {
		return DefaultMaxAliasExpansionNodes
	}
	return prefs.MaxAliasExpansionNodes
}

func (prefs SecurityPreferences) EffectiveMaxAliasExpansionBytes() int {
	if prefs.MaxAliasExpansionBytes == 0 && !prefs.MaxAliasExpansionBytesSet {
		return DefaultMaxAliasExpansionBytes
	}
	return prefs.MaxAliasExpansionBytes
}
