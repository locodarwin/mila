package syncer_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// lockWorld is a project's wiki with a page holding a drawing, a thread
// with a comment by the member, and a subpage.
type lockWorld struct {
	project, main, page, sub, drawing, shape, thread, comment string
}

func newLockWorld(t *testing.T, w *world) lockWorld {
	t.Helper()
	l := lockWorld{project: uuid.NewString(), page: uuid.NewString(), sub: uuid.NewString(),
		drawing: uuid.NewString(), shape: uuid.NewString(), thread: uuid.NewString(), comment: uuid.NewString()}
	l.main = syncer.MainPageID(l.project)
	member := w.users["member"]
	for _, r := range w.push("owner", op("project", l.project, later(0), newProject("Garden")),
		op("page", l.main, later(1), newPage(l.project, nil, "Garden")),
		op("page", l.page, later(2), newPage(l.project, l.main, "Plan")),
		op("page", l.sub, later(3), newPage(l.project, l.page, "Beds"))) {
		wantStatus(t, r, "applied")
	}
	for _, r := range w.push("member",
		op("page_drawing", l.drawing, later(4), map[string]any{"page_id": l.page, "name": "Beds", "made_by": member}),
		op("drawing_shape", l.shape, later(5), shapeRow(l.page, l.drawing, "rect", nil)),
		op("page_thread", l.thread, later(6), map[string]any{"page_id": l.page, "created_by": member, "quote": "the soil"}),
		op("page_comment", l.comment, later(7), map[string]any{"page_id": l.page, "thread_id": l.thread, "author_id": member, "body": "Which soil?"})) {
		wantStatus(t, r, "applied")
	}
	return l
}

func lockOp(id, who string, n int) syncer.Op {
	return op("page", id, later(n), map[string]any{"locked_by": who, "locked_at": time.Now().UTC().Format(time.RFC3339)})
}

func unlockOp(id string, n int) syncer.Op {
	return op("page", id, later(n), map[string]any{"locked_by": nil, "locked_at": nil})
}

func wantLocked(t *testing.T, what string, res syncer.Result) {
	t.Helper()
	if res.Status != "rejected" || res.Code != syncer.LockedCode {
		t.Errorf("%s: %s (%s, code %q), want refused for the lock", what, res.Status, res.Message, res.Code)
	}
}

