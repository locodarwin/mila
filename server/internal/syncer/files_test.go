package syncer_test

import (
	"context"
	"errors"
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

// fileOf takes an upload's answer and gives its file's and version's IDs.
func fileOf(t *testing.T) func(*syncer.Upload, error) (string, string) {
	return func(up *syncer.Upload, err error) (string, string) {
		t.Helper()
		must(t, err)
		return up.File.ID, up.Version.ID
	}
}

func TestFiles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		owner, guest := f.users["owner"], f.users["guest"]
		none := syncer.Limits{}

		// A dropped folder's file: its folder is made, and found again by
		// its name in any case.
		logo, _ := fileOf(t)(f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Dirs: []string{"Brand"}, Name: "logo.svg", Mime: "image/svg+xml", StorageKey: "k1", Size: 100}, none))
		dark, _ := fileOf(t)(f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Dirs: []string{"brand"}, Name: "logo-dark.png", Mime: "image/png", StorageKey: "k2", Size: 50}, none))
		plan, planV1 := fileOf(t)(f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{ProjectID: f.shared, Name: "Plan.docx", Mime: "application/octet-stream", StorageKey: "k3", Size: 30}, none))
		rows := rowsOf(t, f, owner, f.ws)
		if n := counts(rows)["folder"]; n != 1 {
			t.Fatalf("%d folders made, want 1 (Brand, found again)", n)
		}
		var brand string
		for _, r := range rows {
			if r.Entity == "file" && (r.ID == logo || r.ID == dark) {
				if brand == "" {
					brand, _ = r.Fields["folder_id"].(string)
				}
				if r.Fields["folder_id"] != brand || brand == "" {
					t.Fatalf("file %v is not in Brand", r.Fields)
				}
			}
		}

		// A new version is the next number; what Files hold counts every one.
		up, err := f.svc.AddFileVersion(ctx, owner, f.ws, plan, "application/octet-stream", "k4", 70, none, false)
		must(t, err)
		if up.Version.Fields["number"] != int64(2) {
			t.Fatalf("second version is number %v", up.Version.Fields["number"])
		}
		if used, err := f.svc.FilesUsed(ctx, f.ws); err != nil || used != 250 {
			t.Fatalf("FilesUsed = %d, %v; want 250", used, err)
		}

		// Guests see the files of the projects shared with them, never
		// Workspace Files, and add files only there.
		got := counts(rowsOf(t, f, guest, f.ws))
		if got["folder"] != 0 || got["file"] != 1 || got["file_version"] != 2 {
			t.Fatalf("a guest sees %v", got)
		}
		if err := f.svc.CanAddFile(ctx, guest, f.ws, "", ""); apperr.KindOf(err) != apperr.Forbidden {
			t.Fatalf("a guest adding to Workspace Files: %v", err)
		}
		must(t, f.svc.CanAddFile(ctx, guest, f.ws, f.shared, ""))
		if err := f.svc.CanAddFile(ctx, guest, f.ws, f.private, ""); apperr.KindOf(err) != apperr.NotFound {
			t.Fatalf("a guest adding to a project not theirs: %v", err)
		}
		if _, _, err := f.svc.FileVersion(ctx, guest, f.ws, planV1); err != nil {
			t.Fatalf("a guest reading their project's file: %v", err)
		}

		// Limits: past the workspace's, nothing is made.
		_, err = f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Name: "big.bin", Mime: "application/octet-stream", StorageKey: "k5", Size: 51}, syncer.Limits{Workspace: 300})
		if !errors.Is(err, syncer.ErrOverLimit) {
			t.Fatalf("past the limit: %v", err)
		}
		_, err = f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Dirs: []string{"New"}, Name: "big.bin", Mime: "application/octet-stream", StorageKey: "k5", Size: 51}, syncer.Limits{Workspace: 300})
		if !errors.Is(err, syncer.ErrOverLimit) || counts(rowsOf(t, f, owner, f.ws))["folder"] != 1 {
			t.Fatalf("a refused upload left a folder behind, or: %v", err)
		}
		must(t, f.svc.SetFileLimits(ctx, syncer.Limits{Workspace: 1 << 20, File: 0}))
		if l, err := f.svc.FileLimits(ctx); err != nil || l.Workspace != 1<<20 || l.File != 0 {
			t.Fatalf("FileLimits = %+v, %v", l, err)
		}

		h := hlcAt(time.Now(), "f")
		// Files are made by uploads alone.
		wantStatus(t, f.push("owner", op("file", uuid.NewString(), h, map[string]any{"name": "x", "uploaded_by": owner}))[0], "rejected")
		// A folder never goes inside itself; a folder or file stays in its
		// folder's project.
		a, b := uuid.NewString(), uuid.NewString()
		wantStatus(t, f.push("owner", op("folder", a, h, map[string]any{"name": "A", "made_by": owner}))[0], "applied")
		wantStatus(t, f.push("owner", op("folder", b, h, map[string]any{"name": "B", "parent_id": a, "made_by": owner}))[0], "applied")
		wantStatus(t, f.push("owner", op("folder", a, hlcAt(time.Now().Add(time.Second), "f"), map[string]any{"parent_id": b}))[0], "rejected")
		wantStatus(t, f.push("owner", op("folder", uuid.NewString(), h, map[string]any{"name": "C", "parent_id": a, "project_id": f.shared, "made_by": owner}))[0], "rejected")
		wantStatus(t, f.push("owner", op("file", plan, hlcAt(time.Now().Add(time.Second), "f"), map[string]any{"folder_id": brand}))[0], "rejected")
		wantStatus(t, f.push("owner", op("folder", uuid.NewString(), h, map[string]any{"name": "a/b", "made_by": owner}))[0], "rejected")
		// Moving a file to Workspace Files and its folder is one write;
		// the guest loses it.
		wantStatus(t, f.push("owner", op("file", plan, hlcAt(time.Now().Add(2*time.Second), "f"), map[string]any{"project_id": nil, "folder_id": brand}))[0], "applied")
		if _, _, err := f.svc.FileVersion(ctx, guest, f.ws, planV1); apperr.KindOf(err) != apperr.NotFound {
			t.Fatalf("a guest reading a file moved out of their project: %v", err)
		}
		// A guest's move out of their project is refused.
		wantStatus(t, f.push("owner", op("file", plan, hlcAt(time.Now().Add(3*time.Second), "f"), map[string]any{"project_id": f.shared, "folder_id": nil}))[0], "applied")
		wantStatus(t, f.push("guest", op("file", plan, hlcAt(time.Now().Add(4*time.Second), "g"), map[string]any{"project_id": nil}))[0], "rejected")

		// A task links to a file by the pair; the trash holds a deleted file;
		// a deleted version's bytes are not served.
		wantStatus(t, f.push("guest", op("task_file", syncer.PairID(f.task, plan), h, map[string]any{"task_id": f.task, "file_id": plan, "added_by": guest}))[0], "applied")
		wantStatus(t, f.push("guest", op("task_file", uuid.NewString(), h, map[string]any{"task_id": f.task, "file_id": plan, "added_by": guest}))[0], "rejected")
		wantStatus(t, f.push("owner", op("file_version", planV1, hlcAt(time.Now().Add(5*time.Second), "f"), map[string]any{"deleted_at": time.Now().UTC().Format(time.RFC3339Nano)}))[0], "applied")
		if _, _, err := f.svc.FileVersion(ctx, owner, f.ws, planV1); apperr.KindOf(err) != apperr.NotFound {
			t.Fatalf("a deleted version: %v", err)
		}
		if used, _ := f.svc.FilesUsed(ctx, f.ws); used != 220 {
			t.Fatalf("FilesUsed after deleting a version = %d, want 220", used)
		}
		wantStatus(t, f.push("owner", op("file", logo, hlcAt(time.Now().Add(5*time.Second), "f"), map[string]any{"deleted_at": time.Now().UTC().Format(time.RFC3339Nano)}))[0], "applied")
		trash, err := f.svc.Trash(ctx, owner, f.ws)
		must(t, err)
		if len(titled(trash, "file", "name", "logo.svg")) != 1 {
			t.Fatalf("the trash holds %v", trash)
		}

		keys, err := f.svc.StorageKeys(ctx)
		must(t, err)
		for _, k := range []string{"k1", "k2", "k3", "k4"} {
			if !keys[k] {
				t.Fatalf("storage key %s would be swept", k)
			}
		}
	})
}

