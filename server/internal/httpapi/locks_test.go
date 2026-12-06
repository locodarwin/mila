package httpapi

import (
	"context"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/mcptools"
	"github.com/locodarwin/mila/server/internal/milaclient"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// A locked page refuses every way in with the same words: REST, the
// actions behind mila api, and the MCP tools.
func TestALockedPageRefusesTheAPI(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newActionsWorld(t, d)
		ctx := context.Background()
		pages := "/workspaces/" + w.ws + "/pages"
		main := syncer.MainPageID(w.ws)
		if code, out := tokenCall(t, w.s, w.writer, "POST", pages, `{"id":"`+main+`","parent_id":null}`, nil); code != 201 {
			t.Fatalf("main page = %d %v", code, out)
		}
		code, page := tokenCall(t, w.s, w.writer, "POST", pages, `{"parent_id":"`+main+`","title":"Plan","body":"Words."}`, nil)
		if code != 201 {
			t.Fatalf("page = %d %v", code, page)
		}
		id := page["id"].(string)
		_, me := w.owner.do("GET", "/me", nil)
		owner := me["id"].(string)

		// Locking through REST names oneself; when is filled in.
		if code, out := tokenCall(t, w.s, w.writer, "PATCH", pages+"/"+id, `{"locked_by":"someone-else"}`, nil); code != 403 {
			t.Fatalf("a lock in someone else's name = %d %v", code, out)
		}
		code, locked := tokenCall(t, w.s, w.writer, "PATCH", pages+"/"+id, `{"locked_by":"`+owner+`"}`, nil)
		if code != 200 || locked["locked_by"] != owner || locked["locked_at"] == nil {
			t.Fatalf("lock = %d %v", code, locked)
		}

		refused := func(what string, code int, out map[string]any) {
			t.Helper()
			if code != 409 || out["error"] != syncer.LockedCode || out["message"] != syncer.LockedMessage {
				t.Errorf("%s = %d %v", what, code, out)
			}
		}
		code, out := tokenCall(t, w.s, w.writer, "PATCH", pages+"/"+id, `{"title":"Renamed"}`, nil)
		refused("a REST rename", code, out)
		code, out = tokenCall(t, w.s, w.writer, "DELETE", pages+"/"+id, "", nil)
		refused("a REST delete", code, out)
		code, out = w.act(t, "append-notes", `{"page":"`+id+`","text":"More."}`, nil)
		refused("append-notes", code, out)
		code, out = w.act(t, "replace-section", `{"page":"`+id+`","heading":"Plan","text":"More."}`, nil)
		refused("replace-section", code, out)

		c, err := milaclient.Open(ctx, milaclient.Options{Server: w.s.URL, TokenFile: tokenFile(t, w.writer, 0o600)})
		if err != nil {
			t.Fatal(err)
		}
		st, ct := mcp.NewInMemoryTransports()
		if _, err := mcptools.Server(c).Connect(ctx, st, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cs.Close() }()
		// The tools say plainly who holds it.
		plain := "That page is locked by " + me["name"].(string) + "; unlock it first."
		if out, failed := call(t, cs, "append_notes", map[string]any{"page": id, "text": "More."}); !failed || out["error"] != plain {
			t.Errorf("append_notes = %v", out)
		}
		if out, failed := call(t, cs, "replace_section", map[string]any{"page": id, "heading": "Plan", "text": "More."}); !failed || out["error"] != plain {
			t.Errorf("replace_section = %v", out)
		}

		// Unlocked, it takes the change.
		if code, out := tokenCall(t, w.s, w.writer, "PATCH", pages+"/"+id, `{"locked_by":null}`, nil); code != 200 || out["locked_at"] != nil {
			t.Fatalf("unlock = %d %v", code, out)
		}
		if code, out := w.act(t, "append-notes", `{"page":"`+id+`","text":"More."}`, nil); code != 200 {
			t.Errorf("append-notes after unlocking = %d %v", code, out)
		}
	})
}

