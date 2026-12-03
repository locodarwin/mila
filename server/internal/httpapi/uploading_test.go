package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/files"
	"github.com/locodarwin/mila/server/internal/syncer"
)

const mb = 1 << 20

// nearlyFull is a server whose file store is on a disk with room bytes past
// files.MinFree before its own files, which take from the room as they are
// written, as on a disk. It gives the store's folder too.
func nearlyFull(t *testing.T, d *db.DB, room int64) (*testServer, *files.Store, string) {
	t.Helper()
	dir := t.TempDir()
	fs, err := files.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	fs.SetFree(func() (uint64, error) {
		used, _, _ := stored(dir)
		return uint64(files.MinFree + room - used), nil
	})
	return newServerWith(t, d, func(deps *Deps) { deps.Files = fs }), fs, dir
}

// stored is the bytes in a store's folder, the files kept and the saves
// under way.
func stored(dir string) (bytes int64, kept, partial int) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			bytes += info.Size()
		}
		if strings.HasPrefix(e.Name(), ".upload-") {
			partial++
		} else {
			kept++
		}
	}
	return bytes, kept, partial
}

// settle waits for something the server does beside the test.
func settle(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !done(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("never: %s", what)
		}
	}
}

// sending is an upload held open part way: its form up to the file's
// bytes is sent at once, and the bytes as the test says.
type sending struct {
	t      *testing.T
	pw     *io.PipeWriter
	length int64 // what the request says it sends; -1 for not said
	left   int
	answer chan answered
}

type answered struct {
	code int
	out  map[string]any
	err  error
}

const tail = "\r\n--x--\r\n"

