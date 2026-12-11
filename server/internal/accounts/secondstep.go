package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/keyfile"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// A second step after the email link (MS04). An email link proves only
// that someone reads the person's mail; a person who sets up a second step
// (an authenticator app's code, a security key, or one of their passkeys)
// is asked for it after the link, and an admin can require one. Sign-ins
// by passkey, and by the organization's sign-in, finish without it: they
// count as the second step already. Everything that decides whether an
// email link asks is secondStepNeeded, and every email link ends through
// finishEmailLink.

// The kinds of second step, as the API names them.
const (
	StepApp      = "app"
	StepKey      = "key"
	StepPasskey  = "passkey"
	StepRecovery = "recovery"
)

// MethodSecondStep is a sign-in by email link and then a second step. Like
// a passkey's, it is a sign-in strong enough to change how the account
// signs in.
const MethodSecondStep = "second_step"

// The security log's entries for the second step.
const (
	// EventAppAdded and EventAppRemoved name the authenticator app; with
	// method "admin" or "command" a reset took it, and detail names the
	// admin (empty from the server).
	EventAppAdded   = "authenticator_added"
	EventAppRemoved = "authenticator_removed"
	// EventKeyAdded and EventKeyRemoved name the security key, as for apps.
	EventKeyAdded   = "security_key_added"
	EventKeyRemoved = "security_key_removed"
	// EventRecoveryCodesMade is a new set of recovery codes, which ends the
	// last set; EventRecoveryCodeUsed one used to sign in, detail saying
	// how many are left.
	EventRecoveryCodesMade = "recovery_codes_made"
	EventRecoveryCodeUsed  = "recovery_code_used"
	// EventSecondStepReset is an admin (method "admin", detail their name)
	// or the server's command ("command") removing someone's second step
	// and recovery codes. The admin's own log has EventResetSecondStepOf,
	// detail the person's name and address.
	EventSecondStepReset   = "second_step_reset"
	EventResetSecondStepOf = "reset_second_step_of"
	// EventSecondStepRule is an admin changing who must use a second step;
	// detail is the rule, as "everyone, 14 days".
	EventSecondStepRule = "second_step_rule"
)

// Who must use a second step.
const (
	RequireNobody   = "none"
	RequireAdmins   = "admins"
	RequireEveryone = "everyone"
)

const (
	// signInStepLifetime is how long the stage between an email link and
	// the second step lasts, and signInStepTries how many codes it takes.
	signInStepLifetime = 10 * time.Minute
	signInStepTries    = 5
	// appSetupLifetime is how long the QR code shown to set up an
	// authenticator app works.
	appSetupLifetime = 15 * time.Minute
	ceremonyAppSetup = "app_setup"
	// recoveryCodeCount is how many recovery codes a person holds at once.
	recoveryCodeCount = 10
	// maxSecondSteps is how many authenticator apps and security keys one
	// person may have.
	maxSecondSteps = 10
	// secondStepRuleKey holds the rule in instance_setting, as JSON.
	secondStepRuleKey = "second_step_rule"
	// DefaultSecondStepDays is how many days people have to set one up,
	// until an admin says otherwise.
	DefaultSecondStepDays = 14
	// MaxSecondStepDays is the most an admin may give.
	MaxSecondStepDays = 90
	// remindEvery is how often an admin may remind one person.
	remindEvery = time.Hour
	// stepFailuresADay is how many codes one person may have refused at the
	// second step in a day, across every stage, kept in the database so a
	// restart forgets none; stepFailuresTold is how many in a row email the
	// person.
	stepFailuresADay = 30
	stepFailuresTold = 5
)

// SecondStepRule is who this Mila asks for a second step after the email
// link, and how many days they have to set one up.
type SecondStepRule struct {
	Who  string `json:"who"`
	Days int    `json:"days"`
	// orgDomains are the organization sign-in's domains while it is on.
	// Addresses there sign in with the organization, never by email link,
	// and its sign-in counts as a second step, so the rule asks nothing of
	// them; once it is off, their days begin at their first email link.
	orgDomains []string
}

