package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// socket is a browser's sync socket, past its hello.
func socket(t *testing.T, ctx context.Context, s *testServer, c *client) *websocket.Conn {
	t.Helper()
	header := http.Header{"Origin": {c.origin}}
	for _, ck := range c.http.Jar.Cookies(mustURL(s.URL)) {
		header.Add("Cookie", ck.Name+"="+ck.Value)
	}
	sock, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL, "http")+"/api/v1/sync/ws", &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sock.CloseNow() })
	if m := readSocket(t, ctx, sock); m["type"] != "hello" {
		t.Fatalf("first message = %v", m)
	}
	return sock
}

func readSocket(t *testing.T, ctx context.Context, sock *websocket.Conn) map[string]any {
	t.Helper()
	_, raw, err := sock.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

// sayPresence sends one Yjs client's awareness state (small numbers and
// a short state, so each length is one byte).
func sayPresence(t *testing.T, ctx context.Context, sock *websocket.Conn, ws, doc string, clientID, clock byte, state string) {
	t.Helper()
	update := append([]byte{1, clientID, clock, byte(len(state))}, state...)
	raw, _ := json.Marshal(map[string]string{"type": "presence", "workspace": ws, "doc": doc, "update": base64.StdEncoding.EncodeToString(update)})
	if err := sock.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatal(err)
	}
}

// A guest's device that keeps a task's notes open and says nothing more
// hears nobody in them once the task moves to a project the guest cannot
// see: the move puts the device out of its documents, as any other change
// of access does.
func TestAGuestHearsNobodyInATaskMovedOutOfSight(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newActionsWorld(t, d)
		guest := w.s.join(t, w.owner, w.ws, "gus@example.com", "Gus", "guest")
		_, shared := w.act(t, "create-project", `{"name":"Shared"}`, nil)
		w.act(t, "create-project", `{"name":"Private"}`, nil)
		if resp, _ := w.owner.do("PUT", "/workspaces/"+w.ws+"/projects/"+named(shared["project"], "id")+"/guests/"+guest.userID(), nil); resp.StatusCode != 204 {
			t.Fatalf("share = %d", resp.StatusCode)
		}
		code, made := w.act(t, "add-task", `{"title":"Plan","project":"Shared"}`, nil)
		if code != 200 {
			t.Fatalf("add = %d %v", code, made)
		}
		task := named(made["task"], "id")
		doc := "task:" + task

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		mine, theirs := socket(t, ctx, w.s, w.owner), socket(t, ctx, w.s, guest)
		sayPresence(t, ctx, mine, w.ws, doc, 1, 1, `{}`)
		sayPresence(t, ctx, theirs, w.ws, doc, 2, 1, `{}`)
		// Each hears the other.
		if m := readSocket(t, ctx, theirs); m["type"] != "presence" {
			t.Fatalf("guest heard %v", m)
		}
		if m := readSocket(t, ctx, mine); m["type"] != "presence" {
			t.Fatalf("owner heard %v", m)
		}

		if code, out := w.act(t, "move-task", `{"task":"`+task+`","project":"Private"}`, nil); code != 200 {
			t.Fatalf("move = %d %v", code, out)
		}
		// The owner hears the guest's device leave the notes.
		gone, done := context.WithTimeout(ctx, 3*time.Second)
		defer done()
		for {
			_, raw, err := mine.Read(gone)
			if err != nil {
				t.Fatalf("the owner never heard the guest leave the notes: %v", err)
			}
			if strings.Contains(string(raw), `"presence"`) {
				break
			}
		}
		sayPresence(t, ctx, mine, w.ws, doc, 1, 2, `{"cursor":{"anchor":4}}`)
		// The guest's device is told to load afresh, and hears no more of
		// the owner's cursor.
		quiet, stop := context.WithTimeout(ctx, 500*time.Millisecond)
		defer stop()
		reset := false
		for {
			_, raw, err := theirs.Read(quiet)
			if errors.Is(quiet.Err(), context.DeadlineExceeded) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			switch m["type"] {
			case "presence":
				t.Fatalf("the guest still hears who is in the notes: %s", raw)
			case "reset":
				reset = true
			}
		}
		if !reset {
			t.Error("the guest's device was not told its access changed")
		}
	})
}
