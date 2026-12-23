package yqlib

const DefaultMaxINIExpansionSize = 10 * 1024 * 1024

type INIPreferences struct {
	ColorsEnabled           bool
	PreserveSurroundedQuote bool
	KeyValueDelimiters      string
	// MaxExpansionSize limits how many bytes references such as %(name)s can add to the values of a file when it is
	// parsed: 0 uses DefaultMaxINIExpansionSize, -1 disables the limit.
	MaxExpansionSize int
}

func NewDefaultINIPreferences() INIPreferences {
	return INIPreferences{
		ColorsEnabled:           false,
		PreserveSurroundedQuote: false,
		KeyValueDelimiters:      "=:",
		MaxExpansionSize:        DefaultMaxINIExpansionSize,
	}
}

func (p *INIPreferences) Copy() INIPreferences {
	return INIPreferences{
		ColorsEnabled:           p.ColorsEnabled,
		PreserveSurroundedQuote: p.PreserveSurroundedQuote,
		KeyValueDelimiters:      p.KeyValueDelimiters,
		MaxExpansionSize:        p.MaxExpansionSize,
	}
}

var ConfiguredINIPreferences = NewDefaultINIPreferences()
