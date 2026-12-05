package httpapi

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// An image put in by its link is fetched by the server into the task's or
// page's attachments, as an upload of it would be, by whoever may write
// there; anything else the site serves, or anything inside the network, is
// refused with words to show.
func TestLinkedImages(t *testing.T) {
	var pic bytes.Buffer
	if err := png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/cat.png", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(pic.Bytes()) })
	mux.HandleFunc("/page.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("<!doctype html><title>Not a picture</title>"))
	})
	// A picture past the limit: a PNG's start, then more bytes than an upload may hold.
	mux.HandleFunc("/huge.png", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(pic.Bytes()[:16])
		_, _ = io.CopyN(w, zeros{}, MaxUpload)
	})
	site := httptest.NewServer(mux)
	defer site.Close()
	at := netip.MustParseAddrPort(site.Listener.Addr().String())

	s := newServerWith(t, dbtest.Open(t), func(d *Deps) { d.ImageLinkAllow = []netip.AddrPort{at} })
	owner := s.browser(t)
	s.setup(t, owner)
	_, made := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
	ws := made["id"].(string)
	project, task, page := uuid.NewString(), uuid.NewString(), uuid.NewString()
	push := func(c *client, entity, id string, fields map[string]any) {
		t.Helper()
		resp, body := c.do("POST", "/workspaces/"+ws+"/sync/push", map[string]any{"schema": syncer.Schema, "ops": []any{map[string]any{
			"opId": uuid.NewString(), "entity": entity, "id": id, "hlc": hlcNow("x"), "fields": fields,
		}}})
		if resp.StatusCode != 200 || !strings.Contains(body["results"].([]any)[0].(map[string]any)["status"].(string), "applied") {
			t.Fatalf("push %s = %d %v", entity, resp.StatusCode, body)
		}
	}
	push(owner, "project", project, map[string]any{"name": "Garden", "sort_key": "a0"})
	push(owner, "task", task, map[string]any{"title": "Plant", "project_id": project, "sort_key": "a0"})
	push(owner, "page", syncer.MainPageID(project), map[string]any{"project_id": project, "sort_key": "a0"})
	push(owner, "page", page, map[string]any{"project_id": project, "parent_id": syncer.MainPageID(project), "title": "Beds", "sort_key": "a1"})

	fetch := func(c *client, path, address string) (int, map[string]any) {
		t.Helper()
		resp, body := c.do("POST", "/workspaces/"+ws+"/"+path+"/linked-images", map[string]any{"url": address})
		return resp.StatusCode, body
	}

	status, row := fetch(owner, "tasks/"+task, site.URL+"/cat.png")
	if status != 201 || row["entity"] != "attachment" {
		t.Fatalf("a task's image = %d %v", status, row)
	}
	f := row["fields"].(map[string]any)
	if f["filename"] != "cat.png" || f["mime"] != "image/png" || f["size"] != float64(pic.Len()) || f["task_id"] != task {
		t.Fatalf("its row = %v", f)
	}
	// It is served from Mila, as any attachment is.
	resp, got := owner.fetch("/api/v1/workspaces/"+ws+"/attachments/"+row["id"].(string)+"/file", nil)
	if resp.StatusCode != 200 || !bytes.Equal(got, pic.Bytes()) || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("served = %d %q, %d bytes", resp.StatusCode, resp.Header.Get("Content-Type"), len(got))
	}
	if status, row = fetch(owner, "pages/"+page, site.URL+"/cat.png"); status != 201 || row["entity"] != "page_attachment" {
		t.Fatalf("a page's image = %d %v", status, row)
	}

	for _, c := range []struct {
		address string
		status  int
		code    string
	}{
		{site.URL + "/page.png", 422, "not_image"},
		{site.URL + "/missing.png", 422, "unfetchable"},
		{site.URL + "/huge.png", 413, "too_large"},
		{"http://127.0.0.1:1/cat.png", 422, "refused"},
		{"http://192.168.0.10/cat.png", 422, "refused"},
		{"http://localhost/cat.png", 422, "refused"},
		{"javascript:alert(1)", 400, "invalid"},
	} {
		status, body := fetch(owner, "tasks/"+task, c.address)
		if status != c.status || body["error"] != c.code || body["message"] == "" {
			t.Errorf("%s = %d %v, want %d %s", c.address, status, body, c.status, c.code)
		}
	}

	// Someone who may not write to the task can't have it fetched.
	guest := s.join(t, owner, ws, "guest@example.com", "Gus", "guest")
	if status, body := fetch(guest, "tasks/"+task, site.URL+"/cat.png"); status != 404 {
		t.Errorf("a guest without the project = %d %v", status, body)
	}
	if status, body := fetch(guest, "pages/"+page, site.URL+"/cat.png"); status != 404 {
		t.Errorf("a guest without the project, on a page = %d %v", status, body)
	}
	other := uuid.NewString()
	if status, _ := fetch(owner, "tasks/"+other, site.URL+"/cat.png"); status != 404 {
		t.Errorf("no such task = %d", status)
	}

	// Each person may have only so many fetched.
	limited := 0
	for range 20 {
		if status, _ := fetch(owner, "tasks/"+task, site.URL+"/cat.png"); status == 429 {
			limited++
		}
	}
	if limited == 0 {
		t.Error("fetches were never limited")
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
