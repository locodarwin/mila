package accounts

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// RequestEmailChange emails a link to a new address for the user's
// account. The address changes only when the link is opened and the change
// confirmed there, signed in to the account (ConfirmEmailChange), so a
// typo locks nobody out, and only the newest link works: asking again ends
// the ones before. It works only while the session that asked lasts (sessionID,
// empty for none), so ending a session someone took ends what they asked
// for with it. An address another account uses is refused, as is a sixth
// link in an hour.
func (s *Service) RequestEmailChange(ctx context.Context, userID, sessionID, rawEmail string) error {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return err
	}
	user, err := s.st.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if email == user.Email {
		return fail(Invalid, "%s is already your email address.", email)
	}
	if err := s.orgKeepsEmail(ctx, s.st, user.Email, email); err != nil {
		return err
	}
	if _, err := s.st.GetUserByEmail(ctx, email); err == nil {
		return fail(Conflict, "Another account uses %s.", email)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	token, hash := newToken()
	now := store.Now()
	err = s.st.InTx(ctx, func(q store.Queries) error {
		recent, err := q.CountRecentEmailChanges(ctx, sqlitedb.CountRecentEmailChangesParams{
			UserID: userID, Since: now.Add(-time.Hour),
		})
		if err != nil {
			return err
		}
		if recent >= emailChangesPerHour {
			return fail(Conflict, "That is %d links in the last hour. Try again later.", emailChangesPerHour)
		}
		if err := q.EndEmailChanges(ctx, sqlitedb.EndEmailChangesParams{UserID: userID, Now: now}); err != nil {
			return err
		}
		return q.CreateEmailChange(ctx, sqlitedb.CreateEmailChangeParams{
			TokenHash: hash, UserID: userID, Email: email, Now: now, ExpiresAt: now.Add(emailChangeLifetime),
			SessionID: sql.NullString{String: sessionID, Valid: sessionID != ""},
		})
	})
	if err != nil {
		return err
	}
	// The account is named by the address it has now, which its holder
	// proved, never only by its name, which anyone may choose: whoever
	// reads this must be able to tell whether the account is theirs.
	return s.mail.Send(ctx, mailer.Message{
		To:      email,
		Subject: "Confirm your new email address for Mila",
		Text: "Hello,\n\nSomeone signed in to the Mila account " + user.Email + " (named " + user.Name + ") asked to make " + email +
			" its email address instead.\n\nIf that account is yours, open this link in a browser signed in to it, and confirm the change there:\n\n" +
			s.cfg.BaseURL + "/auth/email?token=" + token +
			"\n\nIt works once and expires in 24 hours. Until then the account keeps " + user.Email +
			".\n\nIf that account isn't yours, ignore this email: nothing changes unless someone signed in to it confirms, and this address stays yours.\n",
	})
}

// orgKeepsEmail refuses a change of address into or out of the
// organization's domains while signing in with it is on: into them would
// make someone's way in their organization's account, and out of them
// would keep someone their organization turned off. The server's command
// line is the way to make such a change.
func (s *Service) orgKeepsEmail(ctx context.Context, q store.Queries, from, to string) error {
	o, ok, err := s.loadOrg(ctx, q)
	if err != nil || !ok || !s.orgEnforced(o) || atDomain(from, o.Domains) == atDomain(to, o.Domains) {
		return err
	}
	return &apperr.Error{Kind: Forbidden, Code: "use_organization",
		Message: "While signing in with your organization is on, an address can't move into or out of " + domainWords(o.Domains) + " here. Ask whoever runs this Mila's server."}
}

