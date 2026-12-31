package yqlib

import (
	"fmt"
	"strings"
)

type ExpressionNode struct {
	Operation *Operation
	LHS       *ExpressionNode
	RHS       *ExpressionNode
	Parent    *ExpressionNode
}

type ExpressionParserInterface interface {
	ParseExpression(expression string) (*ExpressionNode, error)
}

type expressionParserImpl struct {
	pathTokeniser expressionTokeniser
	pathPostFixer expressionPostFixer
}

func newExpressionParser() ExpressionParserInterface {
	return &expressionParserImpl{newParticipleLexer(), newExpressionPostFixer()}
}

func (p *expressionParserImpl) ParseExpression(expression string) (*ExpressionNode, error) {
	log.Debugf("Parsing expression: [%v]", expression)
	tokens, err := p.pathTokeniser.Tokenise(expression)
	if err != nil {
		return nil, err
	}
	var Operations []*Operation
	Operations, err = p.pathPostFixer.ConvertToPostfix(tokens)
	if err != nil {
		return nil, err
	}
	return p.createExpressionTree(Operations)
}

// parseUserExpression parses the expression given to an evaluator, marking where it assigns
// or substitutes strings typed in it. Other expressions (e.g. from eval) may be built from untrusted data, so
// they must be parsed with ParseExpression, which does not.
func parseUserExpression(expression string) (*ExpressionNode, error) {
	node, err := ExpressionParser.ParseExpression(expression)
	if err != nil {
		return nil, err
	}
	markTypedStrings(node)
	return node, nil
}

func isTypedString(node *ExpressionNode) bool {
	return node != nil && node.Operation.OperationType == stringInterpolationOpType && !strings.Contains(node.Operation.StringValue, `\(`)
}

func markTypedStrings(node *ExpressionNode) {
	if node == nil {
		return
	}
	switch node.Operation.OperationType {
	case assignOpType:
		node.Operation.AssignsTypedString = isTypedString(node.RHS)
	case subStringOpType:
		node.Operation.SubstitutesTypedStrings = node.RHS != nil && isTypedString(node.RHS.LHS) && isTypedString(node.RHS.RHS)
	}
	markTypedStrings(node.LHS)
	markTypedStrings(node.RHS)
}

func (p *expressionParserImpl) createExpressionTree(postFixPath []*Operation) (*ExpressionNode, error) {
	var stack = make([]*ExpressionNode, 0)

	if len(postFixPath) == 0 {
		return nil, nil
	}

	for _, Operation := range postFixPath {
		var newNode = ExpressionNode{Operation: Operation}
		log.Debugf("pathTree %v ", Operation.toString())
		if Operation.OperationType.NumArgs > 0 {
			numArgs := Operation.OperationType.NumArgs
			switch numArgs {
			case 1:
				if len(stack) < 1 {
					// Allow certain unary ops to accept zero args by interpreting missing RHS as nil
					// TODO - make this more general on OperationType
					if Operation.OperationType == firstOpType {
						// no RHS provided; proceed without popping
						break
					}
					return nil, fmt.Errorf("'%v' expects 1 arg but received none", strings.TrimSpace(Operation.StringValue))
				}
				remaining, rhs := stack[:len(stack)-1], stack[len(stack)-1]
				newNode.RHS = rhs
				rhs.Parent = &newNode
				stack = remaining
			case 2:
				if len(stack) < 2 {
					return nil, fmt.Errorf("'%v' expects 2 args but there is %v", strings.TrimSpace(Operation.StringValue), len(stack))
				}
				remaining, lhs, rhs := stack[:len(stack)-2], stack[len(stack)-2], stack[len(stack)-1]
				newNode.LHS = lhs
				lhs.Parent = &newNode

				newNode.RHS = rhs
				rhs.Parent = &newNode

				stack = remaining
			}
		}
		stack = append(stack, &newNode)
	}
	if len(stack) != 1 {
		return nil, fmt.Errorf("bad expression, please check expression syntax")
	}
	return stack[0], nil
}