// While a page is locked nothing about it changes, through any op, until
// someone who may edit it unlocks it.
func TestALockedPageRefusesChanges(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		member := w.users["member"]

		// Locking names who locked it.
		wantStatus(t, w.push("member", lockOp(l.page, w.users["owner"], 10))[0], "rejected")
		wantStatus(t, w.push("member", lockOp(l.page, member, 11))[0], "applied")
		if f := w.rowFields("page", l.page); f["locked_by"] != member || f["locked_at"] == nil {
			t.Fatalf("the lock: %v", f)
		}

		gone := "2026-12-05T00:00:00Z"
		refused := map[string]syncer.Op{
			"its title":          op("page", l.page, later(12), map[string]any{"title": "Renamed"}),
			"its body":           op("page", l.page, later(12), map[string]any{"body": "New words"}),
			"its place":          op("page", l.page, later(12), map[string]any{"parent_id": l.sub}),
			"its order":          op("page", l.page, later(12), map[string]any{"sort_key": "a5"}),
			"deleting it":        op("page", l.page, later(12), map[string]any{"deleted_at": gone}),
			"typing in it":       op("page_update", uuid.NewString(), later(12), pageRow(l.page, edit(t, 90, "Typed"))),
			"a new drawing":      op("page_drawing", uuid.NewString(), later(12), map[string]any{"page_id": l.page, "made_by": member}),
			"a drawing's shape":  op("drawing_shape", l.shape, later(12), map[string]any{"text": "Moved"}),
			"a new thread":       op("page_thread", uuid.NewString(), later(12), map[string]any{"page_id": l.page, "created_by": member, "quote": ""}),
			"a reply":            op("page_comment", uuid.NewString(), later(12), map[string]any{"page_id": l.page, "thread_id": l.thread, "author_id": member, "body": "Loam"}),
			"editing a comment":  op("page_comment", l.comment, later(12), map[string]any{"body": "Which loam?"}),
			"resolving a thread": op("page_thread", l.thread, later(12), map[string]any{"resolved_at": gone}),
		}
		for what, o := range refused {
			wantLocked(t, what, w.push("member", o)[0])
		}
		// Nor through REST, whose answer says the same.
		_, _, err := w.write("owner", syncer.Write{Entity: "page", ID: l.page, Mode: syncer.Update, Fields: fields(map[string]any{"title": "Mine"})})
		var e *apperr.Error
		if !errors.As(err, &e) || e.Kind != apperr.Conflict || e.Message != syncer.LockedMessage || e.Code != syncer.LockedCode {
			t.Errorf("a REST write to a locked page: %v", err)
		}
		// Nor its files.
		_, err = w.svc.CreateAttachment(ctx, member, w.ws, syncer.NewAttachment{ID: uuid.NewString(), PageID: l.page, Filename: "a.png", Mime: "image/png", StorageKey: "k", Size: 1})
		if !errors.As(err, &e) || e.Code != syncer.LockedCode {
			t.Errorf("an upload to a locked page: %v", err)
		}
		up, err := w.svc.CreateFile(ctx, member, w.ws, syncer.NewFile{ProjectID: l.project, Name: "Plan.pdf", Mime: "application/pdf", StorageKey: "k2", Size: 1}, syncer.Limits{})
		must(t, err)
		wantLocked(t, "a file from Files", w.push("member", op("page_file", uuid.NewString(), later(13), map[string]any{"page_id": l.page, "file_id": up.File.ID, "added_by": member}))[0])

		// A subpage may still be made under it, which leaves it as it is.
		wantStatus(t, w.push("member", op("page", uuid.NewString(), later(14), newPage(l.project, l.page, "Seeds")))[0], "applied")

		// Unlocking, then changing, goes through; so does both in one op.
		wantStatus(t, w.push("owner", unlockOp(l.page, 15))[0], "applied")
		wantStatus(t, w.push("member", op("page", l.page, later(16), map[string]any{"title": "Plans"}))[0], "applied")
		wantStatus(t, w.push("member", lockOp(l.page, member, 17))[0], "applied")
		unlockAndRename := op("page", l.page, later(18), map[string]any{"locked_by": nil, "locked_at": nil, "title": "The plan"})
		wantStatus(t, w.push("owner", unlockAndRename)[0], "applied")
		wantStatus(t, w.push("member", op("page_comment", uuid.NewString(), later(19), map[string]any{"page_id": l.page, "thread_id": l.thread, "author_id": member, "body": "Loam"}))[0], "applied")

		// The history says who locked and unlocked it, and when.
		versions, err := w.svc.PageVersions(ctx, member, w.ws, l.page)
		must(t, err)
		var events []string
		for _, v := range versions {
			if v.Event != "" {
				events = append(events, v.Event+" by "+v.ActorName)
				if v.Body != "" {
					t.Errorf("a lock's entry holds a body: %q", v.Body)
				}
			}
		}
		if got := strings.Join(events, ", "); got != "unlocked by owner, locked by member, unlocked by owner, locked by member" {
			t.Errorf("history: %s", got)
		}
	})
}