// startUpload starts an upload of size bytes to path, saying its length
// when known is true.
func (c *client) startUpload(path, name string, size int, known bool) *sending {
	c.t.Helper()
	head := "--x\r\nContent-Disposition: form-data; name=\"file\"; filename=\"" + name + "\"\r\nContent-Type: application/octet-stream\r\n\r\n"
	pr, pw := io.Pipe()
	req, _ := http.NewRequest("POST", c.base+path, pr)
	req.ContentLength = -1
	if known {
		req.ContentLength = int64(len(head) + size + len(tail))
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	req.Header.Set("Origin", c.origin)
	u := &sending{t: c.t, pw: pw, length: req.ContentLength, left: size, answer: make(chan answered, 1)}
	// A test that fails part way leaves none open, or the server never closes.
	c.t.Cleanup(func() { _ = pw.CloseWithError(errors.New("the test ended")) })
	go func() {
		resp, err := c.http.Do(req)
		if err != nil {
			u.answer <- answered{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		u.answer <- answered{code: resp.StatusCode, out: out}
	}()
	if _, err := pw.Write([]byte(head)); err != nil {
		c.t.Fatal(err)
	}
	return u
}

// send sends n more of the file's bytes.
func (u *sending) send(n int) {
	u.t.Helper()
	if _, err := u.pw.Write(make([]byte, n)); err != nil {
		u.t.Fatal(err)
	}
	u.left -= n
}

// finish sends the rest and gives the answer. A refused upload's sender
// may be cut off part way, as a browser is.
func (u *sending) finish() (int, map[string]any) {
	u.t.Helper()
	if _, err := u.pw.Write(make([]byte, u.left)); err == nil {
		_, _ = u.pw.Write([]byte(tail))
	}
	_ = u.pw.Close()
	return u.result()
}

// result waits for the answer, which a refused upload gets before its
// bytes are sent, and stops sending.
func (u *sending) result() (int, map[string]any) {
	u.t.Helper()
	select {
	case a := <-u.answer:
		_ = u.pw.Close()
		if a.err != nil {
			u.t.Fatal(a.err)
		}
		return a.code, a.out
	case <-time.After(10 * time.Second):
		u.t.Fatal("no answer")
		return 0, nil
	}
}

// Uploads under way together never take more than the disk's room past
// files.MinFree: each holds what it says it sends before its bytes are
// read, and one that does not fit is refused at once with nothing kept.
func TestUploadsShareTheRoom(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		const room = 4 * mb
		s, fs, dir := nearlyFull(t, d, room)
		owner := s.browser(t)
		s.setup(t, owner)
		_, team := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := team["id"].(string)
		dana := s.join(t, owner, ws, "dana@example.com", "Dana", "member")
		path := "/workspaces/" + ws + "/file-uploads"

		// Shawn's 2 MB is on its way, a quarter sent.
		a := owner.startUpload(path, "a.bin", 2*mb, true)
		a.send(512 << 10)
		settle(t, "a's bytes arrived", func() bool { used, _, _ := stored(dir); return used == 512<<10 })
		if got := fs.Spare(); got != room-a.length {
			t.Fatalf("spare with a under way = %d, want the room less all a says it sends", got)
		}

		// Dana's 3 MB would fit in what the disk has free, not beside it: a
		// task's file is refused before a byte is read, and one to Files,
		// which is told the room, is too large for it.
		task := uuid.NewString()
		owner.do("POST", "/workspaces/"+ws+"/sync/push", map[string]any{"schema": syncer.Schema, "ops": []any{map[string]any{
			"opId": uuid.NewString(), "entity": "task", "id": task, "hlc": hlcNow("x"),
			"fields": map[string]any{"title": "With files", "sort_key": "a0"},
		}}})
		b := dana.startUpload("/workspaces/"+ws+"/tasks/"+task+"/attachments", "b.bin", 3*mb, true)
		if code, out := b.result(); code != 503 || !strings.Contains(out["message"].(string), "almost out of disk space") {
			t.Fatalf("b beside a = %d %v", code, out)
		}
		b = dana.startUpload(path, "b.bin", 3*mb, true)
		if code, out := b.result(); code != 413 || !strings.Contains(out["message"].(string), "almost out of disk space") {
			t.Fatalf("b to Files beside a = %d %v", code, out)
		}
		// One whose size is not said holds what is left, and is stopped
		// where it ends.
		c := dana.startUpload(path, "c.bin", 3*mb, false)
		c.send(mb)
		settle(t, "c's bytes arrived", func() bool { used, _, _ := stored(dir); return used == 512<<10+mb })
		if got := fs.Spare(); got != 0 {
			t.Fatalf("spare with c under way = %d", got)
		}
		if code, _ := c.finish(); code != 413 {
			t.Fatalf("c, sent with no length, past the room = %d", code)
		}
		settle(t, "c's room given back", func() bool { return fs.Spare() == room-a.length })
		// Shawn's second, small, fits beside his first, as two at a time
		// from the app always have.
		if code, out := owner.startUpload(path, "small.bin", 512<<10, true).finish(); code != 201 {
			t.Fatalf("a small one beside a = %d %v", code, out)
		}
		// A sender that goes away gives its room back, and its bytes go.
		gone := dana.startUpload(path, "gone.bin", mb, true)
		gone.send(256 << 10)
		settle(t, "gone's bytes arrived", func() bool { used, _, _ := stored(dir); return used == mb+256<<10 })
		_ = gone.pw.CloseWithError(errors.New("the browser closed"))
		<-gone.answer
		if code, out := a.finish(); code != 201 {
			t.Fatalf("a = %d %v", code, out)
		}
		settle(t, "gone's bytes removed", func() bool { _, _, partial := stored(dir); return partial == 0 })
		if got := fs.Spare(); got != room-(2*mb+512<<10) {
			t.Fatalf("spare after = %d, want the room less what was kept", got)
		}
		// Dana's 1 MB fits now.
		if code, out := dana.startUpload(path, "d.bin", mb, true).finish(); code != 201 {
			t.Fatalf("d once a was done = %d %v", code, out)
		}
		if used, kept, partial := stored(dir); used != 3*mb+512<<10 || kept != 3 || partial != 0 {
			t.Fatalf("stored %d in %d files and %d partial", used, kept, partial)
		}
	})
}

// An upload refused once its bytes are saved, by the workspace's limit
// that another passed first, leaves none of them behind.
func TestRefusedUploadLeavesNoBytes(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		const room = 100 * mb
		s, fs, dir := nearlyFull(t, d, room)
		owner := s.browser(t)
		s.setup(t, owner)
		_, list := owner.doList("GET", "/workspaces")
		ws := list[0]["id"].(string)
		if resp, raw := owner.request("PUT", "/admin/files", map[string]any{"workspace": mb, "file": 0}); resp.StatusCode != 200 {
			t.Fatalf("PUT /admin/files = %d %s", resp.StatusCode, raw)
		}
		path := "/workspaces/" + ws + "/file-uploads"
		// Both start within the limit; together they are past it.
		a := owner.startUpload(path, "a.bin", 700<<10, true)
		b := owner.startUpload(path, "b.bin", 700<<10, true)
		settle(t, "both under way", func() bool { _, _, partial := stored(dir); return partial == 2 })
		if code, out := a.finish(); code != 201 {
			t.Fatalf("a = %d %v", code, out)
		}
		if code, out := b.finish(); code != 413 || out["error"] != "too_large" {
			t.Fatalf("b past the limit = %d %v", code, out)
		}
		if _, kept, partial := stored(dir); kept != 1 || partial != 0 {
			t.Fatalf("%d files kept and %d partial, want a's alone", kept, partial)
		}
		if got := fs.Spare(); got != room-700<<10 {
			t.Fatalf("spare = %d", got)
		}
	})
}