// The MCP tools lock and unlock a page as the app does, through REST, and
// their reads say who locked a page and since when.
func TestTheMCPToolsLockAndUnlockAPage(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newActionsWorld(t, d)
		ctx := context.Background()
		pages := "/workspaces/" + w.ws + "/pages"
		main := syncer.MainPageID(w.ws)
		if code, out := tokenCall(t, w.s, w.writer, "POST", pages, `{"id":"`+main+`","parent_id":null}`, nil); code != 201 {
			t.Fatalf("main page = %d %v", code, out)
		}
		code, page := tokenCall(t, w.s, w.writer, "POST", pages, `{"parent_id":"`+main+`","title":"Recipes","body":"Bread."}`, nil)
		if code != 201 {
			t.Fatalf("page = %d %v", code, page)
		}
		id := page["id"].(string)
		_, me := w.owner.do("GET", "/me", nil)
		name := me["name"].(string)

		session := func(secret string) *mcp.ClientSession {
			c, err := milaclient.Open(ctx, milaclient.Options{Server: w.s.URL, TokenFile: tokenFile(t, secret, 0o600)})
			if err != nil {
				t.Fatal(err)
			}
			st, ct := mcp.NewInMemoryTransports()
			if _, err := mcptools.Server(c).Connect(ctx, st, nil); err != nil {
				t.Fatal(err)
			}
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, ct, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cs.Close() })
			return cs
		}
		cs := session(w.writer)

		// Not locked: the reads say nothing of a lock.
		if out, _ := call(t, cs, "read_page", map[string]any{"page": id}); out["locked"] != nil {
			t.Fatalf("read_page before = %v", out)
		}
		// A read-only token may not lock.
		if out, failed := call(t, session(w.reader), "lock_page", map[string]any{"page": id}); !failed {
			t.Fatalf("lock_page with a read-only token = %v", out)
		}

		// The day is the person's.
		zone := time.UTC
		if tz, _ := me["timezone"].(string); tz != "" {
			if z, err := time.LoadLocation(tz); err == nil {
				zone = z
			}
		}
		today := time.Now().In(zone).Format(time.DateOnly)
		since := "Locked by " + name + " since " + today
		out, failed := call(t, cs, "lock_page", map[string]any{"page": id})
		if failed || out["locked"] != since || named(out["page"], "id") != id {
			t.Fatalf("lock_page = %v", out)
		}
		// The server holds the lock in the caller's name, with its time.
		_, row := tokenCall(t, w.s, w.writer, "GET", pages+"/"+id, "", nil)
		if row["locked_by"] != me["id"] || row["locked_at"] == nil {
			t.Fatalf("the page after lock_page = %v", row)
		}
		// Locking it again leaves the lock as it was.
		if out, failed := call(t, cs, "lock_page", map[string]any{"page": id}); failed || out["locked"] != since {
			t.Fatalf("lock_page again = %v", out)
		}
		if _, again := tokenCall(t, w.s, w.writer, "GET", pages+"/"+id, "", nil); again["locked_at"] != row["locked_at"] {
			t.Errorf("locking again moved locked_at: %v, then %v", row["locked_at"], again["locked_at"])
		}

		if out, _ := call(t, cs, "read_page", map[string]any{"page": id}); out["locked"] != since || out["body"] != "Bread." {
			t.Errorf("read_page = %v", out)
		}
		out, _ = call(t, cs, "list_pages", nil)
		for _, p := range out["pages"].([]any) {
			want := any(nil)
			if named(p, "id") == id {
				want = since
			}
			if p.(map[string]any)["locked"] != want {
				t.Errorf("list_pages: %v", p)
			}
		}
		if out, failed := call(t, cs, "append_notes", map[string]any{"page": id, "text": "Rolls."}); !failed || out["error"] != "That page is locked by "+name+"; unlock it first." {
			t.Errorf("append_notes on the locked page = %v", out)
		}

		out, failed = call(t, cs, "unlock_page", map[string]any{"page": id})
		if failed || out["locked"] != false {
			t.Fatalf("unlock_page = %v", out)
		}
		if _, row := tokenCall(t, w.s, w.writer, "GET", pages+"/"+id, "", nil); row["locked_by"] != nil || row["locked_at"] != nil {
			t.Fatalf("the page after unlock_page = %v", row)
		}
		if out, _ := call(t, cs, "read_page", map[string]any{"page": id}); out["locked"] != nil {
			t.Errorf("read_page after unlocking = %v", out)
		}
		if out, failed := call(t, cs, "append_notes", map[string]any{"page": id, "text": "Rolls."}); failed {
			t.Errorf("append_notes after unlocking = %v", out)
		}
		if out, failed := call(t, cs, "unlock_page", map[string]any{"page": "no-such-page"}); !failed {
			t.Errorf("unlock_page of no page = %v", out)
		}
	})
}
