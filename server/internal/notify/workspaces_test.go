package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/jobs"
	"github.com/locodarwin/mila/server/internal/notify"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// level sets how much a workspace may tell someone, leaving their other
// workspaces' choices as they were.
func (w *world) level(role, workspaceID, level string) {
	w.t.Helper()
	p, _, err := w.svc.Prefs(w.ctx, w.users[role])
	must(w.t, err)
	if level == notify.WorkspaceEverything {
		delete(p.Workspaces, workspaceID)
	} else {
		p.Workspaces[workspaceID] = level
	}
	saved, _, err := w.svc.SavePrefs(w.ctx, w.users[role], notify.Prefs{Digest: p.Digest, Workspaces: p.Workspaces}, nil)
	must(w.t, err)
	if saved.Level(workspaceID) != level {
		w.t.Fatalf("saved %v, want %s for %s", saved.Workspaces, level, workspaceID)
	}
}

// kinds sets someone's channels for some kinds.
func (w *world) kinds(role string, kinds map[notify.Kind]notify.Channels) {
	w.t.Helper()
	p, _, err := w.svc.Prefs(w.ctx, w.users[role])
	must(w.t, err)
	_, _, err = w.svc.SavePrefs(w.ctx, w.users[role], notify.Prefs{Kinds: kinds, Digest: p.Digest}, nil)
	must(w.t, err)
}

// workspace makes another workspace with the given people of the world in
// it, each in the same role as in the world's.
func (w *world) workspace(name string, roles ...string) string {
	w.t.Helper()
	id := uuid.NewString()
	must(w.t, w.st.CreateWorkspace(w.ctx, sqlitedb.CreateWorkspaceParams{ID: id, Name: name, Slug: strings.ToLower(name) + "-" + id[:8], Now: store.Now()}))
	for _, role := range roles {
		must(w.t, w.st.CreateMembership(w.ctx, sqlitedb.CreateMembershipParams{WorkspaceID: id, UserID: w.users[role], Role: role, Now: store.Now()}))
	}
	return id
}

// pushIn pushes an edit to another workspace.
func (w *world) pushIn(workspaceID, role, entity, id string, fields map[string]any) {
	w.t.Helper()
	raw := map[string]json.RawMessage{}
	for k, v := range fields {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	seq++
	hlc := fmt.Sprintf("%013d-%04x-%s", time.Now().UnixMilli(), seq, role)
	res, _, err := w.sync.Push(w.ctx, w.users[role], workspaceID, []syncer.Op{{OpID: uuid.NewString(), Entity: entity, ID: id, HLC: hlc, Fields: raw}})
	must(w.t, err)
	if res[0].Status != "applied" {
		w.t.Fatalf("%s %s: %s %s", role, entity, res[0].Status, res[0].Message)
	}
}

// flakyPushes is a pusher that can be down, like an unreachable push
// service. It keeps what goes to one person.
type flakyPushes struct {
	mu   sync.Mutex
	user string
	sent []notify.PushMessage
	down bool
}

func (p *flakyPushes) Push(_ context.Context, userID string, m notify.PushMessage) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.down {
		return errors.New("push service unreachable")
	}
	if userID == p.user {
		p.sent = append(p.sent, m)
	}
	return nil
}

func (p *flakyPushes) take() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for _, m := range p.sent {
		out = append(out, m.Title)
	}
	p.sent = nil
	return out
}

func (p *flakyPushes) set(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
}

// subjects are the subjects of the email sent to the member since last asked.
func subjects(w *world) []string {
	w.t.Helper()
	to := w.email("member")
	var out []string
	for _, m := range w.mail.take() {
		if m.To == to {
			out = append(out, m.Subject)
		}
	}
	return out
}

