package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/locodarwin/mila/server/internal/authz"
	mailer "github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// The admins' side of the second step: who must use one, everyone's, and
// a reset for a lost phone. The rescue from the server's command line is
// ResetSecondStepByEmail.

// SecondStepRule is the rule as it stands, for the admin page.
func (s *Service) SecondStepRuleFor(ctx context.Context, adminID string) (SecondStepRule, error) {
	if _, err := s.admin(ctx, s.st, adminID, authz.ManageSecondSteps); err != nil {
		return SecondStepRule{}, err
	}
	return s.secondStepRule(ctx, s.st)
}

// SetSecondStepRule changes who must use a second step after the email
// link. Whoever it newly asks, and has none yet, starts their days to set
// one up now, and is emailed; turning it on afresh starts everyone's again.
func (s *Service) SetSecondStepRule(ctx context.Context, adminID string, rule SecondStepRule, c Client) (SecondStepRule, error) {
	if !slices.Contains([]string{RequireNobody, RequireAdmins, RequireEveryone}, rule.Who) {
		return SecondStepRule{}, fail(Invalid, "Choose who must use a second step: nobody, admins or everyone.")
	}
	if rule.Days < 1 || rule.Days > MaxSecondStepDays {
		return SecondStepRule{}, fail(Invalid, "The days to set one up must be from 1 to %d.", MaxSecondStepDays)
	}
	var told []store.User
	var actor store.User
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if actor, err = s.admin(ctx, q, adminID, authz.ManageSecondSteps); err != nil {
			return err
		}
		was, err := s.secondStepRule(ctx, q)
		if err != nil {
			return err
		}
		if was.same(rule) {
			return nil
		}
		rule.orgDomains = was.orgDomains
		now := store.Now()
		raw, _ := json.Marshal(rule)
		if err := q.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: secondStepRuleKey, Value: string(raw), UpdatedAt: now}); err != nil {
			return err
		}
		if was.Who == RequireNobody {
			// Days begun under a rule turned off since don't count.
			if err := q.DeleteAllSecondStepDue(ctx); err != nil {
				return err
			}
		}
		if rule.Who != RequireNobody {
			users, err := q.ListLiveUsers(ctx)
			if err != nil {
				return err
			}
			for _, u := range users {
				if !rule.appliesTo(u) || was.Who != RequireNobody && was.appliesTo(u) {
					continue
				}
				h, err := heldBy(ctx, q, u.ID)
				if err != nil {
					return err
				}
				if h.meets() {
					continue
				}
				if err := q.RestartSecondStepDue(ctx, sqlitedb.RestartSecondStepDueParams{UserID: u.ID, Since: now}); err != nil {
					return err
				}
				told = append(told, u)
			}
		}
		_, err = record(ctx, q, adminID, EventSecondStepRule, MethodAdmin, rule.String(), c, false, now)
		return err
	})
	if err != nil {
		return SecondStepRule{}, err
	}
	if len(told) > 0 {
		// Each sends on its own, after the answer: a Mila of many people
		// shouldn't keep the admin waiting on the mail server.
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
			defer cancel()
			due := store.Now().Add(time.Duration(rule.Days) * 24 * time.Hour)
			for _, u := range told {
				s.tell(ctx, s.dueMail(u, actor.Name, due))
			}
		}()
	}
	return rule, nil
}

// dueMail asks someone to set up a second step by when.
func (s *Service) dueMail(u store.User, admin string, due time.Time) mailer.Message {
	local := due.In(Location(u))
	style := DateStyleOf(u)
	when := style.Day(local, true, time.Now().In(Location(u)))
	return mailer.Message{
		To:      u.Email,
		Subject: "Set up a second step for signing in to Mila",
		Text: "Hi " + u.Name + ",\n\n" + admin + ", an admin of Mila, asks you to set up a second step for signing in: a code from an authenticator app (Microsoft Authenticator, Google Authenticator, 1Password and others), a security key, or a passkey.\n\n" +
			"Set one up by " + when + " in Settings, Security:\n\n" + s.cfg.BaseURL + "/settings/security\n\n" +
			"After that day an email link alone won't sign you in. A passkey always signs you in by itself.\n",
	}
}

