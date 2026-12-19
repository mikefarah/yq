package yqlib

type SecurityPreferences struct {
	DisableEnvOps     bool
	DisableFileOps    bool
	EnableSystemOps   bool
	AllowLoadAnyPath  bool
	AllowWriteAnyPath bool
}

var ConfiguredSecurityPreferences = SecurityPreferences{
	DisableEnvOps:     false,
	DisableFileOps:    false,
	EnableSystemOps:   false,
	AllowLoadAnyPath:  false,
	AllowWriteAnyPath: false,
}