// A page with a locked page under it is not moved or deleted, since that
// would take the locked one along; the refusal names it.
func TestALockedSubpageHoldsItsParents(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		deep := uuid.NewString()
		wantStatus(t, w.push("owner", op("page", deep, later(9), newPage(l.project, l.sub, "Raised beds")))[0], "applied")
		wantStatus(t, w.push("member", lockOp(deep, w.users["member"], 10))[0], "applied")
		other := uuid.NewString()
		wantStatus(t, w.push("owner", op("page", other, later(11), newPage(l.project, l.main, "Other")))[0], "applied")

		for what, o := range map[string]syncer.Op{
			"deleting its grandparent": op("page", l.page, later(12), map[string]any{"deleted_at": "2026-12-05T00:00:00Z"}),
			"moving its grandparent":   op("page", l.page, later(12), map[string]any{"parent_id": other}),
			"moving its parent":        op("page", l.sub, later(12), map[string]any{"parent_id": other}),
		} {
			res := w.push("owner", o)[0]
			wantLocked(t, what, res)
			if !strings.Contains(res.Message, `"Raised beds"`) {
				t.Errorf("%s: %q names no locked page", what, res.Message)
			}
		}
		// A change that takes nothing along goes through.
		wantStatus(t, w.push("owner", op("page", l.page, later(13), map[string]any{"title": "Plans"}))[0], "applied")
		// Once it is in the trash it holds nothing up.
		wantStatus(t, w.push("owner", unlockOp(deep, 14))[0], "applied")
		wantStatus(t, w.push("owner", op("page", deep, later(15), map[string]any{"deleted_at": "2026-12-05T00:00:00Z"}))[0], "applied")
		wantStatus(t, w.push("owner", lockOp(deep, w.users["owner"], 16))[0], "applied")
		wantStatus(t, w.push("owner", op("page", l.page, later(17), map[string]any{"parent_id": other}))[0], "applied")
	})
}

// Anyone who may edit a page may lock or unlock it; a guest as for any
// edit to a page, only in a project they are given.
func TestWhoLocksAPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		guest := w.users["guest"]
		wantStatus(t, w.push("guest", lockOp(l.page, guest, 10))[0], "rejected")
		w.share(l.project, true)
		wantStatus(t, w.push("guest", lockOp(l.page, guest, 11))[0], "applied")
		wantLocked(t, "a guest's edit", w.push("guest", op("page", l.page, later(12), map[string]any{"title": "Guest's"}))[0])
		wantStatus(t, w.push("member", unlockOp(l.page, 13))[0], "applied")
		// The workspace's wiki is never a guest's.
		ws := uuid.NewString()
		wantStatus(t, w.push("owner", op("page", syncer.MainPageID(w.ws), later(14), newPage(nil, nil, "")),
			op("page", ws, later(15), newPage(nil, syncer.MainPageID(w.ws), "Policies")))[1], "applied")
		wantStatus(t, w.push("guest", lockOp(ws, guest, 16))[0], "rejected")
	})
}

// The server's own follow-ups still reach a locked page: a link in it to a
// page renamed elsewhere follows the new name.
func TestLinksInALockedPageFollowRenames(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		other := uuid.NewString()
		wantStatus(t, w.push("owner", op("page", other, later(9), newPage(l.project, l.main, "Soil")))[0], "applied")
		href := "/projects/" + l.project + "?tab=wiki&page=" + other
		wantStatus(t, w.push("owner", op("page_update", uuid.NewString(), later(10), pageRow(l.page, edit(t, 91, "See [Soil]("+href+")."))))[0], "applied")
		wantStatus(t, w.push("member", lockOp(l.page, w.users["member"], 11))[0], "applied")
		wantStatus(t, w.push("owner", op("page", other, later(12), map[string]any{"title": "Loam"}))[0], "applied")
		if body := w.rowFields("page", l.page)["body"]; body != "See [Loam]("+href+")." {
			t.Errorf("body = %v", body)
		}
	})
}

