package yqlib

import "errors"

const DefaultMaxHclLoopIterations = 250000

const unlimitedHclLoopIterations = -1

type HclPreferences struct {
	ColorsEnabled                    bool
	SecurityAllowUnquotedExpressions bool
	// EditingHcl writes changed and new strings as HCL expressions and templates where they look like
	// them. Only set it when the input is HCL, or there is none, as other input may be untrusted.
	EditingHcl bool
	// MaxLoopIterations limits the total iterations of for and splat expressions when decoding a file. 0 means
	// DefaultMaxHclLoopIterations, and -1 disables the limit (unsafe for untrusted input). The decoder uses the value
	// in ConfiguredHclPreferences.
	MaxLoopIterations int
}

func NewDefaultHclPreferences() HclPreferences {
	return HclPreferences{ColorsEnabled: false, MaxLoopIterations: DefaultMaxHclLoopIterations}
}

func (p *HclPreferences) Copy() HclPreferences {
	return HclPreferences{
		ColorsEnabled:                    p.ColorsEnabled,
		SecurityAllowUnquotedExpressions: p.SecurityAllowUnquotedExpressions,
		EditingHcl:                       p.EditingHcl,
		MaxLoopIterations:                p.MaxLoopIterations,
	}
}

func (p *HclPreferences) effectiveMaxLoopIterations() (int, error) {
	if p.MaxLoopIterations == 0 {
		return DefaultMaxHclLoopIterations, nil
	}
	if p.MaxLoopIterations < unlimitedHclLoopIterations {
		return 0, errors.New("maximum HCL loop iterations must be positive, or -1 to disable the limit")
	}
	return p.MaxLoopIterations, nil
}

var ConfiguredHclPreferences = NewDefaultHclPreferences()
