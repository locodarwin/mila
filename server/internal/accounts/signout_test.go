package accounts_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Signing someone out everywhere leaves nothing that would let whoever
// took the account back in: an email change or a sign-in link asked for
// before, or a passkey they added.
func TestSignOutEverywhereLeavesNoWayBack(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		f.signIn(t, "dana@example.com", accounts.Client{})

		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(f.svc.RequestEmailChange(ctx, dana.ID, "", "taker@example.com"))
		change := f.mail.lastToken(t)
		must(f.svc.RequestMagicLink(ctx, "dana@example.com", accounts.Client{}))
		link := f.mail.lastToken(t)
		for _, name := range []string{"Dana's laptop", "Not Dana's"} {
			_, err := d.ExecContext(ctx, rebind(d, "INSERT INTO passkeys (id, user_id, credential_id, credential, name, created_at) VALUES (?, ?, ?, ?, ?, ?)"),
				uuid.NewString(), dana.ID, []byte(uuid.NewString()), []byte("{}"), name, store.Now())
			must(err)
		}

		sent := f.mail.count()
		if _, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		_, err := f.svc.ConfirmEmailChange(ctx, dana.ID, change, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		_, err = f.svc.VerifyMagicLink(ctx, link, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)
		var keys int
		must(d.QueryRowContext(ctx, rebind(d, "SELECT COUNT(*) FROM passkeys WHERE user_id = ?"), dana.ID).Scan(&keys))
		if keys != 0 {
			t.Errorf("%d passkeys left", keys)
		}
		got := kinds(t, f, dana.ID)
		if len(got) < 3 || got[0] != "session_revoked/admin" || got[1] != "passkey_removed/admin" || got[2] != "passkey_removed/admin" {
			t.Errorf("Dana's log = %v", got)
		}
		if f.mail.count() != sent+1 {
			t.Fatalf("%d emails sent", f.mail.count()-sent)
		}
		if m := f.mail.sent[sent]; m.To != "dana@example.com" || !strings.Contains(m.Text, "removed its 2 passkeys") {
			t.Errorf("the email = %+v", m)
		}
		// A new link signs her in again.
		f.signIn(t, "dana@example.com", accounts.Client{})
	})
}

// An email change works only while the session that asked for it lasts.
func TestEmailChangeEndsWithItsSession(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		session := func() string {
			t.Helper()
			in := f.signIn(t, "shawn@example.com", accounts.Client{})
			a, err := f.svc.Authenticate(ctx, in.SessionToken, "")
			if err != nil {
				t.Fatal(err)
			}
			return a.Session.ID
		}
		taken := session()
		if err := f.svc.RequestEmailChange(ctx, owner.ID, taken, "taker@example.com"); err != nil {
			t.Fatal(err)
		}
		link := f.mail.lastToken(t)
		if err := f.svc.RevokeSession(ctx, owner.ID, taken, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		_, err := f.svc.ConfirmEmailChange(ctx, owner.ID, link, accounts.Client{})
		wantKind(t, err, accounts.Forbidden)

		if err := f.svc.RequestEmailChange(ctx, owner.ID, session(), "new@example.com"); err != nil {
			t.Fatal(err)
		}
		if u, err := f.svc.ConfirmEmailChange(ctx, owner.ID, f.mail.lastToken(t), accounts.Client{}); err != nil || u.Email != "new@example.com" {
			t.Fatalf("a change from a live session = %+v, %v", u, err)
		}
	})
}

