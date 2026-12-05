package linkimage_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/locodarwin/mila/server/internal/linkimage"
)

// pngBytes is a small picture.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{200, 10, 10, 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// site serves a few addresses, and says where it is.
func site(t *testing.T, routes map[string]http.HandlerFunc) (*httptest.Server, netip.AddrPort) {
	t.Helper()
	mux := http.NewServeMux()
	for p, h := range routes {
		mux.HandleFunc(p, h)
	}
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s, netip.MustParseAddrPort(s.Listener.Addr().String())
}

func serve(body []byte, kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write(body)
	}
}

// code is the Error's code a fetch failed with, or "" for none.
func code(err error) string {
	var e *linkimage.Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return "other: " + err.Error()
	}
	return ""
}

func fetch(t *testing.T, f *linkimage.Fetcher, address string) (*linkimage.Image, []byte, error) {
	t.Helper()
	img, cancel, err := f.Fetch(context.Background(), address)
	if err != nil {
		return nil, nil, err
	}
	defer cancel()
	defer func() { _ = img.Body.Close() }()
	b, err := io.ReadAll(img.Body)
	return img, b, err
}

func TestFetchesAnImageByItsBytes(t *testing.T) {
	pic := pngBytes(t)
	s, at := site(t, map[string]http.HandlerFunc{
		"/a/photo.png": serve(pic, "image/png"),
		// The site's name and type for it count for nothing.
		"/shot":       serve(pic, "text/plain"),
		"/fake.png":   serve([]byte("<html><body>not a picture</body></html>"), "image/png"),
		"/logo":       serve([]byte(`<?xml version="1.0"?><!-- drawn --><svg xmlns="http://www.w3.org/2000/svg" width="4" height="4"></svg>`), "application/octet-stream"),
		"/page.svg":   serve([]byte(`<html><svg></svg></html>`), "image/svg+xml"),
		"/missing":    http.NotFound,
		"/photo.jpeg": serve(pic, "image/jpeg"),
	})
	f := linkimage.New([]netip.AddrPort{at})

	img, got, err := fetch(t, f, s.URL+"/a/photo.png")
	if err != nil || !bytes.Equal(got, pic) || img.Mime != "image/png" || img.Name != "photo.png" {
		t.Fatalf("photo.png: %v, %d bytes, %+v", err, len(got), img)
	}
	if img, _, err = fetch(t, f, s.URL+"/shot"); err != nil || img.Mime != "image/png" || img.Name != "shot.png" {
		t.Errorf("shot: %v %+v", err, img)
	}
	// A PNG named as a JPEG is named as what it is.
	if img, _, err = fetch(t, f, s.URL+"/photo.jpeg"); err != nil || img.Name != "photo.png" {
		t.Errorf("photo.jpeg: %v %+v", err, img)
	}
	if img, _, err = fetch(t, f, s.URL+"/logo"); err != nil || img.Mime != "image/svg+xml" || img.Name != "logo.svg" {
		t.Errorf("logo: %v %+v", err, img)
	}
	for _, p := range []string{"/fake.png", "/page.svg"} {
		if _, _, err = fetch(t, f, s.URL+p); code(err) != "not_image" {
			t.Errorf("%s: %v", p, err)
		}
	}
	// What went wrong on the way is said no more precisely, so it maps nothing.
	if _, _, err = fetch(t, f, s.URL+"/missing"); code(err) != "unfetchable" || strings.Contains(err.Error(), "404") {
		t.Errorf("missing: %v", err)
	}
}

