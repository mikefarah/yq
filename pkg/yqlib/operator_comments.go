package yqlib

import (
	"bufio"
	"bytes"
	"container/list"
	"regexp"
	"strings"
)

type commentOpPreferences struct {
	LineComment bool
	HeadComment bool
	FootComment bool
}

// YAML can attach a map entry's foot comment to its key. Resolve the targets
// before writing so that newly added comments cannot affect later matches.
func (p commentOpPreferences) footCommentTargets(nodes *list.List) map[*CandidateNode]*CandidateNode {
	if !p.FootComment || p.LineComment { // Keep the combined comments operator node-specific.
		return nil
	}
	targets := make(map[*CandidateNode]*CandidateNode, nodes.Len())
	parents := make(map[*CandidateNode]bool)
	for el := nodes.Front(); el != nil; el = el.Next() {
		node := el.Value.(*CandidateNode)
		targets[node] = node
		if node.FootComment == "" && node.Key != nil && node.Key.FootComment != "" &&
			node.Parent != nil && node.Parent.Kind == MappingNode {
			parents[node.Parent] = true
		}
	}

	// Check each map once. Computed results can share a path with a map
	// value, but only the value itself should access the key's comment.
	for parent := range parents {
		for i := 1; i < len(parent.Content); i += 2 {
			key, value := parent.Content[i-1], parent.Content[i]
			if targets[value] == nil || value.FootComment != "" || key.FootComment == "" {
				continue
			}
			if targets[key] != nil {
				// Recursive descent with ... already visits the key.
				targets[value] = nil
			} else {
				targets[value] = key
			}
		}
	}
	return targets
}

func (p commentOpPreferences) readFootCommentTargets(context Context) map[*CandidateNode]*CandidateNode {
	if group := context.inputSelection; p.FootComment && group != nil && context.MatchingNodes.Len() == 1 {
		if group.footComments == nil {
			group.footComments = p.footCommentTargets(group.nodes)
		}
		node := context.MatchingNodes.Front().Value.(*CandidateNode)
		if _, selected := group.footComments[node]; selected {
			return group.footComments
		}
	}
	return p.footCommentTargets(context.MatchingNodes)
}

func structuralLeadingContent(content string) string {
	var preserved strings.Builder
	for _, line := range strings.SplitAfter(content, "\n") {
		if strings.TrimSpace(line) == "$yqDocSeparator$" || yamlDirectiveLineRe.MatchString(line) {
			preserved.WriteString(line)
		}
	}
	return preserved.String()
}

func assignCommentsOperator(d *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {

	log.Debugf("AssignComments operator!")

	lhs, err := d.GetMatchingNodes(context.WritableClone(), expressionNode.LHS)

	if err != nil {
		return Context{}, err
	}

	preferences := expressionNode.Operation.Preferences.(commentOpPreferences)

	comment := ""
	if !expressionNode.Operation.UpdateAssign {
		rhs, err := d.GetMatchingNodes(context.ReadOnlyClone(), expressionNode.RHS)
		if err != nil {
			return Context{}, err
		}

		if rhs.MatchingNodes.Front() != nil {
			comment = rhs.MatchingNodes.Front().Value.(*CandidateNode).Value
		}
	}

	log.Debugf("AssignComments comment is %v", comment)

	targets := preferences.footCommentTargets(lhs.MatchingNodes)
	selection := &nodeSelection{nodes: lhs.MatchingNodes, footComments: targets}
	for el := lhs.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		target := candidate
		if targets != nil {
			target = targets[candidate]
			if target == nil {
				continue
			}
		}

		log.Debugf("AssignComments lhs %v", NodeToString(candidate))

		if expressionNode.Operation.UpdateAssign {
			rhsContext := context.SingleReadonlyChildContext(candidate)
			if targets != nil {
				rhsContext.inputSelection = selection
			}
			rhs, err := d.GetMatchingNodes(rhsContext, expressionNode.RHS)
			if err != nil {
				return Context{}, err
			}

			if rhs.MatchingNodes.Front() != nil {
				comment = rhs.MatchingNodes.Front().Value.(*CandidateNode).Value
			}
		}

		log.Debugf("Setting comment of : %v", candidate.GetKey())
		if preferences.LineComment {
			log.Debugf("Setting line comment of : %v to %v", candidate.GetKey(), comment)
			candidate.LineComment = comment
		}
		if preferences.HeadComment {
			candidate.HeadComment = comment
			candidate.LeadingContent = structuralLeadingContent(candidate.LeadingContent)
		}
		if preferences.FootComment {
			target.FootComment = comment
		}

	}
	return context, nil
}

func getCommentsOperator(_ *dataTreeNavigator, context Context, expressionNode *ExpressionNode) (Context, error) {
	preferences := expressionNode.Operation.Preferences.(commentOpPreferences)
	var startCommentCharacterRegExp = regexp.MustCompile(`^# `)
	var subsequentCommentCharacterRegExp = regexp.MustCompile(`\n# `)

	log.Debugf("GetComments operator!")
	var results = list.New()

	yamlPrefs := ConfiguredYamlPreferences.Copy()
	yamlPrefs.PrintDocSeparators = false
	yamlPrefs.UnwrapScalar = false
	yamlPrefs.ColorsEnabled = false

	targets := preferences.readFootCommentTargets(context)
	for el := context.MatchingNodes.Front(); el != nil; el = el.Next() {
		candidate := el.Value.(*CandidateNode)
		comment := ""
		if preferences.LineComment {
			log.Debugf("Reading line comment of : %v to %v", candidate.GetKey(), candidate.LineComment)
			comment = candidate.LineComment
		} else if preferences.HeadComment && candidate.LeadingContent != "" {
			var chompRegexp = regexp.MustCompile(`\n$`)
			var output bytes.Buffer
			var writer = bufio.NewWriter(&output)
			var encoder = NewYamlEncoder(yamlPrefs)
			if err := encoder.PrintLeadingContent(writer, candidate.LeadingContent); err != nil {
				return Context{}, err
			}
			if err := writer.Flush(); err != nil {
				return Context{}, err
			}
			comment = output.String()
			comment = chompRegexp.ReplaceAllString(comment, "")
		} else if preferences.HeadComment {
			comment = candidate.HeadComment
		} else if preferences.FootComment {
			if target := targets[candidate]; target != nil {
				comment = target.FootComment
			}
		}
		comment = startCommentCharacterRegExp.ReplaceAllString(comment, "")
		comment = subsequentCommentCharacterRegExp.ReplaceAllString(comment, "\n")

		result := candidate.CreateReplacement(ScalarNode, "!!str", comment)
		if candidate.IsMapKey {
			result.IsMapKey = false
			result.Key = candidate
		}
		results.PushBack(result)
	}
	return context.ChildContext(results), nil
}