// EmailChangeFor is the address a change-of-address link would make the
// account's own, without spending it, for the page that asks the person to
// confirm: only for the account that asked (userID, signed in), while the
// session that asked lasts.
func (s *Service) EmailChangeFor(ctx context.Context, userID, token string) (string, error) {
	change, err := s.st.PeekEmailChange(ctx, sqlitedb.PeekEmailChangeParams{TokenHash: hashToken(token), Now: store.Now()})
	if errors.Is(err, sql.ErrNoRows) {
		return "", errEmailLinkGone
	}
	if err != nil {
		return "", err
	}
	if _, err := liveEmailChange(ctx, s.st, sqlitedb.UseEmailChangeRow(change), userID); err != nil {
		return "", err
	}
	if other, err := s.st.GetUserByEmail(ctx, change.Email); err == nil && other.ID != userID {
		return "", fail(Conflict, "Another account has started using %s since the link was sent.", change.Email)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	return change.Email, nil
}

var errEmailLinkGone = fail(Forbidden, "This link has expired, was already used, or a newer one replaced it. Ask for a new one in Settings, Profile.")

// liveEmailChange is the account a change is for, refused unless userID,
// the account signed in where the link was opened, is the one that asked,
// and the session that asked still lasts. Opened anywhere else, by a
// person whose address it is or a mail scanner, the link does nothing: an
// address is someone's only when they confirm it signed in as themselves,
// or anyone could put their account on someone else's address.
func liveEmailChange(ctx context.Context, q store.Queries, change sqlitedb.UseEmailChangeRow, userID string) (store.User, error) {
	if change.UserID != userID {
		return store.User{}, &apperr.Error{Kind: Forbidden, Code: "other_account",
			Message: "This link is for another Mila account than the one signed in here, so nothing changed. If you asked for it, sign in to the account that asked, then open the link again. If you didn't, ignore it."}
	}
	user, err := q.GetUser(ctx, change.UserID)
	if err != nil {
		return store.User{}, err
	}
	if user.DeletedAt.Valid {
		return store.User{}, fail(Forbidden, "This account was deleted.")
	}
	if change.SessionID.Valid {
		sess, err := q.GetUserSession(ctx, sqlitedb.GetUserSessionParams{ID: change.SessionID.String, UserID: user.ID})
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (sess.RevokedAt.Valid || !sess.ExpiresAt.After(store.Now()))) {
			return store.User{}, fail(Forbidden, "The session that asked for this link has signed out since, so the link no longer works. Sign in and ask for a new one in Settings, Profile.")
		}
		if err != nil {
			return store.User{}, err
		}
	}
	return user, nil
}

// ConfirmEmailChange makes the address a link was sent to the account's
// own, once the person confirms it on the link's page, signed in as the
// account that asked (userID): the link proves the address is theirs, the
// session that it is their account (see liveEmailChange). Sign-in links
// still open for the old address stop working, the change goes in the
// security log, and the old address is told.
func (s *Service) ConfirmEmailChange(ctx context.Context, userID, token string, c Client) (store.User, error) {
	now := store.Now()
	var user store.User
	var old string
	var ev SecurityEvent
	err := s.st.InTx(ctx, func(q store.Queries) error {
		// Spent here, and given back (the transaction undone) if refused.
		change, err := q.UseEmailChange(ctx, sqlitedb.UseEmailChangeParams{TokenHash: hashToken(token), Now: store.NullNow()})
		if errors.Is(err, sql.ErrNoRows) {
			return errEmailLinkGone
		}
		if err != nil {
			return err
		}
		if user, err = liveEmailChange(ctx, q, change, userID); err != nil {
			return err
		}
		if err := s.orgKeepsEmail(ctx, q, user.Email, change.Email); err != nil {
			return err
		}
		if other, err := q.GetUserByEmail(ctx, change.Email); err == nil && other.ID != user.ID {
			return fail(Conflict, "Another account has started using %s since the link was sent.", change.Email)
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		old = user.Email
		if err := q.UpdateUserEmail(ctx, sqlitedb.UpdateUserEmailParams{ID: user.ID, Email: change.Email, Now: now}); err != nil {
			return err
		}
		if err := q.DeleteMagicLinks(ctx, old); err != nil {
			return err
		}
		// Tries at signing in with an app's code at the new address were a
		// stranger's, and a pause was for the old one: neither holds now.
		if err := q.DeleteAppCodeTries(ctx, change.Email); err != nil {
			return err
		}
		if err := q.DeleteUserAppCodeState(ctx, user.ID); err != nil {
			return err
		}
		ev, err = record(ctx, q, user.ID, EventEmailChanged, MethodSelf, old+"\n"+change.Email, c, false, now)
		if err != nil {
			return err
		}
		user, err = q.GetUser(ctx, user.ID)
		return err
	})
	if err != nil {
		return store.User{}, err
	}
	// Members see each other's addresses, so their apps hear of it.
	s.peopleChanged(ctx, user.ID)
	s.notices.EmailChanged(ctx, user, old, ev)
	return user, nil
}