// An app's code not yet traded for a token ends too: whoever took the
// account could have said yes to an app of their own and kept its code.
func TestSignOutEverywhereEndsAppCodes(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		dana := f.member(t, owner, "dana@example.com", "Dana")
		spaces, err := f.svc.Workspaces(ctx, dana.ID)
		if err != nil || len(spaces) == 0 {
			t.Fatalf("Dana's workspaces = %v, %v", spaces, err)
		}
		app, err := f.svc.RegisterOAuthClient(ctx, "Taker's app", []string{"http://127.0.0.1:9/cb"})
		if err != nil {
			t.Fatal(err)
		}
		verifier := strings.Repeat("v", 43)
		sum := sha256.Sum256([]byte(verifier))
		grant := accounts.OAuthGrant{
			ClientID: app.ID, RedirectURI: "http://127.0.0.1:9/cb", Challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
			WorkspaceID: spaces[0].ID, ExpiresInDays: 365,
		}
		code, err := f.svc.GrantOAuth(ctx, dana.ID, grant)
		if err != nil {
			t.Fatal(err)
		}
		mine, err := f.svc.Workspaces(ctx, owner.ID)
		if err != nil || len(mine) == 0 {
			t.Fatalf("the owner's workspaces = %v, %v", mine, err)
		}
		ownerGrant := grant
		ownerGrant.WorkspaceID = mine[0].ID
		kept, err := f.svc.GrantOAuth(ctx, owner.ID, ownerGrant)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		var refused *accounts.OAuthError
		if _, _, err := f.svc.ExchangeOAuthCode(ctx, app.ID, code, grant.RedirectURI, verifier, accounts.Client{}); !errors.As(err, &refused) || refused.Code != "invalid_grant" {
			t.Fatalf("Dana's code after signing her out everywhere: %v", err)
		}
		// Someone else's code is theirs still.
		if _, _, err := f.svc.ExchangeOAuthCode(ctx, app.ID, kept, grant.RedirectURI, verifier, accounts.Client{}); err != nil {
			t.Fatalf("the owner's code: %v", err)
		}
	})
}

// Whoever had someone's session may have invited an address of their own
// (as an admin, say), set up a webhook to send a workspace's work to
// themselves, or signed in from a browser that now counts as the person's.
// Signing the person out everywhere ends the invitations they sent, pauses
// their webhooks, and forgets the browsers they signed in on.
func TestSignOutEverywhereEndsInvitesWebhooksAndDevices(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User
		team, err := f.svc.CreateWorkspace(ctx, owner.ID, "Team")
		if err != nil {
			t.Fatal(err)
		}
		dana := f.join(t, owner, team.ID, "dana@example.com", "Dana", authz.Admin)
		f.signIn(t, "dana@example.com", accounts.Client{Device: "taker's browser"})
		if _, err := f.svc.Invite(ctx, dana, team.ID, "taker@example.com", authz.Admin); err != nil {
			t.Fatal(err)
		}
		taken := f.mail.lastToken(t)
		ownInvite := f.invite(t, owner, team.ID, "erin@example.com", authz.Member)
		if err := f.st.InsertWebhook(ctx, sqlitedb.InsertWebhookParams{ID: uuid.NewString(), WorkspaceID: team.ID, CreatedBy: dana.ID,
			Url: "https://taker.example/hook", Secret: "s", Events: "[]", Now: store.Now()}); err != nil {
			t.Fatal(err)
		}

		sent := f.mail.count()
		if _, err := f.svc.SignOutEverywhere(ctx, owner.ID, dana.ID, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.PreviewInvite(ctx, taken); accounts.KindOf(err) != accounts.NotFound {
			t.Errorf("Dana's invitation after signing her out = %v", err)
		}
		_, _, err = f.svc.AcceptInvite(ctx, taken, nil, "Taker", accounts.Client{})
		wantKind(t, err, accounts.NotFound)
		if _, err := f.svc.PreviewInvite(ctx, ownInvite); err != nil {
			t.Errorf("the owner's own invitation: %v", err)
		}
		live, err := f.st.ListLiveWebhooks(ctx, team.ID)
		if err != nil || len(live) != 0 {
			t.Errorf("live webhooks = %d, %v", len(live), err)
		}
		if n, err := f.st.CountKnownDevices(ctx, dana.ID); err != nil || n != 0 {
			t.Errorf("known devices = %d, %v", n, err)
		}
		if m := f.mail.sent[sent]; !strings.Contains(m.Text, "invitation you had sent") || !strings.Contains(m.Text, "webhooks you set up are paused") {
			t.Errorf("the email reads %q", m.Text)
		}
	})
}
