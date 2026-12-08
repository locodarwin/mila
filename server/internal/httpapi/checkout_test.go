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

// A file checked out on the desktop path: checked out and downloaded,
// refused to everyone else by every route, checked in with an upload; and
// released by an owner through the API and the MCP tools.
func TestCheckingAFileOutAndIn(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newActionsWorld(t, d)
		ctx := context.Background()
		base := "/workspaces/" + w.ws + "/"
		code, up := w.s.uploadFile(t, w.owner, base+"file-uploads", nil, "Plan.docx", "PK1")
		if code != 201 {
			t.Fatalf("upload = %d %v", code, up)
		}
		file := up["file"].(map[string]any)["id"].(string)
		dana := w.s.join(t, w.owner, w.ws, "dana@example.com", "Dana", "member")
		danaID := dana.userID()

		// Dana checks it out, and is given the version to download.
		resp, out := dana.do("POST", base+"actions/check-out-file", map[string]any{"file": file})
		if resp.StatusCode != 200 || named(out["file"], "checked_out_by") != danaID || named(out["file"], "checked_out_at") == "" {
			t.Fatalf("check out = %d %v", resp.StatusCode, out)
		}
		version := named(out["version"], "id")
		if r, raw := dana.request("GET", base+"file-versions/"+version+"/file?download=true", nil); r.StatusCode != 200 || string(raw) != "PK1" {
			t.Fatalf("download = %d %q", r.StatusCode, raw)
		}
		// Again changes nothing.
		if resp, out := dana.do("POST", base+"actions/check-out-file", map[string]any{"file": file}); resp.StatusCode != 200 || !strings.Contains(out["said"].(string), "already") {
			t.Fatalf("check out again = %d %v", resp.StatusCode, out)
		}

		// Everyone else is refused, saying who has it.
		refused := func(what string, code int, out map[string]any) {
			t.Helper()
			msg, _ := out["message"].(string)
			if code != 409 || out["error"] != syncer.CheckedOutCode || !strings.HasPrefix(msg, "Dana has this file checked out") {
				t.Errorf("%s = %d %v", what, code, out)
			}
		}
		code, out = w.s.uploadFile(t, w.owner, base+"files/"+file+"/versions", nil, "Plan.docx", "PK2")
		refused("the owner's new version", code, out)
		code, out = tokenCall(t, w.s, w.writer, "DELETE", base+"files/"+file, "", nil)
		refused("a REST delete", code, out)
		code, out = w.act(t, "check-out-file", `{"file":"`+file+`"}`, nil)
		refused("taking the check-out", code, out)
		code, out = w.act(t, "check-in-file", `{"file":"`+file+`"}`, nil)
		if code != 409 || out["error"] != syncer.CheckedOutCode || out["field"] != "release" {
			t.Errorf("checking in Dana's check-out = %d %v", code, out)
		}
		// Renaming is anyone's.
		if code, out := tokenCall(t, w.s, w.writer, "PATCH", base+"files/"+file, `{"name":"Plan v2.docx"}`, nil); code != 200 {
			t.Errorf("rename = %d %v", code, out)
		}

		// Dana uploads her copy and checks in at once.
		code, out = w.s.uploadFile(t, dana, base+"files/"+file+"/versions", map[string]string{"check_in": "true"}, "Plan.docx", "PK3")
		if code != 201 {
			t.Fatalf("check in with an upload = %d %v", code, out)
		}
		if f := out["file"].(map[string]any)["fields"].(map[string]any); f["checked_out_by"] != nil || f["checked_out_at"] != nil {
			t.Fatalf("still checked out: %v", f)
		}

		// An owner releases someone else's, when they say so.
		dana.do("POST", base+"actions/check-out-file", map[string]any{"file": file})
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
		if out, failed := call(t, cs, "check_out_file", map[string]any{"file": file}); !failed || !strings.HasPrefix(out["error"].(string), "Dana has this file checked out") {
			t.Errorf("check_out_file of Dana's = %v", out)
		}
		if out, failed := call(t, cs, "check_in_file", map[string]any{"file": file, "release": true}); failed || named(out["file"], "checked_out_by") != "" {
			t.Errorf("check_in_file with release = %v", out)
		}
		out, failed := call(t, cs, "check_out_file", map[string]any{"file": file})
		if failed || named(out["file"], "checked_out_by") == "" || out["version"] == nil {
			t.Fatalf("check_out_file = %v", out)
		}
		if out, failed := call(t, cs, "check_in_file", map[string]any{"file": file}); failed || out["said"] != "Checked in Plan v2.docx" {
			t.Errorf("check_in_file = %v", out)
		}
		// Dana, a member, can't release the owner's.
		w.act(t, "check-out-file", `{"file":"`+file+`"}`, nil)
		if resp, out := dana.do("POST", base+"actions/check-in-file", map[string]any{"file": file, "release": true}); resp.StatusCode != 409 {
			t.Errorf("a member releasing = %d %v", resp.StatusCode, out)
		}
	})
}