// An export keeps a page's lock and its history; an import and a copy
// bring the lock along with the page and everything on it.
func TestImportsAndCopiesKeepTheLock(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		owner, member := w.users["owner"], w.users["member"]
		l := newLockWorld(t, w)
		wantStatus(t, w.push("member", lockOp(l.page, member, 10))[0], "applied")

		dump, err := w.svc.Dump(ctx, owner, w.ws)
		must(t, err)
		into := newHidden(t, w.st)
		_, err = w.svc.Restore(ctx, into, dump.Rows, dump.Activity, syncer.RestoreOptions{
			FreshIDs: true, Owner: owner, Exporter: owner, From: w.ws, Versions: dump.Versions,
			Keep: func(context.Context, string) (bool, error) { return true, nil },
		})
		must(t, err)
		must(t, w.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: into, UserID: owner, Role: "owner", Now: store.Now()}))
		snap, err := w.svc.Bootstrap(ctx, owner, into)
		must(t, err)
		var page *syncer.Row
		for i, r := range snap.Rows {
			if r.Entity == "page" && r.Fields["title"] == "Plan" {
				page = &snap.Rows[i]
			}
		}
		if page == nil || page.Fields["locked_by"] != member || page.Fields["locked_at"] == nil {
			t.Fatalf("the imported page: %+v", page)
		}
		threads := 0
		for _, r := range snap.Rows {
			if r.Entity == "page_thread" && r.Fields["page_id"] == page.ID {
				threads++
			}
		}
		if threads != 1 {
			t.Errorf("the imported page has %d threads", threads)
		}
		versions, err := w.svc.PageVersions(ctx, owner, into, page.ID)
		must(t, err)
		if len(versions) == 0 || versions[0].Event != "locked" || versions[0].ActorID != member {
			t.Errorf("the imported history: %+v", versions)
		}
		res, _, err := w.svc.Push(ctx, owner, into, []syncer.Op{op("page", page.ID, later(20), map[string]any{"title": "Mine"})})
		must(t, err)
		wantLocked(t, "an edit to the imported page", res[0])
	})
}

func TestCopiesKeepTheLock(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		h := hlcAt(time.Now().Add(-time.Minute), "a")
		main, page, thread := syncer.MainPageID(f.shared), uuid.NewString(), uuid.NewString()
		for _, res := range f.push("owner",
			op("page", main, h, newPage(f.shared, nil, "")),
			op("page", page, h, newPage(f.shared, main, "Paint")),
			op("page_thread", thread, h, map[string]any{"page_id": page, "created_by": owner, "quote": ""}),
			op("page_comment", uuid.NewString(), h, map[string]any{"page_id": page, "thread_id": thread, "author_id": owner, "body": "All of it?"}),
			lockOp(page, owner, 1),
		) {
			wantStatus(t, res, "applied")
		}
		_, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Pages: []string{page}, Into: syncer.IntoWiki}, "seed-lock", false)
		must(t, err)
		rows := rowsOf(t, f, owner, p.ws)
		pages := titled(rows, "page", "title", "Paint")
		if len(pages) != 1 || pages[0].Fields["locked_by"] != owner {
			t.Fatalf("the copied page: %+v", pages)
		}
		if c := titled(rows, "page_comment", "body", "All of it?"); len(c) != 1 {
			t.Errorf("its comment: %+v", c)
		}
		// Moving it away would delete the original, which its lock refuses.
		rep, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Pages: []string{page}, Into: syncer.IntoWiki, Move: true}, "seed-lock-2", false)
		must(t, err)
		if rep.Moved != 0 || rep.Locked != 1 {
			t.Errorf("moved %d locked pages, left %d for their lock", rep.Moved, rep.Locked)
		}
	})
}

// The server says when a page was locked, whatever time a write gives: as
// locked_by comes to name someone, under the edit's own clock, and cleared
// with the lock.
func TestTheServerTimesALock(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		member, owner := w.users["member"], w.users["owner"]
		lockedAt := func() any { return w.rowFields("page", l.page)["locked_at"] }
		near := func(what string, h string) {
			t.Helper()
			s, _ := lockedAt().(string)
			at, err := time.Parse(time.RFC3339Nano, s)
			if err != nil || !at.Equal(hlcTime(h).Truncate(time.Microsecond)) {
				t.Errorf("%s: locked_at = %v, want %v", what, lockedAt(), hlcTime(h))
			}
		}
		old := "2001-01-01T00:00:00Z"
		h := later(10)
		wantStatus(t, w.push("member", op("page", l.page, h, map[string]any{"locked_by": member, "locked_at": old}))[0], "applied")
		near("a lock giving its own time", h)
		// A time alone changes nothing; nor does the same lock again.
		wantStatus(t, w.push("member", op("page", l.page, later(11), map[string]any{"locked_at": old}))[0], "applied")
		near("a time alone", h)
		wantStatus(t, w.push("member", op("page", l.page, later(12), map[string]any{"locked_by": member, "locked_at": old}))[0], "applied")
		near("the same lock again", h)
		// Someone else's lock is theirs from then.
		h = later(13)
		wantStatus(t, w.push("owner", op("page", l.page, h, map[string]any{"locked_by": owner}))[0], "applied")
		near("someone else's lock", h)
		// Unlocking clears it, whatever the write says.
		wantStatus(t, w.push("owner", op("page", l.page, later(14), map[string]any{"locked_by": nil, "locked_at": old}))[0], "applied")
		if at := lockedAt(); at != nil {
			t.Errorf("unlocked, locked_at = %v", at)
		}
		// locked_by alone is a lock, timed.
		h = later(15)
		wantStatus(t, w.push("member", op("page", l.page, h, map[string]any{"locked_by": member}))[0], "applied")
		near("locked_by alone", h)
	})
}

