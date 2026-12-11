package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/keyfile"
	"github.com/locodarwin/mila/server/internal/mailservers"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

const (
	// keyCheckSetting is a value sealed with the data directory's key, kept
	// in the database, to tell at start that secret.key is the one that
	// sealed what the database holds.
	keyCheckSetting = "secret_key_check"
	keyCheckPurpose = "secret.key check"
)

// checkSecretKey refuses to start when secret.key doesn't open what Mila
// sealed in the database, before anything is sealed with it: as when the data
// directory mounted isn't this database's, or another --data-dir is pointed
// at the same Postgres. Starting then would make a new key and seal with it,
// lose web push's subscriptions with Mila's own push key, and seal webhook
// secrets and email-to-task addresses kept from before with a key nobody
// keeps. forget (MILA_FORGET_SEALED) starts anyway, giving those secrets up,
// and from then on the key at hand is the one checked. The check is a value
// sealed in the database; a database from before it was kept is checked
// against one of the secrets sealed then, if it has any.
func checkSecretKey(ctx context.Context, st *store.Store, secrets *keyfile.Key, acc *accounts.Service, forget bool, log *slog.Logger) error {
	sample, found, err := keyCheckSample(ctx, st, acc)
	if err != nil {
		return fmt.Errorf("checking secret.key: %w", err)
	}
	kept := false
	if found {
		_, err := secrets.Open(sample.Value, sample.Purpose)
		switch {
		case errors.Is(err, keyfile.ErrUnreadable) && !forget:
			return fmt.Errorf("%s doesn't open the secrets this Mila sealed in its database (webhook secrets, email-to-task addresses, web push's keys, authenticator apps, the organization sign-in's client secret and email server passwords), as when the data directory isn't the one this database was used with. Mila won't start, so as not to lose them or seal more with another key. Put this database's %s back in the data directory; or, to give those secrets up and make new ones as they are used, start once with MILA_FORGET_SEALED=on", secrets.Path(), keyfile.Name)
		case errors.Is(err, keyfile.ErrUnreadable):
			log.Warn("MILA_FORGET_SEALED is on: starting with a secret.key that doesn't open the secrets sealed in the database, which are given up; turn the setting off again", "key", secrets.Path())
		case err != nil:
			return fmt.Errorf("checking secret.key: %w", err)
		default:
			kept = sample.Purpose == keyCheckPurpose
			if forget {
				log.Warn("MILA_FORGET_SEALED is on, but secret.key opens what Mila sealed, so nothing was given up; turn the setting off")
			}
		}
	}
	if kept {
		return nil
	}
	check, err := secrets.Seal("mila", keyCheckPurpose)
	if err != nil {
		return fmt.Errorf("checking secret.key: %w", err)
	}
	return st.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: keyCheckSetting, Value: check, UpdatedAt: store.Now()})
}

// keyCheckSample is the value the key is checked against: the check kept,
// or for a database from before it, one of the secrets sealed then.
func keyCheckSample(ctx context.Context, st *store.Store, acc *accounts.Service) (keyfile.Sealed, bool, error) {
	check, err := st.GetInstanceSetting(ctx, keyCheckSetting)
	if err == nil {
		return keyfile.Sealed{Value: check, Purpose: keyCheckPurpose}, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return keyfile.Sealed{}, false, err
	}
	if s, found, err := acc.SealedSample(ctx); err != nil || found {
		return s, found, err
	}
	return mailservers.SealedSample(ctx, st)
}
