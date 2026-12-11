package accounts_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/oidctest"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Settings, Admin, Sign-in marks who signs in with the organization even
// when no second step rule was ever saved.
func TestOrgSignInMarkedWithNoRuleSaved(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		owner := f.setup(t)
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		in, _, err := f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, "dana@acme.test", authz.Member), nil, "Dana", accounts.Client{})
		if err != nil {
			t.Fatal(err)
		}
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		people, err := f.svc.SecondStepPeople(ctx, owner.User.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, person := range people {
			if atOrg := person.User.ID == in.User.ID; person.Organization != atOrg {
				t.Errorf("%s: Organization = %v", person.User.Email, person.Organization)
			}
		}
	})
}

// The second step and the organization's sign-in together: a sign-in with
// the organization never meets the second step, a rule asks nothing of the
// addresses that sign in with it, and turning it off gives those people
// their days to set one up afresh rather than a refused email link.
func TestOrgSignInAndTheSecondStep(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f, p := orgFixture(t, d)
		f.svc.StepTries(1000, 1000)
		owner := f.setup(t)
		ws, _ := f.svc.CreateWorkspace(ctx, owner.User.ID, "Team")
		join := func(email, name string) store.User {
			t.Helper()
			in, _, err := f.svc.AcceptInvite(ctx, f.invite(t, owner.User, ws.ID, email, authz.Member), nil, name, accounts.Client{})
			if err != nil {
				t.Fatal(err)
			}
			return in.User
		}
		dana := join("dana@acme.test", "Dana")
		eli := join("eli@acme.test", "Eli")

		// Required of everyone before the organization's sign-in is on:
		// everyone's days begin.
		const dueSubject = "Set up a second step"
		if _, err := f.svc.SetSecondStepRule(ctx, owner.User.ID, accounts.SecondStepRule{Who: accounts.RequireEveryone, Days: 14}, accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return f.mail.countTo("", dueSubject) == 3 })
		addApp(t, f, dana, "Phone")
		hasDays := func(u store.User) bool {
			t.Helper()
			_, err := f.st.GetSecondStepDue(ctx, u.ID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				t.Fatal(err)
			}
			return err == nil
		}
		if !hasDays(eli) {
			t.Fatal("Eli's days didn't begin")
		}

		// On, the rule asks nothing of the addresses at its domain, and their
		// days are forgotten.
		p.Set(func(p *oidctest.Provider) { p.Email = "shawn@example.com" })
		turnOn(t, f, p, *owner, orgSettings(p, "acme.test"))
		if hasDays(eli) || hasDays(dana) {
			t.Fatal("days kept at the organization's domain")
		}
		people, err := f.svc.SecondStepPeople(ctx, owner.User.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, person := range people {
			atOrg := person.User.ID == dana.ID || person.User.ID == eli.ID
			if person.Organization != atOrg || person.Required == atOrg {
				t.Errorf("%s: %+v", person.User.Email, person)
			}
		}
		if st, err := f.svc.SecondStepStatus(ctx, eli); err != nil || st.Required {
			t.Errorf("Eli's status = %+v, %v", st, err)
		}

		// Dana has an authenticator app and everyone must use a second step,
		// yet the organization's sign-in is a session at once.
		for _, u := range []store.User{dana, eli} {
			p.Set(func(p *oidctest.Provider) { p.Email = u.Email })
			address, browser, err := f.svc.BeginOrgSignIn(ctx, "/")
			if err != nil {
				t.Fatal(err)
			}
			state, code := atProvider(t, address)
			done, err := f.svc.FinishOrgSignIn(ctx, state, code, browser, "", accounts.Client{UserAgent: "laptop"})
			if err != nil || done.SignedIn == nil || done.SignedIn.User.ID != u.ID {
				t.Fatalf("%s: finish = %+v, %v", u.Email, done, err)
			}
			if got := kinds(t, f, u.ID); got[0] != "sign_in/organization/new" {
				t.Errorf("%s's log = %v", u.Email, got)
			}
		}
		// The email link stays refused at the domain, second step or not.
		wantCode(t, f.svc.RequestMagicLink(ctx, "dana@acme.test", accounts.Client{}), "use_organization")

		// Turned on afresh, the rule asks the owner again, and not Eli.
		for _, who := range []string{accounts.RequireNobody, accounts.RequireEveryone} {
			if _, err := f.svc.SetSecondStepRule(ctx, owner.User.ID, accounts.SecondStepRule{Who: who, Days: 14}, accounts.Client{}); err != nil {
				t.Fatal(err)
			}
		}
		waitFor(t, func() bool { return f.mail.countTo("", dueSubject) == 4 })
		if f.mail.countTo("shawn@example.com", dueSubject) != 2 || f.mail.countTo("eli@acme.test", dueSubject) != 1 || hasDays(eli) || !hasDays(owner.User) {
			t.Fatalf("told Shawn %d, Eli %d; Eli's days %v", f.mail.countTo("shawn@example.com", dueSubject), f.mail.countTo("eli@acme.test", dueSubject), hasDays(eli))
		}

		// Days long over from before (as if begun before it was on) don't
		// refuse Eli the email link once it is turned off from the server:
		// they begin again.
		if err := f.st.RestartSecondStepDue(ctx, sqlitedb.RestartSecondStepDueParams{UserID: eli.ID, Since: store.Now().Add(-30 * 24 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.TurnOffOrgSignIn(ctx, "", accounts.Client{}); err != nil {
			t.Fatal(err)
		}
		in, err := linkFor(t, f, "eli@acme.test")
		if err != nil || in.Step != nil || in.Due == nil || time.Until(*in.Due) < 13*24*time.Hour {
			t.Fatalf("Eli after off: %+v, %v", in, err)
		}
		// Dana, with her app, is asked for it after the email link now.
		in, err = linkFor(t, f, "dana@acme.test")
		if err != nil || in.Step == nil {
			t.Fatalf("Dana after off: %+v, %v", in, err)
		}
	})
}
