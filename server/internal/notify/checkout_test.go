package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// The holder of a check-out hears when an owner releases it, and once when
// they have had it three days; the notice leads to the file.
func TestCheckoutNotices(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		up, err := w.sync.CreateFile(w.ctx, w.users["member"], w.ws, syncer.NewFile{ProjectID: w.project, Name: "Proposal.docx", Mime: "application/octet-stream", StorageKey: "k1", Size: 3}, syncer.Limits{})
		must(t, err)
		file := up.File.ID

		// Checking out and in tells nobody.
		w.push("member", "file", file, map[string]any{"checked_out_by": w.users["member"]})
		w.push("member", "file", file, map[string]any{"checked_out_by": nil})
		w.run()
		want(t, w.inbox("member"))

		// Released by the owner: the member hears, from the owner.
		w.push("member", "file", file, map[string]any{"checked_out_by": w.users["member"]})
		w.push("owner", "file", file, map[string]any{"checked_out_by": nil})
		w.run()
		want(t, w.inbox("member"), "file_checkout: Shawn released your check-out of Proposal.docx")
		want(t, w.inbox("owner"))
		page, err := w.svc.List(w.ctx, w.users["member"], "", 10)
		must(t, err)
		if url := page.Items[0].URL; url != "/projects/"+w.project+"?file="+file+"&tab=files&ws="+w.ws {
			t.Errorf("leads to %s", url)
		}

		// Held four days: one reminder, then no more for that check-out.
		w.push("guest", "file", file, map[string]any{"checked_out_by": w.users["guest"]})
		w.clock = time.Now().Add(4 * 24 * time.Hour)
		must(t, w.svc.RemindCheckouts(w.ctx))
		must(t, w.svc.RemindCheckouts(w.ctx))
		want(t, w.inbox("guest"), "file_checkout: You still have Proposal.docx checked out")
		// One held a day isn't due yet.
		w.push("guest", "file", file, map[string]any{"checked_out_by": nil})
		w.push("owner", "file", file, map[string]any{"checked_out_by": w.users["owner"]})
		w.clock = time.Now().Add(24 * time.Hour)
		must(t, w.svc.RemindCheckouts(w.ctx))
		want(t, w.inbox("owner"))

		// A guest no longer shown the project no longer sees what it said.
		q := "DELETE FROM project_access WHERE project_id = ? AND user_id = ?"
		if d.Dialect == db.Postgres {
			q = "DELETE FROM project_access WHERE project_id = $1 AND user_id = $2"
		}
		_, err = d.ExecContext(w.ctx, q, w.project, w.users["guest"])
		must(t, err)
		want(t, w.inbox("guest"))
		if got := strings.Join(w.inbox("member"), "|"); !strings.Contains(got, "released") {
			t.Errorf("member's list: %s", got)
		}
	})
}
