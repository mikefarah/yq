//go:build !yq_nohcl

package yqlib

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

const (
	// maxHclNumberExponent is the largest binary exponent of a literal number that is written out, about 1,000 digits.
	maxHclNumberExponent = 3_322
	// hclFreeWork is allowed for each expression, and hclFreeWorkPerByte for each byte of it, so that files with many
	// short expressions or long flat ones are always evaluated.
	hclFreeWork        = 500
	hclFreeWorkPerByte = 10
	// hclOutputWork is the work for each value of a result, as nodes use much more memory than values.
	hclOutputWork = 8
	hclErrorWork  = 10
	// hclObjectWork is the work to create an object, beyond that for its values.
	hclObjectWork = 5
	// hclIterationWork is the work for each element in a for expression, mostly to create its variables.
	hclIterationWork = 3
	// hclTemplateWork is the work to create a string, beyond that for its parts.
	hclTemplateWork = 4
)

var hclIntegerRegex = regexp.MustCompile(`^-?[0-9]+$`)

// hclEvaluator evaluates constant expressions. Nested for expressions multiply the size of their collections, so without
// a limit a few hundred bytes could use all of the available memory.
type hclEvaluator struct {
	limit int
	// remaining is shared by all expressions in a file, for work beyond what the length of each expression allows
	remaining int64
}

func newHclEvaluator(maxEvaluationSize int) *hclEvaluator {
	if maxEvaluationSize == 0 {
		maxEvaluationSize = DefaultMaxHclEvaluationSize
	}
	return &hclEvaluator{limit: maxEvaluationSize, remaining: int64(maxEvaluationSize)}
}

// hclLiteralNumber returns the literal for a number, and whether it is negated.
func hclLiteralNumber(expr hclsyntax.Expression) (literal *hclsyntax.LiteralValueExpr, isNegated bool, ok bool) {
	if negation, isUnary := expr.(*hclsyntax.UnaryOpExpr); isUnary && negation.Op == hclsyntax.OpNegate {
		isNegated = true
		expr = negation.Val
	}
	literal, ok = expr.(*hclsyntax.LiteralValueExpr)
	return literal, isNegated, ok && literal.Val.Type() == cty.Number && !literal.Val.IsNull()
}

func isHugeHclNumber(number *big.Float) bool {
	exponent := hclNumberExponent(number)
	return max(exponent, -exponent) > maxHclNumberExponent
}

// hugeNumberNode keeps the source of literal numbers that are too long to write out, with an optional minus sign.
func (e *hclEvaluator) hugeNumberNode(expr hclsyntax.Expression, src []byte) *CandidateNode {
	literal, isNegated, ok := hclLiteralNumber(expr)
	if !ok || e.limit < 0 || !isHugeHclNumber(literal.Val.AsBigFloat()) {
		return nil
	}
	r := literal.Range()
	if !r.CanSliceBytes(src) {
		return nil
	}
	source := string(r.SliceBytes(src))
	if isNegated {
		source = "-" + source
	}
	if hclIntegerRegex.MatchString(source) {
		return createScalarNode(0, source)
	}
	return createScalarNode(0.0, source)
}

func hclNumberExponent(number *big.Float) int64 {
	return int64(number.MantExp(nil))
}

// evaluate returns false when the expression has no constant value, and an error when it takes too much work to find
// out. It changes the expression, but not its range.
func (e *hclEvaluator) evaluate(expr hclsyntax.Expression) (cty.Value, bool, error) {
	if e.limit < 0 {
		value, diags := expr.Value(nil)
		return value, !diags.HasErrors(), nil
	}

	if key, ok := expr.(*hclsyntax.ObjectConsKeyExpr); ok && hcl.ExprAsKeyword(key) == "" {
		if _, isVariable := key.Wrapped.(*hclsyntax.ScopeTraversalExpr); !isVariable {
			// nodes keep the type of the key, unlike objects that are evaluated
			expr = key.Wrapped
		}
	}
	// plain data never uses up the limit
	plain := expr
	for {
		parentheses, ok := plain.(*hclsyntax.ParenthesesExpr)
		if !ok {
			break
		}
		plain = parentheses.Expression
	}
	if literal, isNegated, ok := hclLiteralNumber(plain); ok && !isHugeHclNumber(literal.Val.AsBigFloat()) {
		if isNegated {
			return literal.Val.Negate(), true, nil
		}
		return literal.Val, true, nil
	}

	r := expr.Range()
	free := hclFreeWork + hclFreeWorkPerByte*int64(r.End.Byte-r.Start.Byte)
	evaluation := &hclEvaluation{bindings: map[string][]int64{}, remaining: free}
	counted := evaluation.count(expr, hclOutput)
	if evaluation.alwaysFails(counted) {
		return cty.NilVal, false, nil
	}

	evaluation.remaining = free + min(e.remaining, math.MaxInt64-free)
	value, stop := evaluation.run(counted)
	e.remaining = min(e.remaining, evaluation.remaining)
	if stop == hclTooMuchWork {
		return cty.NilVal, false, fmt.Errorf("evaluating the HCL expression on line %d exceeds the limit of %d; use --max-hcl-evaluation-size=-1 to disable the limit (unsafe for untrusted input)", r.Start.Line, e.limit)
	}
	return value, stop == hclCompleted, nil
}

