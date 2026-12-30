package ydoc_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/ydoc"
)

func wide(cols, rows int) string {
	return strings.Repeat("a|", cols) + "\n" + strings.Repeat("-|", cols) + "\n" + strings.Repeat("a\n", rows)
}

func made(do func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	do()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func has(n *ydoc.Node, kind string) (count int) {
	if n.Type == kind {
		count++
	}
	for _, c := range n.Content {
		count += has(c, kind)
	}
	return count
}

// A short text that asks for millions of cells stays text, and a real table is one.
func TestAWideTableWithShortRows(t *testing.T) {
	if n := has(ydoc.Parse(wide(20, 500)), "tableRow"); n != 501 {
		t.Errorf("a table of 501 rows has %d", n)
	}
	for what, md := range map[string]string{
		"one":       wide(1000, 2000),
		"in quotes": "> " + strings.ReplaceAll(strings.TrimSpace(wide(1000, 2000)), "\n", "\n> "),
		"many":      strings.Repeat(wide(200, 200)+"\n", 100),
	} {
		var doc *ydoc.Node
		if b := made(func() { doc = ydoc.Parse(md) }); b > 600<<20 {
			t.Errorf("%s: %d characters took %d MB", what, len(md), b>>20)
		}
		if what != "many" && (has(doc, "table") != 0 || !strings.Contains(ydoc.Markdown(doc), "a|a|a")) {
			t.Errorf("%s is no longer the text it was", what)
		}
	}
}

// A table with one long row is written as it is, not filled up to a square.
func TestAnUnevenTableIsWrittenAsItIs(t *testing.T) {
	cell := func(kind string) *ydoc.Node {
		return &ydoc.Node{Type: kind, Content: []*ydoc.Node{{Type: "paragraph"}}}
	}
	write := func(n int) string {
		table := &ydoc.Node{Type: "table", Content: []*ydoc.Node{{Type: "tableRow"}}}
		for range n {
			table.Content[0].Content = append(table.Content[0].Content, cell("tableHeader"))
			table.Content = append(table.Content, &ydoc.Node{Type: "tableRow", Content: []*ydoc.Node{cell("tableCell")}})
		}
		return ydoc.Markdown(ydoc.Doc(table))
	}
	if md := write(3000); len(md) > 1<<20 {
		t.Errorf("6,000 cells took %d MB", len(md)>>20)
	}
	if n := has(ydoc.Parse(write(200)), "tableRow"); n != 201 {
		t.Errorf("read back, it has %d rows", n)
	}
}