// One person's uploads under way are bounded, attachments and Files
// together; someone else's go on meanwhile.
func TestUploadsAtOnce(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		const room = 100 * mb
		s, _, dir := nearlyFull(t, d, room)
		owner := s.browser(t)
		s.setup(t, owner)
		_, team := owner.do("POST", "/workspaces", map[string]string{"name": "Team"})
		ws := team["id"].(string)
		dana := s.join(t, owner, ws, "dana@example.com", "Dana", "member")
		task := uuid.NewString()
		owner.do("POST", "/workspaces/"+ws+"/sync/push", map[string]any{"schema": syncer.Schema, "ops": []any{map[string]any{
			"opId": uuid.NewString(), "entity": "task", "id": task, "hlc": hlcNow("x"),
			"fields": map[string]any{"title": "With files", "sort_key": "a0"},
		}}})
		path := "/workspaces/" + ws + "/file-uploads"
		attach := "/workspaces/" + ws + "/tasks/" + task + "/attachments"
		var open []*sending
		for i := range 8 {
			to := path
			if i%2 == 1 {
				to = attach
			}
			u := owner.startUpload(to, "f.bin", 1024, true)
			open = append(open, u)
			settle(t, "upload under way", func() bool { _, _, partial := stored(dir); return partial == i+1 })
		}
		for _, to := range []string{path, attach} {
			if code, out := owner.startUpload(to, "ninth.bin", 1024, true).finish(); code != 429 || out["error"] != "rate_limited" {
				t.Fatalf("a ninth at once to %s = %d %v", to, code, out)
			}
		}
		if code, out := dana.startUpload(path, "hers.bin", 1024, true).finish(); code != 201 {
			t.Fatalf("Dana's beside them = %d %v", code, out)
		}
		for _, u := range open {
			if code, out := u.finish(); code != 201 {
				t.Fatalf("one of the eight = %d %v", code, out)
			}
		}
		if code, out := owner.startUpload(path, "after.bin", 1024, true).finish(); code != 201 {
			t.Fatalf("one after the eight = %d %v", code, out)
		}
	})
}

// The bound on uploads under way, alone: refused at once, and freed.
func TestUploadTurns(t *testing.T) {
	h := &handlers{uploading: newUploading(2)}
	turn := func(user string) (func(), int) {
		w := httptest.NewRecorder()
		done, ok := h.uploadTurn(w, user)
		if !ok {
			if w.Header().Get("Retry-After") == "" {
				t.Fatal("no Retry-After")
			}
			return nil, w.Code
		}
		return done, 200
	}
	a1, _ := turn("a")
	a2, _ := turn("a")
	if _, code := turn("a"); code != 429 {
		t.Fatalf("a's third = %d", code)
	}
	b1, code := turn("b")
	if code != 200 {
		t.Fatalf("b beside a's two = %d", code)
	}
	a1()
	a3, code := turn("a")
	if code != 200 {
		t.Fatalf("a once one ended = %d", code)
	}
	a2()
	a3()
	b1()
	if len(h.uploading.busy) != 0 {
		t.Fatalf("left busy: %v", h.uploading.busy)
	}
}