// appliesTo says whether the rule asks a person for a second step.
func (r SecondStepRule) appliesTo(u store.User) bool {
	if atDomain(u.Email, r.orgDomains) {
		return false
	}
	return r.Who == RequireEveryone || r.Who == RequireAdmins && u.IsInstanceAdmin
}

// same says whether two rules ask the same of the same people.
func (r SecondStepRule) same(o SecondStepRule) bool { return r.Who == o.Who && r.Days == o.Days }

func (r SecondStepRule) String() string {
	switch r.Who {
	case RequireEveryone:
		return fmt.Sprintf("everyone, %d days", r.Days)
	case RequireAdmins:
		return fmt.Sprintf("admins, %d days", r.Days)
	}
	return "nobody"
}

func (s *Service) secondStepRule(ctx context.Context, q store.Queries) (SecondStepRule, error) {
	rule := SecondStepRule{Who: RequireNobody, Days: DefaultSecondStepDays}
	// With no rule saved, or one that can't be read, it is nobody; the
	// organization's domains count all the same.
	raw, err := q.GetInstanceSetting(ctx, secondStepRuleKey)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return rule, err
	default:
		if err := json.Unmarshal([]byte(raw), &rule); err != nil {
			s.log.Warn("the second step rule can't be read; taking it as nobody", "err", err)
			rule = SecondStepRule{Who: RequireNobody, Days: DefaultSecondStepDays}
		}
	}
	org, ok, err := s.loadOrg(ctx, q)
	if err != nil {
		return rule, err
	}
	if ok && s.orgEnforced(org) {
		rule.orgDomains = org.Domains
	}
	return rule, nil
}

// held is what a person can use as a second step.
type held struct {
	steps    []sqlitedb.SecondStep
	passkeys []store.Passkey
	// fresh are the passkeys that meet a rule: all of them, but while a
	// reset is open only those added since. A reset is the way back in for
	// a lost phone, so a passkey from before (on that phone, perhaps)
	// mustn't be asked for at the email link; it still signs in on its own.
	fresh    []store.Passkey
	recovery int
	// reset says their second step was reset and the reset is still open
	// (openReset).
	reset bool
}

// any says whether they have set up a second step: an authenticator app or
// a security key.
func (h held) any() bool { return len(h.steps) > 0 }

// meets says whether they meet a rule that requires a second step; a
// passkey meets it too, unless it is from before a reset still open.
func (h held) meets() bool { return h.any() || len(h.fresh) > 0 }

func (s *Service) heldBy(ctx context.Context, q store.Queries, userID string) (held, error) {
	var h held
	var err error
	if h.steps, err = q.ListSecondSteps(ctx, userID); err != nil {
		return h, err
	}
	if h.passkeys, err = q.ListPasskeys(ctx, userID); err != nil {
		return h, err
	}
	h.fresh = h.passkeys
	reset, open, err := s.openReset(ctx, q, userID)
	if err != nil {
		return h, err
	}
	if open {
		h.reset = true
		h.fresh = nil
		for _, k := range h.passkeys {
			if k.CreatedAt.After(reset) {
				h.fresh = append(h.fresh, k)
			}
		}
	}
	codes, err := q.ListUnusedRecoveryCodes(ctx, userID)
	h.recovery = len(codes)
	return h, err
}

// resetOpenDays is how many days a reset stays open for someone this Mila
// requires no second step of; for anyone it does, it is their days to set
// one up, which the reset began again.
const resetOpenDays = 14

// resetDays is how many days a reset of someone's second step stays open.
func (s *Service) resetDays(ctx context.Context, q store.Queries, user store.User) (int, error) {
	rule, err := s.secondStepRule(ctx, q)
	if err != nil {
		return 0, err
	}
	if rule.appliesTo(user) {
		return rule.Days, nil
	}
	return resetOpenDays, nil
}

