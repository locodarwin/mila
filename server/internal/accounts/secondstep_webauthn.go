package accounts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// The second step by WebAuthn: one of the person's passkeys or security
// keys, named in the browser's request so it needn't be one it can offer by
// itself. A security key is a credential of its own kind, kept with the
// second steps rather than the passkeys: not discoverable, so it is never a
// sign-in alone, which also covers older keys and keys whose room for
// passkeys is full.

const (
	ceremonyStep        = "step_login"
	ceremonyKeyRegister = "key_register"
)

// stepUser is a person with every credential that may be their second
// step: passkeys, then security keys. passkeys is how many of the first
// are passkeys.
func (s *Service) stepUser(ctx context.Context, user store.User) (wu waUser, passkeys int, err error) {
	wu, err = s.loadWAUser(ctx, user)
	if err != nil {
		return wu, 0, err
	}
	passkeys = len(wu.creds)
	steps, err := s.st.ListSecondSteps(ctx, user.ID)
	if err != nil {
		return wu, 0, err
	}
	for _, st := range steps {
		if st.Kind != StepKey {
			continue
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(st.Credential), &c); err != nil {
			return wu, 0, err
		}
		wu.creds = append(wu.creds, c)
	}
	return wu, passkeys, nil
}

// BeginKeyRegistration starts adding a security key as a second step: a
// credential the key need not keep (no resident key), from a key rather
// than this device or a password manager (cross-platform, with the
// security-key hint, which browsers that know hints follow first), and no
// user verification asked for: a key as the second step is a touch, with
// no PIN, after the email link.
func (s *Service) BeginKeyRegistration(ctx context.Context, user store.User) (*Ceremony, error) {
	if err := s.requirePasskeys(); err != nil {
		return nil, err
	}
	steps, err := s.st.ListSecondSteps(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if len(steps) >= maxSecondSteps {
		return nil, fail(Conflict, "You have %d authenticator apps and security keys, the most one account can have. Remove one first.", maxSecondSteps)
	}
	wu, _, err := s.stepUser(ctx, user)
	if err != nil {
		return nil, err
	}
	exclude := make([]protocol.CredentialDescriptor, len(wu.creds))
	for i := range wu.creds {
		exclude[i] = wu.creds[i].Descriptor()
	}
	options, data, err := s.webauthn.BeginRegistration(wu,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			AuthenticatorAttachment: protocol.CrossPlatform,
			ResidentKey:             protocol.ResidentKeyRequirementDiscouraged,
			UserVerification:        protocol.VerificationDiscouraged,
		}),
		webauthn.WithPublicKeyCredentialHints([]protocol.PublicKeyCredentialHints{protocol.PublicKeyCredentialHintSecurityKey}),
		webauthn.WithExclusions(exclude),
	)
	if err != nil {
		return nil, err
	}
	id, err := s.saveChallenge(ctx, ceremonyKeyRegister, &user.ID, data)
	if err != nil {
		return nil, err
	}
	return &Ceremony{ID: id, Options: options}, nil
}

// FinishKeyRegistration checks the browser's answer and keeps the security
// key under name. The first second step comes with recovery codes, which it
// returns: shown once.
func (s *Service) FinishKeyRegistration(ctx context.Context, user store.User, ceremonyID string, response []byte, rawName string, c Client) (SecondStep, []string, error) {
	if err := s.requirePasskeys(); err != nil {
		return SecondStep{}, nil, err
	}
	name, err := cleanStepName(rawName, "Security key")
	if err != nil {
		return SecondStep{}, nil, err
	}
	ch, data, err := s.takeChallenge(ctx, ceremonyKeyRegister, ceremonyID)
	if err != nil {
		return SecondStep{}, nil, err
	}
	if !ch.UserID.Valid || ch.UserID.String != user.ID {
		return SecondStep{}, nil, fail(Forbidden, "That request belongs to someone else.")
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return SecondStep{}, nil, fail(Invalid, "The browser's answer could not be read.")
	}
	wu, _, err := s.stepUser(ctx, user)
	if err != nil {
		return SecondStep{}, nil, err
	}
	cred, err := s.webauthn.CreateCredential(wu, data, parsed)
	if err != nil {
		s.log.Info("security key registration rejected", "user", user.ID, "err", err)
		return SecondStep{}, nil, fail(Invalid, "The security key could not be verified.")
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return SecondStep{}, nil, err
	}
	var made SecondStep
	var codes []string
	var ev SecurityEvent
	err = s.st.InTx(ctx, func(q store.Queries) error {
		h, err := s.heldBy(ctx, q, user.ID)
		if err != nil {
			return err
		}
		if len(h.steps) >= maxSecondSteps {
			return fail(Conflict, "You have %d authenticator apps and security keys, the most one account can have. Remove one first.", maxSecondSteps)
		}
		now := store.Now()
		id := newID()
		if err := q.CreateSecondStep(ctx, sqlitedb.CreateSecondStepParams{
			ID: id, UserID: user.ID, Kind: StepKey, Name: name, CredentialID: cred.ID, Credential: string(raw), Now: now,
		}); err != nil {
			return err
		}
		if ev, err = record(ctx, q, user.ID, EventKeyAdded, "", name, c, false, now); err != nil {
			return err
		}
		// A new second step ends what a reset left.
		if err := q.DeleteUserSecondStepReset(ctx, user.ID); err != nil {
			return err
		}
		if !h.any() && h.recovery == 0 {
			if codes, err = makeRecoveryCodes(ctx, q, user.ID, now); err != nil {
				return err
			}
		}
		made, err = q.GetSecondStepByCredentialID(ctx, cred.ID)
		return err
	})
	if err != nil {
		return SecondStep{}, nil, err
	}
	s.tellAdded(ctx, user, "A security key", ev)
	return made, codes, nil
}

