package accounts

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238's HMAC-SHA1, which every authenticator app makes codes with.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/boombuler/barcode/qr"
)

// Codes from an authenticator app (TOTP, RFC 6238), as Microsoft
// Authenticator, Google Authenticator, 1Password and the rest make them:
// HMAC-SHA1 over the count of 30-second steps since 1970, six digits.
const (
	totpPeriod = 30
	totpDigits = 6
	// totpSkew is how many steps either side of now are taken, for a phone
	// whose clock is a little off and a code typed as it changed.
	totpSkew = 1
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// newTOTPSecret is a new authenticator app's key: 160 random bits, as RFC
// 4226 recommends, in the base32 the apps take.
func newTOTPSecret() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return base32NoPad.EncodeToString(b)
}

// totpCode is the code for one step.
func totpCode(key []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%0*d", totpDigits, v%1_000_000)
}

// totpStep is the step a time falls in.
func totpStep(t time.Time) int64 { return t.Unix() / totpPeriod }

// totpMatch is the step within totpSkew of now whose code is code, or -1.
// Every step is compared, each in constant time, so how long it takes says
// nothing of which came close; of two that match, the newer is taken.
func totpMatch(secret, code string, now time.Time) int64 {
	key, err := base32NoPad.DecodeString(strings.ToUpper(secret))
	if err != nil || len(code) != totpDigits {
		return -1
	}
	found := int64(-1)
	cur := totpStep(now)
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		if subtle.ConstantTimeCompare([]byte(totpCode(key, cur+d)), []byte(code)) == 1 {
			found = cur + d
		}
	}
	return found
}

// appCode is what someone typed as an authenticator app's code, with the
// spaces and dashes apps show it with taken out; "" when it isn't six digits.
func appCode(raw string) string {
	code := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == ' ' {
			return -1
		}
		return r
	}, raw)
	if len(code) != totpDigits || strings.IndexFunc(code, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return ""
	}
	return code
}

// otpauthURI is what the QR code holds: the key, and how the app should name
// the account ("Mila (you@example.com)").
func otpauthURI(secret, email string) string {
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", "Mila")
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(totpDigits))
	q.Set("period", fmt.Sprint(totpPeriod))
	return "otpauth://totp/" + url.PathEscape("Mila:"+email) + "?" + q.Encode()
}

// qrRows draws text as a QR code, a string of 0s and 1s for each row, 1 for
// a dark module; the app draws it with the theme's colors, and no picture
// is made or sent.
func qrRows(text string) ([]string, error) {
	code, err := qr.Encode(text, qr.M, qr.Auto)
	if err != nil {
		return nil, err
	}
	b := code.Bounds()
	rows := make([]string, 0, b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		var row strings.Builder
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, _, _, _ := code.At(x, y).RGBA(); r < 0x8000 {
				row.WriteByte('1')
			} else {
				row.WriteByte('0')
			}
		}
		rows = append(rows, row.String())
	}
	return rows, nil
}

// spaced writes an authenticator key in groups of four, as people type it.
func spaced(secret string) string {
	var b strings.Builder
	for i, r := range secret {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}