func TestWorkspaceLevels(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		p := &flakyPushes{user: w.users["member"]}
		w.svc.SetPusher(p)
		// Comments on every channel; assignments by push alone.
		w.kinds("member", map[notify.Kind]notify.Channels{
			notify.Comment:  {App: true, Push: true, Email: true},
			notify.Assigned: {Push: true},
		})
		task := w.task("member", w.project, "Fix the gate", nil)
		w.run()

		// Everything: as the kinds say.
		w.comment("owner", task, "One")
		w.assign("owner", w.task("owner", w.project, "Paint the shed", nil), "member", false)
		w.run()
		want(t, w.inbox("member"), "comment: Shawn commented on Fix the gate")
		want(t, p.take(), "Shawn commented on Fix the gate", "Shawn assigned you to Paint the shed")
		want(t, subjects(w), "Shawn commented on Fix the gate")

		// In the app only: everything that would have reached them is in the
		// list, the assignment too, and nothing goes by push or email.
		w.level("member", w.ws, notify.WorkspaceApp)
		w.comment("owner", task, "Two")
		w.assign("owner", w.task("owner", w.project, "Oil the hinges", nil), "member", false)
		w.run()
		want(t, w.inbox("member"), "assigned: Shawn assigned you to Oil the hinges", "comment: Shawn commented on Fix the gate",
			"comment: Shawn commented on Fix the gate")
		want(t, p.take())
		want(t, subjects(w))
		// A kind turned off everywhere stays off.
		w.kinds("member", map[notify.Kind]notify.Channels{notify.Assigned: {}})
		w.assign("owner", w.task("owner", w.project, "Sweep the yard", nil), "member", false)
		w.run()
		if got := w.inbox("member"); len(got) != 3 {
			t.Fatalf("a kind turned off reached the list: %q", got)
		}
		w.kinds("member", map[notify.Kind]notify.Channels{notify.Assigned: {Push: true}})

		// Nothing: no row, no push, no email, for any kind.
		w.level("member", w.ws, notify.WorkspaceOff)
		rows := w.stored("member")
		w.comment("owner", task, "Three, "+w.mention("member")+" and "+w.mention("guest"))
		w.assign("owner", w.task("owner", w.project, "Mend the fence", nil), "member", false)
		w.svc.InviteAccepted(w.ctx, w.ws, w.users["member"], w.users["guest"])
		must(t, w.svc.WebhookStopped(w.ctx, w.users["member"], w.ws, "https://example.com/hook"))
		w.run()
		if got := w.stored("member"); got != rows {
			t.Fatalf("a workspace set to nothing made %d notifications: %q", got-rows, w.inbox("member"))
		}
		want(t, p.take())
		want(t, subjects(w))
		// Others in it hear as before.
		want(t, w.inbox("guest")[:1], "mention: Shawn mentioned you in Fix the gate")

		// But an answer to what they asked for comes, in the app.
		must(t, w.svc.Inform(w.ctx, w.users["member"], w.ws, notify.ExportReady, "Your export of Team is ready", ""))
		must(t, w.svc.Inform(w.ctx, w.users["member"], w.ws, notify.ImportDone, "Imported Team", ""))
		want(t, w.inbox("member")[:2], "import_done: Imported Team", "export_ready: Your export of Team is ready")
		// And security email, which no setting touches.
		u, err := w.st.GetUser(w.ctx, w.users["member"])
		must(t, err)
		w.svc.NewDeviceSignIn(w.ctx, u, accounts.SecurityEvent{Kind: accounts.EventSignIn, NewDevice: true, Ip: "198.51.100.7", CreatedAt: store.Now()})
		w.run()
		if got := subjects(w); len(got) != 1 || !strings.HasPrefix(got[0], "Mila: new sign-in") {
			t.Fatalf("security email = %q", got)
		}

		// Set to nothing after a notification was made, its push and email
		// waiting on a service that is down are never sent.
		w.level("member", w.ws, notify.WorkspaceEverything)
		w.mail.down = true
		p.set(true)
		w.comment("owner", task, "Four")
		w.run()
		want(t, w.inbox("member")[:1], "comment: Shawn commented on Fix the gate")
		w.level("member", w.ws, notify.WorkspaceOff)
		w.mail.down = false
		p.set(false)
		w.clock = w.clock.Add(jobs.Backoff(1) + time.Second)
		w.run()
		want(t, p.take())
		want(t, subjects(w))

		// Timed: due notices are silenced, while reminders the person set
		// come as their channels say.
		day := aWeekOut()
		due := w.task("owner", w.project, "Pay rent", map[string]any{"due_date": day})
		w.assign("owner", due, "member", false)
		w.reminder("member", due, at(t, day, "08:30", time.UTC), nil)
		w.run()
		rows = w.stored("member")
		w.tick(at(t, day, "08:30", time.UTC))
		w.tick(at(t, day, "09:00", time.UTC))
		want(t, w.inbox("member")[:1], "reminder: Reminder: Pay rent")
		if got := w.stored("member"); got != rows+1 {
			t.Fatalf("made %d notifications, want the reminder alone", got-rows)
		}
		want(t, p.take(), "Reminder: Pay rent")
		want(t, subjects(w), "Reminder: Pay rent")

		// In the app only, a reminder still goes by push and email too.
		w.level("member", w.ws, notify.WorkspaceApp)
		w.reminder("member", due, at(t, day, "10:00", time.UTC), nil)
		w.tick(at(t, day, "10:00", time.UTC))
		want(t, p.take(), "Reminder: Pay rent")
		want(t, subjects(w), "Reminder: Pay rent")
		// And a due notice lands in the list alone.
		w.push("owner", "task", due, map[string]any{"due_time": "11:00"})
		w.tick(at(t, day, "11:00", time.UTC))
		want(t, w.inbox("member")[:1], "due: Pay rent is due")
		want(t, p.take())
		want(t, subjects(w))
	})
}

