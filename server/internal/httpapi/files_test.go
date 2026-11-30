package httpapi

import (
	"testing"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

func TestFilesUploads(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		s := newServerOn(t, d)
		c := s.browser(t)
		s.setup(t, c)
		_, list := c.doList("GET", "/workspaces")
		ws := list[0]["id"].(string)
		base := "/workspaces/" + ws + "/"

		// A dropped folder's file: the folder is made, the name is the path's.
		code, out := s.uploadFile(t, c, base+"file-uploads", map[string]string{"path": "Screens/Board.png"}, "ignored.png", "\x89PNG\r\n\x1a\nhello")
		if code != 201 {
			t.Fatalf("upload = %d %v", code, out)
		}
		file := out["file"].(map[string]any)
		version := out["version"].(map[string]any)
		fields := file["fields"].(map[string]any)
		if fields["name"] != "Board.png" || fields["folder_id"] == nil {
			t.Fatalf("file = %v", fields)
		}
		resp, raw := c.request("GET", base+"file-versions/"+version["id"].(string)+"/file", nil)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" || string(raw) != "\x89PNG\r\n\x1a\nhello" {
			t.Fatalf("download = %d %s %q", resp.StatusCode, resp.Header.Get("Content-Type"), raw)
		}
		if resp.Header.Get("Content-Security-Policy") == "" {
			t.Fatal("a file served with no policy")
		}
		resp, _ = c.request("GET", base+"file-versions/"+version["id"].(string)+"/file?download=true", nil)
		if resp.Header.Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("download=true served as %s", resp.Header.Get("Content-Type"))
		}

		// A document sent as bytes takes its type from its name.
		code, out = s.uploadFile(t, c, base+"file-uploads", nil, "Plan.docx", "PK")
		if code != 201 {
			t.Fatalf("upload docx = %d %v", code, out)
		}
		docx := out["file"].(map[string]any)["id"].(string)
		if mime := out["version"].(map[string]any)["fields"].(map[string]any)["mime"]; mime != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
			t.Fatalf("a .docx is %v", mime)
		}
		code, out = s.uploadFile(t, c, base+"files/"+docx+"/versions", nil, "Plan.docx", "PK2")
		if code != 201 || out["version"].(map[string]any)["fields"].(map[string]any)["number"] != float64(2) {
			t.Fatalf("new version = %d %v", code, out)
		}
		// ".." never climbs.
		if code, _ := s.uploadFile(t, c, base+"file-uploads", map[string]string{"path": "../x.txt"}, "x.txt", "x"); code != 400 {
			t.Fatalf("a path going up = %d", code)
		}

		// Limits, set by an admin of this Mila.
		if resp, raw := c.request("PUT", "/admin/files", map[string]any{"workspace": 0, "file": 4}); resp.StatusCode != 200 {
			t.Fatalf("PUT /admin/files = %d %s", resp.StatusCode, raw)
		}
		if code, out := s.uploadFile(t, c, base+"file-uploads", nil, "big.txt", "12345"); code != 413 {
			t.Fatalf("past the file limit = %d %v", code, out)
		}
		if code, out := s.uploadFile(t, c, base+"file-uploads", nil, "small.txt", "1234"); code != 201 {
			t.Fatalf("within the file limit = %d %v", code, out)
		}
		resp, raw = c.request("GET", base+"files-usage", nil)
		if resp.StatusCode != 200 || string(raw) != `{"file_limit":4,"used":22,"workspace_limit":0}`+"\n" {
			t.Fatalf("usage = %d %s", resp.StatusCode, raw)
		}
		if resp, raw := c.request("PUT", "/admin/files", map[string]any{"workspace": 23, "file": 0}); resp.StatusCode != 200 {
			t.Fatalf("PUT /admin/files = %d %s", resp.StatusCode, raw)
		}
		if code, out := s.uploadFile(t, c, base+"file-uploads", nil, "two.txt", "12"); code != 413 {
			t.Fatalf("past the workspace's limit = %d %v", code, out)
		}
		if resp, _ := c.request("PUT", "/admin/files", map[string]any{"workspace": -1, "file": 0}); resp.StatusCode != 400 {
			t.Fatalf("a negative limit = %d", resp.StatusCode)
		}
	})
}
