package syncer_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// A task's files and a page's are found at the same address by their ID,
// so an import keeping its IDs cannot take a page file's ID for a task's
// file (someone who saw the address could otherwise hide the page's file
// from its own workspace), and a row of another workspace never hides
// this one's however it came to share an ID.
func TestAnImportKeepingIDsCannotHideAnotherWorkspacesFiles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		victim := newWorld(t, d)
		owner := victim.users["owner"]
		home := syncer.MainPageID(victim.ws)
		wantStatus(t, victim.push("owner", op("page", home, later(0), newPage(nil, nil, "Team")))[0], "applied")
		pageFile := func(id string) {
			t.Helper()
			_, err := victim.svc.CreateAttachment(ctx, owner, victim.ws, syncer.NewAttachment{ID: id, PageID: home, Filename: "plan.pdf", Mime: "application/pdf", StorageKey: "k-" + id, Size: 1})
			must(t, err)
		}
		taken := uuid.NewString()
		pageFile(taken)

		f := fill(t, d)
		importer := f.users["owner"]
		dump, err := f.svc.Dump(ctx, importer, f.ws)
		must(t, err)
		must(t, f.st.PurgeWorkspace(ctx, f.ws))
		taskFile := func(id string) syncer.Row {
			return syncer.Row{Entity: "attachment", ID: id, Clocks: map[string]string{}, Fields: map[string]any{
				"task_id": f.task, "filename": "squat.pdf", "mime": "application/pdf", "size": 1,
				"storage_key": "squat-" + id, "uploaded_by": importer, "deleted_at": nil,
			}}
		}
		restore := func(rows []syncer.Row) (string, error) {
			into := newHidden(t, f.st)
			must(t, f.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: into, UserID: importer, Role: "owner", Now: store.Now()}))
			_, err := f.svc.Restore(ctx, into, rows, dump.Activity, syncer.RestoreOptions{FreshIDs: false, Owner: importer, Exporter: importer, From: f.ws})
			return into, err
		}
		if _, err := restore(append(dump.Rows, taskFile(taken))); apperr.KindOf(err) != apperr.Conflict {
			t.Fatalf("an import taking a page file's ID for a task's file = %v, want a conflict", err)
		}

		// A task's file of another workspace under an ID this workspace's
		// page file holds too (made here after the import, say): each
		// workspace finds its own.
		twice := uuid.NewString()
		into, err := restore(append(dump.Rows, taskFile(twice)))
		must(t, err)
		pageFile(twice)
		got, err := victim.svc.Attachment(ctx, owner, victim.ws, twice)
		if err != nil || got.Entity != "page_attachment" || got.Fields["filename"] != "plan.pdf" {
			t.Fatalf("the page's file = %+v, %v", got, err)
		}
		got, err = f.svc.Attachment(ctx, importer, into, twice)
		if err != nil || got.Entity != "attachment" || got.Fields["filename"] != "squat.pdf" {
			t.Fatalf("the importer's own file = %+v, %v", got, err)
		}
		if _, err := f.svc.Attachment(ctx, importer, into, taken); apperr.KindOf(err) != apperr.NotFound {
			t.Fatalf("another workspace's page file = %v, want not found", err)
		}
	})
}