// A copy never writes into a page locked in the workspace copied to: a
// locked main page there stays as it is, and the copied one comes as a
// page under it, with what hangs off it.
func TestACopyLeavesALockedPageThereAlone(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		h := hlcAt(time.Now().Add(-time.Minute), "a")
		here, there, thread := syncer.MainPageID(f.ws), syncer.MainPageID(p.ws), uuid.NewString()
		mainHere := newPage(nil, nil, "")
		mainHere["body"] = "Our words"
		for _, res := range f.push("owner",
			op("page", here, h, mainHere),
			op("page_thread", thread, h, map[string]any{"page_id": here, "created_by": owner, "quote": ""}),
		) {
			wantStatus(t, res, "applied")
		}
		res, _, err := f.svc.Push(ctx, owner, p.ws, []syncer.Op{op("page", there, h, newPage(nil, nil, "")), lockOp(there, owner, 1)})
		must(t, err)
		for _, r := range res {
			wantStatus(t, r, "applied")
		}
		_, err = f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Wiki: true}, "seed-locked-main", false)
		must(t, err)
		rows := rowsOf(t, f, owner, p.ws)
		var under *syncer.Row
		for i, r := range rows {
			switch {
			case r.Entity == "page" && r.ID == there:
				if r.Fields["body"] != "" || r.Fields["locked_by"] != owner {
					t.Errorf("the locked main page there: %v", r.Fields)
				}
			case r.Entity == "page" && r.Fields["parent_id"] == there && r.Fields["body"] == "Our words":
				under = &rows[i]
			case r.Entity == "page_thread" && r.Fields["page_id"] == there:
				t.Errorf("a thread was copied onto the locked page: %v", r.Fields)
			}
		}
		if under == nil {
			t.Fatal("the main page copied didn't come as a page under the locked one")
		}
		threads := 0
		for _, r := range rows {
			if r.Entity == "page_thread" && r.Fields["page_id"] == under.ID {
				threads++
			}
		}
		if threads != 1 {
			t.Errorf("the page copied has %d threads, want 1", threads)
		}
	})
}

// What lets a copy write past a lock is only what it makes: a page, and
// rows on one it made. A row on a page locked before, or a change to a
// row there already, is held by the lock.
func TestACopyGoesPastOnlyItsOwnLocks(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		owner := w.users["owner"]
		wantStatus(t, w.push("member", lockOp(l.page, w.users["member"], 10))[0], "applied")
		thread := func(n int) syncer.Op {
			return op("page_thread", uuid.NewString(), later(n), map[string]any{"page_id": l.page, "created_by": owner, "quote": ""})
		}
		res, err := w.svc.ApplyCopied(ctx, owner, w.ws, thread(11))
		must(t, err)
		wantLocked(t, "a copy's thread on a page locked before it", res)
		res, err = w.svc.ApplyCopied(ctx, owner, w.ws, op("page", l.page, later(12), map[string]any{"body": "Copied over"}))
		must(t, err)
		wantLocked(t, "a copy's change to a locked page there", res)
		res, err = w.svc.ApplyCopied(ctx, owner, w.ws, thread(13), l.page)
		must(t, err)
		wantStatus(t, res, "applied")
	})
}

