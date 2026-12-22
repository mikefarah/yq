package yqlib

import "errors"

// DefaultMaxJSONDepth is how deeply maps and arrays can be nested in JSON, unless configured otherwise.
const DefaultMaxJSONDepth = 10000

const unlimitedJSONDepth = -1

type JsonPreferences struct {
	Indent        int
	ColorsEnabled bool
	UnwrapScalar  bool
	// MaxDepth limits how deeply maps and arrays can be nested. 0 means DefaultMaxJSONDepth, and -1 disables
	// the limit (unsafe for untrusted input). NewJSONDecoder uses the value in ConfiguredJSONPreferences.
	MaxDepth int
}

func NewDefaultJsonPreferences() JsonPreferences {
	return JsonPreferences{
		Indent:        2,
		ColorsEnabled: true,
		UnwrapScalar:  true,
		MaxDepth:      DefaultMaxJSONDepth,
	}
}

func (p *JsonPreferences) Copy() JsonPreferences {
	return JsonPreferences{
		Indent:        p.Indent,
		ColorsEnabled: p.ColorsEnabled,
		UnwrapScalar:  p.UnwrapScalar,
		MaxDepth:      p.MaxDepth,
	}
}

func (p *JsonPreferences) effectiveMaxDepth() (int, error) {
	if p.MaxDepth == 0 {
		return DefaultMaxJSONDepth, nil
	}
	if p.MaxDepth < unlimitedJSONDepth {
		return 0, errors.New("maximum JSON depth must be positive, or -1 to disable the limit")
	}
	return p.MaxDepth, nil
}

var ConfiguredJSONPreferences = NewDefaultJsonPreferences()
