package ydoc

import (
	"bytes"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// maxCells is how many cells the tables of one text may have together. Each row takes as many
// as the table is wide, whatever is written in it, so a few thousand characters could ask for
// millions. A table past it stays the text it is written as; a document with that many cells
// has more parts than one may have (Parts) anyway.
const maxCells = 50_000

var cellsRead = parser.NewContextKey()

// boundedTables is goldmark's reader of tables, held to maxCells.
type boundedTables struct{ parser.ParagraphTransformer }

func (b boundedTables) Transform(node *ast.Paragraph, reader text.Reader, pc parser.Context) {
	lines := node.Lines()
	most := 0
	for i := 1; i < lines.Len(); i++ {
		line := lines.At(i)
		if cols := ruleColumns(line.Value(reader.Source())); cols > 0 {
			most = max(most, cols*(lines.Len()-i))
		}
	}
	if most == 0 {
		return
	}
	read, _ := pc.Get(cellsRead).(int)
	if read+most > maxCells {
		return
	}
	pc.Set(cellsRead, read+most)
	b.ParagraphTransformer.Transform(node, reader, pc)
}

// ruleColumns is how many columns the line under a table's header would give it at most, or 0
// for a line that can't be one.
func ruleColumns(line []byte) int {
	for _, c := range line {
		if c != '|' && c != ':' && c != '-' && !util.IsSpace(c) {
			return 0
		}
	}
	return bytes.Count(line, []byte{'|'}) + 1
}

// tables is extension.Table for reading alone, with the limit above.
type tables struct{}

func (tables) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(
		parser.WithParagraphTransformers(util.Prioritized(boundedTables{extension.NewTableParagraphTransformer()}, 200)),
		parser.WithASTTransformers(util.Prioritized(extension.NewTableASTTransformer(), 0)),
	)
}
