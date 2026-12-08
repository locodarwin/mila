package notify

import (
	"context"
	"encoding/json"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/store"
)

// Kind is what a notification is about.
type Kind string

const (
	Mention  Kind = "mention"
	Assigned Kind = "assigned"
	Due      Kind = "due"
	Reminder Kind = "reminder"
	Comment  Kind = "comment"
	// PageComment: someone wrote in a thread on a wiki page that the person
	// is already in.
	PageComment Kind = "page_comment"
	// Unblocked: a task someone is assigned to was waiting for one that
	// is now done.
	Unblocked      Kind = "unblocked"
	InviteAccepted Kind = "invite_accepted"
	// ExportReady and ImportDone answer something the person asked for
	// (Inform); they are not in Kinds, since there is nothing to choose.
	ExportReady Kind = "export_ready"
	ImportDone  Kind = "import_done"
	// EmailTask tells someone their email became a task.
	EmailTask Kind = "email_task"
	// Automation is what a rule says: its Notify change, or that it couldn't go on.
	Automation Kind = "automation"
	// WebhookStopped tells who made a webhook that Mila stopped it for failing.
	WebhookStopped Kind = "webhook_stopped"
	// MemberBecameBot tells a workspace's owners and admins that an
	// instance admin turned one of its people into a bot.
	MemberBecameBot Kind = "member_became_bot"
	// FileCheckout tells someone about their check-out of a file: an owner
	// or admin released it, or they have had it for days (checkout.go).
	FileCheckout Kind = "file_checkout"
)

// Kinds lists every kind, in the order settings show them.
var Kinds = []Kind{Mention, Assigned, Comment, PageComment, Unblocked, Due, Reminder, InviteAccepted, EmailTask, Automation}

// Channels says where one kind of notification goes.
type Channels struct {
	App   bool `json:"app"`
	Push  bool `json:"push"`
	Email bool `json:"email"`
}

// Digest is the daily email: whether it goes out, and at what local hour.
type Digest struct {
	Enabled bool `json:"enabled"`
	Hour    int  `json:"hour"`
}

// Weekly is the weekly report by email: whether it goes out. It goes on
// the first day of the person's week, at the digest's hour.
type Weekly struct {
	Enabled bool `json:"enabled"`
}

// How much a workspace may tell someone, their choice for each workspace
// they are in. Everything is the absence of a choice.
const (
	// WorkspaceEverything: as their choices for each kind say.
	WorkspaceEverything = "everything"
	// WorkspaceApp: in the app's list only, never by push or email, and
	// the workspace is left out of the digest and has no weekly report.
	WorkspaceApp = "app"
	// WorkspaceOff: nothing at all, but for the reminders they set
	// themselves and the answers to what they asked for (Inform).
	WorkspaceOff = "off"
)

// Prefs are a user's notification preferences, stored in their settings
// under "notifications".
type Prefs struct {
	Kinds  map[Kind]Channels `json:"kinds"`
	Digest Digest            `json:"digest"`
	Weekly Weekly            `json:"weekly"`
	// Workspaces holds the workspaces set to WorkspaceApp or WorkspaceOff,
	// by ID. Given to SavePrefs as nil, they stay as they were (an app
	// from before them sends none).
	Workspaces map[string]string `json:"workspaces"`
	// Bots is whether the person hears of their bots' assignments and
	// mentions. Given to SavePrefs as nil, it stays as it was.
	Bots *bool `json:"bots,omitempty"`
}

// HearsOfBots reports whether the person hears of their bots' assignments
// and mentions.
func (p Prefs) HearsOfBots() bool { return p.Bots != nil && *p.Bots }

// Level is how much a workspace may tell the person: WorkspaceEverything,
// WorkspaceApp or WorkspaceOff.
func (p Prefs) Level(workspaceID string) string {
	if l, ok := p.Workspaces[workspaceID]; ok {
		return l
	}
	return WorkspaceEverything
}

// Channels is where a notification of a kind from a workspace goes: the
// kind's channels, narrowed by the workspace's level. In the app only, what
// would have reached the person by push or email lands in the list instead.
// Reminders, which people set for themselves, go as the kind says whatever
// the workspace's level.
func (p Prefs) Channels(workspaceID string, k Kind) Channels {
	c := p.Kinds[k]
	if k == Reminder {
		return c
	}
	switch p.Level(workspaceID) {
	case WorkspaceApp:
		return Channels{App: c.App || c.Push || c.Email}
	case WorkspaceOff:
		return Channels{}
	}
	return c
}

// Outside reports whether the workspace's level lets a notification of a
// kind go by push or email at all, as far as its kind's channels allow.
// Each push and email checks it again as it goes, since the level may have
// changed after the notification was made.
func (p Prefs) Outside(workspaceID string, k Kind) bool {
	return k == Reminder || p.Level(workspaceID) == WorkspaceEverything
}