// openReset says when someone's second step was last reset, and whether
// that reset is still open: before the end it was given when made (the
// rule's days then, or resetDays now for a reset made before ends were
// kept). After that it is as if
// there had been none, so their passkeys from before count again and an
// email link no longer lets them set one up: someone reading their mailbox
// later can't add their own. A second step or passkey set up since ends a
// reset at once (the record goes).
func (s *Service) openReset(ctx context.Context, q store.Queries, userID string) (time.Time, bool, error) {
	row, err := q.GetSecondStepReset(ctx, userID)
	at := row.ResetAt
	if errors.Is(err, sql.ErrNoRows) {
		return at, false, nil
	}
	if err != nil {
		return at, false, err
	}
	if row.EndsAt.Valid {
		return at, store.Now().Before(row.EndsAt.Time), nil
	}
	user, err := q.GetUser(ctx, userID)
	if err != nil {
		return at, false, err
	}
	days, err := s.resetDays(ctx, q, user)
	if err != nil {
		return at, false, err
	}
	return at, store.Now().Before(at.Add(time.Duration(days) * 24 * time.Hour)), nil
}

// methods is what a person may use at the second step: their kinds, the one
// used last first, then their passkeys and last their recovery codes.
func (h held) methods(withPasskeys bool) []string {
	type used struct {
		kind string
		at   time.Time
	}
	var list []used
	add := func(kind string, at sql.NullTime) {
		for i := range list {
			if list[i].kind == kind {
				if at.Valid && at.Time.After(list[i].at) {
					list[i].at = at.Time
				}
				return
			}
		}
		list = append(list, used{kind, at.Time})
	}
	for _, s := range h.steps {
		add(s.Kind, s.LastUsedAt)
	}
	if withPasskeys {
		for _, k := range h.passkeys {
			add(StepPasskey, k.LastUsedAt)
		}
	}
	slices.SortStableFunc(list, func(a, b used) int { return b.at.Compare(a.at) })
	out := make([]string, 0, len(list)+1)
	for _, u := range list {
		out = append(out, u.kind)
	}
	if h.recovery > 0 && len(out) > 0 {
		out = append(out, StepRecovery)
	}
	return out
}

// stepNeed is what an email link's sign-in needs of a person.
type stepNeed struct {
	// methods are what to ask for; none signs them in at once.
	methods []string
	// due is set when this Mila requires a second step of them and they
	// have none yet, while their days to set one up still run: when they
	// end.
	due *time.Time
	// refused is set when those days are over.
	refused bool
}

// secondStepNeeded decides, in one place, what an email link's sign-in
// needs: someone with a second step is asked for it (their passkeys count
// as one then too); someone this Mila requires one of is asked for a
// passkey if they have one (added since their last reset, if any),
// reminded while their days to set one up run, and refused after.
func (s *Service) secondStepNeeded(ctx context.Context, q store.Queries, user store.User) (stepNeed, error) {
	h, err := s.heldBy(ctx, q, user.ID)
	if err != nil {
		return stepNeed{}, err
	}
	if h.any() {
		return stepNeed{methods: h.methods(s.webauthn != nil)}, nil
	}
	rule, err := s.secondStepRule(ctx, q)
	if err != nil || !rule.appliesTo(user) {
		return stepNeed{}, err
	}
	if len(h.fresh) > 0 && s.webauthn != nil {
		return stepNeed{methods: h.methods(true)}, nil
	}
	due, err := startDue(ctx, q, user.ID, rule)
	if err != nil {
		return stepNeed{}, err
	}
	if !store.Now().Before(due) {
		return stepNeed{refused: true}, nil
	}
	return stepNeed{due: &due}, nil
}