// Nothing inside the server's network is reached, by its address, its name,
// a redirect or what a name answers with, unless the operator named it; and
// an address the operator named is reached only when given directly.
func TestRefusesTheInside(t *testing.T) {
	pic := pngBytes(t)
	var reached, reachedNamed int
	inside, insideAt := site(t, map[string]http.HandlerFunc{
		"/secret.png": func(w http.ResponseWriter, r *http.Request) {
			reached++
			serve(pic, "image/png")(w, r)
		},
	})
	_, port, _ := net.SplitHostPort(insideAt.String())
	named, namedAt := site(t, map[string]http.HandlerFunc{
		"/nas.png": func(w http.ResponseWriter, r *http.Request) {
			reachedNamed++
			serve(pic, "image/png")(w, r)
		},
		"/again": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/nas.png", http.StatusFound) },
	})
	_, namedPort, _ := net.SplitHostPort(namedAt.String())
	outside, outsideAt := site(t, map[string]http.HandlerFunc{
		"/ok.png": serve(pic, "image/png"),
		"/inward": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, inside.URL+"/secret.png", http.StatusFound)
		},
		"/byname": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://localhost:"+port+"/secret.png", http.StatusFound)
		},
		"/tonamed": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, named.URL+"/nas.png", http.StatusFound)
		},
		"/tonamedbyname": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://nas.example.test:"+namedPort+"/nas.png", http.StatusFound)
		},
		"/elsewhere": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok.png", http.StatusFound) },
		"/loop":      func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) },
		"/ftp": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "ftp://example.com/a.png", http.StatusFound)
		},
	})
	// The outside site stands in for the internet; the named one is an
	// address the operator allows, such as a NAS.
	f := linkimage.New([]netip.AddrPort{namedAt})
	f.AsInternet(outsideAt)
	f.SetOwn(netip.MustParseAddr("8.8.8.8"))
	f.SetResolver(func(_ context.Context, host string) ([]netip.Addr, error) {
		switch host {
		case "pictures.example.test":
			return []netip.Addr{outsideAt.Addr()}, nil
		case "nas.example.test":
			return []netip.Addr{namedAt.Addr()}, nil
		case "rebound.example.test":
			// A name that answers with inside addresses.
			return []netip.Addr{netip.MustParseAddr("::1"), netip.MustParseAddr("10.0.0.7")}, nil
		case "self.example.test":
			// This server's own public address.
			return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
		}
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	})
	if _, _, err := fetch(t, f, outside.URL+"/ok.png"); err != nil {
		t.Fatalf("the outside site: %v", err)
	}
	_, outPort, _ := net.SplitHostPort(outsideAt.String())
	if _, _, err := fetch(t, f, "http://pictures.example.test:"+outPort+"/ok.png"); err != nil {
		t.Fatalf("the outside site by name: %v", err)
	}
	if _, _, err := fetch(t, f, outside.URL+"/elsewhere"); err != nil {
		t.Errorf("a redirect on the same site: %v", err)
	}
	// Named directly, the operator's address is reached, by its address or a name.
	if _, _, err := fetch(t, f, named.URL+"/nas.png"); err != nil || reachedNamed != 1 {
		t.Errorf("an address the operator allows: %v, reached %d", err, reachedNamed)
	}
	if _, _, err := fetch(t, f, "http://nas.example.test:"+namedPort+"/nas.png"); err != nil || reachedNamed != 2 {
		t.Errorf("an address the operator allows, by name: %v, reached %d", err, reachedNamed)
	}
	for _, c := range []struct{ address, want string }{
		// Plain from the address itself.
		{inside.URL + "/secret.png", "refused"},
		{"http://localhost:" + port + "/secret.png", "refused"},
		{"http://[::1]:" + port + "/secret.png", "refused"},
		{"http://[::ffff:127.0.0.1]:" + port + "/secret.png", "refused"},
		{"http://10.1.2.3/a.png", "refused"},
		{"http://169.254.169.254/latest/meta-data", "refused"},
		{"http://printer.local/a.png", "refused"},
		{"http://0.0.0.0:" + port + "/secret.png", "refused"},
		// Only the web's ports, wherever the address is.
		{"http://8.8.4.4:22/a.png", "refused"},
		{"https://8.8.4.4:8443/a.png", "refused"},
		{"http://pictures.example.test:2222/a.png", "refused"},
		{"http://8.8.8.8/a.png", "refused"},
		// Found out on the way, and said no more precisely.
		{"http://rebound.example.test:" + outPort + "/secret.png", "unfetchable"},
		{"http://rebound.example.test/secret.png", "unfetchable"},
		{"http://self.example.test/a.png", "unfetchable"},
		{outside.URL + "/inward", "unfetchable"},
		{outside.URL + "/byname", "unfetchable"},
		{outside.URL + "/tonamed", "unfetchable"},
		{outside.URL + "/tonamedbyname", "unfetchable"},
		{named.URL + "/again", "unfetchable"},
		{outside.URL + "/ftp", "unfetchable"},
		{outside.URL + "/loop", "unfetchable"},
		{"http://nowhere.example.test/a.png", "unfetchable"},
		{"ftp://example.com/a.png", "invalid"},
		{"file:///etc/passwd", "invalid"},
		{"/api/v1/whatever", "invalid"},
		{"http://user:secret@pictures.example.test/a.png", "invalid"},
	} {
		if _, _, err := fetch(t, f, c.address); code(err) != c.want {
			t.Errorf("%s: %v, want %s", c.address, err, c.want)
		}
	}
	if reached != 0 {
		t.Errorf("the inside site was reached %d times", reached)
	}
	// The redirects into the operator's address never reached it.
	if reachedNamed != 2 {
		t.Errorf("the allowed address was reached %d times, want 2", reachedNamed)
	}
}

