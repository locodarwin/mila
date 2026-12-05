package httpapi

import (
	"context"
	"strings"
	"testing"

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
		if out, failed := call(t, cs, "append_notes", map[string]any{"page": id, "text": "More."}); !failed || !strings.Contains(out["error"].(string), syncer.LockedMessage) {
			t.Errorf("append_notes = %v", out)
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