// startDue is when someone's days to set up a second step end, starting
// them now if they had not begun.
func startDue(ctx context.Context, q store.Queries, userID string, rule SecondStepRule) (time.Time, error) {
	if err := q.StartSecondStepDue(ctx, sqlitedb.StartSecondStepDueParams{UserID: userID, Since: store.Now()}); err != nil {
		return time.Time{}, err
	}
	row, err := q.GetSecondStepDue(ctx, userID)
	if err != nil {
		return time.Time{}, err
	}
	return row.Since.Add(time.Duration(rule.Days) * 24 * time.Hour), nil
}

// PendingStep is the stage between an email link and the second step:
// whose it is, the token for the browser's cookie, and what they may use.
type PendingStep struct {
	Token   string
	User    store.User
	Methods []string
}

// EmailSignIn is how an email link ended: signed in, with Due set while
// this Mila waits for them to set up a second step, or stopped at the
// second step (Step).
type EmailSignIn struct {
	*SignedIn
	Due  *time.Time
	Step *PendingStep
}

// finishEmailLink is the one way an email link ends. A link asked for
// before signing in with the organization was turned on is refused to an
// address at its domains, as asking for one now would be.
func (s *Service) finishEmailLink(ctx context.Context, user store.User, c Client) (*EmailSignIn, error) {
	if button, must, err := s.orgMustUse(ctx, user.Email); err != nil {
		return nil, err
	} else if must {
		return nil, useOrgError(user.Email, button, "by email link")
	}
	need, err := s.secondStepNeeded(ctx, s.st, user)
	if err != nil {
		return nil, err
	}
	switch {
	case need.refused:
		return nil, fail(Forbidden, "This Mila requires a second step, and the days to set one up are over, so an email link alone can't sign you in. Sign in with a passkey, or ask an admin of this Mila to reset your second step.")
	case len(need.methods) > 0:
		token, hash := newToken()
		now := store.Now()
		if err := s.st.CreateSignInStep(ctx, sqlitedb.CreateSignInStepParams{
			TokenHash: hash, UserID: user.ID, Now: now, ExpiresAt: now.Add(signInStepLifetime),
		}); err != nil {
			return nil, err
		}
		return &EmailSignIn{Step: &PendingStep{Token: token, User: user, Methods: need.methods}}, nil
	}
	in, err := s.startSession(ctx, user, c, MethodMagicLink)
	if err != nil {
		return nil, err
	}
	return &EmailSignIn{SignedIn: in, Due: need.due}, nil
}

var stepExpired = fail(Unauthenticated, "That took too long. Open a new sign-in link to try again.")

// PendingSecondStep reads the stage a step cookie names, for the page that
// asks for the second step.
func (s *Service) PendingSecondStep(ctx context.Context, token string) (*PendingStep, error) {
	if token == "" {
		return nil, stepExpired
	}
	row, err := s.st.GetSignInStep(ctx, sqlitedb.GetSignInStepParams{TokenHash: hashToken(token), Now: store.Now()})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, stepExpired
	}
	if err != nil {
		return nil, err
	}
	user, err := s.st.GetUser(ctx, row.UserID)
	if err != nil {
		return nil, err
	}
	h, err := s.heldBy(ctx, s.st, user.ID)
	if err != nil {
		return nil, err
	}
	return &PendingStep{Token: token, User: user, Methods: h.methods(s.webauthn != nil)}, nil
}

