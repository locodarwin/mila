package collabora

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Proof keys: Collabora signs each call it makes to Mila with an RSA key
// whose public half its discovery publishes (proof-key), as Microsoft's WOPI
// proof keys work. The signature, X-WOPI-Proof, is RSA PKCS #1 v1.5 with
// SHA-256 over the access token, the address called in capitals and the
// time (X-WOPI-TimeStamp, in .NET ticks), each after its length. While a
// new key takes over, X-WOPI-ProofOld is the signature with the key before
// it, and discovery's oldvalue that key.

// ProofMaxAge is how old (or how far ahead) a call's time may be.
const ProofMaxAge = 20 * time.Minute

// ErrBadProof is a call whose proof is missing, stale or not Collabora's.
var ErrBadProof = errors.New("collabora: the call's proof is not Collabora's")

// rsaKey is a public key from discovery's modulus and exponent, each
// big-endian bytes in base64.
func rsaKey(modulus, exponent string) (*rsa.PublicKey, error) {
	m, err := base64.StdEncoding.DecodeString(modulus)
	if err != nil || len(m) < 128 {
		return nil, errors.New("modulus is not an RSA modulus in base64")
	}
	e, err := base64.StdEncoding.DecodeString(exponent)
	if err != nil || len(e) == 0 || len(e) > 4 {
		return nil, errors.New("exponent is not an RSA exponent in base64")
	}
	exp := 0
	for _, b := range e {
		exp = exp<<8 | int(b)
	}
	if exp < 3 || exp%2 == 0 {
		return nil, errors.New("exponent is not an RSA exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(m), E: exp}, nil
}

// ticksAtUnix is 1970 in .NET ticks (100 ns since year 1).
const ticksAtUnix = 621355968000000000

// Ticks is a time in .NET ticks, as X-WOPI-TimeStamp writes it.
func Ticks(t time.Time) int64 { return t.UnixNano()/100 + ticksAtUnix }

// ProofBody is what Collabora signs for a call: the access token, the
// address called in capitals (ASCII letters only) and the time.
func ProofBody(token, address string, ticks int64) []byte {
	upper := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}, address)
	out := make([]byte, 0, 4+len(token)+4+len(upper)+4+8)
	out = binary.BigEndian.AppendUint32(out, uint32(len(token)))
	out = append(out, token...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(upper)))
	out = append(out, upper...)
	out = binary.BigEndian.AppendUint32(out, 8)
	return binary.BigEndian.AppendUint64(out, uint64(ticks))
}

// checkProof checks a call's proof against the keys in info: its time is
// within ProofMaxAge of now, and X-WOPI-Proof is signed with the current
// key, or X-WOPI-ProofOld with the current key, or X-WOPI-Proof with the
// old key. With no key in discovery there is nothing to check.
func checkProof(info *Info, token, address string, h http.Header, now time.Time) error {
	if info.Proof == nil {
		return nil
	}
	ticks, err := strconv.ParseInt(h.Get("X-WOPI-TimeStamp"), 10, 64)
	if err != nil {
		return ErrBadProof
	}
	at := time.Unix(0, (ticks-ticksAtUnix)*100)
	if d := now.Sub(at); d > ProofMaxAge || d < -ProofMaxAge {
		return ErrBadProof
	}
	sum := sha256.Sum256(ProofBody(token, address, ticks))
	signed := func(key *rsa.PublicKey, header string) bool {
		sig, err := base64.StdEncoding.DecodeString(h.Get(header))
		return key != nil && err == nil && len(sig) > 0 && rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) == nil
	}
	if signed(info.Proof, "X-WOPI-Proof") || signed(info.Proof, "X-WOPI-ProofOld") || signed(info.OldProof, "X-WOPI-Proof") {
		return nil
	}
	return ErrBadProof
}

// CheckProof checks a call to address (the whole address Collabora called,
// as base_url and the path and query) carrying token. When the proof fails
// with the keys kept, discovery is read again once, in case Collabora's
// keys changed since.
func (d *Discovery) CheckProof(ctx context.Context, token, address string, h http.Header) error {
	info, err := d.Info(ctx)
	if err != nil {
		return err
	}
	if checkProof(info, token, address, h, d.now()) == nil {
		return nil
	}
	info, fetched, err := d.Refresh(ctx)
	if err != nil {
		return err
	}
	if !fetched {
		return ErrBadProof
	}
	return checkProof(info, token, address, h, d.now())
}
