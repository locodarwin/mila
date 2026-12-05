package db_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// Migration 55's Down puts a token's one workspace back in its column; a
// token reaching chosen workspaces and now none would read as one for every
// workspace there, so it is revoked instead.
func TestBotsMigrationDown(t *testing.T) {
	dbtest.EachURL(t, func(t *testing.T, rawURL string) {
		ctx := context.Background()
		d, err := db.Open(ctx, rawURL)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = d.Close() }()
		if _, err := d.MigrateTo(ctx, 55); err != nil {
			t.Fatal(err)
		}
		q := func(s string) string {
			if d.Dialect != db.Postgres {
				return s
			}
			for i := 1; strings.Contains(s, "?"); i++ {
				s = strings.Replace(s, "?", "$"+string(rune('0'+i)), 1)
			}
			return s
		}
		exec := func(s string, args ...any) {
			t.Helper()
			if _, err := d.ExecContext(ctx, q(s), args...); err != nil {
				t.Fatal(err)
			}
		}
		now := time.Now().UTC()
		exec("INSERT INTO users (id, email, name, created_at, updated_at) VALUES ('u', 'u@example.com', 'U', ?, ?)", now, now)
		exec("INSERT INTO workspaces (id, name, slug, is_personal, created_at, updated_at) VALUES ('w', 'W', 'w', false, ?, ?)", now, now)
		for _, id := range []string{"one", "none", "all"} {
			exec("INSERT INTO api_tokens (id, user_id, name, token_hash, can_write, all_workspaces, created_at) VALUES (?, 'u', ?, ?, false, ?, ?)",
				id, id, "h-"+id, id == "all", now)
		}
		exec("INSERT INTO api_token_workspaces (token_id, workspace_id) VALUES ('one', 'w')")
		if err := d.MigrateDownTo(ctx, 54); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			id      string
			ws      sql.NullString
			revoked bool
		}{{"one", sql.NullString{String: "w", Valid: true}, false}, {"none", sql.NullString{}, true}, {"all", sql.NullString{}, false}} {
			var ws sql.NullString
			var revoked sql.NullTime
			if err := d.QueryRowContext(ctx, q("SELECT workspace_id, revoked_at FROM api_tokens WHERE id = ?"), c.id).Scan(&ws, &revoked); err != nil {
				t.Fatal(err)
			}
			if ws != c.ws || revoked.Valid != c.revoked {
				t.Errorf("%s: workspace %v, revoked %v", c.id, ws, revoked.Valid)
			}
		}
	})
}