// hclStop is why an evaluation ended. Evaluations are stopped early using a panic, which run recovers from.
type hclStop int

const (
	hclCompleted hclStop = iota
	hclFailed
	hclTooMuchWork
)

// hclEvaluation measures the work done to evaluate one expression, in units that each take very roughly 0.1µs.
type hclEvaluation struct {
	remaining int64
	// optionalDepth is above zero in parts of an expression where errors can be ignored
	optionalDepth int
	// work is found so far in the part being counted
	work int64
	// loopDepth and bindings are the for expressions around the part being counted, and the variables they set
	loopDepth int64
	bindings  map[string][]int64
	// nestedWork is the number of elements in each list and object, multiplied by the size of those elements
	nestedWork float64
}

func (e *hclEvaluation) run(expr hclsyntax.Expression) (value cty.Value, stop hclStop) {
	defer func() {
		if reason := recover(); reason != nil {
			var isStop bool
			if stop, isStop = reason.(hclStop); !isStop {
				panic(reason)
			}
		}
	}()
	e.optionalDepth = 0
	value, _ = expr.Value(nil)
	return value, hclCompleted
}

func (e *hclEvaluation) spend(amount int64) {
	if amount > e.remaining {
		e.remaining = 0
		panic(hclTooMuchWork)
	}
	e.remaining -= amount
}

type hclValueUse int

const (
	hclRead hclValueUse = iota
	// hclOutput is converted to nodes
	hclOutput
	// hclText is converted to text
	hclText
	// hclKey is converted to text to look up or set an attribute
	hclKey
	// hclCondition converts strings to booleans
	hclCondition
	// hclCompared values are processed again at each level of nesting
	hclCompared
	// hclOperand converts strings to numbers
	hclOperand
	// hclAligned numbers are also shifted to have the same exponent
	hclAligned
)

// countedHclExpression replaces a part of an expression that can be evaluated repeatedly, or that can have a large value.
type countedHclExpression struct {
	hclsyntax.Expression
	evaluation *hclEvaluation
	use        hclValueUse
	// isOptional is set if errors in this part can be ignored, e.g. in the unused branch of a conditional
	isOptional bool
	// other is the first result of a conditional, for the second one
	other *countedHclExpression
	// value, size and depth are from the last time this part was evaluated
	value      cty.Value
	size       int64
	depth      int64
	nestedWork float64
	// work is what this part takes each time, without those parts of it that are counted separately
	work int64
}

func (c *countedHclExpression) Value(ctx *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	e := c.evaluation
	if c.isOptional {
		e.optionalDepth++
	}
	// parts of the value may be discarded, so its size is not enough
	e.spend(c.work)
	value, diags := c.Expression.Value(ctx)
	if diags.HasErrors() && e.optionalDepth == 0 {
		panic(hclFailed)
	}
	// errors are slow to create, and are copied at each level
	e.spend(hclErrorWork * int64(len(diags)))

	if c.use == hclText || c.use == hclKey {
		value = convertHclInteger(value)
	}
	before := e.remaining
	c.value = value
	e.nestedWork = 0
	c.depth = e.measure(value)
	c.size = before - e.remaining
	c.nestedWork = e.nestedWork
	switch c.use {
	case hclOutput:
		e.spend((hclOutputWork - 1) * c.size)
		e.measureText(value, true)
	case hclText, hclCondition:
		e.measureText(value, false)
	case hclKey:
		e.measureText(value, false)
		if value.Type() == cty.String && value.IsKnown() && !value.IsNull() {
			e.spend(hclNameWork(value.AsString()))
		}
	case hclCompared:
		// the values of all parts are compared again at each level
		e.spend(hclWork(4 * float64(c.size) * float64(c.depth)))
	case hclOperand, hclAligned:
		e.measureOperand(value, c.use == hclAligned)
	}
	if c.other != nil {
		e.measureUnified(c.other, c)
	}
	if c.isOptional {
		e.optionalDepth--
	}
	return value, diags
}