// A page of another workspace is missing, locked or not: a refusal never
// says whether it is locked.
func TestALockIsNoClueAcrossWorkspaces(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		wantStatus(t, w.push("member", lockOp(l.page, w.users["member"], 10))[0], "applied")
		outsider := uuid.NewString()
		must(t, w.st.CreateUser(ctx, sqlitedb.CreateUserParams{ID: outsider, Email: "out-" + outsider[:8] + "@example.com", Name: "Out", Now: store.Now()}))
		elsewhere := newHidden(t, w.st)
		must(t, w.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: elsewhere, UserID: outsider, Role: "owner", Now: store.Now()}))
		var said []string
		for i, page := range []string{l.page, l.sub} {
			res, _, err := w.svc.Push(ctx, outsider, elsewhere, []syncer.Op{
				op("page_thread", uuid.NewString(), later(11+i), map[string]any{"page_id": page, "created_by": outsider, "quote": ""}),
			})
			must(t, err)
			if res[0].Status != "rejected" || res[0].Code == syncer.LockedCode {
				t.Fatalf("a thread on a page of another workspace: %+v", res[0])
			}
			said = append(said, res[0].Message)
		}
		if said[0] != said[1] {
			t.Errorf("a locked page and an unlocked one answer apart: %q, %q", said[0], said[1])
		}
	})
}

// On Postgres a lock made while a change to the page is on its way holds
// that change: the change waits for it, then is refused.
func TestALockMadeMeanwhileHolds(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		if d.Dialect != db.Postgres {
			t.Skip("SQLite's writes take turns")
		}
		ctx := context.Background()
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		member := w.users["member"]
		for what, change := range map[string]syncer.Op{
			"a new title":   op("page", l.page, later(20), map[string]any{"title": "Meanwhile"}),
			"a new comment": op("page_comment", uuid.NewString(), later(20), map[string]any{"page_id": l.page, "thread_id": l.thread, "author_id": member, "body": "Meanwhile"}),
			"moving it":     op("page", l.main, later(20), map[string]any{"sort_key": "a9"}),
		} {
			target := l.page
			if what == "moving it" {
				// A lock under a page being moved holds it too.
				target = l.sub
			}
			tx, err := d.BeginTx(ctx, nil)
			must(t, err)
			_, err = tx.ExecContext(ctx, "UPDATE pages SET locked_by = $1, locked_at = now() WHERE id = $2", member, target)
			must(t, err)
			done := make(chan syncer.Result, 1)
			go func() {
				res, _, err := w.svc.Push(ctx, member, w.ws, []syncer.Op{change})
				if err != nil {
					res = []syncer.Result{{Status: "error", Message: err.Error()}}
				}
				done <- res[0]
			}()
			// Once the change waits on the lock, or is done, the lock lands.
			var res *syncer.Result
			for deadline := time.Now().Add(10 * time.Second); res == nil && time.Now().Before(deadline); {
				var waiting int
				must(t, d.QueryRowContext(ctx, "SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()").Scan(&waiting))
				if waiting > 0 {
					break
				}
				select {
				case r := <-done:
					res = &r
				case <-time.After(10 * time.Millisecond):
				}
			}
			must(t, tx.Commit())
			if res == nil {
				r := <-done
				res = &r
			}
			wantLocked(t, what, *res)
			_, err = d.ExecContext(ctx, "UPDATE pages SET locked_by = NULL, locked_at = NULL WHERE id = $1", target)
			must(t, err)
		}
	})
}

