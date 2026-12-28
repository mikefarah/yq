package yqlib

import (
	"bufio"
	"bytes"
	"container/list"
	"fmt"
	"io"
	"regexp"
)

type Printer interface {
	PrintResults(matchingNodes *list.List) error
	PrintedAnything() bool
	//e.g. when given a front-matter doc, like jekyll
	SetAppendix(reader io.Reader)
	SetNulSepOutput(nulSepOutput bool)
}

type resultsPrinter struct {
	encoder           Encoder
	printerWriter     PrinterWriter
	firstTimePrinting bool
	previousDocIndex  uint
	previousFileIndex int
	printedMatches    bool
	treeNavigator     DataTreeNavigator
	appendixReader    io.Reader
	nulSepOutput      bool
	sortKeys          bool
	aliasExpansion    *aliasExpansionBudget // when nil, each call to PrintResults has its own
}

func NewPrinter(encoder Encoder, printerWriter PrinterWriter) Printer {
	return newResultsPrinter(encoder, printerWriter)
}

// NewSortKeysPrinter returns a printer that sorts the keys of every map in each result before printing it.
// The results themselves are changed.
func NewSortKeysPrinter(encoder Encoder, printerWriter PrinterWriter) Printer {
	printer := newResultsPrinter(encoder, printerWriter)
	printer.sortKeys = true
	return printer
}

func newResultsPrinter(encoder Encoder, printerWriter PrinterWriter) *resultsPrinter {
	return &resultsPrinter{
		encoder:           encoder,
		printerWriter:     printerWriter,
		firstTimePrinting: true,
		treeNavigator:     NewDataTreeNavigator(),
		nulSepOutput:      false,
	}
}

func (p *resultsPrinter) SetNulSepOutput(nulSepOutput bool) {
	log.Debug("Setting NUL separator output")

	p.nulSepOutput = nulSepOutput
}

func (p *resultsPrinter) SetAppendix(reader io.Reader) {
	p.appendixReader = reader
}

func (p *resultsPrinter) PrintedAnything() bool {
	return p.printedMatches
}

func (p *resultsPrinter) printNode(node *CandidateNode, writer io.Writer, aliasExpansionChecked bool) error {
	p.printedMatches = p.printedMatches || (node.Tag != "!!null" &&
		(node.Tag != "!!bool" || node.Value != "false"))
	if aliasExpansionChecked {
		if encoder, ok := p.encoder.(interface {
			encodeAfterAliasExpansionCheck(io.Writer, *CandidateNode) error
		}); ok {
			return encoder.encodeAfterAliasExpansionCheck(writer, node)
		}
	}
	return p.encoder.Encode(writer, node)
}

func removeLastEOL(b *bytes.Buffer) {
	data := b.Bytes()
	n := len(data)
	if n >= 2 && data[n-2] == '\r' && data[n-1] == '\n' {
		b.Truncate(n - 2)
	} else if n >= 1 && (data[n-1] == '\r' || data[n-1] == '\n') {
		b.Truncate(n - 1)
	}
}

// resultWriter returns the writer for a result, and a function to call once the result is fully written to it.
func (p *resultsPrinter) resultWriter(node *CandidateNode) (*bufio.Writer, func() error, error) {
	if splitWriter, ok := p.printerWriter.(*multiPrintWriter); ok {
		return splitWriter.deferredWriter(node)
	}
	writer, err := p.printerWriter.GetWriter(node)
	if err != nil {
		return nil, nil, err
	}
	return writer, writer.Flush, nil
}

