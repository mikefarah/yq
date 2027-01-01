package yqlib

import "strings"

// RawExpression records whether a string is HCL code or text. The HCL decoder sets it for the strings
// it reads, and it follows a string when the yq command changes or copies it, e.g. with sub, so that
// text stays text and code stays code. A string without one is text, but what it was made from is not
// known, so the encoder escapes any ${ in it.
//
// These are the valid combinations of the booleans:
//
//	code in the file, e.g. var.region               none
//	template in the file, e.g. "${var.env}-app"     Template
//	text in the file, e.g. "small"                  Template, StringLiteral
//	any of those, changed by the yq command         the same, and ReplacedByUser
//	code from the yq command                        ReplacedByUser
//	text from the yq command                        ReplacedByUser, StringLiteral
//	string typed in it, and not used yet            ReplacedByUser, IsNew
//	the same, joined to text from the file          ReplacedByUser, IsNew, HasFileText
type RawExpression struct {
	// Value and Style are what the file had. Source is written back while the value is unchanged.
	Value string
	Style Style
	// Source is the HCL code that was in the file, e.g. var.region
	Source string
	// Template is true when Source is in quotes or a heredoc, e.g. "${var.env}-app"
	Template bool
	// StringLiteral is true for text: a quoted string or heredoc with nothing to evaluate in the file,
	// or a string from the yq command that goes in quotes. The command can still put ${...} in it.
	StringLiteral bool
	// ReplacedByUser is true when the value came from the yq command, rather than the file
	ReplacedByUser bool
	// IsNew is true when that value has not replaced anything yet, e.g. the "var.x" in
	// .new = "var.x". It could be code or text, so the encoder decides by what it looks like.
	IsNew bool
	// HasFileText is true when a value that IsNew has other text in it, e.g. "var." + .id
	HasFileText bool
}

// What a string from the yq command is
var (
	// typedString is one that has not been used yet, e.g. "var.x"
	typedString = &RawExpression{ReplacedByUser: true, IsNew: true}
	// typedText replaces text or a template, or was given a quoted style
	typedText = &RawExpression{ReplacedByUser: true, StringLiteral: true}
)

func (r *RawExpression) isFromFile() bool {
	return r != nil && !r.ReplacedByUser
}

func (r *RawExpression) isCode() bool {
	return r != nil && !r.Template && !r.StringLiteral && !r.IsNew
}

// hasEscapes reports whether the file had escapes, such as $${, which the value does not show: "$${x}"
// and "${x}" have the same one. A template can also hide them in directives, e.g. "%{ if x }a\n%{ endif }",
// and \u0024 is a $.
func (r *RawExpression) hasEscapes() bool {
	if r.StringLiteral {
		return hasHclTemplate(r.Value)
	}
	return r.Template && (strings.Contains(r.Source, "$${") || strings.Contains(r.Source, "%{") ||
		strings.Contains(r.Source, `\u`) || strings.Contains(r.Source, `\U`))
}

func countHclTemplates(value string) int {
	return strings.Count(value, "${") + strings.Count(value, "%{")
}

func hasHclTemplate(value string) bool {
	return countHclTemplates(value) > 0
}

// mayHaveHclEscapes reports whether the value of a node could hold something that was escaped in the
// file.
func (n *CandidateNode) mayHaveHclEscapes() bool {
	if n.RawExpression == nil {
		return hasHclTemplate(n.Value)
	}
	return n.RawExpression.hasEscapes()
}

// createEditedString is for operators that change a string, e.g. trim. The result is still code or
// text, unlike what other operators return, e.g. tag.
func (n *CandidateNode) createEditedString(value string) *CandidateNode {
	edited := n.CreateReplacement(ScalarNode, n.Tag, value)
	if n.RawExpression != nil {
		raw := *n.RawExpression
		raw.ReplacedByUser = true
		edited.RawExpression = &raw
	}
	return edited
}

// isOnlyTyped reports whether all of a string was typed in the yq command
func (r *RawExpression) isOnlyTyped() bool {
	return r != nil && r.IsNew && !r.HasFileText
}