// Locking and unlocking are kept apart from the page's versions: however
// often a page is locked, what it said before stays in its history.
func TestLocksNeverCrowdOutVersions(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		l := newLockWorld(t, w)
		member := w.users["member"]
		n := 10
		for _, body := range []string{"First", "Second", "Third"} {
			wantStatus(t, w.push("member", op("page", l.page, later(n), map[string]any{"body": body}))[0], "applied")
			n++
		}
		for range 5 {
			var ops []syncer.Op
			for range 50 {
				ops = append(ops, lockOp(l.page, member, n), unlockOp(l.page, n+1))
				n += 2
			}
			for _, res := range w.push("member", ops...) {
				wantStatus(t, res, "applied")
			}
		}
		wantStatus(t, w.push("member", op("page", l.page, later(n), map[string]any{"body": "Fourth"}))[0], "applied")
		versions, err := w.svc.PageVersions(ctx, member, w.ws, l.page)
		must(t, err)
		var bodies []string
		events := 0
		for _, v := range versions {
			if v.Event == "" {
				bodies = append(bodies, v.Body)
			} else {
				events++
			}
		}
		if strings.Join(bodies, ",") != "Fourth,Third,Second,First" {
			t.Errorf("versions of the body: %q", bodies)
		}
		if events != 100 {
			t.Errorf("%d locks and unlocks kept, want the newest 100", events)
		}
		var stored int
		query := "SELECT COUNT(*) FROM page_versions WHERE page_id = ? AND event <> ''"
		if d.Dialect == db.Postgres {
			query = strings.Replace(query, "?", "$1", 1)
		}
		must(t, d.QueryRowContext(ctx, query, l.page).Scan(&stored))
		if stored != 100 {
			t.Errorf("%d locks and unlocks stored, want 100", stored)
		}
	})
}

// A copy of a locked page is the copy's, made by whoever copies it, with
// its lock as it was.
func TestACopiedLockIsNotItsAuthor(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner, member := f.users["owner"], f.users["member"]
		must(t, f.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: p.ws, UserID: member, Role: "member", Now: store.Now()}))
		h := hlcAt(time.Now().Add(-time.Minute), "a")
		main, page := syncer.MainPageID(f.shared), uuid.NewString()
		paint := newPage(f.shared, main, "Paint")
		paint["body"] = "Two coats"
		for _, res := range f.push("owner", op("page", main, h, newPage(f.shared, nil, "")), op("page", page, h, paint)) {
			wantStatus(t, res, "applied")
		}
		wantStatus(t, f.push("member", lockOp(page, member, 1))[0], "applied")
		_, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Pages: []string{page}, Into: syncer.IntoWiki}, "seed-credit", false)
		must(t, err)
		pages := titled(rowsOf(t, f, owner, p.ws), "page", "title", "Paint")
		if len(pages) != 1 || pages[0].Fields["locked_by"] != member {
			t.Fatalf("the copied page: %+v", pages)
		}
		versions, err := f.svc.PageVersions(ctx, owner, p.ws, pages[0].ID)
		must(t, err)
		for _, v := range versions {
			if v.Event == "" && v.ActorID != owner {
				t.Errorf("the copy's version is %s's, want the owner's, who copied it", v.ActorName)
			}
		}
	})
}

// A moving copy leaves a project whose wiki holds a locked page where it
// is, and says so.
func TestAMovingCopyLeavesALockedProject(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		h := hlcAt(time.Now().Add(-time.Minute), "a")
		main, page := syncer.MainPageID(f.shared), uuid.NewString()
		for _, res := range f.push("owner", op("page", main, h, newPage(f.shared, nil, "")), op("page", page, h, newPage(f.shared, main, "Paint")), lockOp(page, owner, 1)) {
			wantStatus(t, res, "applied")
		}
		rep, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Projects: []string{f.shared, f.private}, Move: true}, "seed-move-locked", false)
		must(t, err)
		if rep.Locked != 1 || rep.Moved != 1 {
			t.Errorf("moved %d, left %d for a lock; want 1 and 1", rep.Moved, rep.Locked)
		}
		if got := f.rowFields("project", f.shared)["deleted_at"]; got != nil {
			t.Errorf("the project with the locked page went to the trash at %v", got)
		}
		if got := f.rowFields("page", page)["locked_by"]; got != owner {
			t.Errorf("the locked page: locked_by %v", got)
		}
	})
}
