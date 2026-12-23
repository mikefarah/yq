package yqlib

// DefaultMaxHclEvaluationSize is enough for nested expressions that create about half a million numbers, or 200,000 small
// objects. Long flat expressions are always evaluated.
const DefaultMaxHclEvaluationSize = 10_000_000

type HclPreferences struct {
	ColorsEnabled                    bool
	SecurityAllowUnquotedExpressions bool
	// MaxEvaluationSize limits the work done to evaluate constant expressions when HCL is parsed, as a number of
	// units that each take very roughly 0.1µs: 0 uses DefaultMaxHclEvaluationSize, -1 disables the limit. The limit is
	// shared by all expressions in a file, and going over it is an error. The decoder always uses the value in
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
