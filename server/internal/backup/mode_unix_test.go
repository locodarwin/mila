//go:build unix

package backup_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/locodarwin/mila/server/internal/backup"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/store"
)

// A restored database, and every file on the way to it, is for the owner
// alone from the start, under the umask most systems have, which would
// let SQLite make them readable by all.
func TestRestoredDatabaseIsOwnersOnly(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	ctx := context.Background()
	home := t.TempDir()
	dir := filepath.Join(home, "backups")
	path := filepath.Join(home, "mila.db")
	d, err := db.Open(ctx, "sqlite://"+path)
	must(t, err)
	_, err = backup.Prepare(ctx, d, dir, quiet)
	must(t, err)
	seed(t, store.New(d), "ann@example.com")
	info, err := backup.Snapshot(ctx, d, dir, backup.Manual, at("2026-10-28T03:00:00Z"))
	must(t, err)
	must(t, d.Close())

	// Every file made in the backup directory or beside the database while
	// the restore runs is looked at as it goes.
	seen := map[string]os.FileMode{}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			for _, folder := range []string{home, dir} {
				entries, _ := os.ReadDir(folder)
				for _, e := range entries {
					if st, err := e.Info(); err == nil && !e.IsDir() {
						p := filepath.Join(folder, e.Name())
						seen[p] |= st.Mode().Perm()
					}
				}
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
	_, err = backup.Restore(ctx, "sqlite://"+path, dir, filepath.Join(dir, info.Name), quiet)
	close(stop)
	<-done
	must(t, err)

	// Looked at before anything opens it, which would put it right.
	st, err := os.Stat(path)
	must(t, err)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("restored database mode %v, want 0600", st.Mode().Perm())
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		st, err := e.Info()
		must(t, err)
		if st.Mode().Perm() != 0o600 {
			t.Errorf("backup %s mode %v, want 0600", e.Name(), st.Mode().Perm())
		}
	}
	for p, mode := range seen {
		if mode&0o077 != 0 && !strings.HasSuffix(p, ".lock") {
			t.Errorf("%s was %v while the restore ran", filepath.Base(p), mode)
		}
	}
}
