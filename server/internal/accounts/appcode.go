package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/keyfile"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Signing in with an address and a code from one of the person's
// authenticator apps, with no email sent (MS04). The code stands for what
// the person holds, and the mailbox plays no part, so it counts as a second
// step: the rule that requires one asks nothing more of it, and it is as
// strong as a passkey for what needs a recent sign-in. Recovery codes are
// only for after an email link.
//
// Anyone may try any address here, so every answer that refuses a code is
// the same, whether the address has an account, the account an app, or
// the account its codes for the day: nothing says who has an account.

// MethodAppCode is a sign-in with an address and an authenticator app's
// code; its event's detail is the app's name.
const MethodAppCode = "totp"

// appCodeRefused is every refusal of a code here, whatever the reason.
var appCodeRefused = fail(Invalid, "That code didn't work. Check the app, or use the email link.")

// dummyAppSecret is checked in place of an app's key when there is none,
// so an address without one takes about as long to answer.
var dummyAppSecret = newTOTPSecret()

// SignInWithAppCode signs in the person with an address, given a code from
// one of their authenticator apps. Each code works once, here or at the
// second step, and each address takes a few codes a minute (the people's
// own count, by address, whether it has an account or not). Codes refused
// for an account are counted in the database, apart from the second
// step's, so a stranger running out of tries closes this way alone: the
// email link and passkeys still sign the person in.
func (s *Service) SignInWithAppCode(ctx context.Context, rawEmail, rawCode string, c Client) (*SignedIn, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return nil, err
	}
	// The organization's addresses sign in with it alone, whoever they are:
	// the domain is public on its button, so this says nothing of accounts.
	if button, must, err := s.orgMustUse(ctx, email); err != nil {
		return nil, err
	} else if must {
		return nil, useOrgError(email, button, "with an authenticator app")
	}
	code := appCode(rawCode)
	if code == "" {
		return nil, fail(Invalid, "The code from your authenticator app is six digits.")
	}
	if !s.stepTries.Allow("address " + email) {
		return nil, fail(apperr.TooMany, "Too many codes tried for this address. Wait a few minutes, or use the email link.")
	}

	// The same reads for every address; with no account they find nothing.
	user, err := s.st.GetUserByEmail(ctx, email)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	found := err == nil && !user.DeletedAt.Valid
	if !found {
		user = store.User{}
	}
	failed, err := s.st.GetSecondStepFailures(ctx, user.ID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	capped := err == nil && failed.AppSince.Valid && failed.AppFailed >= stepFailuresADay &&
		store.Now().Sub(failed.AppSince.Time) < 24*time.Hour
	steps, err := s.st.ListSecondSteps(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	now := store.Now()
	var app sqlitedb.SecondStep
	step := int64(-1)
	checked := 0
	for _, st := range steps {
		if st.Kind != StepApp {
			continue
		}
		secret, err := s.openAppSecret(st)
		if errors.Is(err, keyfile.ErrUnreadable) {
			s.log.Warn("an authenticator app's key can't be opened", "user", user.ID, "app", st.ID, "err", err)
			continue
		}
		if err != nil {
			return nil, err
		}
		checked++
		if m := totpMatch(secret, code, now); m >= 0 && step < 0 {
			app, step = st, m
		}
	}
	if checked == 0 {
		totpMatch(dummyAppSecret, code, now)
	}
	if !found {
		return nil, appCodeRefused
	}
	if capped {
		// Even the right code: the answer must look like any other refusal.
		return nil, appCodeRefused
	}
	if step < 0 {
		s.appCodeFailed(ctx, user)
		return nil, appCodeRefused
	}
	taken, err := s.st.TakeAppStep(ctx, sqlitedb.TakeAppStepParams{ID: app.ID, Step: step, Now: store.NullNow()})
	if err != nil {
		return nil, err
	}
	if taken == 0 {
		// Only someone with the app's key gets here, so this says no more.
		s.appCodeFailed(ctx, user)
		return nil, fail(Invalid, "That code was used already. Wait for the next one your app shows.")
	}
	if err := s.st.ClearAppCodeFailuresInARow(ctx, user.ID); err != nil {
		return nil, err
	}
	return s.startSessionWith(ctx, user, c, MethodAppCode, app.Name)
}

// appCodeFailed counts a code refused here against the person, and emails
// them after several in a row. On the server it does so after answering,
// as sign-in links are sent: the writes and the email would otherwise say,
// by the time they take, that the address has an account.
func (s *Service) appCodeFailed(ctx context.Context, user store.User) {
	count := func(ctx context.Context) {
		now := store.Now()
		if err := s.st.StartSecondStepFailures(ctx, sqlitedb.StartSecondStepFailuresParams{UserID: user.ID, Now: now}); err != nil {
			s.log.Warn("counting a refused code", "err", err)
			return
		}
		row, err := s.st.FailAppCode(ctx, sqlitedb.FailAppCodeParams{
			UserID: user.ID, Now: sql.NullTime{Time: now, Valid: true}, WindowStart: sql.NullTime{Time: now.Add(-24 * time.Hour), Valid: true},
		})
		if err != nil {
			s.log.Warn("counting a refused code", "err", err)
			return
		}
		if row.AppInARow != stepFailuresTold {
			return
		}
		s.tell(ctx, mailer.Message{
			To:      user.Email,
			Subject: "Someone is trying codes to sign in to your Mila account",
			Text: fmt.Sprintf("Hi %s,\n\n%d codes in a row were just refused for signing in to your Mila account with your email address and a code from an authenticator app.\n\n", user.Name, stepFailuresTold) +
				"If this was you, type the newest code your authenticator app shows, or use the email link. If it was not, nobody got in: someone is guessing codes. " +
				fmt.Sprintf("Mila refuses more than %d codes a day this way, and the email link and your passkeys still sign you in. ", stepFailuresADay) +
				"You can look over the devices signed in to your account in Settings, Security:\n\n" +
				s.cfg.BaseURL + "/settings/security\n",
		})
	}
	if !s.cfg.SignInMailAfter {
		count(ctx)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		count(ctx)
	}()
}
