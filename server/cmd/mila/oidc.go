package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/locodarwin/mila/server/internal/accounts"
)

const oidcUsage = `usage: mila oidc status [settings flags]
       mila oidc off [settings flags]`

// oidcRun shows signing in with the organization's OpenID Connect provider,
// or turns it off: the way back in when the provider fails, or a setting
// shuts out the admins, since addresses at the organization's domains get the
// email link again. Both work with the server running.
func oidcRun(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(oidcUsage)
	}
	switch args[0] {
	case "status":
		return withAccounts("mila oidc status", args[1:], func(ctx context.Context, acc *accounts.Service) error {
			o, err := acc.OrgSignInStatus(ctx)
			if err != nil {
				return err
			}
			return printOrgSignIn(out, o)
		})
	case "off":
		return withAccounts("mila oidc off", args[1:], func(ctx context.Context, acc *accounts.Service) error {
			was, err := acc.TurnOffOrgSignIn(ctx, "", accounts.Client{})
			if err != nil {
				return err
			}
			if !was {
				_, err = fmt.Fprintln(out, "Signing in with the organization was already off.")
				return err
			}
			_, err = fmt.Fprintln(out, "Signing in with the organization is off. Everyone can sign in by email link again; an admin can turn it back on in Settings, Admin, Sign-in, after trying it.")
			return err
		})
	}
	return errors.New(oidcUsage)
}

func printOrgSignIn(out io.Writer, o accounts.OrgSignIn) error {
	if o.Issuer == "" {
		_, err := fmt.Fprintln(out, "Signing in with the organization isn't set up.")
		return err
	}
	state := "off"
	if o.On {
		state = "on"
	}
	domains := o.Domain
	if domains == "" {
		domains = "(none: everyone keeps the email link)"
	}
	_, err := fmt.Fprintf(out, "Signing in with the organization is %s.\nProvider:  %s\nButton:    %s\nIssuer:    %s\nClient ID: %s\nDomains:   %s\nSign-in address: %s\n",
		state, accounts.OrgProviders[o.Provider], o.Button, o.Issuer, o.ClientID, domains, o.Callback)
	if err == nil && o.SecretProblem != "" {
		_, err = fmt.Fprintln(out, "Client secret: "+o.SecretProblem)
	}
	return err
}

// unlinkOrganization unlinks someone's account from their account at the
// organization's provider, from the server: the way back in for an admin
// whose own sign-in with the organization is refused because their account
// is linked to another account there, who can't reach the admin page. The
// next sign-in with the organization at the address links it again. It
// works with the server running.
func unlinkOrganization(args []string, out io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: mila user unlink-organization <email> [settings flags]")
	}
	return withAccounts("mila user unlink-organization", args[1:], func(ctx context.Context, acc *accounts.Service) error {
		u, was, err := acc.UnlinkOrgAccountByEmail(ctx, args[0])
		if err != nil {
			return err
		}
		if !was {
			_, err = fmt.Fprintf(out, "%s (%s) wasn't linked to an account at the organization's provider.\n", printable(u.Name), printable(u.Email))
			return err
		}
		_, err = fmt.Fprintf(out, "Unlinked %s (%s) from their account at the organization's provider. The next sign-in with the organization at that address links it again, so make sure the right person signs in first.\n", printable(u.Name), printable(u.Email))
		return err
	})
}
