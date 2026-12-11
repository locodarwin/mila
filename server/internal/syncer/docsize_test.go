package syncer_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/syncer"
	"github.com/locodarwin/mila/server/internal/ydoc"
)

// paragraphs is Markdown of n paragraphs of many marks each: a few
// characters to a part, in few blocks, so the document reads and merges
// quickly and what is taken out of it merges away.
func paragraphs(from, n int) string {
	var b strings.Builder
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&b, "p%d:%s\n\n", i, strings.Repeat(" **a** b", 1000))
	}
	return b.String()
}

// varuint is lib0's unsigned integer.
func varuint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// deletions is an update of no structs and n one-clock deletions of a
// client's clocks, every other one from start.
func deletions(client uint64, start, n int) []byte {
	b := varuint([]byte{0}, 1)
	b = varuint(b, client)
	b = varuint(b, uint64(n))
	for i := range n {
		b = varuint(varuint(b, uint64(start+2*i)), 1)
	}
	return b
}

// countingHandler counts the warnings logged.
type countingHandler struct {
	slog.Handler
	warnings *atomic.Int32
}

func (h countingHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		h.warnings.Add(1)
	}
	return nil
}

func (h countingHandler) Enabled(context.Context, slog.Level) bool { return true }

// bigPage is a page whose document is grown by rows of about 88,000 parts
// each, from a client of their own, each building on the ones before.
type bigPage struct {
	w       *world
	now     func() time.Time
	id      string
	md      string
	updates [][]byte
	next    int
}

func newBigPage(t *testing.T, w *world) *bigPage {
	project, _ := w.project("House")
	p := &bigPage{w: w, id: syncer.MainPageID(project), now: time.Now}
	wantStatus(t, w.push("owner", op("page", p.id, hlcAt(p.now(), "a"), newPage(project, nil, "")))[0], "applied")
	return p
}

// grow makes the next row, adding paragraphs, and pushes it.
func (p *bigPage) grow(t *testing.T) (syncer.Result, int) {
	t.Helper()
	md := p.md + paragraphs(p.next, 22)
	u := edit(t, uint64(100+p.next), md, p.updates...)
	res := p.w.push("member", op("page_update", uuid.NewString(), hlcAt(p.now(), "b"), pageRow(p.id, u)))[0]
	if res.Status == "applied" {
		p.md, p.updates = md, append(p.updates, u)
	}
	p.next += 22
	return res, ydoc.Parts(u, 1<<30)
}

// write pushes an edit making the page md.
func (p *bigPage) write(t *testing.T, md string) syncer.Result {
	t.Helper()
	u := edit(t, uint64(900_000+len(p.updates)), md, p.updates...)
	res := p.w.push("member", op("page_update", uuid.NewString(), hlcAt(p.now(), "b"), pageRow(p.id, u)))[0]
	if res.Status == "applied" {
		p.md, p.updates = md, append(p.updates, u)
	}
	return res
}

// A document is held to a bound as a whole: a row that would take it
// past is refused before the document is read, with a code the app
// knows, and an edit that makes it short still fits and is merged once
// the server tries again.
func TestADocumentIsBoundedAsAWhole(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		// The server's clock, which the test moves on. Each row is made at
		// a time of its own, so the rows are read in the order they came.
		var later time.Duration
		now := func() time.Time { return time.Now().Add(later) }
		w.svc.SetNow(now)
		p := newBigPage(t, w)
		p.now = now
		held := 0
		for {
			res, parts := p.grow(t)
			if res.Status == "applied" {
				held += parts
				if held > syncer.MaxDocParts {
					t.Fatalf("%d parts taken, past the bound of %d", held, syncer.MaxDocParts)
				}
				continue
			}
			wantStatus(t, res, "rejected")
			if res.Code != syncer.FullCode || held+parts <= syncer.MaxDocParts {
				t.Fatalf("refused with %q (%s) at %d+%d parts", res.Code, res.Message, held, parts)
			}
			break
		}
		if len(p.updates) < 3 {
			t.Fatalf("only %d rows of about 88,000 parts fit", len(p.updates))
		}
		// What it holds is more than one row may, so it cannot be merged:
		// the refusal says no more than that.
		if n := w.count("page_updates", "page_id = ? AND deleted_at IS NULL", p.id); n != len(p.updates) {
			t.Fatalf("%d rows, want %d", n, len(p.updates))
		}
		// A write of the body through REST that adds as much is refused
		// the same way, on the field it named.
		more := p.md + paragraphs(p.next, 22)
		_, _, err := w.write("member", syncer.Write{Entity: "page", ID: p.id, Mode: syncer.Update, Fields: fields(map[string]any{"body": more})})
		var full *apperr.Error
		if !errors.As(err, &full) || full.Code != syncer.FullCode || full.Field != "body" {
			t.Fatalf("a write of the body: %v", err)
		}
		// Cutting it short is a small row, and fits.
		wantStatus(t, p.write(t, "Short now."), "applied")
		if body := w.rowFields("page", p.id)["body"]; body != "Short now." {
			t.Fatalf("body = %.40q", body)
		}
		// The server tries merging again once compactRetry has passed.
		later = 16 * time.Minute
		wantStatus(t, p.write(t, "Short now, and merged."), "applied")
		if n := w.count("page_updates", "page_id = ? AND deleted_at IS NULL", p.id); n != 1 {
			t.Fatalf("%d rows after merging", n)
		}
		if body := w.rowFields("page", p.id)["body"]; body != "Short now, and merged." {
			t.Fatalf("body = %.40q", body)
		}
	})
}

