package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Client is where a request came from, as far as the server can tell:
// the browser's user agent, the client address (behind a trusted proxy,
// the one it reported), and the token in the browser's device cookie, ""
// when it has none yet.
type Client struct {
	UserAgent string
	IP        string
	Device    string
}

// SecurityEvent is one entry in a user's security log.
type SecurityEvent = sqlitedb.SecurityEvent

// The kinds of security event. What detail holds depends on the kind.
const (
	// EventSignIn is a sign-in; method says how, and new_device marks a
	// browser the account had not signed in from before.
	EventSignIn = "sign_in"
	// EventInviteAccepted is joining a workspace; detail is its name.
	EventInviteAccepted = "invite_accepted"
	// EventPasskeyAdded and EventPasskeyRemoved name the passkey.
	EventPasskeyAdded   = "passkey_added"
	EventPasskeyRemoved = "passkey_removed"
	// EventSignedOut is a device signed out from elsewhere. With method
	// "self", the person did it and detail is that device's user agent;
	// with "admin", an admin signed them out everywhere and detail is the
	// admin's name.
	EventSignedOut = "session_revoked"
	// EventAdminGranted and EventAdminRevoked are instance admin rights
	// given and taken. With method "admin", detail names the admin who
	// did it; "command" is `mila user make-admin`.
	EventAdminGranted = "admin_granted"
	EventAdminRevoked = "admin_revoked"
	// EventEmailChanged is a new email address confirmed; detail is the
	// old address and the new one, a line each.
	EventEmailChanged = "email_changed"
	// EventTokenMade and EventTokenRevoked name the API token in their detail.
	EventTokenMade    = "token_made"
	EventTokenRevoked = "token_revoked"
	// EventAppConnected is an app given a token by OAuth; detail is the app's name.
	EventAppConnected = "app_connected"
	// EventEmailAddressMade and EventEmailAddressRemoved name the workspace of an
	// address that turns email into tasks.
	EventEmailAddressMade    = "email_address_made"
	EventEmailAddressRemoved = "email_address_removed"
	EventEmailSenderAdded    = "email_sender_added"
	// EventWebhookChanged notes a new address or signing secret, the address in its detail.
	EventWebhookChanged = "webhook_changed"
	// EventOrgSignInChanged is signing in with the organization turned on
	// or changed (detail: its button's words) or turned off (detail empty),
	// in the log of the admin who did it.
	EventOrgSignInChanged = "org_sign_in_changed"
	// EventOrgLinked is the account linked to its account at the
	// organization's provider, at its first sign-in with it; EventOrgRefused
	// is a sign-in with it refused because the provider signed in another
	// account there than the one linked. Both have method organization and
	// the button's words as detail.
	EventOrgLinked  = "org_linked"
	EventOrgRefused = "org_sign_in_refused"
	// EventOrgUnlinked is that link removed, by an admin (method admin,
	// detail their name) or from the server (method command);
	// EventUnlinkedOrgOf is the same in the admin's own log, detail the
	// person's name and address.
	EventOrgUnlinked   = "org_unlinked"
	EventUnlinkedOrgOf = "unlinked_org_of"
	// EventTokenReachChanged is the workspaces one of the person's tokens
	// reaches changed; detail names the token.
	EventTokenReachChanged = "token_reach_changed"
	// Bots' events go in their owner's log. EventBotMade and EventBotDeleted
	// name the bot in detail; deleted by an admin (method admin), the
	// admin's name follows on a line of its own.
	EventBotMade    = "bot_made"
	EventBotDeleted = "bot_deleted"
	// EventBotTokenMade, EventBotTokenRevoked and EventBotTokenReachChanged
	// are about one of the owner's bot's tokens: detail is the bot's name and
	// the token's, a line each.
	EventBotTokenMade         = "bot_token_made"
	EventBotTokenRevoked      = "bot_token_revoked"
	EventBotTokenReachChanged = "bot_token_reach_changed"
	// EventBotReceived is a bot an admin gave the person, EventBotGivenAway
	// one of theirs an admin gave someone else: detail is the bot's name,
	// the other owner's and the admin's, a line each.
	EventBotReceived  = "bot_received"
	EventBotGivenAway = "bot_given_away"
	// EventBotConverted is an account turned into a bot of the person's:
	// detail is its name, then the admin's (method admin) on a line of its
	// own; method command is `mila user make-bot`.
	EventBotConverted = "bot_converted"
	// EventMadeBotOf is the same in the converting admin's own log: detail
	// is the account's name, the address it had and its new owner's name, a
	// line each.
	EventMadeBotOf = "made_bot_of"
	// EventBotsSignedOut is an admin signing someone out everywhere ending
	// their bots' tokens too: detail is how many, in the person's log.
	EventBotsSignedOut = "bot_tokens_ended"
	// EventEmailServerChanged is an admin changing how Mila reaches email
	// servers (Settings, Admin, Email), in their own log. method is what
	// was done (EmailServerAdded and the rest); detail is the profile's
	// kind (sending or receiving) and its name, a line each, or for an
	// import, how many profiles came in.
	EventEmailServerChanged = "email_server_changed"
)

