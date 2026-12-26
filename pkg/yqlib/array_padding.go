package yqlib

import (
	"fmt"
	"math"
)

// Expressions commonly read an index from many short arrays (e.g. .[].tags[5]), so the
// total for an evaluation is this many times higher than the limit for a single gap.
const evaluationPaddingFactor = 10

// Numeric keys in properties files are often codes rather than positions (e.g. errors.40401),
// so allow for a few of those. Printing a file that uses the whole total takes about 425 MB.
const propertiesPaddingFactor = 2

// arrayPaddingBudget tracks the null elements added to fill gaps in arrays, so that
// many gaps cannot add up to a huge document.
type arrayPaddingBudget struct {
	used int
	// total allowed, as a multiple of the limit for a single gap
	limitFactor int
	// shared by everything decoded from within an expression (e.g. from_props, load_props)
	embeddedDecoding *arrayPaddingBudget
	// set while reads past the end of an array do not add their padding straight away
	deferred *deferredArrayPadding
}

func newEvaluationArrayPaddingBudget() *arrayPaddingBudget {
	return &arrayPaddingBudget{
		limitFactor:      evaluationPaddingFactor,
		embeddedDecoding: newPropertiesArrayPaddingBudget(),
	}
}

func newDecodingArrayPaddingBudget() *arrayPaddingBudget {
	return &arrayPaddingBudget{limitFactor: 1}
}

func newPropertiesArrayPaddingBudget() *arrayPaddingBudget {
	return &arrayPaddingBudget{limitFactor: propertiesPaddingFactor}
}

func (b *arrayPaddingBudget) totalLimit(limit int) int {
	if limit > math.MaxInt/b.limitFactor {
		return math.MaxInt
	}
	return limit * b.limitFactor
}

// arrayPaddingDecoder is implemented by decoders that can pad arrays and be used within an expression.
type arrayPaddingDecoder interface {
	// shareArrayPadding makes subsequent calls to Init use the given budget, rather
	// than a new one per file. Use nil to go back to a new one per file.
	shareArrayPadding(budget *arrayPaddingBudget)
}

func shareArrayPaddingWithDecoder(context Context, decoder Decoder) {
	paddingDecoder, ok := decoder.(arrayPaddingDecoder)
	if !ok {
		return
	}
	if context.arrayPadding == nil {
		paddingDecoder.shareArrayPadding(nil)
		return
	}
	paddingDecoder.shareArrayPadding(context.arrayPadding.embeddedDecoding)
}

type arrayPaddingLimitError struct {
	index       int
	padding     int
	alreadyUsed int
	limit       int
}

func (e *arrayPaddingLimitError) Error() string {
	alreadyUsed := ""
	limitName := "limit"
	if e.alreadyUsed > 0 {
		alreadyUsed = fmt.Sprintf(" on top of the %d already added", e.alreadyUsed)
		limitName = "total limit"
	}
	return fmt.Sprintf("cannot create array index %d: it requires %d padding elements%s, exceeding the %s of %d; use --max-array-padding-nodes=-1 to disable the limit (unsafe for untrusted input)", e.index, e.padding, alreadyUsed, limitName, e.limit)
}

// checkArrayPadding must be called before growing an array to reach index. Only the
// null elements needed to fill the gap count, so appending to an array is free.
func checkArrayPadding(context Context, index int, contentLength int) error {
	padding := index - contentLength
	if padding <= 0 {
		return nil
	}

	limit := ConfiguredSecurityPreferences.EffectiveMaxArrayPaddingNodes()
	if limit < -1 {
		return fmt.Errorf("array padding limit must be -1 or greater")
	}
	if limit == -1 {
		return nil
	}

	if padding > limit {
		return &arrayPaddingLimitError{index: index, padding: padding, limit: limit}
	}

	budget := context.arrayPadding
	if budget == nil {
		return nil
	}
	totalLimit := budget.totalLimit(limit)
	if padding > totalLimit-budget.used {
		return &arrayPaddingLimitError{index: index, padding: padding, alreadyUsed: budget.used, limit: totalLimit}
	}
	budget.used += padding
	return nil
}