// SecondStepPerson is someone's second step as the admin page lists it.
type SecondStepPerson struct {
	User store.User
	// Kinds are what they have set up: app, key, passkey.
	Kinds        []string
	RecoveryLeft int
	// Required says the rule asks it of them; DueAt is when their days end
	// while they have none, once begun, and PastDue says they have.
	Required bool
	DueAt    *time.Time
	PastDue  bool
	// Organization says they sign in with the organization (their address
	// is at its domains while it is on), so the rule asks nothing of them.
	Organization bool
}

// SecondStepPeople lists everyone's second step, by name.
func (s *Service) SecondStepPeople(ctx context.Context, adminID string) ([]SecondStepPerson, error) {
	if _, err := s.admin(ctx, s.st, adminID, authz.ManageSecondSteps); err != nil {
		return nil, err
	}
	rule, err := s.secondStepRule(ctx, s.st)
	if err != nil {
		return nil, err
	}
	users, err := s.st.ListLiveUsers(ctx)
	if err != nil {
		return nil, err
	}
	steps, err := s.st.ListAllSecondSteps(ctx)
	if err != nil {
		return nil, err
	}
	kinds := map[string][]string{}
	for _, st := range steps {
		if !slices.Contains(kinds[st.UserID], st.Kind) {
			kinds[st.UserID] = append(kinds[st.UserID], st.Kind)
		}
	}
	left, err := s.st.CountUnusedRecoveryCodes(ctx)
	if err != nil {
		return nil, err
	}
	codes := map[string]int{}
	for _, l := range left {
		codes[l.UserID] = int(l.LeftCount)
	}
	dues, err := s.st.ListSecondStepDue(ctx)
	if err != nil {
		return nil, err
	}
	since := map[string]time.Time{}
	for _, d := range dues {
		since[d.UserID] = d.Since
	}
	now := store.Now()
	out := make([]SecondStepPerson, 0, len(users))
	for _, u := range users {
		p := SecondStepPerson{User: u, Kinds: kinds[u.ID], RecoveryLeft: codes[u.ID], Required: rule.appliesTo(u),
			Organization: atDomain(u.Email, rule.orgDomains)}
		keys, err := s.st.ListPasskeys(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		if len(keys) > 0 {
			p.Kinds = append(p.Kinds, StepPasskey)
		}
		if p.Kinds == nil {
			p.Kinds = []string{}
		}
		if t, ok := since[u.ID]; ok && p.Required && len(p.Kinds) == 0 {
			due := t.Add(time.Duration(rule.Days) * 24 * time.Hour)
			p.DueAt = &due
			p.PastDue = !now.Before(due)
		}
		out = append(out, p)
	}
	return out, nil
}

// ResetSecondStep removes someone's authenticator apps, security keys and
// recovery codes, as an admin, for a lost phone: they sign in by email link
// and set one up again, with their days to do it begun again if this Mila
// requires one. It goes in both people's security logs, and they are
// emailed. Their passkeys stay.
func (s *Service) ResetSecondStep(ctx context.Context, adminID, targetID string, c Client) (store.User, error) {
	var target store.User
	var actor store.User
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if actor, err = s.admin(ctx, q, adminID, authz.ManageSecondSteps); err != nil {
			return err
		}
		if target, err = liveUser(ctx, q, targetID); err != nil {
			return err
		}
		if err := s.resetSecondStep(ctx, q, target, MethodAdmin, actor.Name, c); err != nil {
			return err
		}
		_, err = record(ctx, q, adminID, EventResetSecondStepOf, MethodAdmin, target.Name+" ("+target.Email+")", c, false, store.Now())
		return err
	})
	if err != nil {
		return target, err
	}
	s.tellReset(ctx, target, actor.Name+", an admin of Mila,")
	return target, nil
}

// ResetSecondStepByEmail is ResetSecondStep from the server's command line
// (`mila user reset-second-step`): the way back in for anyone, admins
// included, who lost their second step and their recovery codes.
func (s *Service) ResetSecondStepByEmail(ctx context.Context, rawEmail string) (store.User, error) {
	email, err := normalizeEmail(rawEmail)
	if err != nil {
		return store.User{}, err
	}
	u, err := s.st.GetUserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) || err == nil && u.DeletedAt.Valid {
		return u, fail(NotFound, "No user has the email %s.", email)
	}
	if err != nil {
		return u, err
	}
	if err := s.st.InTx(ctx, func(q store.Queries) error {
		return s.resetSecondStep(ctx, q, u, MethodCommand, "", Client{})
	}); err != nil {
		return u, err
	}
	s.tellReset(ctx, u, "Someone at the server Mila runs on")
	return u, nil
}