// convertHclInteger converts small integers to the same text as the library, which takes about a hundred times as long.
func convertHclInteger(value cty.Value) cty.Value {
	if value.Type() != cty.Number || !value.IsKnown() || value.IsNull() {
		return value
	}
	number := value.AsBigFloat()
	integer, accuracy := number.Int64()
	if accuracy != big.Exact || (integer == 0 && number.Signbit()) {
		return value
	}
	return cty.StringVal(strconv.FormatInt(integer, 10))
}

// measureUnified spends the work to convert the results of a conditional to the same type.
func (e *hclEvaluation) measureUnified(first, second *countedHclExpression) {
	firstType, secondType := first.value.Type(), second.value.Type()
	if firstType == cty.DynamicPseudoType || secondType == cty.DynamicPseudoType {
		// nulls and errors have no type
		return
	}
	// the types of all parts are compared again at each level
	e.spend(hclWork(float64(max(first.size, second.size)) * float64(max(first.depth, second.depth)) / 2))
	if !firstType.Equals(secondType) {
		e.spend(hclUnifyWork(first, second))
		e.measureText(first.value, false)
		e.measureText(second.value, false)
	}
}

// hclUnifyWork is the work to find a common type for two values, based on measurements. The library compares the types of
// every two elements in a list, and the number of times that it looks at each part can double with every level.
func hclUnifyWork(first, second *countedHclExpression) int64 {
	smallest, largest := float64(min(first.size, second.size)), float64(max(first.size, second.size))
	depth := float64(min(first.depth, second.depth))
	return hclWork((first.nestedWork+second.nestedWork)/12 + largest*min(4*math.Pow(2, depth), smallest*depth/5))
}

// hclNameWork is the work to look up or set an attribute, as the library normalises its name about four times.
func hclNameWork(name string) int64 {
	return int64(len(name))/16 + 4*hclNormaliseWork(name)
}

// hclNormaliseWork is the work to normalise text, which is only slow if it isn't ASCII.
func hclNormaliseWork(text string) int64 {
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			return int64(len(text)) / 2
		}
	}
	return int64(len(text)) / 128
}

func hclWork(amount float64) int64 {
	return int64(min(amount, 1<<50))
}

// measure spends the size of a value, and returns its depth. Values can share their parts, so a value can be far larger
// than the memory it uses until it is copied.
func (e *hclEvaluation) measure(value cty.Value) int64 {
	e.spend(1)
	valueType := value.Type()
	switch {
	case !value.IsKnown() || value.IsNull():
		return e.measureType(valueType)
	case valueType == cty.String:
		e.spend(int64(len(value.AsString())) / 32)
	case value.CanIterateElements():
		depth := int64(0)
		before := e.remaining
		for it := value.ElementIterator(); it.Next(); {
			key, element := it.Element()
			if key.Type() == cty.String && key.IsKnown() {
				e.spend(1 + int64(len(key.AsString()))/32 + hclNormaliseWork(key.AsString()))
			}
			depth = max(depth, e.measure(element))
		}
		e.nestedWork += float64(value.LengthInt()) * float64(before-e.remaining)
		return depth + 1
	}
	return 1
}

func (e *hclEvaluation) measureType(valueType cty.Type) int64 {
	e.spend(1)
	depth := int64(0)
	switch {
	case valueType.IsTupleType():
		for _, elementType := range valueType.TupleElementTypes() {
			depth = max(depth, e.measureType(elementType))
		}
	case valueType.IsObjectType():
		for name, attributeType := range valueType.AttributeTypes() {
			e.spend(int64(len(name)) / 32)
			depth = max(depth, e.measureType(attributeType))
		}
	case valueType.IsCollectionType():
		depth = e.measureType(valueType.ElementType())
	}
	return depth + 1
}

