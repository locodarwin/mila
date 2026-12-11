package accounts_test

import (
	"context"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Two owners acting on each other at once never leave a workspace with no
// owner. Here one owner's change is still open (Bea already made an admin,
// not yet committed) when the other's begins: on Postgres the second must
// wait for the first and count again, rather than count the owners as they
// were. SQLite runs one write at a time already.
func TestOwnersActingAtOnceKeepAnOwner(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t)
		for name, act := range map[string]func(ws string, bea store.User) error{
			"Bea makes Shawn an admin": func(ws string, bea store.User) error {
				return f.svc.ChangeRole(ctx, bea.ID, ws, owner.User.ID, authz.Admin)
			},
			"Bea removes Shawn": func(ws string, bea store.User) error {
				return f.svc.RemoveMember(ctx, bea.ID, ws, owner.User.ID)
			},
			"Shawn leaves": func(ws string, _ store.User) error {
				return f.svc.RemoveMember(ctx, owner.User.ID, ws, owner.User.ID)
			},
		} {
			ws, err := f.svc.CreateWorkspace(ctx, owner.User.ID, name)
			if err != nil {
				t.Fatal(err)
			}
			bea := f.join(t, owner.User, ws.ID, "bea."+ws.ID[:8]+"@example.com", "Bea", authz.Owner)
			done := make(chan error, 1)
			err = f.st.InTx(ctx, func(q store.Queries) error {
				// Shawn makes Bea an admin, as ChangeRole would, and Bea's
				// own change starts before his commits.
				if err := q.LockOwners(ctx, ws.ID); err != nil {
					return err
				}
				if err := q.UpdateMemberRole(ctx, sqlitedb.UpdateMemberRoleParams{WorkspaceID: ws.ID, UserID: bea.ID, Role: string(authz.Admin)}); err != nil {
					return err
				}
				go func() { done <- act(ws.ID, bea) }()
				time.Sleep(300 * time.Millisecond)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := <-done; accounts.KindOf(err) != accounts.Conflict && accounts.KindOf(err) != accounts.Forbidden {
				t.Errorf("%s: got %v, want it refused", name, err)
			}
			n, err := f.st.CountOwners(ctx, ws.ID)
			if err != nil || n != 1 {
				t.Errorf("%s: %d owners, %v", name, n, err)
			}
		}
	})
}
