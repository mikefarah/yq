//go:build !yq_nojson

package yqlib

import (
	"bytes"
	"io"
)

type jsonEncoder struct {
	prefs        JsonPreferences
	indentString string
}

func NewJSONEncoder(prefs JsonPreferences) Encoder {
	var indentString = ""

	for index := 0; index < prefs.Indent; index++ {
		indentString = indentString + " "
	}

	return &jsonEncoder{prefs, indentString}
}

func (je *jsonEncoder) CanHandleAliases() bool {
	return false
}

func (je *jsonEncoder) PrintDocumentSeparator(_ io.Writer) error {
	return nil
}

func (je *jsonEncoder) PrintLeadingContent(_ io.Writer, _ string) error {
	return nil
}

func (je *jsonEncoder) Encode(writer io.Writer, node *CandidateNode) error {
	if err := checkAliasExpansion(node); err != nil {
		return err
	}
	return je.encodeAfterAliasExpansionCheck(writer, node)
}

func (je *jsonEncoder) encodeAfterAliasExpansionCheck(writer io.Writer, node *CandidateNode) error {
	log.Debugf("I need to encode %v", NodeToString(node))
	log.Debugf("kids %v", len(node.Content))

	if node.Kind == ScalarNode && je.prefs.UnwrapScalar {
		return writeString(writer, node.Value+"\n")
	}

	maxDepth, err := ConfiguredSecurityPreferences.effectiveMaxNestingDepth()
	if err != nil {
		return err
	}
	output := new(bytes.Buffer)
	if err := newJSONNodeWriter(output, je.indentString, maxDepth).writeChild(node, 0); err != nil {
		return wrapJSONError(node, err)
	}
	output.WriteByte('\n')
	if je.prefs.ColorsEnabled {
		return colorizeAndPrint(output.Bytes(), writer)
	}
	_, err = writer.Write(output.Bytes())
	return err
}
