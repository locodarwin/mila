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
// It works with the server running, and they are emailed.
func resetSecondStep(args []string, out io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return errors.New("usage: mila user reset-second-step <email> [settings flags]")
	}
	email := args[0]
	return withAccounts("mila user reset-second-step", args[1:], func(ctx context.Context, acc *accounts.Service) error {
		u, err := acc.ResetSecondStepByEmail(ctx, email)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Reset the second step of %s (%s). An email link alone signs them in until they set one up again; if this Mila requires one, their days to set it up begin now.\n", printable(u.Name), printable(u.Email))
		return err
	})
}
