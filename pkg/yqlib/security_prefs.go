package yqlib

const DefaultMaxAliasExpansionNodes = 1000000
const DefaultMaxExpansionBytes = 128 * 1024 * 1024
const DefaultMaxArrayPaddingNodes = 100000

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