func TestQuietWorkspacesLeftOutOfTheDigest(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		member := w.users["member"]
		sandbox := w.workspace("Sandbox", "owner", "member")
		_, _, err := w.svc.SavePrefs(w.ctx, member, notify.Prefs{Digest: notify.Digest{Enabled: true, Hour: 7}}, nil)
		must(t, err)

		w.clock = time.Date(2026, 10, 28, 6, 0, 0, 0, time.UTC)
		team := w.task("owner", w.project, "Pay rent", map[string]any{"due_date": "2026-10-26"})
		w.assign("owner", team, "member", false)
		sand := uuid.NewString()
		w.pushIn(sandbox, "owner", "task", sand, map[string]any{"title": "Try the sandbox", "sort_key": "a0",
			"created_by": w.users["owner"], "due_date": "2026-10-27"})
		w.pushIn(sandbox, "owner", "task_assignee", pairID(sand, member), map[string]any{"task_id": sand, "user_id": member})
		w.run()
		want(t, w.inbox("member"), "assigned: Shawn assigned you to Try the sandbox", "assigned: Shawn assigned you to Pay rent")
		w.mail.take()

		digest := func(at time.Time) string {
			t.Helper()
			w.clock = at
			must(t, w.svc.SendDigests(w.ctx))
			w.run()
			sent := w.mail.take()
			if len(sent) != 1 {
				t.Fatalf("sent %d digests", len(sent))
			}
			return sent[0].Subject + "\n" + sent[0].Text
		}
		both := digest(time.Date(2026, 10, 28, 7, 0, 0, 0, time.UTC))
		for _, line := range []string{"2 overdue, 2 unread", "Pay rent", "Try the sandbox"} {
			if !strings.Contains(both, line) {
				t.Fatalf("digest lacks %q:\n%s", line, both)
			}
		}

		// In the app only, or nothing: the workspace is left out, its unread
		// notifications and its tasks alike.
		for i, level := range []string{notify.WorkspaceApp, notify.WorkspaceOff} {
			w.level("member", sandbox, level)
			// Unread since the last digest, in both workspaces (in Sandbox's
			// list only while it is in the app only).
			w.clock = time.Date(2026, 10, 29+i, 6, 0, 0, 0, time.UTC)
			w.comment("owner", team, fmt.Sprintf("Paid yet, %d?", i))
			w.pushIn(sandbox, "owner", "comment", uuid.NewString(), map[string]any{"task_id": sand, "author_id": w.users["owner"],
				"body": fmt.Sprintf("Tried it, %d?", i)})
			w.run()
			if level == notify.WorkspaceApp {
				want(t, w.inbox("member")[:2], "comment: Shawn commented on Try the sandbox", "comment: Shawn commented on Pay rent")
			}
			one := digest(time.Date(2026, 10, 29+i, 7, 0, 0, 0, time.UTC))
			if !strings.Contains(one, "digest: 1 overdue, 1 unread\n") || !strings.Contains(one, "Shawn commented on Pay rent") ||
				strings.Contains(one, "andbox") {
				t.Fatalf("%s: digest =\n%s", level, one)
			}
		}
	})
}

func TestQuietWorkspacesHaveNoWeeklyReport(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		member := w.users["member"]
		_, _, err := w.svc.SavePrefs(w.ctx, member, notify.Prefs{Digest: notify.Digest{Hour: 7}}, &notify.Weekly{Enabled: true})
		must(t, err)
		day := func(d, h int) time.Time { return time.Date(2026, 11, d, h, 0, 0, 0, time.UTC) }
		done := func(title string, at time.Time) {
			id := uuid.NewString()
			w.pushAt("member", time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC), "task", id,
				map[string]any{"title": title, "sort_key": "a0", "created_by": member, "project_id": w.project})
			w.pushAt("member", at, "task", id, map[string]any{"completed_at": at.Format(time.RFC3339)})
		}
		done("Pay rent", day(4, 18))
		done("Fix the gate", day(11, 18))
		w.run()
		w.mail.take()
		weekly := func(at time.Time, level string) []string {
			t.Helper()
			w.clock = at
			must(t, w.svc.SendWeekly(w.ctx))
			// Set after the report was queued, the level still holds.
			if level != "" {
				w.level("member", w.ws, level)
			}
			w.run()
			return subjects(w)
		}

		// Dana's week starts on Monday, at 7:00 UTC. In the app only, there
		// is none, and nothing is claimed: set back to Everything within the
		// hours it goes, the week's comes.
		w.level("member", w.ws, notify.WorkspaceApp)
		want(t, weekly(day(9, 7), ""))
		want(t, weekly(day(9, 8), notify.WorkspaceEverything))
		want(t, weekly(day(9, 9), ""), "Team: your week, Nov 2 to 8")

		// Queued, then set to nothing before it was written: none.
		want(t, weekly(day(16, 7), notify.WorkspaceOff))
		want(t, weekly(day(16, 8), ""))
	})
}

