package yqlib

import "regexp"

// rawExpressionEdit records how substitutions typed in the yq expression made a new value from
// one read from a source expression, so an encoder can tell the text from the file apart.
type rawExpressionEdit struct {
	original string
	// origins has the part of original that each byte of the new value came from
	origins []textRange
}

// textRange is empty for text typed in the yq expression
type textRange struct{ start, end int }

func (r textRange) extend(other textRange) textRange {
	if r.start == r.end {
		return other
	}
	if other.start == other.end {
		return r
	}
	return textRange{min(r.start, other.start), max(r.end, other.end)}
}

// substituteInRawExpression returns what describes result, the value of node after replacing
// regex with replacement, both of which must be typed in the yq expression. It returns nil if
// node is not an unchanged source expression, or one that was only changed in the same way.
func substituteInRawExpression(node *CandidateNode, regex *regexp.Regexp, replacement string, result string) *RawExpression {
	raw := node.RawExpression
	if raw == nil || raw.StringLiteral || !raw.matches(node) || (raw.Typed && raw.edit == nil) {
		return nil
	}
	edit := raw.edit
	if edit == nil {
		edit = &rawExpressionEdit{original: raw.Value, origins: make([]textRange, len(raw.Value))}
		for i := range edit.origins {
			edit.origins[i] = textRange{i, i + 1}
		}
	}

	// a reference to a capture group would be replaced with nothing here
	noGroups := make([]int, 2*(regex.NumSubexp()+1))
	replacementIsTyped := string(regex.ExpandString(nil, replacement, "", noGroups)) == replacement

	value := make([]byte, 0, len(result))
	origins := make([]textRange, 0, len(result))
	end := 0
	for _, match := range regex.FindAllStringSubmatchIndex(raw.Value, -1) {
		value = append(value, raw.Value[end:match[0]]...)
		origins = append(origins, edit.origins[end:match[0]]...)
		end = match[1]

		origin := textRange{}
		if !replacementIsTyped {
			// the groups could be from anywhere in the match
			for _, matched := range edit.origins[match[0]:match[1]] {
				origin = origin.extend(matched)
			}
		}
		value = regex.ExpandString(value, replacement, raw.Value, match)
		for len(origins) < len(value) {
			origins = append(origins, origin)
		}
	}
	value = append(value, raw.Value[end:]...)
	origins = append(origins, edit.origins[end:]...)

	if string(value) != result {
		return nil
	}
	return &RawExpression{Value: result, Style: raw.Style, Source: raw.Source, Typed: true, edit: &rawExpressionEdit{edit.original, origins}}
}