// Which addresses may be dialed: web servers' ports on the internet, never
// this server's own, and the operator's addresses only when given directly.
func TestAllowed(t *testing.T) {
	nas := netip.MustParseAddrPort("192.168.1.10:5001")
	f := linkimage.New([]netip.AddrPort{nas})
	f.SetOwn(netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("2001:4860:4860::8888"))
	for _, c := range []struct {
		ap     string
		direct bool
		want   bool
	}{
		{"8.8.4.4:443", true, true},
		{"8.8.4.4:80", false, true},
		{"8.8.4.4:22", true, false},
		{"8.8.4.4:8080", true, false},
		{"8.8.8.8:443", true, false},
		{"[2001:4860:4860::8888]:443", true, false},
		{"[::ffff:8.8.8.8]:443", true, false},
		{"192.168.1.10:5001", true, true},
		{"192.168.1.10:5001", false, false},
		{"192.168.1.10:443", true, false},
		{"127.0.0.1:443", true, false},
	} {
		ap := netip.MustParseAddrPort(c.ap)
		if got := f.Allowed(ap.Addr(), ap.Port(), c.direct); got != c.want {
			t.Errorf("Allowed(%s, direct %t) = %t, want %t", c.ap, c.direct, got, c.want)
		}
	}
}

func TestGivesUpOnASlowSite(t *testing.T) {
	pic := pngBytes(t)
	release := make(chan struct{})
	s, at := site(t, map[string]http.HandlerFunc{
		"/slow.png": func(w http.ResponseWriter, _ *http.Request) {
			select {
			case <-release:
			case <-time.After(5 * time.Second):
			}
			_, _ = w.Write(pic)
		},
		// The start comes at once, the rest never.
		"/stalls.png": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(pic[:len(pic)/2])
			w.(http.Flusher).Flush()
			select {
			case <-release:
			case <-time.After(5 * time.Second):
			}
		},
	})
	defer close(release)
	f := linkimage.New([]netip.AddrPort{at})
	f.Timeout = 200 * time.Millisecond
	began := time.Now()
	if _, _, err := fetch(t, f, s.URL+"/slow.png"); code(err) != "unfetchable" {
		t.Errorf("slow: %v", err)
	}
	if _, _, err := fetch(t, f, s.URL+"/stalls.png"); err == nil {
		t.Error("a site that stops sending gave an image")
	}
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("took %s", took)
	}
}

func TestSniff(t *testing.T) {
	for head, want := range map[string]string{
		"\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR":       "image/png",
		"\xff\xd8\xff\xe0\x00\x10JFIF":              "image/jpeg",
		"GIF89a\x01\x00":                            "image/gif",
		"RIFF\x24\x00\x00\x00WEBPVP8 ":              "image/webp",
		"<svg xmlns='http://www.w3.org/2000/svg'/>": "image/svg+xml",
		"\xef\xbb\xbf\n<!DOCTYPE svg PUBLIC \"-//W3C//DTD SVG 1.1//EN\" \"x\">\n<svg>": "image/svg+xml",
		"<svgfoo>":                 "",
		"<html><svg></svg></html>": "",
		"BM\x00\x00":               "",
		"%PDF-1.7":                 "",
		"":                         "",
	} {
		if got := linkimage.Sniff([]byte(head)); got != want {
			t.Errorf("Sniff(%q) = %q, want %q", head, got, want)
		}
	}
}