// A document past its bound from before the bound was kept takes no row,
// but the refusal merges its rows, and the edit fits when made again.
func TestADocumentPastItsBoundIsMergedToTakeEditsAgain(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		p := newBigPage(t, w)
		// Rows written straight to the database: four of about 88,000
		// parts, and one taking almost all of it out again.
		md := ""
		var updates [][]byte
		for i := range 4 {
			md += paragraphs(i*22, 22)
			updates = append(updates, edit(t, uint64(200+i), md, updates...))
		}
		updates = append(updates, edit(t, 300, "Kept.", updates...))
		ctx := context.Background()
		for _, u := range updates {
			_, err := d.ExecContext(ctx, rebind(d, `INSERT INTO page_updates (id, workspace_id, page_id, data, deleted_at, clocks, created_at, updated_at)
				VALUES (?, ?, ?, ?, NULL, '{}', ?, ?)`), uuid.NewString(), w.ws, p.id, encode(u), time.Now(), time.Now())
			must(t, err)
		}
		p.updates = updates
		res := p.write(t, "Kept, and more.")
		wantStatus(t, res, "rejected")
		if res.Code != syncer.FullCode || !strings.Contains(res.Message, "compacted") {
			t.Fatalf("refused with %q: %s", res.Code, res.Message)
		}
		if n := w.count("page_updates", "page_id = ? AND deleted_at IS NULL", p.id); n != 1 {
			t.Fatalf("%d rows after the refusal", n)
		}
		wantStatus(t, p.write(t, "Kept, and more."), "applied")
		if body := w.rowFields("page", p.id)["body"]; body != "Kept, and more." {
			t.Fatalf("body = %.40q", body)
		}
	})
}

// Rows pushed to one document at once take turns at weighing it: with
// room for one of them, one is taken and the rest are refused, rather than
// each seeing room for itself (on Postgres, where pushes run side by side),
// and none fails for another holding what it waits for.
func TestRowsPushedAtOnceTakeTurnsAtTheBound(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		task := uuid.NewString()
		wantStatus(t, w.push("owner", op("task", task, hlcAt(time.Now(), "a"), newTask(nil, nil, "Beds")))[0], "applied")
		// A page of three rows of about 88,000 parts.
		t.Run("page", func(t *testing.T) {
			md := ""
			var updates [][]byte
			for i := range 3 {
				md += paragraphs(i*22, 22)
				updates = append(updates, edit(t, uint64(200+i), md, updates...))
			}
			takeTurns(t, w, d, "page_update", "page_updates", "page_id", newBigPage(t, w).id, pageRow, updates)
		})
		// Notes may say less than a page, so theirs are rows of deletions of
		// what never came, which show nothing and merge into no row.
		t.Run("notes", func(t *testing.T) {
			var updates [][]byte
			for i := range 3 {
				updates = append(updates, deletions(999, 2*88_000*i, 88_000))
			}
			takeTurns(t, w, d, "doc_update", "doc_updates", "task_id", task, docRow, updates)
		})
	})
}

// takeTurns writes rows of a document straight to the database, then
// pushes, all at once, rows that each fit in the room left but no two do.
func takeTurns(t *testing.T, w *world, d *db.DB, entity, table, parentField, parent string, row func(string, []byte) map[string]any, updates [][]byte) {
	held := 0
	ctx := context.Background()
	for _, u := range updates {
		held += ydoc.Parts(u, 1<<30)
		_, err := d.ExecContext(ctx, rebind(d, `INSERT INTO `+table+` (id, workspace_id, `+parentField+`, data, deleted_at, clocks, created_at, updated_at)
			VALUES (?, ?, ?, ?, NULL, '{}', ?, ?)`), uuid.NewString(), w.ws, parent, encode(u), time.Now(), time.Now())
		must(t, err)
	}
	room := syncer.MaxDocParts - held
	if room <= 0 || room > syncer.MaxDocParts/4 {
		t.Fatalf("%d parts held, of %d", held, syncer.MaxDocParts)
	}
	// Rows of a paragraph each, from clients of their own that saw none of
	// the others, each taking three quarters of the room left.
	paragraph := func(client uint64, words int) []byte {
		return edit(t, client, "q:"+strings.Repeat(" **a** b", words))
	}
	words := room * 3 / 4 * 1000 / ydoc.Parts(paragraph(1, 1000), 1<<30)
	const pushes = 4
	ops := make([]syncer.Op, pushes)
	for i := range ops {
		u := paragraph(uint64(500+i), words)
		if n := ydoc.Parts(u, 1<<30); n > room || 2*n <= room {
			t.Fatalf("a row of %d parts, with room for %d", n, room)
		}
		ops[i] = op(entity, uuid.NewString(), hlcAt(time.Now(), "b"), row(parent, u))
	}
	results := make([]syncer.Result, pushes)
	errs := make([]error, pushes)
	var wg sync.WaitGroup
	for i := range ops {
		wg.Go(func() {
			var res []syncer.Result
			res, _, errs[i] = w.svc.Push(ctx, w.users["member"], w.ws, ops[i:i+1])
			if len(res) == 1 {
				results[i] = res[0]
			}
		})
	}
	wg.Wait()
	applied := 0
	for i, res := range results {
		must(t, errs[i])
		switch {
		case res.Status == "applied":
			applied++
		case res.Code != syncer.FullCode:
			t.Fatalf("refused with %q: %s", res.Code, res.Message)
		}
	}
	if applied != 1 {
		t.Fatalf("%d rows taken, with room for one", applied)
	}
}