// combinedRawExpression returns the RawExpression of a string made by adding another one to n. It is
// the same kind as n, so "var." + .id can be code and .id + "-x" is text. But if either may have
// escapes, or a ${ is only there once they are joined, then the result is escaped text, unless the yq
// command has all of it.
func (n *CandidateNode) combinedRawExpression(other *CandidateNode) *RawExpression {
	onlyTyped := n.RawExpression.isOnlyTyped() && other.RawExpression.isOnlyTyped()
	joinsTemplate := strings.HasPrefix(other.Value, "{") && (strings.HasSuffix(n.Value, "$") || strings.HasSuffix(n.Value, "%"))
	// e.g. .a[0:2] + .b, where .a starts with a ${ that only .b closes
	closesTemplate := n.RawExpression != nil && !n.RawExpression.IsNew && !other.RawExpression.isOnlyTyped() &&
		max(strings.LastIndex(n.Value, "${"), strings.LastIndex(n.Value, "%{")) > strings.LastIndex(n.Value, "}")
	switch {
	case onlyTyped:
		return n.RawExpression
	case other.mayHaveHclEscapes() || joinsTemplate || closesTemplate:
		return nil
	case n.RawExpression == nil && !n.mayHaveHclEscapes() && hasHclTemplate(other.Value):
		// all of its ${ are from the yq command, so they are live
		return typedText
	case n.RawExpression.isOnlyTyped():
		return &RawExpression{ReplacedByUser: true, IsNew: true, HasFileText: true}
	}
	return n.RawExpression
}

// markAsTyped is for values that the yq command reads from elsewhere, e.g. environment variables
func (n *CandidateNode) markAsTyped() {
	if n.Kind == ScalarNode && n.Tag == "!!str" && n.RawExpression == nil {
		n.RawExpression = typedString
		if n.Style != 0 {
			n.RawExpression = typedText
		}
	}
	for _, child := range n.Content {
		child.markAsTyped()
	}
}

// updateRawExpressionForStyle is for when the yq command sets the style of a node. A quoted style
// makes a string text. Clearing it makes a string code, unless it is still what the file had: pretty
// printing must not change the meaning of the rest of the file.
func (n *CandidateNode) updateRawExpressionForStyle(style Style) {
	raw := n.RawExpression
	switch {
	case n.Kind != ScalarNode || n.Tag != "!!str":
	case style != 0:
		if raw != nil && !raw.Template && !raw.StringLiteral {
			n.RawExpression = typedText
		}
	case n.mayHaveHclEscapes():
	case raw == nil || raw.IsNew || (raw.StringLiteral && raw.Value != n.Value):
		n.RawExpression = &RawExpression{ReplacedByUser: true}
	}
}

// updatedRawExpression returns the RawExpression of n after updating it from other. A string from
// elsewhere in the file is still code or text, e.g. .a = .b, but a string typed in the yq command
// becomes the same as what it replaces, e.g. .region = "var.other" replacing var.region.
func (n *CandidateNode) updatedRawExpression(other *CandidateNode) *RawExpression {
	replaced, updated := n.RawExpression, other.RawExpression
	if n.Tag != "!!str" || other.Tag != "!!str" {
		return updated
	}
	unchanged := replaced != nil && replaced.Source != "" && replaced.Value == other.Value && other.Style == 0
	switch {
	case unchanged && (updated == nil || (updated.Value == "" && !replaced.hasEscapes())):
		// made from the value in the file, or typed again, e.g. |= "\(.)"
		return replaced
	case updated == nil && replaced.isCode() && other.Style == 0 && !hasHclTemplate(other.Value):
		// code is still replaced with code when the new value is of unknown origin, e.g. from join
	case updated == nil || !updated.IsNew:
		return updated
	case replaced == nil || replaced.Template || replaced.StringLiteral:
		return typedText
	case replaced.IsNew:
		return updated
	}
	code := *replaced
	code.ReplacedByUser = true
	return &code
}