// What an admin did to an email server profile, the method of
// EventEmailServerChanged.
const (
	EmailServerAdded        = "added"
	EmailServerChanged      = "changed"
	EmailServerRemoved      = "removed"
	EmailServerChosen       = "chosen"
	EmailServersImported    = "imported"
	EmailServerConnected    = "connected"
	EmailServerDisconnected = "disconnected"
)

// How someone signed in, and who changed something for them.
const (
	MethodSetup     = "setup"
	MethodMagicLink = "magic_link"
	MethodPasskey   = "passkey"
	MethodInvite    = "invite"
	MethodSelf      = "self"
	MethodAdmin     = "admin"
	MethodCommand   = "command"
	// MethodOrganization is a sign-in through the organization's OpenID
	// Connect provider; its event's detail is the button's words.
	MethodOrganization = "organization"
)

// Retention of what the security layer keeps.
const (
	// DeviceLifetime is how long a browser's device cookie lasts, and how
	// long a device unused for that long is remembered.
	DeviceLifetime = 400 * 24 * time.Hour
	// securityLogKept is how long security events are kept.
	securityLogKept = 365 * 24 * time.Hour
	// endedKept is how long ended sessions and closed invitations stay,
	// so the admin page can still say when someone was last active.
	endedKept = 30 * 24 * time.Hour
)

// clip cuts what a browser sent, or a name someone chose, to at most n
// bytes worth storing, on a character's edge and as valid UTF-8, which
// Postgres insists on: a name cut through a character made the security
// log's insert fail, and the action it went with.
func clip(s string, n int) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// validDevice reports whether a device cookie's value looks like one the
// server handed out; anything else is replaced.
func validDevice(token string) bool {
	if len(token) < 32 || len(token) > 64 {
		return false
	}
	return strings.IndexFunc(token, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_'
	}) < 0
}

// record writes a security event for a user.
func record(ctx context.Context, q store.Queries, userID, kind, method, detail string, c Client, newDevice bool, at time.Time) (SecurityEvent, error) {
	ev := SecurityEvent{
		ID: newID(), UserID: userID, Kind: kind, Method: method, NewDevice: newDevice,
		Detail: clip(detail, 300), Ip: clip(c.IP, 64), UserAgent: clip(c.UserAgent, 300), CreatedAt: at,
	}
	return ev, q.InsertSecurityEvent(ctx, sqlitedb.InsertSecurityEventParams{
		ID: ev.ID, UserID: ev.UserID, Kind: ev.Kind, Method: ev.Method, NewDevice: ev.NewDevice,
		Detail: ev.Detail, Ip: ev.Ip, UserAgent: ev.UserAgent, Now: ev.CreatedAt,
	})
}

// startSession signs a user in: a new session, the browser remembered as
// one of theirs, and the sign-in in their security log. A sign-in from a
// browser the account has not used before emails them, unless it is the
// account's first device of all (setting up Mila, or joining through an
// invitation, or the first sign-in since the security log began).
func (s *Service) startSession(ctx context.Context, user store.User, c Client, method string) (*SignedIn, error) {
	return s.startSessionWith(ctx, user, c, method, "")
}

// startSessionWith is startSession with a detail for the security log's
// entry: after a second step, what was used; after an organization
// sign-in, its button.
func (s *Service) startSessionWith(ctx context.Context, user store.User, c Client, method, detail string) (*SignedIn, error) {
	var ends sql.NullTime
	if method == MethodOrganization {
		ends = sql.NullTime{Time: store.Now().Add(OrgSessionMaxAge), Valid: true}
	}
	return s.startSessionEnding(ctx, user, c, method, detail, ends)
}

