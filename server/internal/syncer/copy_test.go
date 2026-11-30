package syncer_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/recur"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// personal is a second workspace of the filled one's owner, the member not
// in it, with a project called "shared" (any case), its status "TO DO", a
// label "URGENT" and a choice field "Size" lacking the choice "Large".
type personal struct {
	ws, project, status, label, field string
}

func newPersonal(t *testing.T, f *filled) personal {
	t.Helper()
	ctx := context.Background()
	p := personal{ws: uuid.NewString(), project: uuid.NewString(), status: uuid.NewString(), label: uuid.NewString(), field: uuid.NewString()}
	now := store.Now()
	must(t, f.st.CreateWorkspace(ctx, sqlitedb.CreateWorkspaceParams{ID: p.ws, Name: "Personal", Slug: "personal-" + p.ws[:8], Now: now}))
	must(t, f.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: p.ws, UserID: f.users["owner"], Role: "owner", Now: now}))
	h := hlcAt(time.Now().Add(-time.Minute), "p")
	res, _, err := f.svc.Push(ctx, f.users["owner"], p.ws, []syncer.Op{
		op("project", p.project, h, newProject("shared")),
		op("status", p.status, h, newStatus(p.project, "TO DO", "todo")),
		op("label", p.label, h, map[string]any{"name": "URGENT", "color": "blue", "sort_key": "a0", "deleted_at": nil}),
		op("custom_field", p.field, h, map[string]any{"project_id": nil, "name": "Size", "type": "select",
			"options": []map[string]string{{"id": "s1", "name": "Small", "color": "blue"}}, "sort_key": "a0", "deleted_at": nil}),
	})
	must(t, err)
	for _, r := range res {
		wantStatus(t, r, "applied")
	}
	return p
}

// jsonOf is a field's value as JSON, as the server sends it.
func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func rowsOf(t *testing.T, f *filled, userID, ws string) []syncer.Row {
	t.Helper()
	snap, err := f.svc.Bootstrap(context.Background(), userID, ws)
	must(t, err)
	return snap.Rows
}

func titled(rows []syncer.Row, entity, field, value string) []syncer.Row {
	var out []syncer.Row
	for _, r := range rows {
		if r.Entity == entity && r.Fields[field] == value {
			out = append(out, r)
		}
	}
	return out
}

