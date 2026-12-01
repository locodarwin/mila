package accounts

import (
	"context"
	"encoding/json"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// The second step by WebAuthn: one of the person's passkeys, named in the
// browser's request so it needn't be one it can offer by itself.

const ceremonyStep = "step_login"

// BeginStepKey starts the second step with a passkey, at the stage a step
// cookie names.
func (s *Service) BeginStepKey(ctx context.Context, token string) (*Ceremony, error) {
	if err := s.requirePasskeys(); err != nil {
		return nil, err
	}
	p, err := s.PendingSecondStep(ctx, token)
	if err != nil {
		return nil, err
	}
	wu, err := s.loadWAUser(ctx, p.User)
	if err != nil {
		return nil, err
	}
	if len(wu.creds) == 0 {
		return nil, fail(Invalid, "You have no passkey for this. Use another way.")
	}
	options, data, err := s.webauthn.BeginLogin(wu, webauthn.WithUserVerification(protocol.VerificationPreferred))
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
	wu, err := s.loadWAUser(ctx, user)
	if err != nil {
		return nil, err
	}
	cred, err := s.webauthn.ValidateLogin(wu, data, parsed)
	if err != nil {
		s.log.Info("second step by passkey rejected", "user", user.ID, "err", err)
		return nil, fail(Invalid, "That passkey isn't one of yours, or could not be verified.")
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	key, err := s.st.GetPasskeyByCredentialID(ctx, cred.ID)
	if err != nil {
		return nil, err
	}
	if err := s.st.UpdatePasskeyAfterLogin(ctx, sqlitedb.UpdatePasskeyAfterLoginParams{
		ID: key.ID, Credential: string(raw), Now: store.NullNow(),
	}); err != nil {
		return nil, err
	}
	return s.finishStep(ctx, token, user, c, StepPasskey, key.Name)
}
