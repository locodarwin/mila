package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/locodarwin/mila/server/internal/accounts"
)

// resetSecondStep takes away someone's second step from the server: the way
// back in for anyone who lost it and their recovery codes, admins included.
// --remove-passkeys takes their passkeys too, for a lost device holding one.
// It works with the server running, and they are emailed.
func resetSecondStep(args []string, out io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: mila user reset-second-step <email> [--remove-passkeys] [settings flags]")
	}
	email := args[0]
	removePasskeys := false
	var rest []string
	for _, a := range args[1:] {
		if a == "--remove-passkeys" || a == "-remove-passkeys" {
			removePasskeys = true
			continue
		}
		rest = append(rest, a)
	}
	return withAccounts("mila user reset-second-step", rest, func(ctx context.Context, acc *accounts.Service) error {
		u, keys, err := acc.ResetSecondStepByEmail(ctx, email, removePasskeys)
		if err != nil {
			return err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Reset the second step of %s (%s): their authenticator apps, security keys and recovery codes are gone.", printable(u.Name), printable(u.Email))
		b.WriteString(" Until they set up a new second step or add a passkey, an email link signs them in without one, for their days to set one up if this Mila requires one (those begin now), otherwise for 14 days.")
		switch {
		case removePasskeys && keys == 1:
			b.WriteString(" Their passkey was removed too.")
		case removePasskeys && keys > 1:
			fmt.Fprintf(&b, " Their %d passkeys were removed too.", keys)
		case keys == 1:
			b.WriteString(" Their passkey still signs them in on its own; add --remove-passkeys if the lost device held it.")
		case keys > 1:
			fmt.Fprintf(&b, " Their %d passkeys still sign them in on their own; add --remove-passkeys if the lost device held one.", keys)
		}
		b.WriteString(" They were emailed.\n")
		_, err = io.WriteString(out, b.String())
		return err
	})
}