func liveUser(ctx context.Context, q store.Queries, id string) (store.User, error) {
	u, err := q.GetUser(ctx, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && u.DeletedAt.Valid {
		return u, fail(NotFound, "No such user.")
	}
	return u, err
}

// resetSecondStep takes away a person's second step and recovery codes, and
// any stage between an email link and a second step they are at, noting
// each in their log; their days to set one up begin again.
func (s *Service) resetSecondStep(ctx context.Context, q store.Queries, target store.User, method, by string, c Client) error {
	steps, err := q.ListSecondSteps(ctx, target.ID)
	if err != nil {
		return err
	}
	for _, del := range []func(context.Context, string) error{q.DeleteUserSecondSteps, q.DeleteUserRecoveryCodes, q.DeleteUserSignInSteps} {
		if err := del(ctx, target.ID); err != nil {
			return err
		}
	}
	now := store.Now()
	if err := q.RestartSecondStepDue(ctx, sqlitedb.RestartSecondStepDueParams{UserID: target.ID, Since: now}); err != nil {
		return err
	}
	for _, st := range steps {
		if _, err := record(ctx, q, target.ID, removedEvent(st.Kind), method, st.Name, c, false, now); err != nil {
			return err
		}
	}
	_, err = record(ctx, q, target.ID, EventSecondStepReset, method, by, c, false, now)
	return err
}

func (s *Service) tellReset(ctx context.Context, u store.User, who string) {
	s.tell(ctx, mailer.Message{
		To:      u.Email,
		Subject: "Your second step for Mila was reset",
		Text: "Hi " + u.Name + ",\n\n" + who + " reset your second step: your authenticator apps, security keys and recovery codes no longer sign you in, and an email link alone does until you set one up again. Your passkeys still work.\n\n" +
			"Set a second step up again in Settings, Security:\n\n" + s.cfg.BaseURL + "/settings/security\n\nIf you did not ask for this, tell an admin of your Mila.\n",
	})
}

// RemindSecondStep emails someone who has no second step to set one up,
// beginning their days to do it if they had not. Once an hour at most.
func (s *Service) RemindSecondStep(ctx context.Context, adminID, targetID string) error {
	var target, actor store.User
	var due time.Time
	err := s.st.InTx(ctx, func(q store.Queries) error {
		var err error
		if actor, err = s.admin(ctx, q, adminID, authz.ManageSecondSteps); err != nil {
			return err
		}
		if target, err = liveUser(ctx, q, targetID); err != nil {
			return err
		}
		rule, err := s.secondStepRule(ctx, q)
		if err != nil {
			return err
		}
		h, err := heldBy(ctx, q, target.ID)
		if err != nil {
			return err
		}
		if h.meets() {
			return fail(Conflict, "%s has a second step already.", target.Name)
		}
		if !rule.appliesTo(target) {
			return fail(Conflict, "This Mila doesn't require a second step of %s.", target.Name)
		}
		if row, err := q.GetSecondStepDue(ctx, target.ID); err == nil && row.RemindedAt.Valid && store.Now().Sub(row.RemindedAt.Time) < remindEvery {
			return fail(Conflict, "%s was reminded less than an hour ago.", target.Name)
		}
		if due, err = startDue(ctx, q, target.ID, rule); err != nil {
			return err
		}
		if !store.Now().Before(due) {
			return fail(Conflict, "%s's days to set one up are over: reset their second step to give them the days again.", target.Name)
		}
		return q.RemindSecondStepDue(ctx, sqlitedb.RemindSecondStepDueParams{UserID: target.ID, Now: store.NullNow()})
	})
	if err != nil {
		return err
	}
	s.tell(ctx, s.dueMail(target, actor.Name, due))
	return nil
}

// secondStepGone takes everything of a second step's from someone signed
// out everywhere by an admin: whoever took the account may have added one
// of their own, which would keep its owner out.
func secondStepGone(ctx context.Context, q store.Queries, s *Service, target store.User, by string, c Client) (int, error) {
	steps, err := q.ListSecondSteps(ctx, target.ID)
	if err != nil {
		return 0, err
	}
	codes, err := q.ListUnusedRecoveryCodes(ctx, target.ID)
	if err != nil {
		return 0, err
	}
	if len(steps) == 0 && len(codes) == 0 {
		return 0, q.DeleteUserSignInSteps(ctx, target.ID)
	}
	return len(steps), s.resetSecondStep(ctx, q, target, MethodAdmin, by, c)
}
