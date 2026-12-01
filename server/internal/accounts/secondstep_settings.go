package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// A person's own second step, as Settings, Security shows and changes it.

// SecondStep is an authenticator app or security key of someone's.
type SecondStep = sqlitedb.SecondStep

// SecondStepStatus is a person's second step as Settings, Security shows
// it.
type SecondStepStatus struct {
	Steps []SecondStep
	// Passkeys is how many passkeys they have, which meet a rule too.
	Passkeys     int
	RecoveryLeft int
	// Required says this Mila requires a second step of them.
	Required bool
	// DueAt is when their days to set one up end, while they have none;
	// PastDue says they have.
	DueAt   *time.Time
	PastDue bool
}

// SecondStepStatus reads a person's second step.
func (s *Service) SecondStepStatus(ctx context.Context, user store.User) (SecondStepStatus, error) {
	h, err := s.heldBy(ctx, s.st, user.ID)
	if err != nil {
		return SecondStepStatus{}, err
	}
	out := SecondStepStatus{Steps: h.steps, Passkeys: len(h.passkeys), RecoveryLeft: h.recovery}
	if out.Steps == nil {
		out.Steps = []SecondStep{}
	}
	rule, err := s.secondStepRule(ctx, s.st)
	if err != nil {
		return out, err
	}
	out.Required = rule.appliesTo(user)
	if out.Required && !h.meets() {
		due, ok, err := dueOf(ctx, s.st, user.ID, rule)
		if err != nil {
			return out, err
		}
		if ok {
			out.DueAt = &due
			out.PastDue = !store.Now().Before(due)
		}
	}
	return out, nil
}