// tryStep counts a try at the second step against the stage and against
// the person, and says whose it is.
func (s *Service) tryStep(ctx context.Context, token string) (store.User, error) {
	if token == "" {
		return store.User{}, stepExpired
	}
	row, err := s.st.TrySignInStep(ctx, sqlitedb.TrySignInStepParams{TokenHash: hashToken(token), Now: store.Now(), MaxTries: signInStepTries})
	if errors.Is(err, sql.ErrNoRows) {
		// Expired, used, or out of tries: whichever, it ends here.
		_, _ = s.st.TakeSignInStep(ctx, hashToken(token))
		return store.User{}, fail(Unauthenticated, "That sign-in has ended, after too many tries or too long. Open a new sign-in link to try again.")
	}
	if err != nil {
		return store.User{}, err
	}
	if !s.stepTries.Allow(row.UserID) {
		return store.User{}, fail(apperr.TooMany, "Too many codes tried for this account. Wait a few minutes, then try again.")
	}
	failed, err := s.st.GetSecondStepFailures(ctx, row.UserID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return store.User{}, err
	}
	if err == nil && failed.Failed >= stepFailuresADay && store.Now().Sub(failed.Since) < 24*time.Hour {
		return store.User{}, fail(apperr.TooMany, "Too many codes were refused for this account today. Try again tomorrow, sign in with a passkey, or ask an admin of this Mila to reset your second step.")
	}
	user, err := s.st.GetUser(ctx, row.UserID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && user.DeletedAt.Valid {
		return user, stepExpired
	}
	if err != nil {
		return user, err
	}
	// A stage begun before signing in with the organization was turned on
	// ends for an address at its domains, before any code is spent.
	if button, must, err := s.orgMustUse(ctx, user.Email); err != nil {
		return user, err
	} else if must {
		_, _ = s.st.TakeSignInStep(ctx, hashToken(token))
		return user, useOrgError(user.Email, button, "by email link")
	}
	if s.stepTried != nil {
		s.stepTried()
	}
	return user, err
}

// finishStep ends the stage, once, and signs the person in, noting what
// they used: kind, then the name of the app, key or passkey.
func (s *Service) finishStep(ctx context.Context, token string, user store.User, c Client, kind, name string) (*SignedIn, error) {
	n, err := s.st.TakeSignInStep(ctx, hashToken(token))
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, stepExpired
	}
	return s.stepSession(ctx, user, c, kind, name)
}

// stepSession signs in someone whose stage was taken, noting what they
// used, and starts their count of codes refused in a row again.
func (s *Service) stepSession(ctx context.Context, user store.User, c Client, kind, name string) (*SignedIn, error) {
	if err := s.st.ClearSecondStepFailuresInARow(ctx, user.ID); err != nil {
		return nil, err
	}
	detail := kind
	if name != "" {
		detail += "\n" + name
	}
	return s.startSessionWith(ctx, user, c, MethodSecondStep, detail)
}

// stepFailed counts a code refused at the second step against the person,
// across every stage, and emails them after several in a row: whoever is
// trying has their email link.
func (s *Service) stepFailed(ctx context.Context, user store.User) {
	now := store.Now()
	if err := s.st.StartSecondStepFailures(ctx, sqlitedb.StartSecondStepFailuresParams{UserID: user.ID, Now: now}); err != nil {
		s.log.Warn("counting a refused code", "err", err)
		return
	}
	row, err := s.st.FailSecondStep(ctx, sqlitedb.FailSecondStepParams{UserID: user.ID, Now: now, WindowStart: now.Add(-24 * time.Hour)})
	if err != nil {
		s.log.Warn("counting a refused code", "err", err)
		return
	}
	if row.InARow != stepFailuresTold {
		return
	}
	s.tell(ctx, mailer.Message{
		To:      user.Email,
		Subject: "Someone is trying codes to sign in to your Mila account",
		Text: fmt.Sprintf("Hi %s,\n\n%d codes in a row were just refused at the second step of signing in to your Mila account. Someone who has your email link is trying codes.\n\n", user.Name, stepFailuresTold) +
			"If this was you, type the newest code your authenticator app shows, or use a recovery code. If it was not, someone can open the sign-in links sent to your email: change your email password, and sign out the devices you do not know in Settings, Security:\n\n" +
			s.cfg.BaseURL + "/settings/security\n\n" + fmt.Sprintf("Mila refuses more than %d codes a day for your account.\n", stepFailuresADay),
	})
}

