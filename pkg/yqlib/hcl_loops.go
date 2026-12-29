//go:build !yq_nohcl

package yqlib

import (
	"fmt"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// hclLoopLimit counts the iterations of all loops in a file.
type hclLoopLimit struct {
	max   int
	count int
	err   error
}

// hclLoopSource is the collection that a loop iterates over. A loop evaluates it once, before its first iteration, so
// all iterations are counted up front, and a loop that would exceed the limit never starts.
type hclLoopSource struct {
	hclsyntax.Expression
	limit *hclLoopLimit
	line  int
}

// limitHclLoops wraps the collection of every for and splat expression in the body.
func limitHclLoops(body *hclsyntax.Body, maxIterations int) *hclLoopLimit {
	limit := &hclLoopLimit{max: maxIterations}
	if maxIterations == unlimitedHclLoopIterations {
		return limit
	}
	var sources []*hclsyntax.Expression
	_ = hclsyntax.VisitAll(body, func(node hclsyntax.Node) hcl.Diagnostics {
		switch loop := node.(type) {
		case *hclsyntax.ForExpr:
			sources = append(sources, &loop.CollExpr)
		case *hclsyntax.SplatExpr:
			sources = append(sources, &loop.Source)
		}
		return nil
	})
	// VisitAll does not visit the expression inside a wrapper, so only wrap once all loops have been found
	for _, source := range sources {
		*source = &hclLoopSource{*source, limit, (*source).Range().Start.Line}
	}
	return limit
}

func (s *hclLoopSource) Value(ctx *hcl.EvalContext) (cty.Value, hcl.Diagnostics) {
	if s.limit.err == nil {
		value, diags := s.Expression.Value(ctx)
		iterations := 1 // splats also accept a single value, and conditions are evaluated even without elements
		// after an error, splats also go over the types in a tuple with an unknown value
		if value.Type().IsTupleType() || (value.IsKnown() && !value.IsNull() && value.CanIterateElements()) {
			iterations = max(iterations, value.LengthInt())
		}
		s.limit.count += iterations
		if s.limit.count <= s.limit.max {
			return value, diags
		}
		if s.limit.err == nil {
			s.limit.err = fmt.Errorf("HCL loop on line %d exceeds the limit of %d loop iterations in a file; use --max-hcl-loop-iterations=-1 to disable the limit (unsafe for untrusted input)", s.line, s.limit.max)
		}
	}
	return cty.DynamicVal, hcl.Diagnostics{{Severity: hcl.DiagError, Summary: "Too many loop iterations"}}
}
