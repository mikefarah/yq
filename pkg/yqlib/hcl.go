package yqlib

// DefaultMaxHclEvaluationSize is enough for nested expressions that create about a hundred thousand values, and for long flat ones.
const DefaultMaxHclEvaluationSize = 5_000_000

type HclPreferences struct {
	ColorsEnabled                    bool
	SecurityAllowUnquotedExpressions bool
	// MaxEvaluationSize limits the work done to evaluate constant expressions when HCL is parsed, in roughly the number
	// of values created. A single expression can use half of what is left: 0 uses DefaultMaxHclEvaluationSize, -1 disables the limit. The decoder always uses the value in
	// ConfiguredHclPreferences.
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
