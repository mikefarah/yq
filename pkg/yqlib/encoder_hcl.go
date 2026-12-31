//go:build !yq_nohcl

package yqlib

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/fatih/color"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	hclwrite "github.com/hashicorp/hcl/v2/hclwrite"
	"github.com/zclconf/go-cty/cty"
)

type hclEncoder struct {
	prefs HclPreferences
	// headComments holds the comments to write above the attributes of the current document
	headComments map[hclMappingKey]string
	// commentedNames holds the same comments by the token of the attribute name they belong to
	commentedNames map[*hclwrite.Token]string
}

type hclMappingKey struct {
	mapping *CandidateNode
	key     string
}

// hclInsertion is text to insert at a byte offset of the HCL source.
type hclInsertion struct {
	offset int
	text   string
}

// NewHclEncoder creates a new HCL encoder
func NewHclEncoder(prefs HclPreferences) Encoder {
	return &hclEncoder{prefs: prefs}
}

func (he *hclEncoder) CanHandleAliases() bool {
	return false
}

func (he *hclEncoder) PrintDocumentSeparator(_ io.Writer) error {
	return nil
}

func (he *hclEncoder) PrintLeadingContent(_ io.Writer, _ string) error {
	return nil
}

func (he *hclEncoder) Encode(writer io.Writer, node *CandidateNode) error {
	log.Debugf("I need to encode %v", NodeToString(node))
	if node.Kind == ScalarNode {
		return writeString(writer, node.Value+"\n")
	}

	f := hclwrite.NewEmptyFile()
	body := f.Body()

	he.headComments = make(map[hclMappingKey]string)
	he.commentedNames = make(map[*hclwrite.Token]string)
	he.collectHeadComments(node)

	if err := he.encodeNode(body, node); err != nil {
		return fmt.Errorf("failed to encode HCL: %w", err)
	}

	// Bytes also sets the final indentation of the tokens, which commentInsertions needs
	output := f.Bytes()
	finalOutput := compactSpacing(output, he.commentInsertions(body))
	if rootComment := hclCommentLines(node.HeadComment); rootComment != "" {
		finalOutput = append([]byte(rootComment+"\n"), finalOutput...)
	}

	if he.prefs.ColorsEnabled {
		colourized := he.colorizeHcl(finalOutput)
		_, err := writer.Write(colourized)
		return err
	}

	_, err := writer.Write(finalOutput)
	return err
}

// Newlines are kept, as an expression can need the one before == to end a comment or heredoc.
var hclSpacesBeforeEquals = regexp.MustCompile(`(\S)[ \t]{2,}=`)

// compactSpacing removes extra whitespace before '=' in attribute assignments, and adds the
// insertions, which must be sorted by offset and outside strings, in the same pass.
func compactSpacing(input []byte, insertions []hclInsertion) []byte {
	source := string(input)
	var result strings.Builder
	compact := func(start, end int) {
		result.WriteString(hclSpacesBeforeEquals.ReplaceAllString(source[start:end], "$1 ="))
	}
	forEachHclSegment(source, func(start, end int, inString bool) {
		if inString {
			result.WriteString(source[start:end])
			return
		}
		for len(insertions) > 0 && insertions[0].offset < end {
			compact(start, insertions[0].offset)
			result.WriteString(insertions[0].text)
			start = insertions[0].offset
			insertions = insertions[1:]
		}
		compact(start, end)
	})
	return []byte(result.String())
}

// forEachHclSegment splits HCL source into the parts inside and outside string literals and
// heredocs, so text-based post-processing never changes values.
func forEachHclSegment(source string, visit func(start, end int, inString bool)) {
	tokens, diags := hclsyntax.LexConfig([]byte(source), "", hcl.InitialPos)
	if diags.HasErrors() {
		visit(0, len(source), false)
		return
	}
	depth := 0
	segmentStart := 0
	for _, token := range tokens {
		switch token.Type {
		case hclsyntax.TokenOQuote, hclsyntax.TokenOHeredoc:
			if depth == 0 {
				visit(segmentStart, token.Range.End.Byte, false)
				segmentStart = token.Range.End.Byte
			}
			depth++
		case hclsyntax.TokenCQuote, hclsyntax.TokenCHeredoc:
			depth--
			if depth == 0 {
				visit(segmentStart, token.Range.Start.Byte, true)
				segmentStart = token.Range.Start.Byte
			}
		}
	}
	visit(segmentStart, len(source), false)
}

// collectHeadComments recursively collects the comments above the keys of nested mappings.
// Mappings inside sequences are not included, so their comments are not written.
func (he *hclEncoder) collectHeadComments(node *CandidateNode) {
	if node.Kind != MappingNode {
		return
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		if comment := hclCommentLines(keyNode.HeadComment); comment != "" {
			he.headComments[hclMappingKey{node, keyNode.Value}] = comment
		}
		he.collectHeadComments(node.Content[i+1])
	}
}

