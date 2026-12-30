package accounts

import (
	"context"
	"database/sql"
	"errors"
	"time"

	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

const setupTokenKey = "setup_token_hash"

// SetupRequired reports whether the instance has no users yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	n, err := s.st.CountUsers(ctx)
	return n == 0, err
}

// SetupLink creates a fresh one-time link that creates the instance owner,
// or returns "" when the instance already has users. The server prints it
// at startup; a new one replaces the old on every start.
func (s *Service) SetupLink(ctx context.Context) (string, error) {
	needed, err := s.SetupRequired(ctx)
	if err != nil || !needed {
		return "", err
	}
	token, hash := newToken()
	if err := s.st.SetInstanceSetting(ctx, setupTokenKey, hash); err != nil {
		return "", err
	}
	return s.cfg.BaseURL + "/setup?token=" + token, nil
}

// SignedIn is the result of any successful sign-in: who, and the session
// token to put in their cookie.
type SignedIn struct {
	User         store.User
	SessionToken string
	// DeviceToken is the browser's device cookie: the one it sent, or a
	// new one when it had none.
	DeviceToken string
	// OrgButton is set, with no session, when an invitation made someone's
	// account at the organization's domains: they sign in with its button.
	OrgButton string
}

// CompleteSetup creates the first user as instance admin, with a personal
// workspace, and signs them in. The setup token works once.
func (s *Service) CompleteSetup(ctx context.Context, token, name, email string, c Client) (*SignedIn, error) {
	name, err := cleanName(name, "Name")
	if err != nil {
		return nil, err
	}
	email, err = normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	var user store.User
	err = s.st.InTx(ctx, func(q store.Queries) error {
		stored, err := q.GetInstanceSetting(ctx, setupTokenKey)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && stored != hashToken(token)) {
			return fail(Forbidden, "This setup link is not valid. Restart Mila to print a new one.")
		}
		if err != nil {
			return err
		}
		if n, err := q.CountUsers(ctx); err != nil {
			return err
		} else if n > 0 {
			return fail(Conflict, "Mila is already set up.")
		}
		user, err = createUser(ctx, q, name, email, true)
		if err != nil {
			return err
		}
		return q.DeleteInstanceSetting(ctx, setupTokenKey)
	})
	if err != nil {
		return nil, err
	}
	return s.startSession(ctx, user, c, MethodSetup)
}

// createUser makes a user and their personal workspace.
func createUser(ctx context.Context, q store.Queries, name, email string, admin bool) (store.User, error) {
	now := store.Now()
	id := newID()
	if err := q.CreateUser(ctx, sqlitedb.CreateUserParams{
		ID: id, Email: email, Name: name, IsInstanceAdmin: admin, Now: now,
	}); err != nil {
		return store.User{}, err
	}
	wsID := newID()
	if err := q.CreateWorkspace(ctx, sqlitedb.CreateWorkspaceParams{
		ID: wsID, Name: "Personal", Slug: slugFor(name), IsPersonal: true, Now: now,
	}); err != nil {
		return store.User{}, err
	}
	if err := q.CreateMembership(ctx, sqlitedb.CreateMembershipParams{
		WorkspaceID: wsID, UserID: id, Role: "owner", Now: now,
	}); err != nil {
		return store.User{}, err
	}
	return q.GetUser(ctx, id)
}

