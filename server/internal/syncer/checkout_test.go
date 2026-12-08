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
	"github.com/locodarwin/mila/server/internal/ids"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// checkoutWorld is a project shared with the guest, holding a folder with
// a file of two versions, and an admin beside the owner, member and guest.
type checkoutWorld struct {
	*world
	project, folder, file, v1, v2 string
}

func newCheckoutWorld(t *testing.T, d *db.DB) checkoutWorld {
	t.Helper()
	ctx := context.Background()
	w := newWorld(t, d)
	admin := uuid.NewString()
	must(t, w.st.CreateUser(ctx, sqlitedb.CreateUserParams{ID: admin, Email: "admin-" + admin[:8] + "@example.com", Name: "admin", Now: store.Now()}))
	must(t, w.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: w.ws, UserID: admin, Role: "admin", Now: store.Now()}))
	w.users["admin"] = admin
	c := checkoutWorld{world: w, project: uuid.NewString(), folder: uuid.NewString()}
	wantStatus(t, w.push("owner", op("project", c.project, later(0), newProject("Proposals")))[0], "applied")
	wantStatus(t, w.push("owner", op("folder", c.folder, later(1), map[string]any{
		"project_id": c.project, "parent_id": nil, "name": "Drafts", "made_by": w.users["owner"]}))[0], "applied")
	w.share(c.project, true)
	up, err := w.svc.CreateFile(ctx, w.users["member"], w.ws, syncer.NewFile{ProjectID: c.project, FolderID: c.folder, Name: "Proposal.docx", Mime: "application/octet-stream", StorageKey: "k1", Size: 10}, syncer.Limits{})
	must(t, err)
	c.file, c.v1 = up.File.ID, up.Version.ID
	up, err = w.svc.AddFileVersion(ctx, w.users["member"], w.ws, c.file, "application/octet-stream", "k2", 12, syncer.Limits{}, false)
	must(t, err)
	c.v2 = up.Version.ID
	return c
}

func checkOutOp(file, who string, n int) syncer.Op {
	return op("file", file, later(n), map[string]any{"checked_out_by": who})
}

func checkInOp(file string, n int) syncer.Op {
	return op("file", file, later(n), map[string]any{"checked_out_by": nil})
}

func wantCheckedOut(t *testing.T, what string, res syncer.Result) {
	t.Helper()
	if res.Status != "rejected" || res.Code != syncer.CheckedOutCode {
		t.Errorf("%s: %s (%s, code %q), want refused for the check-out", what, res.Status, res.Message, res.Code)
	}
}

func wantCheckedOutErr(t *testing.T, what string, err error) {
	t.Helper()
	var e *apperr.Error
	if !errors.As(err, &e) || e.Kind != apperr.Conflict || e.Code != syncer.CheckedOutCode {
		t.Errorf("%s: %v, want refused for the check-out", what, err)
	}
}

// While a file is checked out, nobody but its holder makes a new version of
// it, by any route, deletes it or deletes its versions; renaming, moving
// and linking it stay open to everyone.
func TestACheckedOutFileHoldsItsVersions(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		c := newCheckoutWorld(t, d)
		member, owner := c.users["member"], c.users["owner"]

		// A check-out is in one's own name, and the server says since when.
		wantStatus(t, c.push("member", checkOutOp(c.file, owner, 10))[0], "rejected")
		wantStatus(t, c.push("member", checkOutOp(c.file, member, 11))[0], "applied")
		if f := c.rowFields("file", c.file); f["checked_out_by"] != member || f["checked_out_at"] == nil {
			t.Fatalf("the check-out: %v", f)
		}

		// The owner can't add a version, by upload or otherwise.
		err := c.svc.CanAddVersion(ctx, owner, c.ws, c.file)
		wantCheckedOutErr(t, "an upload's first check", err)
		if !strings.HasPrefix(err.Error(), "member has this file checked out since ") {
			t.Errorf("the refusal says %q", err)
		}
		_, err = c.svc.AddFileVersion(ctx, owner, c.ws, c.file, "application/octet-stream", "k3", 5, syncer.Limits{}, false)
		wantCheckedOutErr(t, "a new version", err)
		gone := time.Now().UTC().Format(time.RFC3339Nano)
		refused := map[string]syncer.Op{
			"deleting it":                 op("file", c.file, later(12), map[string]any{"deleted_at": gone}),
			"deleting a version":          op("file_version", c.v1, later(12), map[string]any{"deleted_at": gone}),
			"taking the check-out":        checkOutOp(c.file, owner, 12),
			"deleting the folder it's in": op("folder", c.folder, later(12), map[string]any{"deleted_at": gone}),
		}
		for what, o := range refused {
			wantCheckedOut(t, what, c.push("owner", o)[0])
		}
		// Nor through REST.
		_, _, err = c.write("owner", syncer.Write{Entity: "file_version", ID: c.v1, Mode: syncer.Update, Fields: fields(map[string]any{"deleted_at": gone})})
		wantCheckedOutErr(t, "a REST delete of a version", err)

		// Renaming, moving and linking it go through.
		task := uuid.NewString()
		for _, res := range c.push("owner",
			op("file", c.file, later(13), map[string]any{"name": "Proposal v2.docx"}),
			op("file", c.file, later(14), map[string]any{"folder_id": nil}),
			op("task", task, later(15), newTask(c.project, nil, "Send it")),
			op("task_file", ids.Pair(task, c.file), later(16), map[string]any{"task_id": task, "file_id": c.file, "added_by": owner})) {
			wantStatus(t, res, "applied")
		}

		// The holder does all of it.
		_, err = c.svc.AddFileVersion(ctx, member, c.ws, c.file, "application/octet-stream", "k4", 7, syncer.Limits{}, false)
		must(t, err)
		wantStatus(t, c.push("member", op("file_version", c.v1, later(17), map[string]any{"deleted_at": gone}))[0], "applied")
		if f := c.rowFields("file", c.file); f["checked_out_by"] != member {
			t.Fatalf("an upload without check_in ended the check-out: %v", f)
		}
		// An upload with check_in ends it, in one go.
		up, err := c.svc.AddFileVersion(ctx, member, c.ws, c.file, "application/octet-stream", "k5", 8, syncer.Limits{}, true)
		must(t, err)
		if up.File.Fields["checked_out_by"] != nil || up.File.Fields["checked_out_at"] != nil {
			t.Fatalf("checked in with an upload: %v", up.File.Fields)
		}
		// Then anyone may again.
		_, err = c.svc.AddFileVersion(ctx, owner, c.ws, c.file, "application/octet-stream", "k6", 9, syncer.Limits{}, false)
		must(t, err)
		wantStatus(t, c.push("owner", op("file_version", c.v2, later(18), map[string]any{"deleted_at": gone}))[0], "applied")
	})
}

