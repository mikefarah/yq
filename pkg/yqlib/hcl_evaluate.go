//go:build !yq_nohcl

package yqlib

import (
	"math"
	"math/big"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// maxHclNumberExponent is the largest binary exponent of a number that is converted to text, about 1,000 digits.
const maxHclNumberExponent = 3_322

// hclEvaluator evaluates constant expressions. Nested for expressions multiply the size of their collections, so without
// a limit a few hundred bytes could use all of the available memory.
type hclEvaluator struct {
	isUnlimited bool
	// remaining is shared by all expressions in a file, for work beyond what the length of each expression allows
	remaining int
	// remainingReferencing is for expressions with variables or functions, which nearly always turn out not to be
	// constant, so that they don't affect the others
	remainingReferencing int
	hasWarned            bool
}

func newHclEvaluator(maxEvaluationSize int) *hclEvaluator {
	if maxEvaluationSize == 0 {
		maxEvaluationSize = DefaultMaxHclEvaluationSize
	}
	return &hclEvaluator{
		isUnlimited:          maxEvaluationSize < 0,
		remaining:            maxEvaluationSize,
		remainingReferencing: maxEvaluationSize,
	}
}

// hugeNumberSource returns the source of literal numbers that are too long to write out, with an optional minus sign.
func (e *hclEvaluator) hugeNumberSource(expr hclsyntax.Expression, src []byte) (string, bool) {
	sign := ""
	if negation, ok := expr.(*hclsyntax.UnaryOpExpr); ok && negation.Op == hclsyntax.OpNegate {
		sign = "-"
		expr = negation.Val
	}
	literal, ok := expr.(*hclsyntax.LiteralValueExpr)
	if !ok || e.isUnlimited || literal.Val.Type() != cty.Number || literal.Val.IsNull() || !isHugeHclNumber(literal.Val.AsBigFloat()) {
		return "", false
	}
	r := literal.Range()
	return sign + string(r.SliceBytes(src)), r.CanSliceBytes(src)
}

// isHugeHclNumber is true for numbers that would take too long to convert to text: 1e100000000 would take minutes.
func isHugeHclNumber(number *big.Float) bool {
	exponent := number.MantExp(nil)
	return exponent > maxHclNumberExponent || exponent < -maxHclNumberExponent
}

// evaluate returns false when the expression has no constant value, or when it takes too much work to find out. It
// changes the expression, but not its range.
func (e *hclEvaluator) evaluate(expr hclsyntax.Expression) (cty.Value, bool) {
	if e.isUnlimited {
		value, diags := expr.Value(nil)
		return value, !diags.HasErrors()
	}

	r := expr.Range()
	free := 4 * (r.End.Byte - r.Start.Byte)
	evaluation := &hclEvaluation{hasReferences: len(hclsyntax.Variables(expr)) > 0}
	counted := evaluation.count(expr, hclRead)
	remaining := &e.remaining
	if evaluation.hasReferences {
		remaining = &e.remainingReferencing
	}
	// one expression can't use up the limit for the others
	allowed := *remaining/2 + *remaining%2
	evaluation.remaining = free + min(allowed, math.MaxInt-free)
	value, diags := counted.Value(nil)
	*remaining -= allowed - min(allowed, max(0, evaluation.remaining))

	// changing the limit would not help expressions that have errors, such as those using variables
	if evaluation.isRefused && !evaluation.hasErrors && !e.hasWarned {
		log.Warningf("HCL input: keeping the expression on line %d as text, as evaluating it could use too much memory or time (further warnings are suppressed); use --hcl-max-evaluation-size=-1 to disable the limit (unsafe for untrusted input)", r.Start.Line)
		e.hasWarned = true
	}
	return value, !evaluation.isRefused && !diags.HasErrors()
}

// hclEvaluation measures the work done to evaluate one expression, in roughly the number of values created.
type hclEvaluation struct {
	remaining     int
	isRefused     bool
	hasReferences bool
	hasErrors     bool
	// expressions is the number found so far in the part being counted
	expressions int
}

type hclValueUse int

const (
	hclRead hclValueUse = iota
	// hclCopied values are processed again at each level of nesting, e.g. to compare their types
	hclCopied
	// hclArithmetic converts strings to numbers
	hclArithmetic
)

// countedHclExpression replaces a part of an expression that can be evaluated repeatedly, or that can have a large value.
type countedHclExpression struct {
	hclsyntax.Expression
	evaluation *hclEvaluation
	use        hclValueUse
	// expressions is the number in this part, without those in parts of it that are counted separately
	expressions int
}

func (c *countedHclExpression) Value(ctx *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	if c.evaluation.isRefused {
		return c.refuse()
	}
	value, diags := c.Expression.Value(ctx)
	if c.evaluation.isRefused {
		return c.refuse()
	}
	// parts of the value may have been discarded, so its size is not enough
	c.evaluation.spend(c.expressions)
	if diags.HasErrors() {
		c.evaluation.hasErrors = true
	}
	// errors are slow to create, and are copied at each level
	c.evaluation.spend(10 * len(diags))
	if c.use == hclArithmetic && value.Type() == cty.String && value.IsKnown() && !value.IsNull() {
		if number, err := cty.ParseNumberVal(value.AsString()); err == nil {
			c.evaluation.measure(number)
		}
	}
	before := c.evaluation.remaining
	depth := c.evaluation.measure(value)
	if c.use == hclCopied && depth > 1 {
		size := before - c.evaluation.remaining
		if size > c.evaluation.remaining/depth {
			c.evaluation.isRefused = true
		} else {
			c.evaluation.spend(size * (depth - 1))
		}
	}
	if c.evaluation.isRefused {
		return c.refuse()
	}
	return value, diags
}

func (c *countedHclExpression) refuse() (cty.Value, hcl.Diagnostics) {
	return cty.DynamicVal, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Too much work to evaluate"}}
}

func (e *hclEvaluation) spend(amount int) {
	e.remaining -= amount
	if e.remaining < 0 {
		e.isRefused = true
	}
}

// measure spends the size of a value, and returns its depth. Values can share their parts, so a value can be far larger
// than the memory it uses until it is copied.
func (e *hclEvaluation) measure(value cty.Value) int {
	e.spend(1)
	if e.isRefused {
		return 1
	}
	valueType := value.Type()
	switch {
	case !value.IsKnown() || value.IsNull():
		return e.measureType(valueType)
	case valueType == cty.String:
		e.spend(len(value.AsString()) / 32)
	case valueType == cty.Number:
		number := value.AsBigFloat()
		if isHugeHclNumber(number) {
			e.isRefused = true
			return 1
		}
		e.spend(int(math.Abs(float64(number.MantExp(nil)))) / 100)
	case value.CanIterateElements():
		depth := 0
		for it := value.ElementIterator(); it.Next() && !e.isRefused; {
			key, element := it.Element()
			if key.Type() == cty.String && key.IsKnown() {
				e.spend(len(key.AsString()) / 32)
			}
			depth = max(depth, e.measure(element))
		}
		return depth + 1
	}
	return 1
}

func (e *hclEvaluation) measureType(valueType cty.Type) int {
	e.spend(1)
	depth := 0
	if e.isRefused {
		return 1
	}
	switch {
	case valueType.IsTupleType():
		for _, elementType := range valueType.TupleElementTypes() {
			depth = max(depth, e.measureType(elementType))
		}
	case valueType.IsObjectType():
		for name, attributeType := range valueType.AttributeTypes() {
			e.spend(len(name) / 32)
			depth = max(depth, e.measureType(attributeType))
		}
	case valueType.IsCollectionType():
		depth = e.measureType(valueType.ElementType())
	}
	return depth + 1
}

func (e *hclEvaluation) count(expr hclsyntax.Expression, use hclValueUse) hclsyntax.Expression {
	if expr == nil {
		return nil
	}
	outer := e.expressions
	e.expressions = 0
	e.countParts(expr)
	counted := &countedHclExpression{Expression: expr, evaluation: e, use: use, expressions: e.expressions}
	e.expressions = outer
	return counted
}

// countParts replaces the parts of an expression that need to be measured. The other parts can't be evaluated more often,
// or be much larger, than the parts around them.
func (e *hclEvaluation) countParts(expr hclsyntax.Expression) {
	e.expressions++
	switch expr := expr.(type) {
	case *hclsyntax.ParenthesesExpr:
		e.countParts(expr.Expression)
	case *hclsyntax.TemplateWrapExpr:
		e.countParts(expr.Wrapped)
	case *hclsyntax.TemplateJoinExpr:
		e.countParts(expr.Tuple)
	case *hclsyntax.ScopeTraversalExpr:
		e.checkIndexes(expr.Traversal)
	case *hclsyntax.RelativeTraversalExpr:
		e.countParts(expr.Source)
		e.checkIndexes(expr.Traversal)
	case *hclsyntax.TupleConsExpr:
		for _, element := range expr.Exprs {
			e.countParts(element)
		}
	case *hclsyntax.ObjectConsExpr:
		for _, item := range expr.Items {
			e.countParts(item.KeyExpr)
			e.countParts(item.ValueExpr)
		}
	case *hclsyntax.ObjectConsKeyExpr:
		// the library needs to see variables, as they can be literal names
		if _, isVariable := expr.Wrapped.(*hclsyntax.ScopeTraversalExpr); !isVariable && hcl.ExprAsKeyword(expr) == "" {
			expr.Wrapped = e.count(expr.Wrapped, hclRead)
		}
	case *hclsyntax.TemplateExpr:
		for i, part := range expr.Parts {
			expr.Parts[i] = e.count(part, hclRead)
		}
	case *hclsyntax.IndexExpr:
		e.countParts(expr.Collection)
		expr.Key = e.count(expr.Key, hclArithmetic)
	case *hclsyntax.UnaryOpExpr:
		expr.Val = e.count(expr.Val, hclArithmetic)
	case *hclsyntax.BinaryOpExpr:
		use := hclArithmetic
		if expr.Op == hclsyntax.OpEqual || expr.Op == hclsyntax.OpNotEqual {
			use = hclCopied
		}
		expr.LHS = e.count(expr.LHS, use)
		expr.RHS = e.count(expr.RHS, use)
	case *hclsyntax.ConditionalExpr:
		expr.Condition = e.count(expr.Condition, hclRead)
		expr.TrueResult = e.count(expr.TrueResult, hclCopied)
		expr.FalseResult = e.count(expr.FalseResult, hclCopied)
	case *hclsyntax.ForExpr:
		expr.CollExpr = e.count(expr.CollExpr, hclRead)
		expr.KeyExpr = e.count(expr.KeyExpr, hclRead)
		expr.ValExpr = e.count(expr.ValExpr, hclRead)
		expr.CondExpr = e.count(expr.CondExpr, hclRead)
	case *hclsyntax.SplatExpr:
		expr.Source = e.count(expr.Source, hclRead)
		expr.Each = e.count(expr.Each, hclRead)
	case *hclsyntax.FunctionCallExpr:
		// functions are never defined, so these are always errors
		e.hasReferences = true
	}
}

// checkIndexes refuses huge literal indexes, as they are converted to text to look up object attributes.
func (e *hclEvaluation) checkIndexes(traversal hcl.Traversal) {
	for _, step := range traversal {
		if index, ok := step.(hcl.TraverseIndex); ok && index.Key.Type() == cty.Number && isHugeHclNumber(index.Key.AsBigFloat()) {
			e.isRefused = true
		}
	}
}