// measureText spends the work to convert the numbers in a value to text, and to normalise its strings.
func (e *hclEvaluation) measureText(value cty.Value, isOutput bool) {
	switch {
	case !value.IsKnown() || value.IsNull():
	case value.Type() == cty.Number:
		e.spend(hclNumberTextWork(value.AsBigFloat(), isOutput))
	case value.Type() == cty.String:
		if !isOutput {
			e.spend(hclNormaliseWork(value.AsString()))
		}
	case value.CanIterateElements():
		for it := value.ElementIterator(); it.Next(); {
			_, element := it.Element()
			e.measureText(element, isOutput)
		}
	}
}

// measureOperand spends the work to parse a string as a number, and to shift numbers with very different exponents.
func (e *hclEvaluation) measureOperand(value cty.Value, isAligned bool) {
	if !value.IsKnown() || value.IsNull() {
		return
	}
	if value.Type() == cty.String {
		length := float64(len(value.AsString()))
		e.spend(hclWork(length * length / 100_000))
		if !isAligned {
			return
		}
		number, err := cty.ParseNumberVal(value.AsString())
		if err != nil {
			return
		}
		value = number
	}
	if value.Type() == cty.Number && isAligned {
		exponent := hclNumberExponent(value.AsBigFloat())
		e.spend(max(exponent, -exponent) / 64)
	}
}

// hclNumberTextWork is the work to write all of the digits of a number, based on measurements. Shifting a number to its
// smallest digit is much slower than writing it, but integers in the output don't need that.
func hclNumberTextWork(number *big.Float, isOutput bool) int64 {
	exponent := float64(hclNumberExponent(number))
	work := 0.0
	if size := math.Abs(exponent); size > 64 {
		work = size/4 + size*size/1_500_000
	}
	if smallest := float64(number.Prec()) - exponent; smallest > 0 && (!isOutput || !number.IsInt()) {
		work += smallest * smallest / 1_250
	}
	return hclWork(work)
}

// failingHclExpression replaces variables and functions that don't exist. The library would search every for expression
// around them, and compare the name with that of every variable to suggest a similar one.
type failingHclExpression struct {
	hclsyntax.Expression
}

func (f *failingHclExpression) Value(_ *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	return cty.DynamicVal, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Unknown variable or function"}}
}

func (e *hclEvaluation) count(expr hclsyntax.Expression, use hclValueUse) *countedHclExpression {
	return e.countWithWork(expr, use, 0)
}

// countWithWork adds work that is needed every time the expression is evaluated.
func (e *hclEvaluation) countWithWork(expr hclsyntax.Expression, use hclValueUse, work int64) *countedHclExpression {
	outer := e.work
	e.work = work
	expr = e.countParts(expr)
	counted := &countedHclExpression{Expression: expr, evaluation: e, use: use, work: e.work}
	e.work = outer
	return counted
}

func (e *hclEvaluation) countOptional(expr hclsyntax.Expression, use hclValueUse) *countedHclExpression {
	counted := e.count(expr, use)
	counted.isOptional = true
	return counted
}

