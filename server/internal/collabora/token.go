package collabora

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// TokenLife is how long an access token lasts: a working day and more. A
// token is never worth more than its person's access at the time of each
// call, which every call checks again.
const TokenLife = 10 * time.Hour

// Token is what an access token says: who, signed in with which session,
// in which workspace, which file, whether they may save, and until when.
// It is worth something only while that session lasts, which every use
// checks, so signing out ends it.
type Token struct {
	User      string    `json:"u"`
	Session   string    `json:"s"`
	Workspace string    `json:"w"`
	File      string    `json:"f"`
	Write     bool      `json:"wr"`
	Expires   time.Time `json:"-"`
	// Exp is Expires in Unix seconds, as signed.
	Exp int64 `json:"exp"`
}

// Signer makes and checks access tokens with a key of its own, derived
// from the data directory's key.
type Signer struct {
	key []byte
}

// NewSigner signs with key, which must be at least 32 bytes.
func NewSigner(key []byte) (*Signer, error) {
	if len(key) < 32 {
		return nil, errors.New("collabora: signing key too short")
	}
	return &Signer{key: key}, nil
}

// tokenPrefix names the format, so a token of another kind or version is
// refused before its signature is read.
const tokenPrefix = "mw1."

// Sign is t as an access token: its fields as base64url JSON, then an
// HMAC-SHA256 over them.
func (s *Signer) Sign(t Token) string {
	t.Exp = t.Expires.Unix()
	body, _ := json.Marshal(t)
	payload := base64.RawURLEncoding.EncodeToString(body)
	return tokenPrefix + payload + "." + base64.RawURLEncoding.EncodeToString(s.mac(payload))
}

func (s *Signer) mac(payload string) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(tokenPrefix + payload))
	return m.Sum(nil)
}

// ErrBadToken is an access token that is not one of this Mila's, was
// changed, or has expired.
var ErrBadToken = errors.New("collabora: not a valid access token")

// Verify reads an access token, checking its signature in constant time
// and that it has not expired at now.
func (s *Signer) Verify(raw string, now time.Time) (Token, error) {
	rest, ok := strings.CutPrefix(raw, tokenPrefix)
	if !ok {
		return Token{}, ErrBadToken
	}
	payload, sig, ok := strings.Cut(rest, ".")
	if !ok {
		return Token{}, ErrBadToken
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(payload)) {
		return Token{}, ErrBadToken
	}
	body, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return Token{}, ErrBadToken
	}
	var t Token
	if err := json.Unmarshal(body, &t); err != nil || t.User == "" || t.Session == "" || t.Workspace == "" || t.File == "" {
		return Token{}, ErrBadToken
	}
	t.Expires = time.Unix(t.Exp, 0)
	if !now.Before(t.Expires) {
		return Token{}, ErrBadToken
	}
	return t, nil
}