var wrongCode = fail(Invalid, "That code didn't work. Type the newest code your authenticator app shows; if it still fails, check that your phone's clock is right.")

// FinishWithAppCode signs in with a code from one of the person's
// authenticator apps, at the stage a step cookie names. A code works once.
func (s *Service) FinishWithAppCode(ctx context.Context, token, rawCode string, c Client) (*SignedIn, error) {
	user, err := s.tryStep(ctx, token)
	if err != nil {
		return nil, err
	}
	code := appCode(rawCode)
	if code == "" {
		return nil, fail(Invalid, "The code from your authenticator app is six digits.")
	}
	steps, err := s.st.ListSecondSteps(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	now := store.Now()
	unreadable := 0
	apps := 0
	for _, st := range steps {
		if st.Kind != StepApp {
			continue
		}
		apps++
		secret, err := s.openAppSecret(st)
		if errors.Is(err, keyfile.ErrUnreadable) {
			unreadable++
			s.log.Warn("an authenticator app's key can't be opened", "user", user.ID, "app", st.ID, "err", err)
			continue
		}
		if err != nil {
			return nil, err
		}
		step := totpMatch(secret, code, now)
		if step < 0 {
			continue
		}
		taken, err := s.st.TakeAppStep(ctx, sqlitedb.TakeAppStepParams{ID: st.ID, Step: step, Now: store.NullNow()})
		if err != nil {
			return nil, err
		}
		if taken == 0 {
			s.stepFailed(ctx, user)
			return nil, fail(Invalid, "That code was used already. Wait for the next one your app shows.")
		}
		return s.finishStep(ctx, token, user, c, StepApp, st.Name)
	}
	if apps > 0 && unreadable == apps {
		return nil, fail(Invalid, "Mila can't check codes from your authenticator app here: the key it was set up with is missing from this server, as when Mila moves to another server without its secret.key. Use a recovery code, or ask an admin of this Mila to reset your second step.")
	}
	s.stepFailed(ctx, user)
	return nil, wrongCode
}

// FinishWithRecoveryCode signs in with one of the person's recovery codes,
// at the stage a step cookie names, using it up.
func (s *Service) FinishWithRecoveryCode(ctx context.Context, token, raw string, c Client) (*SignedIn, error) {
	user, err := s.tryStep(ctx, token)
	if err != nil {
		return nil, err
	}
	left, err := s.useRecoveryCode(ctx, token, user, raw, c)
	if errors.Is(err, errNotRecoveryCode) {
		s.stepFailed(ctx, user)
		return nil, fail(Invalid, "That isn't one of your recovery codes, or it was used already.")
	}
	if err != nil {
		return nil, err
	}
	in, err := s.stepSession(ctx, user, c, StepRecovery, "")
	if err != nil {
		return nil, err
	}
	what := fmt.Sprintf("%d recovery codes are left", left)
	switch left {
	case 0:
		what = "That was your last recovery code. Make new ones in Settings, Security now, so you have some if you need them"
	case 1:
		what = "1 recovery code is left"
	}
	s.tell(ctx, mailer.Message{
		To:      user.Email,
		Subject: "A recovery code signed in to your Mila account",
		Text: "Hi " + user.Name + ",\n\nOne of your recovery codes was just used to sign in to Mila, in place of your second step. " + what +
			".\n\nIf this was not you, sign in, sign out the devices you do not know and make new recovery codes in Settings, Security:\n\n" +
			s.cfg.BaseURL + "/settings/security\n",
	})
	return in, nil
}

// errNotRecoveryCode is a code that isn't one of the person's unused
// recovery codes.
var errNotRecoveryCode = errors.New("not a recovery code of theirs")

// useRecoveryCode takes the stage a step cookie names and spends one of the
// person's recovery codes, in one transaction, and says how many codes are
// left; each is compared in constant time. A wrong code takes neither, and
// a stage taken meanwhile by another request spends no code.
func (s *Service) useRecoveryCode(ctx context.Context, token string, user store.User, raw string, c Client) (int, error) {
	code := recoveryCode(raw)
	if code == "" {
		return 0, errNotRecoveryCode
	}
	want := recoveryHash(user.ID, code)
	left := 0
	err := s.st.InTx(ctx, func(q store.Queries) error {
		n, err := q.TakeSignInStep(ctx, hashToken(token))
		if err != nil {
			return err
		}
		if n == 0 {
			return stepExpired
		}
		hashes, err := q.ListUnusedRecoveryCodes(ctx, user.ID)
		if err != nil {
			return err
		}
		match := ""
		for _, h := range hashes {
			if subtle.ConstantTimeCompare([]byte(h), []byte(want)) == 1 {
				match = h
			}
		}
		if match == "" {
			return errNotRecoveryCode
		}
		now := store.Now()
		n, err = q.UseRecoveryCode(ctx, sqlitedb.UseRecoveryCodeParams{UserID: user.ID, CodeHash: match, Now: sql.NullTime{Time: now, Valid: true}})
		if err != nil {
			return err
		}
		if n == 0 {
			return errNotRecoveryCode
		}
		left = len(hashes) - 1
		_, err = record(ctx, q, user.ID, EventRecoveryCodeUsed, "", fmt.Sprint(left), c, false, now)
		return err
	})
	return left, err
}

// recoveryAlphabet is what recovery codes are made of: letters and digits
// that can't be read as one another.
const recoveryAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// newRecoveryCode is twelve characters (about 59 bits), in three groups.
func newRecoveryCode() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	var out strings.Builder
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			out.WriteByte('-')
		}
		// 256 is not a multiple of 31, but the bias it leaves is a few
		// thousandths of a bit.
		out.WriteByte(recoveryAlphabet[int(v)%len(recoveryAlphabet)])
	}
	return out.String()
}