// The holder checks a file in; owners and admins may release someone
// else's check-out, members may not; a guest checks out the files of the
// projects shared with them.
func TestWhoChecksFilesInAndOut(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		c := newCheckoutWorld(t, d)
		member, guest := c.users["member"], c.users["guest"]

		wantStatus(t, c.push("guest", checkOutOp(c.file, guest, 10))[0], "applied")
		_, err := c.svc.AddFileVersion(ctx, member, c.ws, c.file, "application/octet-stream", "k3", 5, syncer.Limits{}, false)
		wantCheckedOutErr(t, "a member's version of the guest's file", err)
		// A member can't release it, nor can the member check it in for them.
		wantCheckedOut(t, "a member releasing it", c.push("member", checkInOp(c.file, 11))[0])
		// The guest checks it in.
		wantStatus(t, c.push("guest", checkInOp(c.file, 12))[0], "applied")
		if f := c.rowFields("file", c.file); f["checked_out_by"] != nil || f["checked_out_at"] != nil {
			t.Fatalf("checked in: %v", f)
		}

		// An admin and an owner release someone else's.
		wantStatus(t, c.push("member", checkOutOp(c.file, member, 13))[0], "applied")
		wantStatus(t, c.push("guest", checkInOp(c.file, 14))[0], "rejected")
		wantStatus(t, c.push("admin", checkInOp(c.file, 15))[0], "applied")
		wantStatus(t, c.push("member", checkOutOp(c.file, member, 16))[0], "applied")
		wantStatus(t, c.push("owner", checkInOp(c.file, 17))[0], "applied")

		// A file in the trash isn't checked out.
		gone := time.Now().UTC().Format(time.RFC3339Nano)
		wantStatus(t, c.push("member", op("file", c.file, later(18), map[string]any{"deleted_at": gone}))[0], "applied")
		wantStatus(t, c.push("member", checkOutOp(c.file, member, 19))[0], "rejected")

		// Someone deleted from Mila leaves nothing checked out.
		wantStatus(t, c.push("member", op("file", c.file, later(20), map[string]any{"deleted_at": nil}))[0], "applied")
		wantStatus(t, c.push("member", checkOutOp(c.file, member, 21))[0], "applied")
		must(t, c.svc.Forget(ctx, c.ws, member))
		if f := c.rowFields("file", c.file); f["checked_out_by"] != nil {
			t.Fatalf("still checked out by someone who left: %v", f)
		}
	})
}

// Two people checking out the same file at once, as the app does (through
// the check-out action's REST write): one gets it, the other is refused,
// never both.
func TestCheckingOutAtOnce(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		c := newCheckoutWorld(t, d)
		done := make(chan error, 2)
		for _, role := range []string{"owner", "member"} {
			go func() {
				_, _, err := c.svc.Write(context.Background(), c.users[role], c.ws, syncer.Write{Entity: "file", ID: c.file, Mode: syncer.Update,
					Fields: fields(map[string]any{"checked_out_by": c.users[role]})})
				done <- err
			}()
		}
		a, b := <-done, <-done
		if (a == nil) == (b == nil) {
			t.Fatalf("both the same: %v / %v", a, b)
		}
		if a == nil {
			a = b
		}
		wantCheckedOutErr(t, "the second check-out", a)
	})
}
