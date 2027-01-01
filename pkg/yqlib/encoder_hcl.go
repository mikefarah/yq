//go:build !yq_nohcl

package yqlib

import (
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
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
// With addBrackets, src is put in brackets if a newline would end it early (e.g. a list element
// split before an operator).
func hclExpressionTokens(src string, addBrackets bool) (hclwrite.Tokens, error) {
	src = strings.TrimSpace(src)
	// a trailing newline is needed to close heredocs
	terminated := []byte(src + "\n")
	if err := checkHclDepth(terminated, true); err != nil {
		return nil, err
	}
	if _, diags := hclsyntax.ParseExpression(terminated, "", hcl.InitialPos); diags.HasErrors() {
		return nil, fmt.Errorf("cannot encode %q as an HCL expression: %w", src, diags)
	}
	sources := []string{src}
	if addBrackets {
		// a heredoc or line comment at the end needs the closing bracket on its own line
		sources = append(sources, "("+src+")", "(\n"+src+"\n)")
	}
	for _, source := range sources {
		if isHclAttributeValue(source) {
			return hclwrite.Tokens{{Type: hclsyntax.TokenIdent, Bytes: []byte(source), SpacesBefore: 1}}, nil
		}
	}
	return nil, fmt.Errorf("cannot encode %q as a single HCL expression", src)
}

// newHclExpressionTokens is for code that was not read from HCL. Text such as "a # b" is valid
// code too, so comments are only allowed if the code it replaces has some. A comment at the end,
// or a name of "for" at the start, would change the meaning of a list it is in.
func newHclExpressionTokens(src string, addBrackets bool, allowComments bool) (hclwrite.Tokens, error) {
	tokens, err := hclExpressionTokens(src, addBrackets)
	if err != nil {
		return nil, err
	}
	lexed := lexHclExpression(strings.TrimSpace(src))
	if slices.ContainsFunc(lexed, isHclComment) && (!allowComments || isHclComment(lexed[len(lexed)-1])) {
		return nil, fmt.Errorf("cannot encode %q as an HCL expression: it contains a comment", src)
	}
	first := slices.IndexFunc(lexed, func(token hclsyntax.Token) bool { return !isHclComment(token) })
	if first >= 0 && string(lexed[first].Bytes) == "for" {
		return nil, fmt.Errorf("cannot encode %q as an HCL expression: it would start a for expression in a list", src)
	}
	return tokens, nil
}

// lexHclExpression returns the tokens of src, without newlines or the end of the file after it
func lexHclExpression(src string) hclsyntax.Tokens {
	tokens, _ := hclsyntax.LexExpression([]byte(src+"\n"), "", hcl.InitialPos)
	for len(tokens) > 0 && (tokens[len(tokens)-1].Type == hclsyntax.TokenNewline || tokens[len(tokens)-1].Type == hclsyntax.TokenEOF) {
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

func isHclComment(token hclsyntax.Token) bool {
	return token.Type == hclsyntax.TokenComment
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
func hclCandidateExpressionSource(valueNode *CandidateNode) (string, error) {
	switch {
	case valueNode.Style == 0 || valueNode.Style&LiteralStyle != 0:
		return valueNode.Value, nil
	case valueNode.Style&DoubleQuotedStyle != 0 && (strings.Contains(valueNode.Value, "${") || strings.Contains(valueNode.Value, "%{")):
		return hclTemplateSource(valueNode.Value, false)
	}
	return "", errHclQuotedStyle
}

// The reasons for writing a string as text, for the warning and debug logs
var (
	errHclConverted   = errors.New("the input is not HCL")
	errHclText        = errors.New("it replaces text or a template, comes from text or has a quoted style")
	errHclPlainText   = errors.New("it looks like plain text")
	errHclQuotedStyle = errors.New("it has a quoted style")
	errHclEscapes     = errors.New("yq cannot tell which parts of it were escaped in the file")
	errHclTemplate    = errors.New("it is not a valid template")
)

// isPlainHclText reports whether a new string is more likely to be text, though it is valid code.
// HCL reads a word, e.g. us-east-1, as a name, and some ordinary text as sums: 2024-01-01 is a
// subtraction and text/plain a division. Nobody puts brackets or comparisons in such text, so
// (5) and a == b are code.
func isPlainHclText(source string) bool {
	expression, diags := hclsyntax.ParseExpression([]byte(source), "", hcl.InitialPos)
	return !diags.HasErrors() && isPlainHclExpression(expression)
}

// isPlainHclExpression reports whether an expression is only made of words, numbers, true, false,
// null and sums of them.
func isPlainHclExpression(expression hclsyntax.Expression) bool {
	switch e := expression.(type) {
	case *hclsyntax.LiteralValueExpr:
		return true
	case *hclsyntax.ScopeTraversalExpr:
		return len(e.Traversal) == 1
	case *hclsyntax.UnaryOpExpr:
		return e.Op == hclsyntax.OpNegate && isPlainHclExpression(e.Val)
	case *hclsyntax.BinaryOpExpr:
		return e.Op.Type == cty.Number && isPlainHclExpression(e.LHS) && isPlainHclExpression(e.RHS)
	}
	return false
}

// typedHclExpressionTokens returns the tokens for a string that the yq command changed or added when
// editing HCL, or an error with the reason if it has nothing to evaluate. The command writes HCL, so
// its ${...} are live, in quotes too, and it has to write $${ for the characters ${.
func (he *hclEncoder) typedHclExpressionTokens(valueNode *CandidateNode) (hclwrite.Tokens, error) {
	raw := valueNode.RawExpression
	switch {
	case !he.prefs.AllowTypedExpressions:
		return nil, errHclConverted
	case hasHclTemplate(valueNode.Value) && valueNode.mayHaveHclEscapes():
		return nil, errHclEscapes
	case raw == nil:
		return nil, errHclText
	}
	allowComments := slices.ContainsFunc(lexHclExpression(raw.Source), isHclComment)
	textReason := errHclText

	// ordinary code, e.g. .region = "var.other" replacing var.region, but not replacing "text"
	if !raw.Template && !raw.StringLiteral {
		if raw.IsNew && !he.prefs.SecurityAllowUnquotedExpressions && isPlainHclText(valueNode.Value) {
			return nil, errHclPlainText
		}
		tokens, err := newHclExpressionTokens(valueNode.Value, true, allowComments)
		if err == nil {
			return tokens, nil
		}
		textReason = err
	}

	// a template, e.g. ${var.env}-web
	if !hasHclTemplate(valueNode.Value) {
		return nil, textReason
	}
	source, err := hclTemplateSource(valueNode.Value, true)
	if err == nil {
		var tokens hclwrite.Tokens
		if tokens, err = newHclExpressionTokens(source, true, allowComments); err == nil {
			return tokens, nil
		}
	}
	return nil, fmt.Errorf("%w: %w", errHclTemplate, err)
}

// hclSourceTokens returns the tokens of the HCL code a string was read from, or false if it was
// changed or given another style since. With SecurityAllowUnquotedExpressions, clearing the style of
// text in the file turns it into an expression.
func (he *hclEncoder) hclSourceTokens(valueNode *CandidateNode) (hclwrite.Tokens, bool, error) {
	raw := valueNode.RawExpression
	if raw == nil || raw.Source == "" || raw.Value != valueNode.Value || he.isUnquotedHclText(valueNode) {
		return nil, false, nil
	}
	if raw.Style != valueNode.Style && valueNode.Style != 0 && (raw.StringLiteral || !he.prefs.AllowTypedExpressions) {
		return nil, false, nil
	}
	tokens, err := hclExpressionTokens(raw.Source, true)
	return tokens, err == nil, err
}

// isUnquotedHclText reports whether the style of text in the file was cleared, when that makes it code
func (he *hclEncoder) isUnquotedHclText(valueNode *CandidateNode) bool {
	raw := valueNode.RawExpression
	return he.prefs.SecurityAllowUnquotedExpressions && raw.isFromFile() && raw.StringLiteral && !raw.hasEscapes() &&
		raw.Value == valueNode.Value && raw.Style != 0 && valueNode.Style == 0
}

// rawHclExpressionTokens returns the tokens to write a string scalar as code, or false if it must
// be written as quoted text. These are written as code:
//   - code from the file, while it is unchanged
//   - when editing HCL, code that the yq command changed or added
//   - any other valid code, but only if SecurityAllowUnquotedExpressions is set
func (he *hclEncoder) rawHclExpressionTokens(valueNode *CandidateNode) (hclwrite.Tokens, bool, error) {
	if tokens, unchanged, err := he.hclSourceTokens(valueNode); unchanged || err != nil {
		log.Debugf("HCL output: keeping %v from the file", valueNode.RawExpression.Source)
		return tokens, unchanged, err
	}
	tokens, textReason := he.typedHclExpressionTokens(valueNode)
	if textReason == nil {
		log.Debugf("HCL output: writing %q as code or a template: it comes from the yq command", valueNode.Value)
		return tokens, true, nil
	}

	if he.prefs.SecurityAllowUnquotedExpressions && (!he.prefs.AllowTypedExpressions || he.isUnquotedHclText(valueNode) || isUnknownHclWord(valueNode)) {
		tokens, err := unquotedHclExpressionTokens(valueNode)
		if err == nil {
			log.Debugf("HCL output: writing %q as code: --security-allow-unquoted-hcl-expressions is set", valueNode.Value)
			return tokens, true, nil
		}
		textReason = err
	} else {
		he.warnAboutQuotedHclExpression(valueNode, textReason)
	}
	log.Debugf("HCL output: writing %q as text: %v", valueNode.Value, textReason)
	return nil, false, nil
}

// isUnknownHclWord reports whether a string is plain, but not known to be text, e.g. from split
func isUnknownHclWord(valueNode *CandidateNode) bool {
	return valueNode.RawExpression == nil && valueNode.Style == 0 && !valueNode.mayHaveHclEscapes()
}

// unquotedHclExpressionTokens returns the tokens for a string that is only written as code if
// SecurityAllowUnquotedExpressions is set, or an error with the reason if it is not valid.
func unquotedHclExpressionTokens(valueNode *CandidateNode) (hclwrite.Tokens, error) {
	source, err := hclCandidateExpressionSource(valueNode)
	if err != nil {
		return nil, err
	}
	return newHclExpressionTokens(source, false, false)
}

// warnAboutQuotedHclExpression warns, once, about a string written as text that could be code.
func (he *hclEncoder) warnAboutQuotedHclExpression(valueNode *CandidateNode, textReason error) {
	if !showHclQuotedExpressionWarning {
		return
	}
	advice := "If the input is trusted, use --security-allow-unquoted-hcl-expressions to write such strings as expressions."
	switch {
	case errors.Is(textReason, errHclConverted):
		// bare identifiers such as prod are almost always meant as strings, so don't warn
		if len(valueNode.Value) > hclMaxWarningCheckLength || hclsyntax.ValidIdentifier(strings.TrimSpace(valueNode.Value)) {
			return
		}
		if _, err := unquotedHclExpressionTokens(valueNode); err != nil {
			return
		}
	case errors.Is(textReason, errHclEscapes):
		if raw := valueNode.RawExpression; raw != nil && raw.StringLiteral && countHclTemplates(valueNode.Value) <= countHclTemplates(raw.Value) {
			// text with nothing new to evaluate, so this is no surprise
			return
		}
		advice = "Edit it by hand instead."
	case errors.Is(textReason, errHclTemplate):
		advice = "Use $${ for the characters ${."
	default:
		return
	}
	log.Warningf("HCL output: writing %q as quoted text, as %v. %v Further warnings are suppressed.", valueNode.Value, textReason, advice)
	showHclQuotedExpressionWarning = false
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