// recoveryCode is what someone typed, as it is hashed: lowercase, without
// spaces or dashes, the letters people misread as digits put back.
func recoveryCode(raw string) string {
	code := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', ' ':
			return -1
		case 'O', 'o', '0':
			return 'o'
		}
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, raw)
	if len(code) != 12 {
		return ""
	}
	return code
}

// recoveryHash is what is kept of a recovery code: a hash bound to its
// owner, so the same code would hash apart for two people.
func recoveryHash(userID, code string) string {
	sum := sha256.Sum256([]byte("mila recovery code\n" + userID + "\n" + code))
	return hex.EncodeToString(sum[:])
}

// makeRecoveryCodes replaces a person's recovery codes with a new set,
// which it returns: shown once.
func makeRecoveryCodes(ctx context.Context, q store.Queries, userID string, now time.Time) ([]string, error) {
	if err := q.DeleteUserRecoveryCodes(ctx, userID); err != nil {
		return nil, err
	}
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		codes[i] = newRecoveryCode()
		if err := q.InsertRecoveryCode(ctx, sqlitedb.InsertRecoveryCodeParams{
			UserID: userID, CodeHash: recoveryHash(userID, recoveryCode(codes[i])), Now: now,
		}); err != nil {
			return nil, err
		}
	}
	return codes, nil
}

// tell emails a person about a change to how they sign in; it is in their
// security log already, so a failure is only logged.
func (s *Service) tell(ctx context.Context, m mailer.Message) {
	if err := s.mail.Send(ctx, m); err != nil {
		s.log.Warn("security email not sent", "subject", m.Subject, "err", err)
	}
}

// appSecretPurpose binds a sealed authenticator key to its owner.
func appSecretPurpose(userID string) string { return "authenticator app " + userID }

func (s *Service) openAppSecret(st sqlitedb.SecondStep) (string, error) {
	if s.cfg.Secrets == nil {
		return "", keyfile.ErrUnreadable
	}
	return s.cfg.Secrets.Open(st.Secret, appSecretPurpose(st.UserID))
}