// countParts replaces the parts of an expression that need to be measured. The other parts can't be evaluated more often,
// or be much larger, than the parts around them.
func (e *hclEvaluation) countParts(expr hclsyntax.Expression) hclsyntax.Expression {
	e.work++
	switch expr := expr.(type) {
	case *hclsyntax.ParenthesesExpr:
		expr.Expression = e.countParts(expr.Expression)
	case *hclsyntax.TemplateWrapExpr:
		expr.Wrapped = e.countParts(expr.Wrapped)
	case *hclsyntax.TemplateJoinExpr:
		expr.Tuple = e.count(expr.Tuple, hclText)
	case *hclsyntax.FunctionCallExpr:
		return &failingHclExpression{expr}
	case *hclsyntax.ScopeTraversalExpr:
		depths := e.bindings[expr.Traversal.RootName()]
		if len(depths) == 0 {
			return &failingHclExpression{expr}
		}
		// variables are searched for in each for expression, starting with the innermost
		e.work += (e.loopDepth - depths[len(depths)-1]) * (1 + int64(len(expr.Traversal.RootName()))/1024)
		e.countTraversal(expr.Traversal)
	case *hclsyntax.RelativeTraversalExpr:
		expr.Source = e.countParts(expr.Source)
		e.countTraversal(expr.Traversal)
	case *hclsyntax.TupleConsExpr:
		for i, element := range expr.Exprs {
			expr.Exprs[i] = e.countParts(element)
		}
	case *hclsyntax.ObjectConsExpr:
		e.work += hclObjectWork
		for i, item := range expr.Items {
			expr.Items[i].KeyExpr = e.countParts(item.KeyExpr)
			expr.Items[i].ValueExpr = e.countParts(item.ValueExpr)
		}
	case *hclsyntax.ObjectConsKeyExpr:
		e.countKey(expr)
	case *hclsyntax.TemplateExpr:
		e.work += hclTemplateWork
		for i, part := range expr.Parts {
			expr.Parts[i] = e.count(part, hclText)
		}
	case *hclsyntax.IndexExpr:
		expr.Collection = e.countParts(expr.Collection)
		expr.Key = e.count(e.count(expr.Key, hclKey), hclOperand)
	case *hclsyntax.UnaryOpExpr:
		use := hclOperand
		if expr.Op == hclsyntax.OpLogicalNot {
			use = hclCondition
		}
		expr.Val = e.count(expr.Val, use)
	case *hclsyntax.BinaryOpExpr:
		e.countBinary(expr)
	case *hclsyntax.ConditionalExpr:
		expr.Condition = e.count(expr.Condition, hclCondition)
		trueResult, falseResult := e.countOptional(expr.TrueResult, hclRead), e.countOptional(expr.FalseResult, hclRead)
		falseResult.other = trueResult
		expr.TrueResult, expr.FalseResult = trueResult, falseResult
	case *hclsyntax.ForExpr:
		e.countFor(expr)
	case *hclsyntax.SplatExpr:
		expr.Source = e.count(expr.Source, hclRead)
		expr.Each = e.count(expr.Each, hclRead)
	}
	return expr
}

func (e *hclEvaluation) countKey(expr *hclsyntax.ObjectConsKeyExpr) {
	if name := hcl.ExprAsKeyword(expr); name != "" {
		e.work += hclNameWork(name)
		return
	}
	// the library needs to see variables, as it refuses names with several parts
	if _, isVariable := expr.Wrapped.(*hclsyntax.ScopeTraversalExpr); !isVariable {
		expr.Wrapped = e.count(expr.Wrapped, hclKey)
	}
}

func (e *hclEvaluation) countBinary(expr *hclsyntax.BinaryOpExpr) {
	if expr.Op.ShortCircuit != nil {
		expr.LHS = e.countOptional(expr.LHS, hclCondition)
		expr.RHS = e.countOptional(expr.RHS, hclCondition)
		return
	}
	use := hclOperand
	switch expr.Op {
	case hclsyntax.OpEqual, hclsyntax.OpNotEqual:
		use = hclCompared
	case hclsyntax.OpAdd, hclsyntax.OpSubtract, hclsyntax.OpModulo:
		use = hclAligned
	}
	expr.LHS = e.count(expr.LHS, use)
	expr.RHS = e.count(expr.RHS, use)
}

func (e *hclEvaluation) countFor(expr *hclsyntax.ForExpr) {
	expr.CollExpr = e.count(expr.CollExpr, hclRead)

	e.loopDepth++
	names := []string{expr.KeyVar, expr.ValVar}
	for _, name := range names {
		e.bindings[name] = append(e.bindings[name], e.loopDepth)
	}
	// this is added to the part that is evaluated first for each element
	work := hclIterationWork + int64(len(expr.KeyVar)+len(expr.ValVar))/1024
	if expr.CondExpr != nil {
		expr.CondExpr = e.countWithWork(expr.CondExpr, hclCondition, work)
		work = 0
	}
	if expr.KeyExpr != nil {
		e.work += hclObjectWork
		expr.KeyExpr = e.countWithWork(expr.KeyExpr, hclKey, work)
		work = 0
	}
	expr.ValExpr = e.countWithWork(expr.ValExpr, hclRead, work)
	for _, name := range names {
		e.bindings[name] = e.bindings[name][:len(e.bindings[name])-1]
	}
	e.loopDepth--
}

func (e *hclEvaluation) countTraversal(traversal hcl.Traversal) {
	for i, step := range traversal {
		switch step := step.(type) {
		case hcl.TraverseAttr:
			e.work += 1 + hclNameWork(step.Name)
		case hcl.TraverseIndex:
			e.work++
			// numbers are converted to text to look up object attributes
			step.Key = convertHclInteger(step.Key)
			traversal[i] = step
			switch {
			case !step.Key.IsKnown() || step.Key.IsNull():
			case step.Key.Type() == cty.String:
				e.work += hclNameWork(step.Key.AsString())
			case step.Key.Type() == cty.Number:
				e.work += hclNumberTextWork(step.Key.AsBigFloat(), false)
			}
		}
	}
}