func TestCopyEverything(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		req := syncer.CopyRequest{From: f.ws, To: p.ws, Everything: true}

		check, err := f.svc.Copy(ctx, owner, req, "seed-1", true)
		must(t, err)
		if len(rowsOf(t, f, owner, p.ws)) != 4 {
			t.Fatal("a check wrote something")
		}
		// Shared joins "shared"; Private comes new. The member is not in
		// Personal: their comment is credited to the owner, their
		// assignment stays behind.
		if strings.Join(check.Joined, ",") != "shared" || strings.Join(check.Made, ",") != "Private" ||
			check.Copied["task"] != 4 || check.Left["task_assignee"] != 1 || check.Credited != 1 || check.Views != 1 {
			t.Fatalf("check %+v", check)
		}

		rep, err := f.svc.Copy(ctx, owner, req, "seed-1", false)
		must(t, err)
		if rep.Copied["task"] != 4 || rep.Copied["comment"] != 1 || rep.Left["task_assignee"] != 1 {
			t.Fatalf("report %+v", rep)
		}
		rows := rowsOf(t, f, owner, p.ws)
		if n := len(titled(rows, "project", "name", "Shared")); n != 0 {
			t.Errorf("Shared made again (%d) instead of joining shared", n)
		}
		task := titled(rows, "task", "title", "Write the report")
		if len(task) != 1 {
			t.Fatalf("tasks %v", titled(rows, "task", "title", "Write the report"))
		}
		tk := task[0]
		if tk.ID == f.task || tk.Fields["project_id"] != p.project || tk.Fields["status_id"] != p.status {
			t.Errorf("task not placed: %+v", tk.Fields)
		}
		sub := titled(rows, "task", "title", "Subtask")
		if len(sub) != 1 || sub[0].Fields["parent_id"] != tk.ID {
			t.Errorf("subtask %+v", sub)
		}
		// Statuses, labels and fields matched by name; the choice missing
		// is added to the field there.
		if find(rows, "task_label", syncer.PairID(tk.ID, p.label)) == nil {
			t.Error("label not matched by name")
		}
		v := find(rows, "custom_field_value", syncer.PairID(tk.ID, p.field))
		if v == nil || jsonOf(v.Fields["value"]) != `"o1"` {
			t.Errorf("field value %+v", v)
		}
		field := find(rows, "custom_field", p.field)
		var opts []any
		_ = json.Unmarshal([]byte(jsonOf(field.Fields["options"])), &opts)
		if len(opts) != 2 {
			t.Errorf("choices there: %v", field.Fields["options"])
		}
		for _, c := range titled(rows, "comment", "task_id", tk.ID) {
			if c.Fields["author_id"] != owner {
				t.Errorf("comment by %v, want the owner", c.Fields["author_id"])
			}
		}
		// A repeating task's next keeps the app's ID for it.
		var first, next *syncer.Row
		for i, r := range titled(rows, "task", "title", "Water plants") {
			if r.Fields["created_by"] != nil {
				next = &titled(rows, "task", "title", "Water plants")[i]
			} else {
				first = &titled(rows, "task", "title", "Water plants")[i]
			}
		}
		if first == nil || next == nil || next.ID != recur.NextTaskID(first.ID) {
			t.Errorf("series not followed: %v %v", first, next)
		}
		// The trash stays behind; the originals stay where they were.
		if len(titled(rows, "task", "title", "Old idea")) != 0 {
			t.Error("a task in the trash came across")
		}
		if find(rowsOf(t, f, owner, f.ws), "task", f.task) == nil {
			t.Error("original gone without Move")
		}

		// The same copy again (cut short and run again) makes nothing new.
		before := len(rowsOf(t, f, owner, p.ws))
		_, err = f.svc.Copy(ctx, owner, req, "seed-1", false)
		must(t, err)
		if after := len(rowsOf(t, f, owner, p.ws)); after != before {
			t.Errorf("running it again made %d rows", after-before)
		}
	})
}

func TestCopySingleTasksAndMove(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		// The report goes to the Inbox, with its subtask, and leaves the
		// original in the trash.
		rep, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Tasks: []string{f.task}, Into: syncer.IntoInbox, Move: true}, "seed-2", false)
		must(t, err)
		if rep.Copied["task"] != 2 || rep.Moved != 1 {
			t.Fatalf("report %+v", rep)
		}
		rows := rowsOf(t, f, owner, p.ws)
		tk := titled(rows, "task", "title", "Write the report")
		if len(tk) != 1 || tk[0].Fields["project_id"] != nil || tk[0].Fields["status_id"] != nil {
			t.Fatalf("task %+v", tk)
		}
		if len(titled(rows, "task", "parent_id", tk[0].ID)) != 1 {
			t.Error("subtask did not come along")
		}
		// A project's field does not apply in the Inbox; the workspace's does.
		if find(rows, "custom_field_value", syncer.PairID(tk[0].ID, p.field)) == nil {
			t.Error("workspace field's value lost")
		}
		orig := find(rowsOf(t, f, owner, f.ws), "task", f.task)
		if orig != nil && orig.Fields["deleted_at"] == nil {
			t.Error("original not moved to the trash")
		}

		// Into a project there by its ID.
		rep, err = f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Tasks: []string{f.first}, Into: p.project}, "seed-3", false)
		must(t, err)
		if rep.Copied["task"] != 1 {
			t.Fatalf("report %+v", rep)
		}
		if got := titled(rowsOf(t, f, owner, p.ws), "task", "project_id", p.project); len(got) != 1 {
			t.Errorf("into the project: %v", got)
		}
	})
}

