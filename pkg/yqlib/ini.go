package yqlib

type INIPreferences struct {
	ColorsEnabled           bool
	PreserveSurroundedQuote bool
	KeyValueDelimiters      string
	// SecurityAllowUnsafeEncoding writes names and values even when they would be read back differently.
	SecurityAllowUnsafeEncoding bool
}

func NewDefaultINIPreferences() INIPreferences {
	return INIPreferences{
		ColorsEnabled:           false,
		PreserveSurroundedQuote: false,
		KeyValueDelimiters:      "=:",
	}
}

func (p *INIPreferences) Copy() INIPreferences {
	return INIPreferences{
		ColorsEnabled:               p.ColorsEnabled,
		PreserveSurroundedQuote:     p.PreserveSurroundedQuote,
		KeyValueDelimiters:          p.KeyValueDelimiters,
		SecurityAllowUnsafeEncoding: p.SecurityAllowUnsafeEncoding,
	}
}

var ConfiguredINIPreferences = NewDefaultINIPreferences()
