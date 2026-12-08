package collabora

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// sign is what Collabora sends for a call.
func sign(t *testing.T, k *rsa.PrivateKey, token, address string, ticks int64) string {
	t.Helper()
	sum := sha256.Sum256(ProofBody(token, address, ticks))
	sig, err := rsa.SignPKCS1v15(rand.Reader, k, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(sig)
}

// proofKeyXML is discovery's proof-key element for a key and an old one.
func proofKeyXML(k, old *rsa.PublicKey) string {
	enc := func(k *rsa.PublicKey) (string, string) {
		return base64.StdEncoding.EncodeToString(k.N.Bytes()), base64.StdEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes())
	}
	m, e := enc(k)
	om, oe := enc(old)
	return fmt.Sprintf(`<proof-key value="unused" modulus="%s" exponent="%s" oldvalue="unused" oldmodulus="%s" oldexponent="%s"/>`, m, e, om, oe)
}

func discoveryWith(proofKey string) string {
	return `<wopi-discovery><net-zone name="external-http"><app name="writer">` +
		`<action ext="docx" name="edit" urlsrc="http://office.test/browser/x/cool.html?"/></app></net-zone>` +
		proofKey + `</wopi-discovery>`
}

// The body signed is Collabora's: each part after its length, big-endian,
// the address in capitals.
func TestProofBody(t *testing.T) {
	got := ProofBody("tok", "http://mila.test/wopi/files/f?access_token=tok", 0x0102030405060708)
	want := []byte{0, 0, 0, 3, 't', 'o', 'k', 0, 0, 0, 46}
	want = append(want, "HTTP://MILA.TEST/WOPI/FILES/F?ACCESS_TOKEN=TOK"...)
	want = append(want, 0, 0, 0, 8, 1, 2, 3, 4, 5, 6, 7, 8)
	if !bytes.Equal(got, want) {
		t.Fatalf("body\n got %v\nwant %v", got, want)
	}
	if Ticks(time.Unix(0, 0)) != 621355968000000000 {
		t.Fatal("ticks at 1970")
	}
}

func TestCheckProof(t *testing.T) {
	cur, old, other := newKey(t), newKey(t), newKey(t)
	info := &Info{Proof: &cur.PublicKey, OldProof: &old.PublicKey}
	now := time.Now()
	const token, address = "mw1.abc", "http://mila.test/wopi/files/f1?access_token=mw1.abc"
	ticks := Ticks(now)
	headers := func(proof, proofOld string, ticks int64) http.Header {
		h := http.Header{}
		h.Set("X-WOPI-TimeStamp", fmt.Sprint(ticks))
		h.Set("X-WOPI-Proof", proof)
		if proofOld != "" {
			h.Set("X-WOPI-ProofOld", proofOld)
		}
		return h
	}
	good := sign(t, cur, token, address, ticks)
	for name, c := range map[string]struct {
		h  http.Header
		ok bool
	}{
		"signed":                     {headers(good, good, ticks), true},
		"old proof with the key":     {headers("bm9wZQ==", good, ticks), true},
		"proof with the old key":     {headers(sign(t, old, token, address, ticks), "", ticks), true},
		"another key":                {headers(sign(t, other, token, address, ticks), "", ticks), false},
		"no proof":                   {headers("", "", ticks), false},
		"no time":                    {http.Header{"X-Wopi-Proof": {good}}, false},
		"another time":               {headers(good, "", ticks+1), false},
		"stale":                      {headers(sign(t, cur, token, address, Ticks(now.Add(-21*time.Minute))), "", Ticks(now.Add(-21*time.Minute))), false},
		"from the future":            {headers(sign(t, cur, token, address, Ticks(now.Add(21*time.Minute))), "", Ticks(now.Add(21*time.Minute))), false},
		"within the time":            {headers(sign(t, cur, token, address, Ticks(now.Add(-19*time.Minute))), "", Ticks(now.Add(-19*time.Minute))), true},
		"signed for another call":    {headers(sign(t, cur, token, address+"x", ticks), "", ticks), false},
		"signed for another token":   {headers(sign(t, cur, "mw1.xyz", address, ticks), "", ticks), false},
		"old proof with the old key": {headers("bm9wZQ==", sign(t, old, token, address, ticks), ticks), false},
	} {
		err := checkProof(info, token, address, c.h, now)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Letters' case in the address doesn't matter, as Collabora signs it in capitals.
	if err := checkProof(info, token, strings.ToUpper(address[:20])+address[20:], headers(good, "", ticks), now); err != nil {
		t.Errorf("case: %v", err)
	}
	// With no key in discovery, there is nothing to check.
	if err := checkProof(&Info{}, token, address, http.Header{}, now); err != nil {
		t.Errorf("no key: %v", err)
	}
}

func TestParseProofKey(t *testing.T) {
	cur, old := newKey(t), newKey(t)
	info, err := ParseDiscovery(strings.NewReader(discoveryWith(proofKeyXML(&cur.PublicKey, &old.PublicKey))))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Proof.Equal(&cur.PublicKey) || !info.OldProof.Equal(&old.PublicKey) {
		t.Fatal("proof keys read wrong")
	}
	for name, bad := range map[string]string{
		"modulus":  `<proof-key modulus="!!" exponent="AQAB"/>`,
		"short":    `<proof-key modulus="AQAB" exponent="AQAB"/>`,
		"exponent": strings.Replace(proofKeyXML(&cur.PublicKey, &old.PublicKey), `exponent="AQAB"`, `exponent=""`, 1),
	} {
		if _, err := ParseDiscovery(strings.NewReader(discoveryWith(bad))); err == nil {
			t.Errorf("%s: an unreadable proof key was taken as none", name)
		}
	}
}

// When Collabora's key changes, the first call signed with the new one
// reads discovery again, once; bad proofs can't make Mila ask every time.
func TestProofKeyRotation(t *testing.T) {
	a, b, before := newKey(t), newKey(t), newKey(t)
	var key atomic.Pointer[rsa.PrivateKey]
	key.Store(a)
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(discoveryWith(proofKeyXML(&key.Load().PublicKey, &before.PublicKey))))
	}))
	defer srv.Close()
	d := NewDiscovery(srv.URL)
	ctx := context.Background()
	const token, address = "mw1.t", "http://mila.test/wopi/files/f?access_token=mw1.t"
	call := func(k *rsa.PrivateKey) http.Header {
		ticks := Ticks(time.Now())
		h := http.Header{}
		h.Set("X-WOPI-TimeStamp", fmt.Sprint(ticks))
		h.Set("X-WOPI-Proof", sign(t, k, token, address, ticks))
		return h
	}
	if err := d.CheckProof(ctx, token, address, call(a)); err != nil || asked.Load() != 1 {
		t.Fatalf("first call: %v, asked %d", err, asked.Load())
	}
	// Rotated within the minute: not asked again, refused.
	key.Store(b)
	if err := d.CheckProof(ctx, token, address, call(b)); !errors.Is(err, ErrBadProof) || asked.Load() != 1 {
		t.Fatalf("within the gap: %v, asked %d", err, asked.Load())
	}
	d.refreshGap = 0
	if err := d.CheckProof(ctx, token, address, call(b)); err != nil || asked.Load() != 2 {
		t.Fatalf("after the key changed: %v, asked %d", err, asked.Load())
	}
	// A forger's call reads discovery again once, and is still refused.
	if err := d.CheckProof(ctx, token, address, call(newKey(t))); !errors.Is(err, ErrBadProof) || asked.Load() != 3 {
		t.Fatalf("forged: %v, asked %d", err, asked.Load())
	}
}
