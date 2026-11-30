package ownership_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/notify"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

func TestCopyRunsAsAJob(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d, 64<<20)
		f.fill()
		owner := f.users["owner"]
		to := uuid.NewString()
		must(t, f.st.CreateWorkspace(ctx, sqlitedb.CreateWorkspaceParams{ID: to, Name: "Personal", Slug: "personal-" + to[:8], Now: store.Now()}))
		must(t, f.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: to, UserID: owner, Role: "owner", Now: store.Now()}))
		req := syncer.CopyRequest{From: f.ws, To: to, Projects: []string{f.id("shared")}, Move: true}

		check, err := f.svc.CheckCopy(ctx, owner, req)
		must(t, err)
		if check.Copied["task"] != 4 || check.Moved != 1 {
			t.Fatalf("check %+v", check)
		}
		c, err := f.svc.StartCopy(ctx, owner, req)
		must(t, err)
		if c.Status != "queued" || c.FromName != "Team: Alpha" || c.ToName != "Personal" {
			t.Fatalf("copy %+v", c)
		}
		if _, err := f.svc.StartCopy(ctx, owner, req); err == nil {
			t.Error("a second copy started while one waits")
		}
		_, err = f.runner.RunDue(ctx)
		must(t, err)
		list, err := f.svc.Copies(ctx, owner)
		must(t, err)
		if len(list) != 1 || list[0].Status != "ready" || list[0].ToNow != "Personal" {
			t.Fatalf("copies %+v", list)
		}
		if len(f.told.kinds) == 0 || f.told.kinds[len(f.told.kinds)-1] != notify.ImportDone || f.told.titles[len(f.told.titles)-1] != "Copied into Personal" {
			t.Errorf("told %v %v", f.told.kinds, f.told.titles)
		}
		// The file is the same file, not a second one.
		snap, err := f.sync.Bootstrap(ctx, owner, to)
		must(t, err)
		var att *syncer.Row
		for i, r := range snap.Rows {
			if r.Entity == "attachment" {
				att = &snap.Rows[i]
			}
		}
		orig, err := f.sync.Bootstrap(ctx, owner, f.ws)
		must(t, err)
		var was *syncer.Row
		for i, r := range orig.Rows {
			if r.Entity == "attachment" {
				was = &orig.Rows[i]
			}
			if r.Entity == "project" && r.ID == f.id("shared") && r.Fields["deleted_at"] == nil {
				t.Error("the project moved, but is not in the trash")
			}
		}
		if att == nil || was == nil || att.Fields["storage_key"] != was.Fields["storage_key"] || att.ID == was.ID {
			t.Errorf("attachment there %v, here %v", att, was)
		}
	})
}