func TestCopyWikis(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		h := hlcAt(time.Now().Add(-time.Minute), "a")
		main, page, sub := syncer.MainPageID(f.shared), uuid.NewString(), uuid.NewString()
		body := newPage(f.shared, main, "Paint")
		body["body"] = "See [the report](/projects/" + f.shared + "?task=" + f.task + ")."
		mainPage := newPage(f.shared, nil, "")
		mainPage["body"] = "About the house."
		for _, res := range f.push("owner",
			op("page", main, h, mainPage),
			op("page", page, h, body),
			op("page", sub, h, newPage(f.shared, page, "Colors")),
		) {
			wantStatus(t, res, "applied")
		}
		// The project's wiki comes with it, its main page's text to the main
		// page there (none yet), links pointing at the copies.
		_, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Projects: []string{f.shared}}, "seed-4", false)
		must(t, err)
		rows := rowsOf(t, f, owner, p.ws)
		there := find(rows, "page", syncer.MainPageID(p.project))
		if there == nil || there.Fields["body"] != "About the house." {
			t.Fatalf("main page there: %+v", there)
		}
		paint := titled(rows, "page", "title", "Paint")
		tk := titled(rows, "task", "title", "Write the report")
		if len(paint) != 1 || len(tk) != 1 || paint[0].Fields["parent_id"] != there.ID {
			t.Fatalf("paint %+v", paint)
		}
		if want := "See [the report](/projects/" + p.project + "?task=" + tk[0].ID + ")."; paint[0].Fields["body"] != want {
			t.Errorf("body %q, want %q", paint[0].Fields["body"], want)
		}
		if c := titled(rows, "page", "title", "Colors"); len(c) != 1 || c[0].Fields["parent_id"] != paint[0].ID {
			t.Errorf("subpage %+v", c)
		}

		// A single page into the workspace's wiki, which has no main page
		// yet: it is made, and the page goes under it with its subpage.
		_, err = f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Pages: []string{page}, Into: syncer.IntoWiki}, "seed-5", false)
		must(t, err)
		rows = rowsOf(t, f, owner, p.ws)
		wsMain := find(rows, "page", syncer.MainPageID(p.ws))
		var mine []syncer.Row
		for _, r := range titled(rows, "page", "title", "Paint") {
			if r.Fields["project_id"] == nil {
				mine = append(mine, r)
			}
		}
		if wsMain == nil || len(mine) != 1 || mine[0].Fields["parent_id"] != wsMain.ID {
			t.Fatalf("workspace wiki: main %v, pages %+v", wsMain, mine)
		}

		// The same wiki again: the main page there has text now, so this
		// one's comes as a page named after the project.
		_, err = f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Projects: []string{f.shared}}, "seed-6", false)
		must(t, err)
		if got := titled(rowsOf(t, f, owner, p.ws), "page", "title", "Shared"); len(got) != 1 || got[0].Fields["parent_id"] != there.ID {
			t.Errorf("main page as a page: %+v", got)
		}
	})
}

func TestCopyRefusesGuests(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		must(t, f.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: p.ws, UserID: f.users["guest"], Role: "member", Now: store.Now()}))
		_, err := f.svc.Copy(ctx, f.users["guest"], syncer.CopyRequest{From: f.ws, To: p.ws, Everything: true}, "seed", true)
		var e *apperr.Error
		if !errors.As(err, &e) || e.Kind != apperr.Forbidden {
			t.Fatalf("a guest copied: %v", err)
		}
		_, err = f.svc.Copy(ctx, f.users["member"], syncer.CopyRequest{From: f.ws, To: p.ws, Everything: true}, "seed", true)
		if !errors.As(err, &e) || e.Kind != apperr.NotFound {
			t.Fatalf("copied into a workspace they are not in: %v", err)
		}
	})
}