// alwaysFails is true for counted expressions that certainly need the value of a variable or a function, so that they
// are not evaluated only to find that out, and don't reach the limit first.
func (e *hclEvaluation) alwaysFails(expr hclsyntax.Expression) bool {
	switch expr := expr.(type) {
	case *countedHclExpression:
		return e.alwaysFails(expr.Expression)
	case *hclsyntax.ParenthesesExpr:
		return e.alwaysFails(expr.Expression)
	case *hclsyntax.TemplateWrapExpr:
		return e.alwaysFails(expr.Wrapped)
	case *hclsyntax.TemplateJoinExpr:
		return e.alwaysFails(expr.Tuple)
	case *failingHclExpression:
		return true
	case *hclsyntax.RelativeTraversalExpr:
		return e.alwaysFails(expr.Source)
	case *hclsyntax.TupleConsExpr:
		return e.anyAlwaysFails(expr.Exprs...)
	case *hclsyntax.ObjectConsExpr:
		for _, item := range expr.Items {
			if e.anyAlwaysFails(item.KeyExpr, item.ValueExpr) {
				return true
			}
		}
	case *hclsyntax.ObjectConsKeyExpr:
		_, isVariable := expr.Wrapped.(*hclsyntax.ScopeTraversalExpr)
		return isVariable && hcl.ExprAsKeyword(expr) == "" || e.alwaysFails(expr.Wrapped)
	case *hclsyntax.TemplateExpr:
		return e.anyAlwaysFails(expr.Parts...)
	case *hclsyntax.IndexExpr:
		return e.anyAlwaysFails(expr.Collection, expr.Key)
	case *hclsyntax.UnaryOpExpr:
		return e.alwaysFails(expr.Val)
	case *hclsyntax.BinaryOpExpr:
		if expr.Op.ShortCircuit != nil {
			return e.alwaysFails(expr.LHS) && e.alwaysFails(expr.RHS)
		}
		return e.anyAlwaysFails(expr.LHS, expr.RHS)
	case *hclsyntax.ConditionalExpr:
		return e.conditionalAlwaysFails(expr)
	case *hclsyntax.ForExpr:
		if e.alwaysFails(expr.CollExpr) {
			return true
		}
		if !hasHclElements(expr.CollExpr) {
			return false
		}
		if expr.CondExpr != nil {
			return e.alwaysFails(expr.CondExpr)
		}
		return expr.KeyExpr != nil && e.alwaysFails(expr.KeyExpr) || e.alwaysFails(expr.ValExpr)
	case *hclsyntax.SplatExpr:
		return e.alwaysFails(expr.Source)
	}
	return false
}

func (e *hclEvaluation) anyAlwaysFails(expressions ...hclsyntax.Expression) bool {
	for _, expr := range expressions {
		if e.alwaysFails(expr) {
			return true
		}
	}
	return false
}

func (e *hclEvaluation) conditionalAlwaysFails(expr *hclsyntax.ConditionalExpr) bool {
	if e.alwaysFails(expr.Condition) {
		return true
	}
	trueFails, falseFails := e.alwaysFails(expr.TrueResult), e.alwaysFails(expr.FalseResult)
	if trueFails == falseFails {
		return trueFails
	}
	// conditions using the variables of a for expression can't be evaluated here
	condition, stop := e.run(expr.Condition)
	if stop != hclCompleted || !condition.IsKnown() || condition.IsNull() || condition.Type() != cty.Bool {
		return false
	}
	return condition.True() == trueFails
}

// hasHclElements is true for lists and objects that are written out and not empty.
func hasHclElements(expr hclsyntax.Expression) bool {
	switch expr := expr.(type) {
	case *countedHclExpression:
		return hasHclElements(expr.Expression)
	case *hclsyntax.ParenthesesExpr:
		return hasHclElements(expr.Expression)
	case *hclsyntax.TupleConsExpr:
		return len(expr.Exprs) > 0
	case *hclsyntax.ObjectConsExpr:
		return len(expr.Items) > 0
	}
	return false
}