// addHeadComment records that name is the attribute written for a key of a mapping, so that
// the comment of the key, if any, is written above it.
func (he *hclEncoder) addHeadComment(name *hclwrite.Token, mapping *CandidateNode, key string) {
	if comment, exists := he.headComments[hclMappingKey{mapping, key}]; exists {
		he.commentedNames[name] = comment
	}
}

// commentInsertions returns where each comment goes in the formatted output of body: on the
// lines above its attribute, with the same indentation.
func (he *hclEncoder) commentInsertions(body *hclwrite.Body) []hclInsertion {
	if len(he.commentedNames) == 0 {
		return nil
	}
	insertions := make([]hclInsertion, 0, len(he.commentedNames))
	offset := 0
	for _, token := range body.BuildTokens(nil) {
		if comment, exists := he.commentedNames[token]; exists {
			indent := strings.Repeat(" ", token.SpacesBefore)
			text := indent + strings.ReplaceAll(comment, "\n", "\n"+indent) + "\n"
			insertions = append(insertions, hclInsertion{offset, text})
		}
		offset += token.SpacesBefore + len(token.Bytes)
	}
	return insertions
}

// hclCommentLines makes sure every line of a comment is an HCL comment, so comment
// text from other formats (e.g. multi-line properties comments) cannot emit HCL.
func hclCommentLines(comment string) string {
	comment = strings.ReplaceAll(comment, "\r\n", "\n")
	comment = strings.ReplaceAll(comment, "\r", "\n")
	lines := strings.Split(strings.TrimSpace(comment), "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "//") {
			line = "# " + line
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func (he *hclEncoder) colorizeHcl(input []byte) []byte {
	hcl := string(input)
	result := strings.Builder{}

	// Create colour functions for different token types
	commentColor := color.New(color.FgHiBlack).SprintFunc()
	stringColor := color.New(color.FgGreen).SprintFunc()
	numberColor := color.New(color.FgHiMagenta).SprintFunc()
	keyColor := color.New(color.FgCyan).SprintFunc()
	boolColor := color.New(color.FgHiMagenta).SprintFunc()

	// Simple tokenization for HCL colouring
	i := 0
	for i < len(hcl) {
		ch := hcl[i]

		// Comments - from # to end of line
		if ch == '#' {
			end := i
			for end < len(hcl) && hcl[end] != '\n' {
				end++
			}
			result.WriteString(commentColor(hcl[i:end]))
			i = end
			continue
		}

		// Strings - quoted text
		if ch == '"' || ch == '\'' {
			quote := ch
			end := i + 1
			for end < len(hcl) && hcl[end] != quote {
				if hcl[end] == '\\' {
					end++ // skip escaped char
				}
				end++
			}
			if end < len(hcl) {
				end++ // include closing quote
			}
			result.WriteString(stringColor(hcl[i:end]))
			i = end
			continue
		}

		// Numbers - sequences of digits, possibly with decimal point or minus
		if (ch >= '0' && ch <= '9') || (ch == '-' && i+1 < len(hcl) && hcl[i+1] >= '0' && hcl[i+1] <= '9') {
			end := i
			if ch == '-' {
				end++
			}
			for end < len(hcl) && ((hcl[end] >= '0' && hcl[end] <= '9') || hcl[end] == '.') {
				end++
			}
			result.WriteString(numberColor(hcl[i:end]))
			i = end
			continue
		}

		// Identifiers/keys - alphanumeric + underscore
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || ch == '_' {
			end := i
			for end < len(hcl) && ((hcl[end] >= 'a' && hcl[end] <= 'z') ||
				(hcl[end] >= 'A' && hcl[end] <= 'Z') ||
				(hcl[end] >= '0' && hcl[end] <= '9') ||
				hcl[end] == '_' || hcl[end] == '-') {
				end++
			}
			ident := hcl[i:end]

			// Check if this is a keyword/reserved word
			switch ident {
			case "true", "false", "null":
				result.WriteString(boolColor(ident))
			default:
				// Check if followed by = (it's a key)
				j := end
				for j < len(hcl) && (hcl[j] == ' ' || hcl[j] == '\t') {
					j++
				}
				if j < len(hcl) && hcl[j] == '=' {
					result.WriteString(keyColor(ident))
				} else if j < len(hcl) && hcl[j] == '{' {
					// Block type
					result.WriteString(keyColor(ident))
				} else {
					result.WriteString(ident) // plain text for other identifiers
				}
			}
			i = end
			continue
		}

		// Everything else (whitespace, operators, brackets) - no color
		result.WriteByte(ch)
		i++
	}

	return []byte(result.String())
}

type invalidHclIdentifierError struct {
	name string
}

func (e *invalidHclIdentifierError) Error() string {
	return fmt.Sprintf("cannot encode %q as an HCL attribute name or block type: it is not a valid HCL identifier", e.name)
}

// validateHclIdentifier rejects attribute names and block types that hclwrite would
// otherwise write verbatim, allowing them to inject arbitrary HCL.
func validateHclIdentifier(name string) error {
	if !hclsyntax.ValidIdentifier(name) {
		return &invalidHclIdentifierError{name: name}
	}
	return nil
}

func appendHclBlock(body *hclwrite.Body, blockType string, labels []string) (*hclwrite.Block, error) {
	if err := validateHclIdentifier(blockType); err != nil {
		return nil, err
	}
	return body.AppendNewBlock(blockType, labels), nil
}

// hclExpressionTokens checks that src is exactly one valid HCL expression and returns it
// as a single token, so it is written verbatim and can never add attributes or blocks.
// Only source read from HCL can contain comments, which would silently change the value
// elsewhere, or be put in parentheses, which it needs if a newline would now end it early
// (e.g. a list element split before an operator).
func hclExpressionTokens(src string, readFromHcl bool) (hclwrite.Tokens, error) {
	src = strings.TrimSpace(src)
	// a trailing newline is needed to close heredocs
	terminated := []byte(src + "\n")
	if err := checkHclDepth(terminated, true); err != nil {
		return nil, err
	}
	if _, diags := hclsyntax.ParseExpression(terminated, "", hcl.InitialPos); diags.HasErrors() {
		return nil, fmt.Errorf("cannot encode %q as an HCL expression: %w", src, diags)
	}
	if !readFromHcl {
		lexed, _ := hclsyntax.LexExpression(terminated, "", hcl.InitialPos)
		for _, token := range lexed {
			if token.Type == hclsyntax.TokenComment {
				return nil, fmt.Errorf("cannot encode %q as an HCL expression: it contains a comment", src)
			}
		}
		if len(lexed) > 0 && string(lexed[0].Bytes) == "for" {
			return nil, fmt.Errorf("cannot encode %q as an HCL expression: it would start a for expression in a list", src)
		}
	}
	sources := []string{src}
	if readFromHcl {
		// a heredoc or line comment at the end needs the closing parenthesis on its own line
		sources = append(sources, "("+src+")", "(\n"+src+"\n)")
	}
	for _, source := range sources {
		if isHclAttributeValue(source) {
			return hclwrite.Tokens{{Type: hclsyntax.TokenIdent, Bytes: []byte(source), SpacesBefore: 1}}, nil
		}
	}
	return nil, fmt.Errorf("cannot encode %q as a single HCL expression", src)
}

// isHclAttributeValue reports whether src can be written after "name = " without its
// newlines ending the attribute early or adding anything after it.
func isHclAttributeValue(src string) bool {
	file, diags := hclwrite.ParseConfig([]byte("expr = "+src+"\n"), "", hcl.InitialPos)
	return !diags.HasErrors() && file.Body().GetAttribute("expr") != nil && len(file.Body().Attributes()) == 1 && len(file.Body().Blocks()) == 0
}

// keepHclEscapes undoes escaping text that was already escaped
var keepHclEscapes = strings.NewReplacer("$$${", "$${", "%%%{", "%%{")

// hclTemplateSource converts a string containing ${...} interpolations or %{...} directives
// into a quoted HCL template, escaping everything outside them. It lexes the string once
// with the HCL template lexer, so its cost is linear in the length of the string.
// With keepEscapes, $${ and %%{ are already escaped, rather than text to escape again.
func hclTemplateSource(value string, keepEscapes bool) (string, error) {
	tokens, _ := hclsyntax.LexTemplate([]byte(value), "", hcl.InitialPos)
	var source strings.Builder
	source.WriteByte('"')
	depth := 0
	sequenceStart := 0
	isTemplate := false
	for _, token := range tokens {
		start, end := token.Range.Start.Byte, token.Range.End.Byte
		switch {
		case depth == 0 && (token.Type == hclsyntax.TokenTemplateInterp || token.Type == hclsyntax.TokenTemplateControl):
			depth = 1
			sequenceStart = start
		case depth == 0 && token.Type == hclsyntax.TokenEOF:
		case depth == 0:
			literal := escapeHclTemplateLiteral(value[start:end])
			if keepEscapes {
				escapedTwice := literal
				literal = keepHclEscapes.Replace(escapedTwice)
				isTemplate = isTemplate || literal != escapedTwice
			}
			source.WriteString(literal)
		case token.Type == hclsyntax.TokenTemplateInterp || token.Type == hclsyntax.TokenTemplateControl:
			depth++
		case token.Type == hclsyntax.TokenTemplateSeqEnd:
			depth--
			if depth == 0 {
				source.WriteString(value[sequenceStart:end])
				isTemplate = true
			}
		}
	}
	if depth != 0 {
		return "", fmt.Errorf("cannot encode %q as an HCL template: unclosed or invalid interpolation", value)
	}
	if !isTemplate {
		return "", fmt.Errorf("cannot encode %q as an HCL template: it has no interpolation", value)
	}
	source.WriteByte('"')
	return source.String(), nil
}

func escapeHclTemplateLiteral(literal string) string {
	tokens := hclwrite.TokensForValue(cty.StringVal(literal))
	// strip the opening and closing quote tokens
	return string(tokens[1 : len(tokens)-1].Bytes())
}

var showHclQuotedExpressionWarning = true

// hclMaxWarningCheckLength limits the strings parsed only to decide whether to warn, as
// HCL template parsing is slow for very large strings.
const hclMaxWarningCheckLength = 4096

var showHclObjectFallbackWarning = true

// hclCandidateExpressionSource returns the HCL source a string would have been written
// as before strings were quoted by default: plain and literal strings as expressions,
// and double-quoted strings containing ${...} or %{...} as templates.
func hclCandidateExpressionSource(valueNode *CandidateNode) (string, bool) {
	switch {
	case valueNode.Style == 0 || valueNode.Style&LiteralStyle != 0:
		return valueNode.Value, true
	case valueNode.Style&DoubleQuotedStyle != 0 && (strings.Contains(valueNode.Value, "${") || strings.Contains(valueNode.Value, "%{")):
		template, err := hclTemplateSource(valueNode.Value, false)
		if err != nil {
			log.Debugf("writing %q as a quoted string: %v", valueNode.Value, err)
			return "", false
		}
		return template, true
	}
	return "", false
}

// hclStyleCleared reports whether a scalar read from HCL has had its style cleared, which
// keeps its meaning. With SecurityAllowUnquotedExpressions, clearing the style of a string
// literal is instead how it is turned into an expression.
func (he *hclEncoder) hclStyleCleared(valueNode *CandidateNode) bool {
	return valueNode.Style == 0 && (!he.prefs.SecurityAllowUnquotedExpressions || !valueNode.RawExpression.StringLiteral)
}

// isPlainHclText reports whether a string typed over an expression is a valid expression, but
// clearly meant as text: only constants (e.g. 1.10 or 2024-01-01), or also words (e.g. us-east-1
// or text/plain). Words are expressions when they replace one without a ".", such as a type.
func isPlainHclText(raw *RawExpression) bool {
	expression, diags := hclsyntax.ParseExpression([]byte(raw.Value), "", hcl.InitialPos)
	if diags.HasErrors() {
		return false
	}
	return isPlainHclExpression(expression, strings.Contains(raw.Source, "."))
}

func isPlainHclExpression(expression hclsyntax.Expression, includeWords bool) bool {
	switch e := expression.(type) {
	case *hclsyntax.LiteralValueExpr:
		return true
	case *hclsyntax.ScopeTraversalExpr:
		return includeWords && len(e.Traversal) == 1
	case *hclsyntax.ParenthesesExpr:
		return isPlainHclExpression(e.Expression, includeWords)
	case *hclsyntax.UnaryOpExpr:
		return e.Op == hclsyntax.OpNegate && isPlainHclExpression(e.Val, includeWords)
	case *hclsyntax.BinaryOpExpr:
		// comparisons and logic do not look like text, unlike the arithmetic in 2024-01-01 or text/plain
		return e.Op.Type == cty.Number && isPlainHclExpression(e.LHS, includeWords) && isPlainHclExpression(e.RHS, includeWords)
	}
	return false
}

// hclEditKeepsText reports whether all of the text (inside quotes, outside interpolations, or in
// comments) read from HCL is still text after a substitution, so that none of it is evaluated.
// Escapes that could hide a ${ are refused, as the value does not record them, and so are
// directives, as the value has their source, with its escapes, among text that has none.
func hclEditKeepsText(raw *RawExpression) bool {
	for _, escape := range []string{"$${", "%{", `\u`, `\U`} {
		if strings.Contains(raw.Source, escape) || strings.Contains(raw.Value, escape) {
			return false
		}
	}

	// count the text before each byte, so that long origins are not searched again and again
	textBefore := make([]int, len(raw.edit.original)+1)
	for i, text := range hclTextBytes(raw.edit.original, raw.Style) {
		textBefore[i+1] = textBefore[i]
		if text {
			textBefore[i+1]++
		}
	}
	isText := hclTextBytes(raw.Value, raw.Style)
	for i, origin := range raw.edit.origins {
		if !isText[i] && textBefore[origin.end] > textBefore[origin.start] {
			return false
		}
	}
	return true
}

// hclTextBytes reports which bytes of an expression, or the inside of a quoted template, are text.
func hclTextBytes(value string, style Style) []bool {
	lex := hclsyntax.LexExpression
	if style&DoubleQuotedStyle != 0 {
		lex = hclsyntax.LexTemplate
	}
	tokens, _ := lex([]byte(value), "", hcl.InitialPos)
	text := make([]bool, len(value))
	for _, token := range tokens {
		switch token.Type {
		case hclsyntax.TokenQuotedLit, hclsyntax.TokenStringLit, hclsyntax.TokenComment:
			for i := token.Range.Start.Byte; i < token.Range.End.Byte; i++ {
				text[i] = true
			}
		}
	}
	return text
}

// typedHclExpressionTokens returns the tokens for a string typed in the yq expression to
// replace an expression or template read from HCL, or false if it is not valid as one or
// is clearly text.
func typedHclExpressionTokens(valueNode *CandidateNode) (hclwrite.Tokens, bool) {
	raw := valueNode.RawExpression
	if raw == nil || !raw.Typed || !raw.matches(valueNode) {
		return nil, false
	}
	if raw.edit != nil {
		if raw.Value == raw.edit.original {
			tokens, err := hclExpressionTokens(raw.Source, true)
			return tokens, err == nil
		}
		if !hclEditKeepsText(raw) {
			return nil, false
		}
	}
	if raw.Style == 0 {
		if tokens, err := hclExpressionTokens(raw.Value, false); err == nil {
			return tokens, !isPlainHclText(raw)
		}
		if raw.edit != nil {
			return nil, false
		}
	}
	// a template can also replace a plain expression
	source, err := hclTemplateSource(raw.Value, true)
	if err != nil {
		return nil, false
	}
	tokens, err := hclExpressionTokens(source, false)
	return tokens, err == nil
}

// rawHclExpressionTokens returns the tokens to write unquoted for a string scalar, or
// false if it must be written as a quoted string literal. Expressions read by the HCL
// decoder are written raw while their value is unchanged and their style is unchanged or
// cleared, as are valid strings typed in the yq expression to replace them. Other strings are
// only written raw when SecurityAllowUnquotedExpressions is set and they are valid HCL
// expressions or templates.
func (he *hclEncoder) rawHclExpressionTokens(valueNode *CandidateNode) (hclwrite.Tokens, bool, error) {
	if tokens, ok := typedHclExpressionTokens(valueNode); ok {
		return tokens, true, nil
	}
	if raw := valueNode.RawExpression; raw != nil && !raw.Typed && raw.Value == valueNode.Value && (raw.Style == valueNode.Style || he.hclStyleCleared(valueNode)) {
		tokens, err := hclExpressionTokens(raw.Source, true)
		return tokens, err == nil, err
	}

	// Without the flag, expression parsing is only needed to decide whether to warn. Bare
	// identifiers such as prod or us-east-1 are almost always meant as strings, so don't warn.
	if !he.prefs.SecurityAllowUnquotedExpressions && (!showHclQuotedExpressionWarning ||
		len(valueNode.Value) > hclMaxWarningCheckLength ||
		hclsyntax.ValidIdentifier(strings.TrimSpace(valueNode.Value))) {
		return nil, false, nil
	}

	source, ok := hclCandidateExpressionSource(valueNode)
	if !ok {
		return nil, false, nil
	}
	tokens, err := hclExpressionTokens(source, false)
	if err != nil {
		log.Debugf("writing %q as a quoted string: %v", valueNode.Value, err)
		return nil, false, nil
	}
	if !he.prefs.SecurityAllowUnquotedExpressions {
		if showHclQuotedExpressionWarning {
			log.Warningf("HCL output: writing %q as a quoted string rather than an HCL expression, as it was not read unchanged from HCL input. "+
				"If the input is trusted, use --security-allow-unquoted-hcl-expressions to write such strings as expressions. Further warnings are suppressed.", valueNode.Value)
			showHclQuotedExpressionWarning = false
		}
		return nil, false, nil
	}
	return tokens, true, nil
}

// terminateHeredoc adds the newline that must follow a heredoc's closing marker when an
// expression ending in a heredoc is followed by more of a tuple or object.
func terminateHeredoc(node *CandidateNode, tokens hclwrite.Tokens) hclwrite.Tokens {
	if node.Kind != ScalarNode {
		// sequences and mappings end with a bracket, and checking them again at every level would be slow
		return tokens
	}
	source := string(tokens.Bytes())
	if !strings.Contains(source, "<<") {
		return tokens
	}
	lexed, _ := hclsyntax.LexExpression([]byte(source+"\n"), "", hcl.InitialPos)
	for i := len(lexed) - 1; i >= 0; i-- {
		switch lexed[i].Type {
		case hclsyntax.TokenEOF, hclsyntax.TokenNewline:
			continue
		case hclsyntax.TokenCHeredoc:
			return append(tokens, &hclwrite.Token{Type: hclsyntax.TokenNewline, Bytes: []byte("\n")})
		}
		break
	}
	return tokens
}

// hclValueTokens encodes a node as an HCL attribute value, writing nested mappings and
// sequences as objects and tuples so that raw expressions and key order are kept.
func (he *hclEncoder) hclValueTokens(node *CandidateNode) (hclwrite.Tokens, error) {
	switch node.Kind {
	case ScalarNode:
		if node.Tag == "!!str" {
			tokens, raw, err := he.rawHclExpressionTokens(node)
			if err != nil {
				return nil, err
			}
			if raw {
				return tokens, nil
			}
		}
		ctyValue, err := nodeToCtyValue(node)
		if err != nil {
			return nil, err
		}
		return hclwrite.TokensForValue(ctyValue), nil
	case SequenceNode:
		elems := make([]hclwrite.Tokens, 0, len(node.Content))
		for _, child := range node.Content {
			tokens, err := he.hclValueTokens(child)
			if err != nil {
				return nil, err
			}
			elems = append(elems, terminateHeredoc(child, tokens))
		}
		return hclwrite.TokensForTuple(elems), nil
	case MappingNode:
		if len(node.Content) == 0 {
			return hclwrite.TokensForValue(cty.EmptyObjectVal), nil
		}
		// a repeated key (e.g. from JSON) is written once, where it first appears, with its last
		// value, as HCL objects need unique keys (matching how block attributes are replaced)
		lastValue := make(map[string]*CandidateNode, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			lastValue[node.Content[i].Value] = node.Content[i+1]
		}
		attrs := make([]hclwrite.ObjectAttrTokens, 0, len(lastValue))
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			value, pending := lastValue[key]
			if !pending {
				continue
			}
			delete(lastValue, key)
			nameTokens := hclwrite.TokensForValue(cty.StringVal(key))
			// an unquoted "for" as the first key would start a for expression
			if hclsyntax.ValidIdentifier(key) && (key != "for" || len(attrs) > 0) {
				nameTokens = hclwrite.TokensForIdentifier(key)
				he.addHeadComment(nameTokens[0], node, key)
			}
			valueTokens, err := he.hclValueTokens(value)
			if err != nil {
				return nil, err
			}
			attrs = append(attrs, hclwrite.ObjectAttrTokens{Name: nameTokens, Value: terminateHeredoc(value, valueTokens)})
		}
		return hclwrite.TokensForObject(attrs), nil
	case AliasNode:
		return nil, fmt.Errorf("HCL encoder does not support aliases")
	default:
		return nil, fmt.Errorf("unsupported node kind: %v", node.Kind)
	}
}

// encodeAttribute encodes the value of a key of a mapping as an HCL attribute
func (he *hclEncoder) encodeAttribute(body *hclwrite.Body, mapping *CandidateNode, key string, valueNode *CandidateNode) error {
	if err := validateHclIdentifier(key); err != nil {
		return err
	}
	tokens, err := he.hclValueTokens(valueNode)
	if err != nil {
		return err
	}
	attribute := body.SetAttributeRaw(key, tokens)
	he.addHeadComment(attribute.BuildTokens(nil)[0], mapping, key)
	return nil
}

// hasHclBlocks reports whether a node holds blocks read from HCL, which would silently
// change meaning if written as an object.
func hasHclBlocks(node *CandidateNode) bool {
	if node.EncodeHint == EncodeHintBlock {
		return true
	}
	for _, child := range node.Content {
		if hasHclBlocks(child) {
			return true
		}
	}
	return false
}

// encodeBlockIfMapping attempts to encode a value as a block. Returns true if it was encoded as a block.
// A mapping of plain data with keys that cannot be written as HCL identifiers is left to be
// written as an object attribute, with quoted keys, instead.
func (he *hclEncoder) encodeBlockIfMapping(body *hclwrite.Body, key string, valueNode *CandidateNode) (bool, error) {
	if valueNode.Kind != MappingNode || valueNode.Style == FlowStyle {
		return false, nil
	}

	scratch := hclwrite.NewEmptyFile().Body()
	handled, err := he.encodeBlock(scratch, key, valueNode)
	var identifierErr *invalidHclIdentifierError
	if errors.As(err, &identifierErr) && hclsyntax.ValidIdentifier(key) && !hasHclBlocks(valueNode) {
		if showHclObjectFallbackWarning {
			log.Warningf("HCL output: writing %q as an object attribute rather than a block, as it contains a key (%q) that is not a valid HCL identifier. Further warnings are suppressed.", key, identifierErr.name)
			showHclObjectFallbackWarning = false
		}
		return false, nil
	}
	if err != nil || !handled {
		return handled, err
	}
	for _, block := range scratch.Blocks() {
		body.AppendBlock(block)
	}
	return true, nil
}

func (he *hclEncoder) encodeBlock(body *hclwrite.Body, key string, valueNode *CandidateNode) (bool, error) {
	// If EncodeHintSeparateBlock is set, emit children as separate blocks regardless of label extraction
	if valueNode.EncodeHint == EncodeHintSeparateBlock {
		if handled, err := he.encodeMappingChildrenAsBlocks(body, key, valueNode); err != nil || handled {
			return handled, err
		}
	}

	// Try to extract block labels from a single-entry mapping chain
	if labels, bodyNode, ok := extractBlockLabels(valueNode); ok && hclKeysAreIdentifiers(bodyNode) {
		if len(labels) > 1 && mappingChildrenAllMappings(bodyNode) {
			primaryLabels := labels[:len(labels)-1]
			nestedType := labels[len(labels)-1]
			block, err := appendHclBlock(body, key, primaryLabels)
			if err != nil {
				return true, err
			}
			if handled, err := he.encodeMappingChildrenAsBlocks(block.Body(), nestedType, bodyNode); err != nil || handled {
				return true, err
			}
			return true, he.encodeNodeAttributes(block.Body(), bodyNode)
		}
		block, err := appendHclBlock(body, key, labels)
		if err != nil {
			return true, err
		}
		return true, he.encodeNodeAttributes(block.Body(), bodyNode)
	}

	// If all child values are mappings, treat each child key as a labelled instance of this block type
	if handled, err := he.encodeMappingChildrenAsBlocks(body, key, valueNode); err != nil || handled {
		return handled, err
	}

	// No labels detected, render as unlabelled block
	block, err := appendHclBlock(body, key, nil)
	if err != nil {
		return true, err
	}
	return true, he.encodeNodeAttributes(block.Body(), valueNode)
}

// hclKeysAreIdentifiers reports whether a mapping can be a block body, rather than
// needing to be written as an object with quoted keys.
func hclKeysAreIdentifiers(node *CandidateNode) bool {
	for i := 0; i < len(node.Content); i += 2 {
		if !hclsyntax.ValidIdentifier(node.Content[i].Value) {
			return false
		}
	}
	return true
}

// encodeNode encodes a CandidateNode directly to HCL, preserving style information
func (he *hclEncoder) encodeNode(body *hclwrite.Body, node *CandidateNode) error {
	if node.Kind != MappingNode {
		return fmt.Errorf("HCL encoder expects a mapping at the root level, got %v", kindToString(node.Kind))
	}
	return he.encodeNodeAttributes(body, node)
}

// mappingChildrenAllMappings reports whether all values in a mapping node are non-flow mappings.
func mappingChildrenAllMappings(node *CandidateNode) bool {
	if node == nil || node.Kind != MappingNode || node.Style == FlowStyle {
		return false
	}
	if len(node.Content) == 0 {
		return false
	}
	for i := 0; i < len(node.Content); i += 2 {
		childVal := node.Content[i+1]
		if childVal.Kind != MappingNode || childVal.Style == FlowStyle {
			return false
		}
	}
	return true
}

// encodeMappingChildrenAsBlocks emits a block for each mapping child, treating the child key as a label.
// Returns handled=true when it emitted blocks.
func (he *hclEncoder) encodeMappingChildrenAsBlocks(body *hclwrite.Body, blockType string, valueNode *CandidateNode) (bool, error) {
	if !mappingChildrenAllMappings(valueNode) {
		return false, nil
	}

	// Only emit as separate blocks if EncodeHintSeparateBlock is set
	// This allows the encoder to respect the original block structure preserved by the decoder
	if valueNode.EncodeHint != EncodeHintSeparateBlock {
		return false, nil
	}
	if err := validateHclIdentifier(blockType); err != nil {
		return true, err
	}

	for i := 0; i < len(valueNode.Content); i += 2 {
		childKey := valueNode.Content[i].Value
		childVal := valueNode.Content[i+1]

		// Check if this child also represents multiple blocks (all children are mappings)
		if mappingChildrenAllMappings(childVal) {
			// Recursively emit each grandchild as a separate block with extended labels
			for j := 0; j < len(childVal.Content); j += 2 {
				grandchildKey := childVal.Content[j].Value
				grandchildVal := childVal.Content[j+1]
				labels := []string{childKey, grandchildKey}

				// Try to extract additional labels if this is a single-entry chain
				if extraLabels, bodyNode, ok := extractBlockLabels(grandchildVal); ok {
					labels = append(labels, extraLabels...)
					grandchildVal = bodyNode
				}

				block := body.AppendNewBlock(blockType, labels)
				if err := he.encodeNodeAttributes(block.Body(), grandchildVal); err != nil {
					return true, err
				}
			}
		} else {
			// Single block with this child as label(s)
			labels := []string{childKey}
			if extraLabels, bodyNode, ok := extractBlockLabels(childVal); ok {
				labels = append(labels, extraLabels...)
				childVal = bodyNode
			}
			block := body.AppendNewBlock(blockType, labels)
			if err := he.encodeNodeAttributes(block.Body(), childVal); err != nil {
				return true, err
			}
		}
	}

	return true, nil
}

// encodeNodeAttributes encodes the attributes of a mapping node (used for blocks)
func (he *hclEncoder) encodeNodeAttributes(body *hclwrite.Body, node *CandidateNode) error {
	if node.Kind != MappingNode {
		return fmt.Errorf("expected mapping node for block body")
	}

	for i := 0; i < len(node.Content); i += 2 {
		keyNode := node.Content[i]
		valueNode := node.Content[i+1]
		key := keyNode.Value

		// Render as block or attribute depending on value type
		if handled, err := he.encodeBlockIfMapping(body, key, valueNode); err != nil {
			return err
		} else if handled {
			continue
		}

		// Render attribute for non-block value
		if err := he.encodeAttribute(body, node, key, valueNode); err != nil {
			return err
		}
	}
	return nil
}

// extractBlockLabels detects a chain of single-entry mappings that encode block labels.
// It returns the collected labels and the final mapping to be used as the block body.
// Pattern: {label1: {label2: { ... {bodyMap} }}}
func extractBlockLabels(node *CandidateNode) ([]string, *CandidateNode, bool) {
	var labels []string
	current := node
	for current != nil && current.Kind == MappingNode && len(current.Content) == 2 {
		keyNode := current.Content[0]
		valNode := current.Content[1]
		if valNode.Kind != MappingNode || valNode.Style == FlowStyle {
			break
		}
		labels = append(labels, keyNode.Value)
		// If the child is itself a single mapping entry with a mapping value, keep descending.
		if len(valNode.Content) == 2 && valNode.Content[1].Kind == MappingNode && valNode.Content[1].Style != FlowStyle {
			current = valNode
			continue
		}
		// Otherwise, we have reached the body mapping.
		return labels, valNode, true
	}
	return nil, nil, false
}

// nodeToCtyValue converts a CandidateNode directly to cty.Value, preserving order
func nodeToCtyValue(node *CandidateNode) (cty.Value, error) {
	switch node.Kind {
	case ScalarNode:
		// Parse scalar value based on its tag
		switch node.Tag {
		case "!!bool":
			return cty.BoolVal(node.Value == "true"), nil
		case "!!int":
			var i int64
			_, err := fmt.Sscanf(node.Value, "%d", &i)
			if err != nil {
				return cty.NilVal, err
			}
			return cty.NumberIntVal(i), nil
		case "!!float":
			var f float64
			_, err := fmt.Sscanf(node.Value, "%f", &f)
			if err != nil {
				return cty.NilVal, err
			}
			return cty.NumberFloatVal(f), nil
		case "!!null":
			return cty.NullVal(cty.DynamicPseudoType), nil
		default:
			// Default to string
			return cty.StringVal(node.Value), nil
		}
	case MappingNode:
		// Preserve order by iterating Content directly
		m := make(map[string]cty.Value)
		for i := 0; i < len(node.Content); i += 2 {
			keyNode := node.Content[i]
			valueNode := node.Content[i+1]
			v, err := nodeToCtyValue(valueNode)
			if err != nil {
				return cty.NilVal, err
			}
			m[keyNode.Value] = v
		}
		return cty.ObjectVal(m), nil
	case SequenceNode:
		vals := make([]cty.Value, len(node.Content))
		for i, item := range node.Content {
			v, err := nodeToCtyValue(item)
			if err != nil {
				return cty.NilVal, err
			}
			vals[i] = v
		}
		return cty.TupleVal(vals), nil
	case AliasNode:
		return cty.NilVal, fmt.Errorf("HCL encoder does not support aliases")
	default:
		return cty.NilVal, fmt.Errorf("unsupported node kind: %v", node.Kind)
	}
}