func (p *resultsPrinter) PrintResults(matchingNodes *list.List) error {
	log.Debugf("PrintResults for %v matches", matchingNodes.Len())

	if matchingNodes.Len() == 0 {
		log.Debug("no matching results, nothing to print")
		return nil
	}

	aliasExpansion := p.aliasExpansion
	if aliasExpansion == nil {
		aliasExpansion = &aliasExpansionBudget{}
	}
	shareAliasExpansionWithWriter(aliasExpansion, p.printerWriter)

	aliasExpansionChecked := !p.encoder.CanHandleAliases()
	if aliasExpansionChecked {
		explodeOp := Operation{OperationType: explodeOpType}
		explodeNode := ExpressionNode{Operation: &explodeOp}
		context, err := p.treeNavigator.GetMatchingNodes(Context{MatchingNodes: matchingNodes, aliasExpansion: aliasExpansion}, &explodeNode)
		if err != nil {
			return err
		}
		matchingNodes = context.MatchingNodes
	}

	if p.firstTimePrinting {
		node := matchingNodes.Front().Value.(*CandidateNode)
		p.previousDocIndex = node.GetDocument()
		p.previousFileIndex = node.GetFileIndex()
		p.firstTimePrinting = false
	}

	// Results can share nodes, so sorting one can affect another: look up the aliases of all of them first.
	anchorsBeforeSorting := map[*CandidateNode]map[*CandidateNode]*CandidateNode{}
	if p.sortKeys {
		for el := matchingNodes.Front(); el != nil; el = el.Next() {
			node := el.Value.(*CandidateNode)
			if _, resolved := anchorsBeforeSorting[node]; !resolved {
				anchorsBeforeSorting[node] = resolveAliases(node)
			}
		}
	}

	for el := matchingNodes.Front(); el != nil; el = el.Next() {

		mappedDoc := el.Value.(*CandidateNode)
		log.Debugf("print sep logic: p.firstTimePrinting: %v, previousDocIndex: %v", p.firstTimePrinting, p.previousDocIndex)
		log.Debugf("%v", NodeToString(mappedDoc))
		writer, finishWriting, errorWriting := p.resultWriter(mappedDoc)
		if errorWriting != nil {
			return errorWriting
		}
		if p.sortKeys {
			if err := sortAllKeys(mappedDoc, anchorsBeforeSorting[mappedDoc]); err != nil {
				return err
			}
		}

		commentsStartWithSepExp := regexp.MustCompile(`^\$yqDocSeparator\$`)
		commentStartsWithSeparator := commentsStartWithSepExp.MatchString(mappedDoc.LeadingContent)

		if (p.previousDocIndex != mappedDoc.GetDocument() || p.previousFileIndex != mappedDoc.GetFileIndex()) && !commentStartsWithSeparator {
			if err := p.encoder.PrintDocumentSeparator(writer); err != nil {
				return err
			}
		}

		var destination io.Writer = writer
		tempBuffer := bytes.NewBuffer(nil)
		if p.nulSepOutput {
			destination = tempBuffer
		}

		if err := p.encoder.PrintLeadingContent(destination, mappedDoc.LeadingContent); err != nil {
			return err
		}

		if err := p.printNode(mappedDoc, destination, aliasExpansionChecked); err != nil {
			return err
		}

		if p.nulSepOutput {
			removeLastEOL(tempBuffer)
			tempBufferBytes := tempBuffer.Bytes()
			if bytes.IndexByte(tempBufferBytes, 0) != -1 {
				return fmt.Errorf(
					"can't serialise value because it contains NUL char and you are using NUL separated output",
				)
			}
			if _, err := writer.Write(tempBufferBytes); err != nil {
				return err
			}
			if _, err := writer.Write([]byte{0}); err != nil {
				return err
			}
		}

		p.previousDocIndex = mappedDoc.GetDocument()
		if err := finishWriting(); err != nil {
			return err
		}
		log.Debugf("done printing results")
	}

	// what happens if I remove output format check?
	if p.appendixReader != nil {
		writer, err := p.printerWriter.GetWriter(nil)
		if err != nil {
			return err
		}

		log.Debug("Piping appendix reader...")
		betterReader := bufio.NewReader(p.appendixReader)
		_, err = io.Copy(writer, betterReader)
		if err != nil {
			return err
		}
		if err := writer.Flush(); err != nil {
			return err
		}
	}

	return nil
}