// Summaries reports whether a workspace is in the person's daily digest
// and has its weekly report: only at WorkspaceEverything.
func (p Prefs) Summaries(workspaceID string) bool {
	return p.Level(workspaceID) == WorkspaceEverything
}

// alwaysInApp kinds cannot leave the in-app list, which is their record.
var alwaysInApp = map[Kind]bool{Mention: true, Reminder: true}

// AlwaysInApp reports whether a kind always shows in the app.
func AlwaysInApp(k Kind) bool { return alwaysInApp[k] }

// Defaults are the preferences of someone who never changed them.
func Defaults() Prefs {
	return Prefs{
		Kinds: map[Kind]Channels{
			Mention:        {App: true, Push: true, Email: true},
			Assigned:       {App: true, Push: true},
			Due:            {App: true, Push: true, Email: true},
			Reminder:       {App: true, Push: true, Email: true},
			Comment:        {App: true},
			PageComment:    {App: true},
			Unblocked:      {App: true, Push: true},
			InviteAccepted: {App: true, Email: true},
			EmailTask:      {App: true},
			Automation:     {App: true, Push: true},
		},
		Digest:     Digest{Enabled: false, Hour: 7},
		Workspaces: map[string]string{},
		Bots:       new(bool),
	}
}

// PrefsOf reads a user's preferences: the defaults, with whatever they
// stored on top.
func PrefsOf(u store.User) Prefs {
	p := Defaults()
	raw, ok := accounts.SettingsOf(u)["notifications"]
	if !ok {
		return p
	}
	var stored Prefs
	if err := json.Unmarshal(raw, &stored); err != nil {
		return p
	}
	for _, k := range Kinds {
		if c, ok := stored.Kinds[k]; ok {
			p.Kinds[k] = c
		}
	}
	if stored.Digest.Hour >= 0 && stored.Digest.Hour <= 23 {
		p.Digest = stored.Digest
	}
	p.Weekly = stored.Weekly
	if stored.Bots != nil {
		p.Bots = stored.Bots
	}
	for id, level := range stored.Workspaces {
		if quieter(level) {
			p.Workspaces[id] = level
		}
	}
	return p.normalized()
}

func (p Prefs) normalized() Prefs {
	for k := range alwaysInApp {
		c := p.Kinds[k]
		c.App = true
		p.Kinds[k] = c
	}
	return p
}

// Prefs returns a user's notification preferences.
func (s *Service) Prefs(ctx context.Context, userID string) (Prefs, store.User, error) {
	u, err := s.st.GetUser(ctx, userID)
	if err != nil {
		return Prefs{}, u, err
	}
	return PrefsOf(u), u, nil
}

// SavePrefs replaces a user's preferences. Kinds left out keep their
// current channels, and with weekly nil the weekly report stays as it was
// (an app from before it sends none); mentions and reminders always stay
// in the app. Workspaces, when given, replace the choices for workspaces,
// keeping only those the user is in; nil leaves them as they were.
func (s *Service) SavePrefs(ctx context.Context, userID string, p Prefs, weekly *Weekly) (Prefs, store.User, error) {
	if p.Digest.Hour < 0 || p.Digest.Hour > 23 {
		return Prefs{}, store.User{}, apperr.New(apperr.Invalid, "The digest hour must be from 0 to 23.")
	}
	for k := range p.Kinds {
		if !known(k) {
			return Prefs{}, store.User{}, apperr.New(apperr.Invalid, "%q is not a kind of notification.", k)
		}
	}
	var workspaces map[string]string
	if p.Workspaces != nil {
		for _, level := range p.Workspaces {
			if !quieter(level) {
				return Prefs{}, store.User{}, apperr.New(apperr.Invalid, "%q is not a choice for a workspace's notifications.", level)
			}
		}
		in, err := s.st.ListWorkspacesForUser(ctx, userID)
		if err != nil {
			return Prefs{}, store.User{}, err
		}
		workspaces = map[string]string{}
		for _, ws := range in {
			if level, ok := p.Workspaces[ws.ID]; ok {
				workspaces[ws.ID] = level
			}
		}
	}
	var saved Prefs
	u, err := accounts.UpdateSettings(ctx, s.st, userID, func(set accounts.Settings) error {
		current := PrefsOf(store.User{Settings: mustJSON(set)})
		for k, c := range p.Kinds {
			current.Kinds[k] = c
		}
		current.Digest = p.Digest
		if weekly != nil {
			current.Weekly = *weekly
		}
		if workspaces != nil {
			current.Workspaces = workspaces
		}
		if p.Bots != nil {
			on := *p.Bots
			current.Bots = &on
		}
		saved = current.normalized()
		raw, err := json.Marshal(saved)
		set["notifications"] = raw
		return err
	})
	return saved, u, err
}

// quieter reports whether a level is one stored for a workspace: anything
// but Everything, which is the absence of a choice.
func quieter(level string) bool { return level == WorkspaceApp || level == WorkspaceOff }

func known(k Kind) bool {
	for _, x := range Kinds {
		if x == k {
			return true
		}
	}
	return false
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
