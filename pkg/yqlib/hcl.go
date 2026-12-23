package yqlib

const DefaultMaxHclDepth = 10000

type HclPreferences struct {
	ColorsEnabled                    bool
	SecurityAllowUnquotedExpressions bool
	// MaxDepth limits how deeply HCL can be nested when it is parsed: 0 uses DefaultMaxHclDepth, -1 disables the
	// limit. The decoder always uses the value in ConfiguredHclPreferences.
	MaxDepth int
}

func NewDefaultHclPreferences() HclPreferences {
	return HclPreferences{ColorsEnabled: false, MaxDepth: DefaultMaxHclDepth}
}

func (p *HclPreferences) Copy() HclPreferences {
	return HclPreferences{
		ColorsEnabled:                    p.ColorsEnabled,
		SecurityAllowUnquotedExpressions: p.SecurityAllowUnquotedExpressions,
		MaxDepth:                         p.MaxDepth,
	}
}

var ConfiguredHclPreferences = NewDefaultHclPreferences()