// BeginStepKey starts the second step with a passkey or security key, at
// the stage a step cookie names. kind narrows it to the person's security
// keys (StepKey: the browser is told to ask for a key, with no PIN) or to
// their passkeys (StepPasskey: the browser offers this device, a phone or a
// password manager as it sees fit); empty allows either, as before.
func (s *Service) BeginStepKey(ctx context.Context, token, kind string) (*Ceremony, error) {
	if err := s.requirePasskeys(); err != nil {
		return nil, err
	}
	p, err := s.PendingSecondStep(ctx, token)
	if err != nil {
		return nil, err
	}
	wu, passkeys, err := s.stepUser(ctx, p.User)
	if err != nil {
		return nil, err
	}
	creds := wu.creds
	opts := []webauthn.LoginOption{webauthn.WithUserVerification(protocol.VerificationPreferred)}
	switch kind {
	case "":
	case StepKey:
		creds = wu.creds[passkeys:]
		opts = []webauthn.LoginOption{
			webauthn.WithUserVerification(protocol.VerificationDiscouraged),
			webauthn.WithAssertionPublicKeyCredentialHints([]protocol.PublicKeyCredentialHints{protocol.PublicKeyCredentialHintSecurityKey}),
		}
	case StepPasskey:
		creds = wu.creds[:passkeys]
	default:
		return nil, fail(Invalid, "Ask for a security key or a passkey.")
	}
	if len(creds) == 0 {
		switch kind {
		case StepKey:
			return nil, fail(Invalid, "You have no security key for this. Use another way.")
		case StepPasskey:
			return nil, fail(Invalid, "You have no passkey for this. Use another way.")
		}
		return nil, fail(Invalid, "You have no passkey or security key for this. Use another way.")
	}
	allow := make([]protocol.CredentialDescriptor, len(creds))
	for i := range creds {
		allow[i] = creds[i].Descriptor()
	}
	opts = append(opts, webauthn.WithAllowedCredentials(allow))
	options, data, err := s.webauthn.BeginLogin(wu, opts...)
	if err != nil {
		return nil, err
	}
	id, err := s.saveChallenge(ctx, ceremonyStep, &p.User.ID, data)
	if err != nil {
		return nil, err
	}
	return &Ceremony{ID: id, Options: options}, nil
}

// FinishStepKey checks the browser's answer and signs the person in.
func (s *Service) FinishStepKey(ctx context.Context, token, ceremonyID string, response []byte, c Client) (*SignedIn, error) {
	if err := s.requirePasskeys(); err != nil {
		return nil, err
	}
	user, err := s.tryStep(ctx, token)
	if err != nil {
		return nil, err
	}
	ch, data, err := s.takeChallenge(ctx, ceremonyStep, ceremonyID)
	if err != nil {
		return nil, err
	}
	if !ch.UserID.Valid || ch.UserID.String != user.ID {
		return nil, fail(Forbidden, "That request belongs to someone else.")
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return nil, fail(Invalid, "The browser's answer could not be read.")
	}
	wu, _, err := s.stepUser(ctx, user)
	if err != nil {
		return nil, err
	}
	cred, err := s.webauthn.ValidateLogin(wu, data, parsed)
	if err != nil {
		s.log.Info("second step by passkey or key rejected", "user", user.ID, "err", err)
		return nil, fail(Invalid, "That passkey or security key isn't one of yours, or could not be verified.")
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	if key, err := s.st.GetPasskeyByCredentialID(ctx, cred.ID); err == nil && key.UserID == user.ID {
		if err := s.st.UpdatePasskeyAfterLogin(ctx, sqlitedb.UpdatePasskeyAfterLoginParams{
			ID: key.ID, Credential: string(raw), Now: store.NullNow(),
		}); err != nil {
			return nil, err
		}
		return s.finishStep(ctx, token, user, c, StepPasskey, key.Name)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	st, err := s.st.GetSecondStepByCredentialID(ctx, cred.ID)
	if err != nil || st.UserID != user.ID || st.Kind != StepKey {
		return nil, fail(Invalid, "That security key isn't one of yours.")
	}
	if err := s.st.UpdateKeyAfterUse(ctx, sqlitedb.UpdateKeyAfterUseParams{
		ID: st.ID, Credential: string(raw), Now: store.NullNow(),
	}); err != nil {
		return nil, err
	}
	return s.finishStep(ctx, token, user, c, StepKey, st.Name)
}
