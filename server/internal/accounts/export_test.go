package accounts

import (
	"context"
	"strings"
	"time"

	"github.com/locodarwin/mila/server/internal/ratelimit"
	"github.com/locodarwin/mila/server/internal/store"
)

// AppCodeAt is the code an authenticator app shows at t, for a key as
// setting one up gives it (in groups of four).
func AppCodeAt(secret string, t time.Time) string {
	key, err := base32NoPad.DecodeString(strings.ReplaceAll(secret, " ", ""))
	if err != nil {
		panic(err)
	}
	return totpCode(key, totpStep(t))
}

// TOTPCode and TOTPMatch are RFC 6238's, for its test vectors.
func TOTPCode(key []byte, step int64) string             { return totpCode(key, step) }
func TOTPMatch(secret, code string, now time.Time) int64 { return totpMatch(secret, code, now) }

// StepTried runs f once each try at the second step is counted.
func (s *Service) StepTried(f func()) { s.stepTried = f }

// AppCodeTried runs f for each try at signing in with an app's code that
// its counts leave open.
func (s *Service) AppCodeTried(f func()) { s.appCodeTried = f }

// AppCodeCounting runs f between making an address's count of tries and
// counting one.
func (s *Service) AppCodeCounting(f func()) { s.appCodeCounting = f }

// StepTries lifts the limit on codes per person, for tests that try many.
func (s *Service) StepTries(perHour, burst int) { s.stepTries = ratelimit.NewPerHour(perHour, burst) }

// StartSession is startSession: every way of signing in (email link,
// passkey, app code, organization, invitation, desktop) ends there.
func (s *Service) StartSession(ctx context.Context, u store.User, method string) (*SignedIn, error) {
	return s.startSession(ctx, u, Client{}, method)
}
