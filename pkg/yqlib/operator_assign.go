package yqlib

type assignPreferences struct {
	DontOverWriteAnchor bool
	OnlyWriteNull       bool
	ClobberCustomTags   bool
}

// assignValue updates target from source. If source was typed in the yq command (typedString) and
// replaces HCL code, e.g. .region = "var.other" replacing var.region, it is marked as such, so that
// the encoder can write it as code too.
func assignValue(target *CandidateNode, source *CandidateNode, prefs assignPreferences, typedString bool) {
	replaced := target.RawExpression
	replacesSource := replaced != nil && replaced.matches(target)
	target.UpdateFrom(source, prefs)
	if !replacesSource {
		return
	}
	switch {
	case !typedString:
		if target.RawExpression == nil && target.Tag == "!!str" {
			log.Debugf("treating %q as text, not code: it replaces %v, but came from elsewhere or was computed", target.Value, replaced.Source)
		}
	case !replaced.ReplacedByUser && source.Value == replaced.Value && !replaced.hasEscapes():
		// the same text as in the file, so UpdateFrom kept its code
	case replaced.StringLiteral:
		log.Debugf("treating %q as text, not code: it replaces %v, which was quoted text", target.Value, replaced.Source)
		target.RawExpression = nil
	default:
		target.RawExpression = &RawExpression{Value: source.Value, Style: replaced.Style, Source: replaced.Source, ReplacedByUser: true}
	}
}

func assignUpdateFunc(prefs assignPreferences, typedString bool) crossFunctionCalculation {
	return func(_ *dataTreeNavigator, _ Context, lhs *CandidateNode, rhs *CandidateNode) (*CandidateNode, error) {
		if !prefs.OnlyWriteNull || lhs.Tag == "!!null" {
			assignValue(lhs, rhs, prefs, typedString)
		}
		return lhs, nil
	}
}

// they way *= (multipleAssign) is handled, we set the multiplePrefs
// on the node, not assignPrefs. Long story.
func getAssignPreferences(preferences interface{}) assignPreferences {
	prefs := assignPreferences{}

	switch typedPref := preferences.(type) {
	case assignPreferences:
		prefs = typedPref
	case multiplyPreferences:
		prefs = typedPref.AssignPrefs
	}
	return prefs
}

func assignUpdateOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	lhs, err := d.GetMatchingNodes(context.WritableClone(), expressionNode.LHS)
	if err != nil {
		return Context{}, err
	}

	prefs := getAssignPreferences(expressionNode.Operation.Preferences)

	log.Debugf("assignUpdateOperator prefs: %v", prefs)

	if !expressionNode.Operation.UpdateAssign {
		// this works because we already ran against LHS with an editable context.
		_, err := crossFunction(d, context.ReadOnlyClone(), expressionNode, assignUpdateFunc(prefs, expressionNode.Operation.AssignsTypedString), false)
		return context, err
	}

	//traverse backwards through the context -
	// like delete, we need to run against the children first.
	// (e.g. consider when running with expression '.. |= [.]' - we need
	// to wrap the children first
	for el := lhs.MatchingNodes.Back(); el != nil; el = el.Prev() {
		candidate := el.Value.(*CandidateNode)

		rhs, err := d.GetMatchingNodes(context.SingleChildContext(candidate), expressionNode.RHS)

		if err != nil {
			return Context{}, err
		}

		// grab the first value
		first := rhs.MatchingNodes.Front()

		if first != nil {
			rhsCandidate := first.Value.(*CandidateNode)
			assignValue(candidate, rhsCandidate, prefs, expressionNode.Operation.AssignsTypedString)
		}
	}

	return context, nil
}

// does not update content or values
func assignAttributesOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	log.Debug("getting lhs matching nodes for update")
	lhs, err := d.GetMatchingNodes(context.WritableClone(), expressionNode.LHS)
	if err != nil {
		return Context{}, err
	}
	for el := lhs.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)

		rhs, err := d.GetMatchingNodes(context.SingleReadonlyChildContext(candidate), expressionNode.RHS)

		if err != nil {
			return Context{}, err
		}

		// grab the first value
		first := rhs.MatchingNodes.Front()

		if first != nil {
			prefs := assignPreferences{}
			if expressionNode.Operation.Preferences != nil {
				prefs = expressionNode.Operation.Preferences.(assignPreferences)
			}
			if !prefs.OnlyWriteNull || candidate.Tag == "!!null" {
				candidate.UpdateAttributesFrom(first.Value.(*CandidateNode), prefs)
			}
		}
	}
	return context, nil
}
