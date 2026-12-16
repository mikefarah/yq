package yqlib

const DefaultMaxAliasExpansionNodes = 1000000

type SecurityPreferences struct {
	DisableEnvOps          bool
	DisableFileOps         bool
	EnableSystemOps        bool
	AllowWriteAnyPath      bool
	MaxAliasExpansionNodes int
}

var ConfiguredSecurityPreferences = SecurityPreferences{
	DisableEnvOps:          false,
	DisableFileOps:         false,
	EnableSystemOps:        false,
	AllowWriteAnyPath:      false,
	MaxAliasExpansionNodes: DefaultMaxAliasExpansionNodes,
}
