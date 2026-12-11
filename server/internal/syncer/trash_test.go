package syncer_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// A deletion stays in the trash for its full time, counted by the server's
// clock from when it took the deletion, whatever deleted_at says. A member's
// push, a REST write and a guest's push naming a time long past or far
// ahead all leave the row listed and kept, and so does a delete made on a
// device that was offline for days; only once the server's own time has
// passed does Purge take them, with what is under them.
func TestTheTrashKeepsWhatClientsBackdate(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		start := time.Now().UTC().Truncate(time.Millisecond)
		clock := start
		w.svc.SetNow(func() time.Time { return clock })
		tick := func() string {
			clock = clock.Add(time.Second)
			return hlcAt(clock, "dev")
		}
		const past, future = "2000-01-01T00:00:00Z", "2999-01-01T00:00:00Z"

		home, shared, emptied := uuid.NewString(), uuid.NewString(), uuid.NewString()
		w.push("owner",
			op("project", home, tick(), newProject("Home")),
			op("project", shared, tick(), newProject("Shared")),
			op("project", emptied, tick(), newProject("Old")),
		)
		w.share(shared, true)
		// The device that goes offline has the task from before then.
		offlineAt := clock.Add(-5 * 24 * time.Hour)
		made := map[string]string{"offline": uuid.NewString()}
		wantStatus(t, w.push("owner", op("task", made["offline"], hlcAt(offlineAt.Add(-time.Hour), "away"), newTask(home, nil, "offline")))[0], "applied")
		for _, name := range []string{"pushed", "pushedAhead", "patched", "patchedAhead", "guest", "under"} {
			project := home
			switch name {
			case "guest":
				project = shared
			case "under":
				project = emptied
			}
			made[name] = uuid.NewString()
			wantStatus(t, w.push("owner", op("task", made[name], tick(), newTask(project, nil, name)))[0], "applied")
		}

		// Deleted far ahead first, so the list is seen to go by when the
		// server took each deletion rather than by what it says.
		wantStatus(t, w.push("member", op("task", made["pushedAhead"], tick(), map[string]any{"deleted_at": future}))[0], "applied")
		wantStatus(t, w.push("member", op("task", made["pushed"], tick(), map[string]any{"deleted_at": past}))[0], "applied")
		wantStatus(t, w.push("member", op("project", emptied, tick(), map[string]any{"deleted_at": past}))[0], "applied")
		wantStatus(t, w.push("guest", op("task", made["guest"], tick(), map[string]any{"deleted_at": past}))[0], "applied")
		tick()
		w.mustWrite("member", syncer.Write{Entity: "task", ID: made["patched"], Mode: syncer.Update, Fields: fields(map[string]any{"deleted_at": past})})
		tick()
		w.mustWrite("member", syncer.Write{Entity: "task", ID: made["patchedAhead"], Mode: syncer.Update, Fields: fields(map[string]any{"deleted_at": future})})
		// Deleted on a device five days ago, sent only now: the device's
		// time is kept as it said, and the stay counts from now.
		wantStatus(t, w.push("member", op("task", made["offline"], hlcAt(offlineAt, "away"), map[string]any{"deleted_at": offlineAt.Format(time.RFC3339Nano)}))[0], "applied")
		if got := w.taskFields(made["offline"])["deleted_at"]; got != offlineAt.Format(time.RFC3339Nano) {
			t.Fatalf("the offline delete is stored as %v, want the device's %s", got, offlineAt.Format(time.RFC3339Nano))
		}
		deleted := []string{made["pushed"], made["pushedAhead"], made["patched"], made["patchedAhead"], made["offline"], made["guest"], emptied}

		inTrash := func(role string) map[string]bool {
			t.Helper()
			trash, err := w.svc.Trash(ctx, w.users[role], w.ws)
			must(t, err)
			out := map[string]bool{}
			for _, r := range trash {
				out[r.ID] = true
			}
			return out
		}
		kept := func(when string) {
			t.Helper()
			listed := inTrash("owner")
			for _, id := range deleted {
				if !listed[id] {
					t.Fatalf("%s: %s is not in the trash", when, id)
				}
			}
			if !inTrash("guest")[made["guest"]] {
				t.Fatalf("%s: the guest's deletion is not in their trash", when)
			}
			n, err := w.svc.Purge(ctx)
			must(t, err)
			if n != 0 {
				t.Fatalf("%s: purged %d rows, want none", when, n)
			}
			for _, id := range append(deleted, made["under"]) {
				table := "tasks"
				if id == emptied {
					table = "projects"
				}
				if w.count(table, "id = ?", id) != 1 {
					t.Fatalf("%s: %s is gone", when, id)
				}
			}
		}
		kept("just deleted")

		trash, err := w.svc.Trash(ctx, w.users["owner"], w.ws)
		must(t, err)
		var tasks []string
		for _, r := range trash {
			if r.Entity == "task" {
				tasks = append(tasks, r.ID)
			}
		}
		if len(tasks) == 0 || tasks[0] != made["offline"] || tasks[len(tasks)-1] != made["pushedAhead"] {
			t.Fatalf("trash order %v: want the last deletion taken (%s) first and the first (%s) last", tasks, made["offline"], made["pushedAhead"])
		}

		// Brought back from the trash it is live again, and stays so.
		w.push("member", op("task", made["pushed"], tick(), map[string]any{"deleted_at": nil}))
		deleted = deleted[1:]

		taken := clock
		clock = taken.Add(syncer.TrashDays*24*time.Hour - time.Minute)
		kept("a minute short of the full time")

		clock = taken.Add(syncer.TrashDays*24*time.Hour + time.Minute)
		n, err := w.svc.Purge(ctx)
		must(t, err)
		if n != int64(len(deleted)) {
			t.Fatalf("purged %d rows, want %d", n, len(deleted))
		}
		if len(inTrash("owner")) != 0 {
			t.Fatal("the trash still lists what was purged")
		}
		for _, id := range deleted {
			if w.count("tasks", "id = ?", id)+w.count("projects", "id = ?", id) != 0 {
				t.Fatalf("%s survived the purge", id)
			}
		}
		if w.count("tasks", "id = ?", made["under"]) != 0 {
			t.Fatal("the task in the purged project survived it")
		}
		if w.count("tasks", "id = ? AND deleted_at IS NULL", made["pushed"]) != 1 {
			t.Fatal("the task brought back was purged")
		}
	})
}