// startSessionEnding is startSessionWith for a session that ends by ends at
// the latest, however it is used: a desktop app's sign-in made from one
// with the organization keeps its end.
func (s *Service) startSessionEnding(ctx context.Context, user store.User, c Client, method, detail string, ends sql.NullTime) (*SignedIn, error) {
	token, hash := newToken()
	device := c.Device
	if !validDevice(device) {
		device, _ = newToken()
	}
	now := store.Now()
	var ev SecurityEvent
	var wrongBefore int64
	err := s.st.InTx(ctx, func(q store.Queries) error {
		// Every way of signing in ends here, and a bot never signs in: read
		// afresh, so an account turned into one a moment ago is refused.
		if now, err := q.GetUser(ctx, user.ID); err != nil {
			return err
		} else if isBot(now) {
			return errBotSignIn
		}
		err := q.CreateSession(ctx, sqlitedb.CreateSessionParams{
			ID: newID(), TokenHash: hash, UserID: user.ID, UserAgent: clip(c.UserAgent, 300), Ip: clip(c.IP, 64),
			Now: now, ExpiresAt: sessionLimit(now, method, ends, now.Add(SessionLifetime)), Method: method, EndsAt: ends,
		})
		if err != nil {
			return err
		}
		newDevice := false
		deviceHash := hashToken(device)
		seen, err := q.TouchKnownDevice(ctx, sqlitedb.TouchKnownDeviceParams{UserID: user.ID, DeviceHash: deviceHash, Now: now})
		if err != nil {
			return err
		}
		if seen == 0 {
			known, err := q.CountKnownDevices(ctx, user.ID)
			if err != nil {
				return err
			}
			newDevice = known > 0
			if err := q.InsertKnownDevice(ctx, sqlitedb.InsertKnownDeviceParams{UserID: user.ID, DeviceHash: deviceHash, Now: now}); err != nil {
				return err
			}
		}
		if reopensAppCode[method] {
			if err := q.ReopenAppCode(ctx, user.Email); err != nil {
				return err
			}
		}
		// Signing in clears the person's wrong app codes in a row, whatever
		// the way; any there were go in the log first, so a stranger's few
		// a day never go unseen behind the person's own sign-ins.
		if reopensAppCode[method] || method == MethodAppCode {
			if wrongBefore, err = takeAppCodeWrong(ctx, q, user.ID); err != nil {
				return err
			}
			if wrongBefore > 0 {
				if _, err := record(ctx, q, user.ID, EventAppCodeWrongBefore, "", fmt.Sprint(wrongBefore), c, false, now); err != nil {
					return err
				}
			}
		}
		ev, err = record(ctx, q, user.ID, EventSignIn, method, detail, c, newDevice, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	if wrongBefore >= appCodeWrongTold {
		s.tellAppCodeWrongBefore(ctx, user, wrongBefore)
	}
	if ev.NewDevice {
		s.notices.NewDeviceSignIn(ctx, user, ev)
	}
	return &SignedIn{User: user, SessionToken: token, DeviceToken: device}, nil
}

// SecurityEvents lists a user's security log, newest first, at most limit
// entries from before the event with ID `before` ("" for the newest). The
// second result reports whether older ones remain.
func (s *Service) SecurityEvents(ctx context.Context, userID, before string, limit int) ([]SecurityEvent, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	list, err := s.st.ListSecurityEvents(ctx, sqlitedb.ListSecurityEventsParams{UserID: userID, Before: before, MaxRows: int64(limit + 1)})
	if err != nil {
		return nil, false, err
	}
	more := len(list) > limit
	if more {
		list = list[:limit]
	}
	return list, more, nil
}

// Tidied counts what Tidy removed.
type Tidied struct {
	Sessions, MagicLinks, EmailChanges, Challenges, Invites, Events, Devices, SignInSteps, AppCodeTries int64
}

// Tidy removes sign-in records past their use: sessions and invitations
// that ended more than 30 days ago, used or expired sign-in links, email
// changes and passkey ceremonies, security events older than a year, and devices not
// signed in from for longer than their cookie lasts, stages between an
// email link and a second step that ran out, and tries at signing in with
// an app's code whose day is over. The server runs it
// hourly.
func (s *Service) Tidy(ctx context.Context, now time.Time) (Tidied, error) {
	var t Tidied
	steps := []struct {
		n   *int64
		del func(context.Context, time.Time) (int64, error)
		at  time.Time
	}{
		{&t.Sessions, s.st.DeleteEndedSessions, now.Add(-endedKept)},
		// A day's grace keeps the hourly count of sign-in links whole.
		{&t.MagicLinks, s.st.DeleteOldMagicLinks, now.Add(-24 * time.Hour)},
		{&t.EmailChanges, s.st.DeleteOldEmailChanges, now.Add(-24 * time.Hour)},
		{&t.Challenges, s.st.DeleteExpiredChallenges, now},
		{&t.Invites, s.st.DeleteClosedInvites, now.Add(-endedKept)},
		{&t.Events, s.st.DeleteOldSecurityEvents, now.Add(-securityLogKept)},
		{&t.Devices, s.st.DeleteOldKnownDevices, now.Add(-DeviceLifetime)},
		{&t.SignInSteps, s.st.DeleteOldSignInSteps, now},
		// Tries at signing in with an app's code, past their day.
		{&t.AppCodeTries, s.st.DeleteOldAppCodeTries, now.Add(-24 * time.Hour)},
	}
	for _, step := range steps {
		n, err := step.del(ctx, step.at.UTC().Truncate(time.Microsecond))
		if err != nil {
			return t, err
		}
		*step.n = n
	}
	return t, nil
}
