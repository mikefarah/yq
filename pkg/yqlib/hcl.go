package yqlib

// DefaultMaxHclEvaluationSize is enough for nested expressions that create about a million values, and for long flat ones.
const DefaultMaxHclEvaluationSize = 30_000_000

type HclPreferences struct {
	ColorsEnabled                    bool
	SecurityAllowUnquotedExpressions bool
	// MaxEvaluationSize limits the work done to evaluate constant expressions when HCL is parsed, in roughly the number
	// of values created: 0 uses DefaultMaxHclEvaluationSize, -1 disables the limit. The limit is shared by all expressions
	// in a file, and going over it is an error. The decoder always uses the value in ConfiguredHclPreferences.
	MaxEvaluationSize int
}

func NewDefaultHclPreferences() HclPreferences {
	return HclPreferences{ColorsEnabled: false, MaxEvaluationSize: DefaultMaxHclEvaluationSize}
}

func (p *HclPreferences) Copy() HclPreferences {
	return HclPreferences{
		ColorsEnabled:                    p.ColorsEnabled,
		SecurityAllowUnquotedExpressions: p.SecurityAllowUnquotedExpressions,
		MaxEvaluationSize:                p.MaxEvaluationSize,
	}
}

var ConfiguredHclPreferences = NewDefaultHclPreferences()