func TestFilesComeBack(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		owner := f.users["owner"]
		none := syncer.Limits{}
		_, err := f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Dirs: []string{"Brand", "Logos"}, Name: "logo.svg", Mime: "image/svg+xml", StorageKey: "k1", Size: 100}, none)
		must(t, err)
		plan, _ := fileOf(t)(f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{ProjectID: f.shared, Dirs: []string{"Plans"}, Name: "Plan.md", Mime: "text/markdown", StorageKey: "k3", Size: 30}, none))
		_, err = f.svc.AddFileVersion(ctx, owner, f.ws, plan, "text/markdown", "k4", 31, none, false)
		must(t, err)
		wantStatus(t, f.push("owner", op("task_file", syncer.PairID(f.task, plan), hlcAt(time.Now(), "f"), map[string]any{"task_id": f.task, "file_id": plan, "added_by": owner}))[0], "applied")

		// An import with new IDs and one keeping them bring the same.
		dump, err := f.svc.Dump(ctx, owner, f.ws)
		must(t, err)
		want := counts(dump.Rows)
		if want["folder"] != 3 || want["file"] != 2 || want["file_version"] != 3 || want["task_file"] != 1 {
			t.Fatalf("the export holds %v", want)
		}
		for _, fresh := range []bool{true, false} {
			if !fresh {
				// Keeping IDs needs them free: the workspace goes first.
				_, err := d.ExecContext(ctx, rebind(d, "DELETE FROM workspaces WHERE id = ?"), f.ws)
				must(t, err)
			}
			into := newHidden(t, f.st)
			rep, err := f.svc.Restore(ctx, into, dump.Rows, dump.Activity, syncer.RestoreOptions{FreshIDs: fresh, Owner: owner, Exporter: owner, From: f.ws})
			must(t, err)
			must(t, f.st.CreateMembership(ctx, sqlitedb.CreateMembershipParams{WorkspaceID: into, UserID: owner, Role: "owner", Now: store.Now()}))
			for _, e := range []string{"folder", "file", "file_version", "task_file"} {
				if rep.Restored[e] != want[e] {
					t.Fatalf("fresh %v: restored %d %s, want %d (dropped %v)", fresh, rep.Restored[e], e, want[e], rep.Dropped)
				}
			}
			// Each file is where it was: Plan.md in Shared's Plans.
			rows := rowsOf(t, f, owner, into)
			byID := map[string]syncer.Row{}
			for _, r := range rows {
				byID[r.ID] = r
			}
			md := titled(rows, "file", "name", "Plan.md")
			if len(md) != 1 {
				t.Fatalf("fresh %v: %d Plan.md", fresh, len(md))
			}
			folder := byID[md[0].Fields["folder_id"].(string)]
			project := byID[md[0].Fields["project_id"].(string)]
			if folder.Fields["name"] != "Plans" || project.Fields["name"] != "Shared" || folder.Fields["project_id"] != project.ID {
				t.Fatalf("fresh %v: Plan.md is in %v of %v", fresh, folder.Fields, project.Fields)
			}
		}
	})
}

