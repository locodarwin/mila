package httpapi

import (
	"io"
	"net/http"
	"testing"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
)

// An export holds what its maker saw when it ran, so it goes when their
// access narrows: a member made a guest, or a guest who loses a project,
// can no longer download one made before.
func TestAnExportGoesWhenItsMakersAccessNarrows(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newActionsWorld(t, d)
		dana := w.s.join(t, w.owner, w.ws, "dana@example.com", "Dana", "member")
		gus := w.s.join(t, w.owner, w.ws, "gus@example.com", "Gus", "guest")
		projects := map[string]string{}
		for _, name := range []string{"Garden", "Kitchen"} {
			_, made := w.act(t, "create-project", `{"name":"`+name+`"}`, nil)
			projects[name] = named(made["project"], "id")
			if resp, _ := w.owner.do("PUT", "/workspaces/"+w.ws+"/projects/"+projects[name]+"/guests/"+gus.userID(), nil); resp.StatusCode != 204 {
				t.Fatalf("share %s = %d", name, resp.StatusCode)
			}
		}
		export := func(c *client) string {
			t.Helper()
			resp, e := c.do("POST", "/workspaces/"+w.ws+"/exports", map[string]string{"format": "json"})
			if resp.StatusCode != http.StatusAccepted {
				t.Fatalf("start export = %d %v", resp.StatusCode, e)
			}
			if _, err := w.s.runner.RunDue(t.Context()); err != nil {
				t.Fatal(err)
			}
			return e["id"].(string)
		}
		download := func(c *client, id string) int {
			t.Helper()
			req, _ := http.NewRequest("GET", c.base+"/exports/"+id+"/download", nil)
			resp, err := c.http.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			_, _ = io.Copy(io.Discard, resp.Body)
			return resp.StatusCode
		}

		// A member's, as they become a guest.
		danas := export(dana)
		if got := download(dana, danas); got != 200 {
			t.Fatalf("the member's own download = %d", got)
		}
		if resp, _ := w.owner.do("PATCH", "/workspaces/"+w.ws+"/members/"+dana.userID(), map[string]any{"role": "guest"}); resp.StatusCode != 204 {
			t.Fatalf("make a guest = %d", resp.StatusCode)
		}
		if got := download(dana, danas); got != 404 {
			t.Errorf("a member's export after becoming a guest = %d, want 404", got)
		}

		// A guest's, as one of their projects is taken away; one made
		// afterward is theirs.
		gusOld := export(gus)
		if got := download(gus, gusOld); got != 200 {
			t.Fatalf("the guest's own download = %d", got)
		}
		if resp, _ := w.owner.do("DELETE", "/workspaces/"+w.ws+"/projects/"+projects["Kitchen"]+"/guests/"+gus.userID(), nil); resp.StatusCode != 204 {
			t.Fatalf("unshare = %d", resp.StatusCode)
		}
		if got := download(gus, gusOld); got != 404 {
			t.Errorf("a guest's export after losing a project = %d, want 404", got)
		}
		if got := download(gus, export(gus)); got != 200 {
			t.Errorf("the guest's new export = %d", got)
		}
	})
}