// Undoing a batch that brought a row back from the trash puts back the
// deleted_at it had, however old; the row is in the trash again for its
// full time from the undo.
func TestUndoingARestoreKeepsTheTrashTime(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		start := time.Now().UTC().Truncate(time.Millisecond)
		clock := start
		w.svc.SetNow(func() time.Time { return clock })
		const past = "2000-01-01T00:00:00Z"
		task := w.mustWrite("owner", syncer.Write{Entity: "task", Mode: syncer.Create, Fields: fields(map[string]any{"title": "Fence"})}).ID
		clock = clock.Add(time.Second)
		w.mustWrite("owner", syncer.Write{Entity: "task", ID: task, Mode: syncer.Update, Fields: fields(map[string]any{"deleted_at": past})})
		clock = clock.Add(time.Second)
		const batch = "restore-run"
		w.mustWrite("owner", syncer.Write{Entity: "task", ID: task, Mode: syncer.Update, Batch: batch, Fields: fields(map[string]any{"deleted_at": nil})})

		clock = clock.Add(time.Hour)
		got, err := w.svc.UndoBatch(ctx, w.users["owner"], w.ws, batch)
		must(t, err)
		if got.Undone != 1 {
			t.Fatalf("undone %d, kept %+v", got.Undone, got.Kept)
		}
		rec, err := w.svc.Get(ctx, w.users["owner"], w.ws, "task", task)
		must(t, err)
		if rec.Fields["deleted_at"] != past {
			t.Fatalf("deleted_at after the undo = %v, want %s", rec.Fields["deleted_at"], past)
		}
		undone := clock
		for _, at := range []time.Time{undone, undone.Add(syncer.TrashDays*24*time.Hour - time.Minute)} {
			clock = at
			trash, err := w.svc.Trash(ctx, w.users["owner"], w.ws)
			must(t, err)
			if len(trash) != 1 || trash[0].ID != task {
				t.Fatalf("trash at %s = %+v", at, trash)
			}
			// The trash says when the server took it, which the purge goes
			// by, not the deleted_at the device sent.
			if trash[0].TrashedAt == nil || !trash[0].TrashedAt.Equal(undone) {
				t.Fatalf("trashed at %v, want %s", trash[0].TrashedAt, undone)
			}
			if n, err := w.svc.Purge(ctx); err != nil || n != 0 {
				t.Fatalf("purge at %s: %d, %v", at, n, err)
			}
		}
		clock = undone.Add(syncer.TrashDays*24*time.Hour + time.Minute)
		if n, err := w.svc.Purge(ctx); err != nil || n != 1 {
			t.Fatalf("purge after the full time: %d, %v", n, err)
		}
	})
}