func TestCopyBringsFiles(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		p := newPersonal(t, f)
		owner := f.users["owner"]
		none := syncer.Limits{}
		plan, _ := fileOf(t)(f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{ProjectID: f.shared, Dirs: []string{"Plans"}, Name: "Plan.md", Mime: "text/markdown", StorageKey: "k3", Size: 30}, none))
		_, err := f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Name: "Workspace.md", Mime: "text/markdown", StorageKey: "k1", Size: 10}, none)
		must(t, err)
		wantStatus(t, f.push("owner", op("task_file", syncer.PairID(f.task, plan), hlcAt(time.Now(), "f"), map[string]any{"task_id": f.task, "file_id": plan, "added_by": owner}))[0], "applied")

		// A project brings its files, not Workspace Files.
		rep, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Projects: []string{f.shared}}, "seed-f", false)
		must(t, err)
		if rep.Copied["folder"] != 1 || rep.Copied["file"] != 1 || rep.Copied["file_version"] != 1 || rep.Copied["task_file"] != 1 {
			t.Fatalf("copied %v", rep.Copied)
		}
		rows := rowsOf(t, f, owner, p.ws)
		md := titled(rows, "file", "name", "Plan.md")
		if len(md) != 1 || md[0].Fields["project_id"] != p.project {
			t.Fatalf("Plan.md came as %v", md)
		}
		for _, r := range rows {
			if r.Entity == "file_version" && r.Fields["storage_key"] != "k3" {
				t.Fatalf("the copy's version has key %v, not the one stored", r.Fields["storage_key"])
			}
		}
		// No room there: the copy is refused before anything is written.
		must(t, f.svc.SetFileLimits(ctx, syncer.Limits{Workspace: 35}))
		if _, err := f.svc.Copy(ctx, owner, syncer.CopyRequest{From: f.ws, To: p.ws, Everything: true}, "seed-g", true); err == nil {
			t.Fatal("a copy past the files limit was let through")
		}
	})
}