// dueOf is when someone's days to set up a second step end, if they have
// begun: they begin at their first email link once a rule asks, or when an
// admin turns the rule on or reminds them.
func dueOf(ctx context.Context, q store.Queries, userID string, rule SecondStepRule) (time.Time, bool, error) {
	row, err := q.GetSecondStepDue(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return row.Since.Add(time.Duration(rule.Days) * 24 * time.Hour), true, nil
}

// AppSetup is an authenticator app being set up: its key, written out and
// as the QR code apps scan, and the ID that finishes it.
type AppSetup struct {
	ID string
	// Secret is the key in groups of four, to type into an app.
	Secret string
	URI    string
	// QR is the code's rows, 1 for a dark module.
	QR []string
}

func (s *Service) requireSecrets() error {
	if s.cfg.Secrets == nil {
		return fail(Invalid, "Authenticator apps need Mila's data directory, where it keeps the key that seals their codes.")
	}
	return nil
}

// BeginAppSetup makes a new key for an authenticator app, kept sealed on the
// server until the person shows a code from it.
func (s *Service) BeginAppSetup(ctx context.Context, user store.User) (*AppSetup, error) {
	if err := s.requireSecrets(); err != nil {
		return nil, err
	}
	steps, err := s.st.ListSecondSteps(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if len(steps) >= maxSecondSteps {
		return nil, fail(Conflict, "You have %d authenticator apps and security keys, the most one account can have. Remove one first.", maxSecondSteps)
	}
	secret := newTOTPSecret()
	sealed, err := s.cfg.Secrets.Seal(secret, appSecretPurpose(user.ID))
	if err != nil {
		return nil, err
	}
	id := newID()
	if err := s.st.CreateChallenge(ctx, sqlitedb.CreateChallengeParams{
		ID: id, UserID: sql.NullString{String: user.ID, Valid: true}, Kind: ceremonyAppSetup, Data: sealed,
		ExpiresAt: store.Now().Add(appSetupLifetime),
	}); err != nil {
		return nil, err
	}
	uri := otpauthURI(secret, user.Email)
	rows, err := qrRows(uri)
	if err != nil {
		return nil, err
	}
	return &AppSetup{ID: id, Secret: spaced(secret), URI: uri, QR: rows}, nil
}

// cleanStepName is a second step's name, with what it is called when none
// is given.
func cleanStepName(raw, otherwise string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		name = otherwise
	}
	if strings.ContainsRune(name, 0) || len([]rune(name)) > 60 {
		return "", fail(Invalid, "Names must be at most 60 characters")
	}
	return name, nil
}

// FinishAppSetup turns an authenticator app on once the person shows a code
// from it. The first second step someone sets up comes with their recovery
// codes, which it returns: shown once.
func (s *Service) FinishAppSetup(ctx context.Context, user store.User, setupID, rawCode, rawName string, c Client) (SecondStep, []string, error) {
	name, err := cleanStepName(rawName, "Authenticator app")
	if err != nil {
		return SecondStep{}, nil, err
	}
	if !s.stepTries.Allow(user.ID) {
		return SecondStep{}, nil, fail(apperr.TooMany, "Too many codes tried. Wait a few minutes, then try again.")
	}
	ch, err := s.st.PeekChallenge(ctx, sqlitedb.PeekChallengeParams{ID: setupID, Kind: ceremonyAppSetup, Now: store.Now()})
	if errors.Is(err, sql.ErrNoRows) || err == nil && (!ch.UserID.Valid || ch.UserID.String != user.ID) {
		return SecondStep{}, nil, fail(Invalid, "That took too long. Start again to get a new QR code.")
	}
	if err != nil {
		return SecondStep{}, nil, err
	}
	secret, err := s.cfg.Secrets.Open(ch.Data, appSecretPurpose(user.ID))
	if err != nil {
		return SecondStep{}, nil, err
	}
	code := appCode(rawCode)
	if code == "" {
		return SecondStep{}, nil, fail(Invalid, "Type the six-digit code your authenticator app shows.")
	}
	step := totpMatch(secret, code, store.Now())
	if step < 0 {
		return SecondStep{}, nil, fail(Invalid, "That code doesn't match. Type the newest code the app shows for Mila; if it still fails, check that your phone's clock is right.")
	}
	var made SecondStep
	var codes []string
	var ev SecurityEvent
	err = s.st.InTx(ctx, func(q store.Queries) error {
		if _, err := q.TakeChallenge(ctx, sqlitedb.TakeChallengeParams{ID: setupID, Kind: ceremonyAppSetup, Now: store.Now()}); errors.Is(err, sql.ErrNoRows) {
			return fail(Conflict, "That authenticator app was set up already.")
		} else if err != nil {
			return err
		}
		h, err := s.heldBy(ctx, q, user.ID)
		if err != nil {
			return err
		}
		if len(h.steps) >= maxSecondSteps {
			return fail(Conflict, "You have %d authenticator apps and security keys, the most one account can have. Remove one first.", maxSecondSteps)
		}
		now := store.Now()
		id := newID()
		if err := q.CreateSecondStep(ctx, sqlitedb.CreateSecondStepParams{
			ID: id, UserID: user.ID, Kind: StepApp, Name: name, Secret: ch.Data, Now: now,
		}); err != nil {
			return err
		}
		// The code just shown signs nobody in.
		if _, err := q.TakeAppStep(ctx, sqlitedb.TakeAppStepParams{ID: id, Step: step, Now: sql.NullTime{}}); err != nil {
			return err
		}
		if ev, err = record(ctx, q, user.ID, EventAppAdded, "", name, c, false, now); err != nil {
			return err
		}
		// A new second step ends what a reset left.
		if err := q.DeleteUserSecondStepReset(ctx, user.ID); err != nil {
			return err
		}
		if !h.any() && h.recovery == 0 {
			if codes, err = makeRecoveryCodes(ctx, q, user.ID, now); err != nil {
				return err
			}
		}
		steps, err := q.ListSecondSteps(ctx, user.ID)
		for _, st := range steps {
			if st.ID == id {
				made = st
			}
		}
		return err
	})
	if err != nil {
		return SecondStep{}, nil, err
	}
	s.tellAdded(ctx, user, "An authenticator app", ev)
	return made, codes, nil
}

// tellAdded emails a person that a second step was added: whoever added it
// can't sign in by email link alone any more.
func (s *Service) tellAdded(ctx context.Context, user store.User, what string, ev SecurityEvent) {
	s.tell(ctx, mailer.Message{
		To:      user.Email,
		Subject: "Your Mila account has a new second step",
		Text: "Hi " + user.Name + ",\n\n" + what + " named \"" + ev.Detail + "\" was added to your Mila account as a second step. From now on, an email link signs you in only with it, or another second step you have.\n\nIf this was not you, sign in, remove it in Settings, Security, and sign out the devices you do not know:\n\n" +
			s.cfg.BaseURL + "/settings/security\n",
	})
}

// RenameSecondStep relabels one of a person's authenticator apps or keys.
func (s *Service) RenameSecondStep(ctx context.Context, userID, id, raw string) error {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return fail(Invalid, "Names must be 1 to 60 characters")
	}
	name, err := cleanStepName(name, "")
	if err != nil {
		return err
	}
	n, err := s.st.RenameSecondStep(ctx, sqlitedb.RenameSecondStepParams{ID: id, UserID: userID, Name: name})
	if err == nil && n == 0 {
		return fail(NotFound, "No such authenticator app or security key.")
	}
	return err
}

