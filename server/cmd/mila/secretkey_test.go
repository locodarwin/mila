package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/mail"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Mila won't start with a secret.key that doesn't open what it sealed in
// the database, and makes and seals nothing first; MILA_FORGET_SEALED starts
// it anyway, and from then on that key is the one checked. A database from
// before the check is checked against a secret sealed then.
func TestStartWantsTheKeyThatSealed(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		log := slog.New(slog.NewTextHandler(io.Discard, nil))
		st := store.New(d)
		sender, err := mail.New("", "mila@example.com", log)
		if err != nil {
			t.Fatal(err)
		}
		acc, err := accounts.New(st, sender, log, accounts.Config{BaseURL: "http://localhost:8080", Origin: "http://localhost:8080", RPID: "localhost"})
		if err != nil {
			t.Fatal(err)
		}
		right, wrong := t.TempDir(), t.TempDir()
		start := func(dir string, forget bool) error {
			return checkSecretKey(ctx, st, keyfile.At(dir), acc, forget, log)
		}
		stored := func() string {
			v, _ := st.GetInstanceSetting(ctx, keyCheckSetting)
			return v
		}

		// A new database: the key is made, and checked from then on.
		if err := start(right, false); err != nil || stored() == "" {
			t.Fatalf("first start: %v", err)
		}
		if err := start(right, false); err != nil {
			t.Fatalf("again: %v", err)
		}
		check := stored()
		err = start(wrong, false)
		if err == nil || !strings.Contains(err.Error(), "MILA_FORGET_SEALED") || !strings.Contains(err.Error(), filepath.Join(wrong, keyfile.Name)) {
			t.Fatalf("another key: %v", err)
		}
		if _, err := os.Stat(filepath.Join(wrong, keyfile.Name)); !os.IsNotExist(err) || stored() != check {
			t.Fatal("refused, but made a key or changed the check")
		}

		// Given up on purpose: that key is checked from then on.
		if err := start(wrong, true); err != nil {
			t.Fatalf("forgetting: %v", err)
		}
		if err := start(wrong, false); err != nil {
			t.Fatalf("after forgetting: %v", err)
		}
		if err := start(right, false); err == nil {
			t.Fatal("the old key still passes")
		}

		// A database from before the check, with an email server's password
		// sealed by the right key.
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(st.DeleteInstanceSetting(ctx, keyCheckSetting))
		sealed, err := keyfile.At(right).Seal("hunter2", "email_server.p1")
		must(err)
		must(st.InsertEmailServer(ctx, sqlitedb.InsertEmailServerParams{ID: "p1", Kind: "sending", Name: "Mail", Settings: "{}", Secret: sealed, Now: store.Now()}))
		if err := start(wrong, false); err == nil || stored() != "" {
			t.Fatalf("another key against a password sealed before: %v", err)
		}
		if err := start(right, false); err != nil || stored() == "" {
			t.Fatalf("the right key: %v", err)
		}
	})
}
