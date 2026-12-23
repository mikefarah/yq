package yqlib

type HclPreferences struct {
	ColorsEnabled                    bool
	SecurityAllowUnquotedExpressions bool
}

func NewDefaultHclPreferences() HclPreferences {
	return HclPreferences{ColorsEnabled: false}
}

func (p *HclPreferences) Copy() HclPreferences {
	return HclPreferences{
		ColorsEnabled:                    p.ColorsEnabled,
		SecurityAllowUnquotedExpressions: p.SecurityAllowUnquotedExpressions,
	}
}

var ConfiguredHclPreferences = NewDefaultHclPreferences()