func TestSavingWorkspaceChoices(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		w := newWorld(t, d)
		member := w.users["member"]
		other := w.workspace("Other", "member")
		gone := w.workspace("Gone", "member")
		p, _, err := w.svc.SavePrefs(w.ctx, member, notify.Prefs{Workspaces: map[string]string{
			w.ws: notify.WorkspaceApp, other: notify.WorkspaceOff, gone: notify.WorkspaceOff, uuid.NewString(): notify.WorkspaceOff,
		}}, nil)
		must(t, err)
		if len(p.Workspaces) != 3 || p.Level(w.ws) != notify.WorkspaceApp || p.Level(other) != notify.WorkspaceOff || p.Level(gone) != notify.WorkspaceOff {
			t.Fatalf("saved %v", p.Workspaces)
		}
		// Everything is no entry, and any other word is refused.
		for _, bad := range []string{notify.WorkspaceEverything, "quiet", ""} {
			if _, _, err := w.svc.SavePrefs(w.ctx, member, notify.Prefs{Workspaces: map[string]string{w.ws: bad}}, nil); err == nil {
				t.Fatalf("%q was accepted", bad)
			}
		}
		// A save without them leaves them be.
		p, _, err = w.svc.SavePrefs(w.ctx, member, notify.Prefs{Digest: notify.Digest{Hour: 9}}, nil)
		must(t, err)
		if len(p.Workspaces) != 3 {
			t.Fatalf("a save without workspaces changed them: %v", p.Workspaces)
		}
		// Left, a workspace's choice goes at the next save of them.
		must(t, w.st.DeleteMembership(w.ctx, sqlitedb.DeleteMembershipParams{WorkspaceID: gone, UserID: member}))
		p, _, err = w.svc.SavePrefs(w.ctx, member, notify.Prefs{Digest: notify.Digest{Hour: 9}, Workspaces: p.Workspaces}, nil)
		must(t, err)
		if len(p.Workspaces) != 2 || p.Level(gone) != notify.WorkspaceEverything {
			t.Fatalf("kept a workspace left: %v", p.Workspaces)
		}
		// An empty set puts every workspace back to Everything.
		p, _, err = w.svc.SavePrefs(w.ctx, member, notify.Prefs{Digest: notify.Digest{Hour: 9}, Workspaces: map[string]string{}}, nil)
		must(t, err)
		if len(p.Workspaces) != 0 || p.Level(w.ws) != notify.WorkspaceEverything {
			t.Fatalf("after clearing: %v", p.Workspaces)
		}
	})
}

func TestWorkspaceChoicesFromOldSettings(t *testing.T) {
	for name, stored := range map[string]string{
		"none":       `{"kinds":{"comment":{"app":true,"email":true}},"digest":{"enabled":true,"hour":8}}`,
		"unknown":    `{"workspaces":{"a":"loud","b":"everything","c":"off"}}`,
		"wrong type": `{"workspaces":["a"]}`,
	} {
		u := store.User{Settings: `{"notifications":` + stored + `}`}
		p := notify.PrefsOf(u)
		if p.Workspaces == nil {
			t.Fatalf("%s: a nil map, which answers null", name)
		}
		for _, ws := range []string{"a", "b", "x"} {
			if p.Level(ws) != notify.WorkspaceEverything {
				t.Fatalf("%s: %s is %s", name, ws, p.Level(ws))
			}
		}
		if name == "unknown" && p.Level("c") != notify.WorkspaceOff {
			t.Fatalf("%s: lost a choice: %v", name, p.Workspaces)
		}
		if name == "none" && (!p.Kinds[notify.Comment].Email || p.Digest.Hour != 8) {
			t.Fatalf("%s: lost the rest: %+v", name, p)
		}
		raw, _ := json.Marshal(p)
		if !strings.Contains(string(raw), `"workspaces":{`) {
			t.Fatalf("%s: answers %s", name, raw)
		}
	}
}