// A save made over a version is kept only while that version is still the
// file's current one, checked in its own transaction; and it says when the
// new version was made, as CurrentFile reads it.
func TestAddFileVersionOver(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := fill(t, d)
		owner := f.users["owner"]
		none := syncer.Limits{}
		file, v1 := fileOf(t)(f.svc.CreateFile(ctx, owner, f.ws, syncer.NewFile{Name: "Plan.docx", Mime: "application/octet-stream", StorageKey: "o1", Size: 10}, none))

		up, err := f.svc.AddFileVersionOver(ctx, owner, f.ws, file, "application/octet-stream", "o2", 10, none, v1, false)
		must(t, err)
		cur, err := f.svc.CurrentFile(ctx, owner, f.ws, file)
		must(t, err)
		if cur.VersionID != up.Version.ID || !cur.At.Equal(up.At) || up.At.IsZero() {
			t.Fatalf("new version %s at %v, current %s at %v", up.Version.ID, up.At, cur.VersionID, cur.At)
		}

		// Over the version before: another came in since.
		if _, err := f.svc.AddFileVersionOver(ctx, owner, f.ws, file, "application/octet-stream", "o3", 10, none, v1, false); !errors.Is(err, syncer.ErrVersionChanged) {
			t.Fatalf("over an old version: %v", err)
		}
		// Over a version deleted since.
		_, _, err = f.svc.Write(ctx, owner, f.ws, syncer.Write{Entity: "file_version", ID: up.Version.ID, Mode: syncer.Delete})
		must(t, err)
		if _, err := f.svc.AddFileVersionOver(ctx, owner, f.ws, file, "application/octet-stream", "o4", 10, none, up.Version.ID, false); !errors.Is(err, syncer.ErrVersionChanged) {
			t.Fatalf("over a deleted version: %v", err)
		}
		cur, err = f.svc.CurrentFile(ctx, owner, f.ws, file)
		must(t, err)
		if cur.VersionID != v1 {
			t.Fatalf("a refused save was kept: current %s", cur.VersionID)
		}
	})
}