// stepWords names a kind of second step in a sentence.
func stepWords(kind string) string {
	if kind == StepKey {
		return "security key"
	}
	return "authenticator app"
}

func removedEvent(kind string) string {
	if kind == StepKey {
		return EventKeyRemoved
	}
	return EventAppRemoved
}

// DeleteSecondStep removes one of a person's authenticator apps or keys.
// Removing the last turns the second step off, with the recovery codes,
// unless this Mila requires one of them and they have no passkey: then
// they add another first.
func (s *Service) DeleteSecondStep(ctx context.Context, user store.User, id string, c Client) error {
	var gone SecondStep
	off := false
	err := s.st.InTx(ctx, func(q store.Queries) error {
		h, err := s.heldBy(ctx, q, user.ID)
		if err != nil {
			return err
		}
		found := false
		for _, st := range h.steps {
			if st.ID == id {
				gone, found = st, true
			}
		}
		if !found {
			return fail(NotFound, "No such authenticator app or security key.")
		}
		rule, err := s.secondStepRule(ctx, q)
		if err != nil {
			return err
		}
		if len(h.steps) == 1 && len(h.passkeys) == 0 && rule.appliesTo(user) {
			return fail(Conflict, "This Mila requires a second step, and this is your only one. Add another before removing it.")
		}
		if _, err := q.DeleteSecondStep(ctx, sqlitedb.DeleteSecondStepParams{ID: id, UserID: user.ID}); err != nil {
			return err
		}
		now := store.Now()
		if len(h.steps) == 1 {
			off = true
			if err := q.DeleteUserRecoveryCodes(ctx, user.ID); err != nil {
				return err
			}
		}
		_, err = record(ctx, q, user.ID, removedEvent(gone.Kind), "", gone.Name, c, false, now)
		return err
	})
	if err != nil {
		return err
	}
	after := " You still have another second step."
	if off {
		after = " It was your last, so an email link alone signs you in again, and your recovery codes no longer work."
	}
	s.tell(ctx, mailer.Message{
		To:      user.Email,
		Subject: "A second step was removed from your Mila account",
		Text: "Hi " + user.Name + ",\n\nThe " + stepWords(gone.Kind) + " named \"" + gone.Name + "\" was removed from your Mila account." + after +
			"\n\nIf this was not you, sign in, sign out the devices you do not know and look over your second step in Settings, Security:\n\n" +
			s.cfg.BaseURL + "/settings/security\n",
	})
	return nil
}

// MakeRecoveryCodes gives a person a new set of recovery codes, ending the
// last, and returns them: shown once. Only someone with a second step has
// them.
func (s *Service) MakeRecoveryCodes(ctx context.Context, user store.User, c Client) ([]string, error) {
	var codes []string
	err := s.st.InTx(ctx, func(q store.Queries) error {
		h, err := s.heldBy(ctx, q, user.ID)
		if err != nil {
			return err
		}
		if !h.meets() {
			return fail(Conflict, "Recovery codes stand in for a second step. Set one up first.")
		}
		now := store.Now()
		if codes, err = makeRecoveryCodes(ctx, q, user.ID, now); err != nil {
			return err
		}
		_, err = record(ctx, q, user.ID, EventRecoveryCodesMade, "", fmt.Sprint(len(codes)), c, false, now)
		return err
	})
	return codes, err
}