// RequestMagicLink emails a sign-in link if the address belongs to a user.
// It reports success either way, so the form cannot be used to find out
// who has an account, and quietly sends nothing past five links an hour.
// A browser the account signed in on before (its device cookie, in c) has
// five of its own, apart from everyone else's, so a stranger asking over
// and over can't keep the person from signing in; the last link of either
// five says so. An address at the organization's domains, while signing in
// with the organization is on, is refused for every address alike, so that
// says nothing about accounts either: those sign in with the organization.
func (s *Service) RequestMagicLink(ctx context.Context, rawEmail string, c Client) error {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	if button, must, err := s.orgMustUse(ctx, email); err != nil {
		return err
	} else if must {
		return useOrgError(email, button, "by email link")
	}
	user, err := s.st.GetUserByEmail(ctx, email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// The same work whether there is an account or not, so the time taken
	// tells nothing: the browser looked up, and for an address no account
	// has, a link nobody is sent, which expires unused.
	known, err := s.knownDevice(ctx, user.ID, c.Device)
	if err != nil {
		return err
	}
	link, last, err := s.createMagicLink(ctx, email, known)
	if err != nil || link == "" || user.ID == "" || isBot(user) {
		return err
	}
	limit := ""
	switch {
	case last && known != "":
		limit = "\n\nThis is the last link Mila sends for this browser this hour. If you need another, wait a while, or sign in with a passkey.\n"
	case last:
		limit = "\n\nThis is the last link Mila sends to this address this hour, except to a browser you have signed in on before. If you didn't ask for these, someone else is asking with your address: ignore them, and ask for a link from a browser you have used Mila in before, or sign in with a passkey.\n"
	}
	return s.sendSignInLink(ctx, mailer.Message{
		To:      email,
		Subject: "Sign in to Mila",
		Text: "Hi " + user.Name + ",\n\nOpen this link to sign in to Mila:\n\n" + link +
			"\n\nIt works once and expires in 15 minutes. If you did not ask for it, you can ignore this email.\n" + limit,
	})
}

// knownDevice is the hash of device, a browser's device cookie, when the
// account userID signed in on that browser before, else "". It looks even
// for no account (""), so the time taken is the same.
func (s *Service) knownDevice(ctx context.Context, userID, device string) (string, error) {
	if !validDevice(device) {
		return "", nil
	}
	hash := hashToken(device)
	n, err := s.st.IsKnownDevice(ctx, sqlitedb.IsKnownDeviceParams{UserID: userID, DeviceHash: hash})
	if err != nil || n == 0 || userID == "" {
		return "", err
	}
	return hash, nil
}

// LoginLink makes a sign-in link without sending it, for the admin
// command that rescues an instance with no email set up.
func (s *Service) LoginLink(ctx context.Context, rawEmail string) (string, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return "", err
	}
	if u, err := s.st.GetUserByEmail(ctx, email); errors.Is(err, sql.ErrNoRows) {
		return "", fail(NotFound, "No user has the email %s.", email)
	} else if err != nil {
		return "", err
	} else if isBot(u) {
		return "", errBotSignIn
	}
	token, hash := newToken()
	now := store.Now()
	err = s.st.CreateMagicLink(ctx, sqlitedb.CreateMagicLinkParams{
		TokenHash: hash, Email: email, Now: now, ExpiresAt: now.Add(magicLinkLifetime),
	})
	return s.cfg.BaseURL + "/auth/link?token=" + token, err
}

// createMagicLink makes a sign-in link for the address, within the hour's
// allowance of links asked for from the browser the account knows by the
// device hash known, or for those from anywhere else (known ""); "" past
// it. last says it is the allowance's last one.
func (s *Service) createMagicLink(ctx context.Context, email, known string) (string, bool, error) {
	now := store.Now()
	recent, err := s.st.CountRecentMagicLinks(ctx, sqlitedb.CountRecentMagicLinksParams{
		Email: email, Since: now.Add(-time.Hour), DeviceHash: known,
	})
	if err != nil {
		return "", false, err
	}
	if recent >= magicLinksPerHour {
		s.log.Warn("magic link limit reached", "email", email, "known_device", known != "")
		return "", false, nil
	}
	token, hash := newToken()
	err = s.st.CreateMagicLink(ctx, sqlitedb.CreateMagicLinkParams{
		TokenHash: hash, Email: email, Now: now, ExpiresAt: now.Add(magicLinkLifetime), DeviceHash: known,
	})
	return s.cfg.BaseURL + "/auth/link?token=" + token, recent == magicLinksPerHour-1, err
}

// MagicLinkEmail is the address a sign-in link signs in to, without
// spending it: the link's page asks before it switches a browser signed
// in to another account, so a link someone sends cannot quietly sign a
// person in as them.
func (s *Service) MagicLinkEmail(ctx context.Context, token string) (string, error) {
	email, err := s.st.PeekMagicLink(ctx, sqlitedb.PeekMagicLinkParams{TokenHash: hashToken(token), Now: store.Now()})
	if errors.Is(err, sql.ErrNoRows) {
		return "", fail(Forbidden, "This sign-in link has expired or was already used. Ask for a new one.")
	}
	return email, err
}

// VerifyMagicLink signs in with a link's token, or stops at the second step
// (finishEmailLink). Each token works once.
func (s *Service) VerifyMagicLink(ctx context.Context, token string, c Client) (*EmailSignIn, error) {
	email, err := s.st.UseMagicLink(ctx, sqlitedb.UseMagicLinkParams{TokenHash: hashToken(token), Now: store.NullNow()})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fail(Forbidden, "This sign-in link has expired or was already used. Ask for a new one.")
	}
	if err != nil {
		return nil, err
	}
	user, err := s.st.GetUserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		// The account has had another address since the link was sent.
		return nil, fail(Forbidden, "This sign-in link has expired or was already used. Ask for a new one.")
	}
	if err != nil {
		return nil, err
	}
	if isBot(user) {
		return nil, errBotSignIn
	}
	return s.finishEmailLink(ctx, user, c)
}

// sendSignInLink sends a sign-in link, after the answer when
// cfg.SignInMailAfter says so; a failure is then only logged.
func (s *Service) sendSignInLink(ctx context.Context, m mailer.Message) error {
	if !s.cfg.SignInMailAfter {
		return s.mail.Send(ctx, m)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		if err := s.mail.Send(ctx, m); err != nil {
			s.log.Warn("sending a sign-in link", "err", err)
		}
	}()
	return nil
}
