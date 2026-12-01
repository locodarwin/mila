package main

import (
	"bytes"
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
)

// mila user reset-second-step finds the person by address and resets them.
func TestResetSecondStepCommand(t *testing.T) {
	flags := []string{"--data-dir", t.TempDir()}
	err := withAccounts("test", flags, func(ctx context.Context, acc *accounts.Service) error {
		link, err := acc.SetupLink(ctx)
		if err != nil {
			return err
		}
		u, _ := url.Parse(link)
		_, err = acc.CompleteSetup(ctx, u.Query().Get("token"), "Shawn", "shawn@example.com", accounts.Client{})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := resetSecondStep(append([]string{"Shawn@example.com"}, flags...), &out); err != nil || !strings.Contains(out.String(), "Reset the second step of Shawn (shawn@example.com)") {
		t.Fatalf("reset = %v, %q", err, out.String())
	}
	if !strings.Contains(out.String(), "Until they set up a new second step or add a passkey, an email link signs them in without one, for their days to set one up if this Mila requires one (those begin now), otherwise for 14 days.") {
		t.Fatalf("reset said %q", out.String())
	}
	// --remove-passkeys is the command's own, not a setting.
	out.Reset()
	if err := resetSecondStep(append([]string{"shawn@example.com", "--remove-passkeys"}, flags...), &out); err != nil || !strings.Contains(out.String(), "Reset the second step of Shawn") {
		t.Fatalf("with --remove-passkeys = %v, %q", err, out.String())
	}
	if err := resetSecondStep(append([]string{"nobody@example.com"}, flags...), &out); err == nil || !strings.Contains(err.Error(), "No user") {
		t.Fatalf("someone unknown = %v", err)
	}
	if err := resetSecondStep(nil, &out); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("no address = %v", err)
	}
}
