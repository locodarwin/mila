package ydoc_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/ydoc"
)

func lib0uint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// deleteEveryOther is an update of no structs and n one-clock deletions
// of a client's clocks, every other one from start.
func deleteEveryOther(client uint64, start, n int) []byte {
	b := lib0uint([]byte{0}, 1)
	b = lib0uint(b, client)
	b = lib0uint(b, uint64(n))
	for i := range n {
		b = lib0uint(lib0uint(b, uint64(start+2*i)), 1)
	}
	return b
}

// Deleting a paragraph and then, letter by letter, the text it held is
// read in time in line with the deletions. ygo before 1.59 split the
// deleted text at each and merged it back a piece at a time, each merge
// moving every struct after it: one update of 99,000 parts took seconds.
func TestDeletingInsideDeletedTextTakesLinearTime(t *testing.T) {
	const n = 99_000
	base, err := ydoc.Replace(nil, ydoc.Parse(strings.Repeat("a", 2*n+10)), 7)
	if err != nil {
		t.Fatal(err)
	}
	// Clock 1 is the paragraph's text; the letters follow it.
	one, err := ydoc.Merge(base, deleteEveryOther(7, 1, n))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := ydoc.Check(one); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); !raceDetector && took > time.Second {
		t.Fatalf("an update of %d bytes took %v to check", len(one), took.Round(time.Millisecond))
	}
	start = time.Now()
	if _, err := ydoc.Read(base, deleteEveryOther(7, 1, n)); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); !raceDetector && took > time.Second {
		t.Fatalf("a document of two rows took %v to read", took.Round(time.Millisecond))
	}
}

// An update naming parts no other update brought is told apart from one
// that builds on what the others hold.
func TestReadAddingRefusesWhatTheDocumentLacks(t *testing.T) {
	base, err := ydoc.Replace(nil, ydoc.Parse("Buy cedar boards."), 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ydoc.ReadAdding([][]byte{base}, deleteEveryOther(999, 0, 10)); !errors.Is(err, ydoc.ErrDangling) {
		t.Fatalf("deletions of another client's clocks: %v", err)
	}
	if _, err := ydoc.ReadAdding([][]byte{base}, deleteEveryOther(7, 1_000, 10)); !errors.Is(err, ydoc.ErrDangling) {
		t.Fatalf("deletions past what the client wrote: %v", err)
	}
	// An insert after text the document never had waits for it too.
	other, err := ydoc.Replace(nil, ydoc.Parse("Elsewhere."), 8)
	if err != nil {
		t.Fatal(err)
	}
	after, err := ydoc.Replace([][]byte{other}, ydoc.Parse("Elsewhere, and more."), 9)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ydoc.ReadAdding([][]byte{base}, after); !errors.Is(err, ydoc.ErrDangling) {
		t.Fatalf("an insert after another document's text: %v", err)
	}
	edit, err := ydoc.Replace([][]byte{base}, ydoc.Parse("Buy boards."), 9)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ydoc.ReadAdding([][]byte{base}, edit)
	if err != nil || ydoc.Markdown(doc) != "Buy boards." {
		t.Fatalf("an edit: %v", err)
	}
	// Parts left waiting before are not the new update's doing.
	doc, err = ydoc.ReadAdding([][]byte{base, deleteEveryOther(999, 0, 10)}, edit)
	if err != nil || ydoc.Markdown(doc) != "Buy boards." {
		t.Fatalf("an edit to a document with parts waiting: %v", err)
	}
}

// Parts counts as far as its limit and no further.
func TestPartsStopsPastItsLimit(t *testing.T) {
	u := deleteEveryOther(7, 0, 5_000)
	if n := ydoc.Parts(u, 1<<30); n != 5_000 {
		t.Fatalf("Parts = %d", n)
	}
	if n := ydoc.Parts(u, 100); n <= 100 || n > 5_000 {
		t.Fatalf("Parts to 100 = %d", n)
	}
}

// The editor reads a mark whose name ends in a hash (link--Ab12+/=x) as the
// mark without it, so such a link is held to the same rule.
func TestAHashedLinkIsALink(t *testing.T) {
	update := func(mark string) []byte {
		doc := &ydoc.Node{Type: "doc", Content: []*ydoc.Node{{Type: "paragraph", Content: []*ydoc.Node{
			{Type: "text", Text: "here", Marks: []ydoc.Mark{{Type: mark, Attrs: map[string]any{"href": 123}}}},
		}}}}
		u, err := ydoc.Replace(nil, doc, 7)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	for _, mark := range []string{"link", "link--abcdEF12", "link--Ab12+/=x", "x\nlink--abcdefgh", "x\u2028link--abcdefgh", "x\rlink--abcdefgh"} {
		if err := ydoc.Check(update(mark)); !errors.Is(err, ydoc.ErrBadLink) {
			t.Errorf("%q: Check = %v", mark, err)
		}
	}
	// Other marks, and names that only look like a link's.
	for _, mark := range []string{"bold--abcdefgh", "link--abcdefg", "link--abcdefghi", "xlink--abcdefgh", "link-abcdefgh", "link--abcdefgh--12345678", "link--abcd_fgh", "link\n--abcdefgh"} {
		if err := ydoc.Check(update(mark)); err != nil {
			t.Errorf("%q: Check = %v", mark, err)
		}
	}
}

// A link whose address or title is not text stops the editor drawing the
// document, so an update giving one is refused; the server's own reading
// of such a document, from before, takes it as a link to nowhere.
func TestALinkWhoseAddressIsNotTextIsRefused(t *testing.T) {
	for _, attrs := range []map[string]any{{"href": 123}, {"href": map[string]any{}}, {"href": "/a", "title": 5}, {"href": []any{"x"}}} {
		doc := &ydoc.Node{Type: "doc", Content: []*ydoc.Node{{Type: "paragraph", Content: []*ydoc.Node{
			{Type: "text", Text: "here", Marks: []ydoc.Mark{{Type: "link", Attrs: attrs}}},
		}}}}
		u, err := ydoc.Replace(nil, doc, 7)
		if err != nil {
			t.Fatal(err)
		}
		if err := ydoc.Check(u); !errors.Is(err, ydoc.ErrBadLink) {
			t.Errorf("%v: Check = %v", attrs, err)
		}
		read, err := ydoc.Read(u)
		if err != nil {
			t.Fatal(err)
		}
		if md := ydoc.Markdown(read); !strings.HasPrefix(md, "[here](") {
			t.Errorf("%v: Markdown = %q", attrs, md)
		}
	}
	good, err := ydoc.Replace(nil, ydoc.Parse("[here](https://example.com \"Title\")"), 7)
	if err != nil {
		t.Fatal(err)
	}
	if err := ydoc.Check(good); err != nil {
		t.Fatalf("a link: %v", err)
	}
}