// A merge that cannot be made (what the document holds is more than one
// row may) never fails the edit it follows, and is not tried again on
// every edit after it.
func TestAMergeThatCannotBeMadeLeavesTheEditAlone(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		var warnings atomic.Int32
		w.svc = syncer.New(w.st, slog.New(countingHandler{warnings: &warnings}), nil)
		p := newBigPage(t, w)
		for range 2 {
			if res, _ := p.grow(t); res.Status != "applied" {
				t.Fatalf("a large row: %s (%s)", res.Status, res.Message)
			}
		}
		// Enough small rows for a merge by their number: the first rows
		// outweigh the rest, as they do in a long document.
		for i := range 64 {
			// One letter of the first row's taken out.
			u := deletions(100, 1000+2*i, 1)
			wantStatus(t, w.push("member", op("page_update", uuid.NewString(), hlcAt(time.Now(), "b"), pageRow(p.id, u)))[0], "applied")
		}
		if n := warnings.Load(); n != 1 {
			t.Fatalf("%d merges failed, want one and then none tried", n)
		}
	})
}

// A row naming parts the document never had (deletions of clocks no
// update brought) is refused: Yjs would keep it waiting for them, through
// every merge, for good.
func TestARowNamingWhatTheDocumentLacksIsRefused(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		now := time.Now()
		task := uuid.NewString()
		wantStatus(t, w.push("owner", op("task", task, hlcAt(now, "a"), newTask(nil, nil, "Beds")))[0], "applied")
		first := edit(t, 11, "Buy cedar boards.")
		wantStatus(t, w.push("owner", op("doc_update", uuid.NewString(), hlcAt(now, "a"), docRow(task, first)))[0], "applied")
		res := w.push("member", op("doc_update", uuid.NewString(), hlcAt(now, "b"), docRow(task, deletions(999, 1, 1000))))[0]
		wantStatus(t, res, "rejected")
		// Named, so the device builds its copy again from the rows.
		if res.Code != syncer.RefusedCode {
			t.Fatalf("code %q", res.Code)
		}
		if n := w.count("doc_updates", "task_id = ?", task); n != 1 {
			t.Fatalf("%d rows", n)
		}
		// Deleting what it holds is an edit like any other.
		wantStatus(t, w.push("member", op("doc_update", uuid.NewString(), hlcAt(now, "b"), docRow(task, edit(t, 12, "Buy boards.", first))))[0], "applied")
		if got := w.taskFields(task)["notes"]; got != "Buy boards." {
			t.Fatalf("notes = %q", got)
		}
	})
}

// A row giving a link an address that is not text is refused: the editor
// could not draw the document for anyone.
func TestARowWithALinkToANumberIsRefused(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		now := time.Now()
		task := uuid.NewString()
		wantStatus(t, w.push("owner", op("task", task, hlcAt(now, "a"), newTask(nil, nil, "Beds")))[0], "applied")
		doc := &ydoc.Node{Type: "doc", Content: []*ydoc.Node{{Type: "paragraph", Content: []*ydoc.Node{
			{Type: "text", Text: "here", Marks: []ydoc.Mark{{Type: "link", Attrs: map[string]any{"href": 123}}}},
		}}}}
		u, err := ydoc.Replace(nil, doc, 11)
		must(t, err)
		res := w.push("member", op("doc_update", uuid.NewString(), hlcAt(now, "b"), docRow(task, u)))[0]
		wantStatus(t, res, "rejected")
		if !strings.Contains(res.Message, "link") || res.Code != syncer.RefusedCode {
			t.Fatalf("message %q, code %q", res.Message, res.Code)
		}
		// So is a row the server can't read at all, but not a refusal
		// of another field.
		res = w.push("member", op("doc_update", uuid.NewString(), hlcAt(now, "b"), map[string]any{"task_id": task, "data": "////", "deleted_at": nil}))[0]
		if res.Status != "rejected" || res.Code != syncer.RefusedCode {
			t.Fatalf("unreadable: %s, code %q", res.Status, res.Code)
		}
		res = w.push("member", op("task", task, hlcAt(now, "c"), map[string]any{"title": ""}))[0]
		if res.Status != "rejected" || res.Code != "" {
			t.Fatalf("an empty title: %s, code %q", res.Status, res.Code)
		}
	})
}
