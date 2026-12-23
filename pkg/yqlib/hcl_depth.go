//go:build !yq_nohcl

package yqlib

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

// hclFrame is a pair of brackets, or a quoted string or heredoc. Chained operators, index operators and template
// directives inside it also recurse, in the HCL parser or when evaluated, so each counts as a level until the
// expression ends.
type hclFrame struct {
	// closer is the token that ends the frame. Other closing tokens are errors that the parser recovers from, so
	// they must not reduce the depth.
	closer hclsyntax.TokenType
	// baseDepth is 1 for brackets, plus 1 for each label of a block, and 0 for strings
	baseDepth int
	depth     int
	// newlines only end expressions directly inside bodies and objects
	newlineEndsExpression bool

	// isBody is true for the file and for blocks, where names before an opening brace are a block type and labels
	isBody    bool
	names     int
	hasEquals bool
}

// checkHclDepth returns an error when source is nested too deeply. The HCL parser has no limit of its own, and
// overflowing the stack is fatal.
func checkHclDepth(source []byte, isExpression bool) error {
	maxDepth := ConfiguredHclPreferences.MaxDepth
	if maxDepth == 0 {
		maxDepth = DefaultMaxHclDepth
	}
	if maxDepth < -1 {
		return fmt.Errorf("maximum HCL depth must be positive, or -1 to disable the limit")
	}
	// every level takes at least one byte
	if maxDepth == -1 || len(source) <= maxDepth {
		return nil
	}

	tokens, _ := hclsyntax.LexConfig(source, "", hcl.InitialPos)
	frames := []hclFrame{{newlineEndsExpression: !isExpression, isBody: !isExpression}}
	current := &frames[0]
	total := 0
	add := func(levels int) {
		current.depth += levels
		total += levels
	}
	endExpression := func() {
		add(current.baseDepth - current.depth)
	}
	open := func(frame hclFrame) {
		frames = append(frames, frame)
		current = &frames[len(frames)-1]
		add(frame.baseDepth)
	}

	// the last token that is not a newline or comment, which the parser can skip
	previous := hclsyntax.TokenNil
	for i, token := range tokens {
		if current.isBody && !current.hasEquals && (token.Type == hclsyntax.TokenIdent || token.Type == hclsyntax.TokenOQuote) {
			current.names++
		}
		switch token.Type {
		case hclsyntax.TokenOBrace:
			if current.isBody && !current.hasEquals {
				// the decoder creates a map for the block type and for each label
				open(hclFrame{closer: hclsyntax.TokenCBrace, baseDepth: max(current.names, 1), newlineEndsExpression: true, isBody: true})
			} else {
				open(hclFrame{closer: hclsyntax.TokenCBrace, baseDepth: 1, newlineEndsExpression: !isHclKeyword(tokens, i+1, "for")})
			}
		case hclsyntax.TokenOBrack:
			if endsHclOperand(previous) {
				add(1)
			}
			open(hclFrame{closer: hclsyntax.TokenCBrack, baseDepth: 1})
		case hclsyntax.TokenOParen:
			open(hclFrame{closer: hclsyntax.TokenCParen, baseDepth: 1})
		case hclsyntax.TokenTemplateInterp:
			open(hclFrame{closer: hclsyntax.TokenTemplateSeqEnd, baseDepth: 1})
		case hclsyntax.TokenTemplateControl:
			if isHclKeyword(tokens, i+1, "if", "for") {
				add(1)
			} else if isHclKeyword(tokens, i+1, "endif", "endfor") && current.depth > 0 {
				add(-1)
			}
			open(hclFrame{closer: hclsyntax.TokenTemplateSeqEnd, baseDepth: 1})
		case hclsyntax.TokenOQuote:
			open(hclFrame{closer: hclsyntax.TokenCQuote})
		case hclsyntax.TokenOHeredoc:
			open(hclFrame{closer: hclsyntax.TokenCHeredoc})
		case hclsyntax.TokenCBrace, hclsyntax.TokenCBrack, hclsyntax.TokenCParen, hclsyntax.TokenTemplateSeqEnd,
			hclsyntax.TokenCQuote, hclsyntax.TokenCHeredoc:
			if len(frames) > 1 && token.Type == current.closer {
				total -= current.depth
				frames = frames[:len(frames)-1]
				current = &frames[len(frames)-1]
			}
		case hclsyntax.TokenEqual:
			current.hasEquals = true
		case hclsyntax.TokenBang, hclsyntax.TokenMinus, hclsyntax.TokenPlus, hclsyntax.TokenStar, hclsyntax.TokenSlash,
			hclsyntax.TokenPercent, hclsyntax.TokenEqualOp, hclsyntax.TokenNotEqual, hclsyntax.TokenLessThan,
			hclsyntax.TokenLessThanEq, hclsyntax.TokenGreaterThan, hclsyntax.TokenGreaterThanEq, hclsyntax.TokenAnd,
			hclsyntax.TokenOr, hclsyntax.TokenQuestion:
			add(1)
		case hclsyntax.TokenComma:
			endExpression()
		case hclsyntax.TokenNewline, hclsyntax.TokenComment:
			isLineEnd := len(token.Bytes) > 0 && token.Bytes[len(token.Bytes)-1] == '\n'
			if isLineEnd && current.newlineEndsExpression {
				endExpression()
				current.names = 0
				current.hasEquals = false
			}
		}
		if token.Type != hclsyntax.TokenNewline && token.Type != hclsyntax.TokenComment {
			previous = token.Type
		}
		if total > maxDepth {
			return fmt.Errorf("HCL nesting exceeds the limit of %d levels; use --hcl-max-depth=-1 to disable the limit (unsafe for untrusted input)", maxDepth)
		}
	}
	return nil
}

// endsHclOperand is true when an opening square bracket after the token is an index or splat, not a tuple.
func endsHclOperand(tokenType hclsyntax.TokenType) bool {
	switch tokenType {
	case hclsyntax.TokenIdent, hclsyntax.TokenCBrack, hclsyntax.TokenCParen, hclsyntax.TokenCBrace, hclsyntax.TokenCQuote,
		hclsyntax.TokenStar, hclsyntax.TokenNumberLit:
		return true
	}
	return false
}

func isHclKeyword(tokens hclsyntax.Tokens, index int, keywords ...string) bool {
	for index < len(tokens) && (tokens[index].Type == hclsyntax.TokenNewline || tokens[index].Type == hclsyntax.TokenComment) {
		index++
	}
	if index >= len(tokens) || tokens[index].Type != hclsyntax.TokenIdent {
		return false
	}
	for _, keyword := range keywords {
		if string(tokens[index].Bytes) == keyword {
			return true
		}
	}
	return false
}
