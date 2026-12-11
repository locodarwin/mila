package accounts_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/store"
)

// softKey is a passkey held by a software authenticator with no
// attestation, answering ceremonies the way a browser passes them on.
// verified says whether the authenticator checked the person (a PIN, a
// fingerprint) before answering, as a security key with no PIN cannot.
type softKey struct {
	key      *ecdsa.PrivateKey
	id       []byte
	handle   []byte
	verified bool
	count    uint32
}

const testOrigin = "http://localhost:8080"

func newSoftKey(t *testing.T, verified bool) *softKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &softKey{key: key, id: []byte(uuid.NewString())[:16], verified: verified}
}

// flags is the authenticator data's flags: user present, and verified
// when the key checked the person.
func (k *softKey) flags() byte {
	if k.verified {
		return 0x05
	}
	return 0x01
}

// create answers a registration ceremony's options.
func (k *softKey) create(t *testing.T, c *accounts.Ceremony) []byte {
	t.Helper()
	options, ok := c.Options.(*protocol.CredentialCreation)
	if !ok {
		t.Fatalf("options = %T", c.Options)
	}
	raw, err := json.Marshal(options.Response.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	var handle protocol.URLEncodedBase64
	if err := json.Unmarshal(raw, &handle); err != nil {
		t.Fatal(err)
	}
	k.handle = handle
	pub, err := k.key.PublicKey.ECDH()
	if err != nil {
		t.Fatal(err)
	}
	point := pub.Bytes() // 0x04, X, Y

	// CBOR, by hand: the COSE key (EC2, ES256, P-256, x, y), then the
	// attestation object.
	cose := []byte{0xa5, 0x01, 0x02, 0x03, 0x26, 0x20, 0x01, 0x21}
	cose = append(append(cose, cborBytes(point[1:33])...), 0x22)
	cose = append(cose, cborBytes(point[33:])...)
	rp := sha256.Sum256([]byte(options.Response.RelyingParty.ID))
	auth := append([]byte{}, rp[:]...)
	auth = append(auth, k.flags()|0x40, 0, 0, 0, 0) // attested data too; count 0
	auth = append(auth, make([]byte, 16)...)        // no AAGUID
	auth = append(auth, 0, byte(len(k.id)))
	auth = append(append(auth, k.id...), cose...)
	att := []byte{0xa3, 0x63, 'f', 'm', 't', 0x64, 'n', 'o', 'n', 'e', 0x67, 'a', 't', 't', 'S', 't', 'm', 't', 0xa0,
		0x68, 'a', 'u', 't', 'h', 'D', 'a', 't', 'a'}
	att = append(att, cborBytes(auth)...)

	client := clientData(t, "webauthn.create", options.Response.Challenge)
	b64 := base64.RawURLEncoding.EncodeToString
	response, err := json.Marshal(map[string]any{
		"id": b64(k.id), "rawId": b64(k.id), "type": "public-key",
		"response": map[string]any{"clientDataJSON": b64(client), "attestationObject": b64(att), "transports": []string{"internal"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// get answers a sign-in ceremony's options, signing as the passkey.
func (k *softKey) get(t *testing.T, c *accounts.Ceremony) []byte {
	t.Helper()
	options, ok := c.Options.(*protocol.CredentialAssertion)
	if !ok {
		t.Fatalf("options = %T", c.Options)
	}
	k.count++
	rp := sha256.Sum256([]byte(options.Response.RelyingPartyID))
	auth := append(append([]byte{}, rp[:]...), k.flags())
	auth = binary.BigEndian.AppendUint32(auth, k.count)
	client := clientData(t, "webauthn.get", options.Response.Challenge)
	clientHash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, auth...), clientHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	response, err := json.Marshal(map[string]any{
		"id": b64(k.id), "rawId": b64(k.id), "type": "public-key",
		"response": map[string]any{
			"clientDataJSON": b64(client), "authenticatorData": b64(auth),
			"signature": b64(sig), "userHandle": b64(k.handle),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func clientData(t *testing.T, kind string, challenge []byte) []byte {
	t.Helper()
	client, err := json.Marshal(map[string]string{
		"type":      kind,
		"challenge": base64.RawURLEncoding.EncodeToString(challenge),
		"origin":    testOrigin,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// cborBytes is a CBOR byte string of b.
func cborBytes(b []byte) []byte {
	switch {
	case len(b) < 24:
		return append([]byte{0x40 | byte(len(b))}, b...)
	case len(b) < 256:
		return append([]byte{0x58, byte(len(b))}, b...)
	}
	return append([]byte{0x59, byte(len(b) >> 8), byte(len(b))}, b...)
}

// addPasskey runs the registration ceremony for k.
func addPasskey(f *fixture, u store.User, k *softKey, name string, t *testing.T) (store.Passkey, error) {
	t.Helper()
	ctx := context.Background()
	c, err := f.svc.BeginPasskeyRegistration(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	return f.svc.FinishPasskeyRegistration(ctx, u, c.ID, k.create(t, c), name, accounts.Client{})
}

// registerPasskey adds a passkey the way a browser does, through the
// registration ceremony, as a software authenticator that checks the
// person.
func registerPasskey(t *testing.T, f *fixture, u store.User, name string) store.Passkey {
	t.Helper()
	k, err := addPasskey(f, u, newSoftKey(t, true), name, t)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// signInWithPasskey runs the sign-in ceremony for k.
func signInWithPasskey(t *testing.T, f *fixture, k *softKey) (*accounts.SignedIn, error) {
	t.Helper()
	ctx := context.Background()
	c, err := f.svc.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return f.svc.FinishPasskeyLogin(ctx, c.ID, k.get(t, c), accounts.Client{})
}

// A passkey signs in alone and counts as a recent sign-in, so both its
// ceremonies ask the authenticator to check the person, and an answer
// without that check is refused with a way forward: an email link, and a
// PIN on the security key. Possession alone (a stolen key with no PIN)
// never signs in.
func TestPasskeysNeedTheirPersonChecked(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		f := newFixture(t, d)
		owner := f.setup(t).User

		reg, err := f.svc.BeginPasskeyRegistration(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		if uv := reg.Options.(*protocol.CredentialCreation).Response.AuthenticatorSelection.UserVerification; uv != protocol.VerificationRequired {
			t.Errorf("registration asks for user verification %q, want required", uv)
		}
		login, err := f.svc.BeginPasskeyLogin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if uv := login.Options.(*protocol.CredentialAssertion).Response.UserVerification; uv != protocol.VerificationRequired {
			t.Errorf("sign-in asks for user verification %q, want required", uv)
		}

		// A key with no PIN can't be added.
		if _, err := addPasskey(f, owner, newSoftKey(t, false), "No PIN", t); err == nil {
			t.Fatal("a passkey that didn't check the person was added")
		} else if accounts.KindOf(err) != accounts.Invalid || !strings.Contains(err.Error(), "Set a PIN") {
			t.Fatalf("adding one without a check: %v", err)
		}

		// One that checks the person is added and signs in.
		k := newSoftKey(t, true)
		if _, err := addPasskey(f, owner, k, "Phone", t); err != nil {
			t.Fatal(err)
		}
		if in, err := signInWithPasskey(t, f, k); err != nil || in.User.ID != owner.ID {
			t.Fatalf("signing in with a checked passkey: %v", err)
		}

		// The same passkey answering without the check, as a key added
		// before Mila asked for one and with no PIN would: refused, saying
		// what to do, never a 500.
		k.verified = false
		_, err = signInWithPasskey(t, f, k)
		if accounts.KindOf(err) != accounts.Unauthenticated {
			t.Fatalf("signing in without the check: %v, want Unauthenticated", err)
		}
		if msg := err.Error(); !strings.Contains(msg, "email link") || !strings.Contains(msg, "PIN") {
			t.Fatalf("signing in without the check says %q", msg)
		}
	})
}
