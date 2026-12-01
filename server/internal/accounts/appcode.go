package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Signing in with an address and a code from one of the person's
// authenticator apps, with no email sent (MS04). The code stands for what
// the person holds and the mailbox plays no part, so the rule that requires
// a second step asks nothing more of it. But one code is all it takes, and
// a code can be phished, so it never counts as a recent sign-in: changing
// how the account signs in, its address or its tokens wants an email link
// (with its second step), a passkey or the organization's button.
// Recovery codes are only for after an email link.
//
// Anyone may try any address here, so every answer that refuses a code is
// the same, and every address takes the same work: the tries are counted by
// the address typed, whether it has an account or not, before the code is
// checked, each in a transaction of its own that returns its counts, so
// tries made at once can't pass a limit between them. Five wrong in a
// row for the person, however far apart, pause this way for them until
// they sign in another way or change their address; 30 in a day at the
// address close it until the day ends, and five in a row there hold back a
// burst of tries before their count catches up.

// MethodAppCode is a sign-in with an address and an authenticator app's
// code; its event's detail is the app's name.
const MethodAppCode = "totp"

// EventAppCodePaused is sign-in with an app's code closed for the person
// after appCodeInARow wrong codes in a row; detail is how many.
const EventAppCodePaused = "app_code_paused"

// appCodeInARow is how many wrong codes in a row close sign-in by an app's
// code, until the person signs in another way (reopensAppCode).
const appCodeInARow = 5

// appCodeRefused is every refusal of a code here, whatever the reason.
var appCodeRefused = fail(Invalid, "That code didn't work. Check the app, or use the email link.")

// dummyAppSecret is checked in place of an app's key when there is none,
// so an address without one takes about as long to answer.
var dummyAppSecret = newTOTPSecret()

// reopensAppCode are the ways of signing in that open sign-in by an app's
// code again after wrong codes closed it: each proves more than a code.
var reopensAppCode = map[string]bool{
	MethodMagicLink: true, MethodSecondStep: true, MethodPasskey: true, MethodOrganization: true,
}

// SignInWithAppCode signs in the person with an address, given a code from
// one of their authenticator apps. Each code works once, here or at the
// second step, and each address takes a few codes a minute in memory, and
// in the database at most appCodeInARow wrong in a row and stepFailuresADay
// a day, counted apart from the second step's so a stranger closing this
// way never closes the email link.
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

	// The try is counted before anything else, for every address alike, in
	// one transaction: the row is held from its making to its count, so
	// tidying can't take it between.
	now := store.Now()
	var tries sqlitedb.TryAppCodeRow
	err = s.st.InTx(ctx, func(q store.Queries) error {
		if err := q.StartAppCodeTries(ctx, sqlitedb.StartAppCodeTriesParams{Email: email, Now: now}); err != nil {
			return err
		}
		if s.appCodeCounting != nil {
			s.appCodeCounting()
		}
		var err error
		tries, err = q.TryAppCode(ctx, sqlitedb.TryAppCodeParams{Email: email, Now: now, WindowStart: now.Add(-24 * time.Hour)})
		return err
	})
	if err != nil {
		return nil, err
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
	paused, err := s.st.AppCodePaused(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	open := tries.InARow <= appCodeInARow && tries.Failed <= stepFailuresADay && paused == 0
	if open && s.appCodeTried != nil {
		s.appCodeTried()
	}
	steps, err := s.st.ListSecondSteps(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	var app sqlitedb.SecondStep
	step := int64(-1)
	checked, apps := 0, 0
	for _, st := range steps {
		if st.Kind != StepApp {
			continue
		}
		apps++
		// A key that can't be opened is the server's trouble, logged here;
		// the answer is the same as for any other code that didn't work.
		secret, err := s.openAppSecret(st)
		if err != nil {
			s.log.Warn("an authenticator app's key can't be opened", "user", user.ID, "app", st.ID, "err", err)
			continue
		}
		checked++
		if m := totpMatch(secret, code, now); m >= 0 && step < 0 {
			app, step = st, m
		}
	}
	if checked == 0 {
		totpMatch(dummyAppSecret, code, now)
	}

	refused := func() (*SignedIn, error) {
		if found {
			s.appCodeWrong(ctx, user, apps > 0, c)
		}
		return nil, appCodeRefused
	}
	if !found || !open || step < 0 {
		return refused()
	}
	taken, err := s.st.TakeAppStep(ctx, sqlitedb.TakeAppStepParams{ID: app.ID, Step: step, Now: store.NullNow()})
	if err != nil {
		return nil, err
	}
	if taken == 0 {
		// Used already, here or at the second step.
		return refused()
	}
	if err := s.st.AppCodeWorked(ctx, email); err != nil {
		return nil, err
	}
	if err := s.st.DeleteUserAppCodeState(ctx, user.ID); err != nil {
		return nil, err
	}
	return s.startSessionWith(ctx, user, c, MethodAppCode, app.Name)
}

// appCodeWrong counts a refused code against the person, however long
// since the last: the address's counts go with its day, this stays until a
// code works or they sign in another way. The appCodeInARow-th pauses
// sign-in by an app's code for them, and when they have an app, notes it
// in their security log and emails them; without one the pause changes
// nothing they could see. On the server it does so after answering, as
// sign-in links are sent: the writes and the email would otherwise say, by
// the time they take, that the address has an account. Meanwhile the
// address's own count in a row holds back a burst of tries.
func (s *Service) appCodeWrong(ctx context.Context, user store.User, hasApp bool, c Client) {
	tell := func(ctx context.Context) {
		n, err := s.st.AppCodeWrong(ctx, user.ID)
		if err != nil {
			s.log.Warn("counting a wrong app code", "err", err)
			return
		}
		if n != appCodeInARow {
			return
		}
		if err := s.st.PauseAppCode(ctx, sqlitedb.PauseAppCodeParams{UserID: user.ID, Now: store.NullNow()}); err != nil {
			s.log.Warn("pausing sign-in by app code", "err", err)
		}
		if !hasApp {
			return
		}
		if _, err := record(ctx, s.st, user.ID, EventAppCodePaused, "", fmt.Sprint(appCodeInARow), c, false, store.Now()); err != nil {
			s.log.Warn("noting sign-in by app code paused", "err", err)
		}
		s.tell(ctx, mailer.Message{
			To:      user.Email,
			Subject: "Signing in to Mila with an authenticator app code is paused",
			Text: fmt.Sprintf("Hi %s,\n\n%d codes in a row were just refused for signing in to your Mila account with your email address and a code from an authenticator app, so Mila has paused signing in that way. Nobody got in.\n\n", user.Name, appCodeInARow) +
				"To start it again, sign in once with an email link (and your second step), a passkey, or your organization's button. Those still work as before.\n\n" +
				"If this was not you, someone is guessing codes. You can look over the devices signed in to your account in Settings, Security:\n\n" +
				s.cfg.BaseURL + "/settings/security\n",
		})
	}
	if !s.cfg.SignInMailAfter {
		tell(ctx)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		tell(ctx)
	}()
}
