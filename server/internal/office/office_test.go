package office

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// A release server: the zip, and SHA256SUMS.txt listing it as listed.
func releaseServer(t *testing.T, zipName string, body []byte, listed string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "SHA256SUMS.txt":
			_, _ = io.WriteString(w, "0000  other.zip\n"+listed+"  "+zipName+"\n")
		case zipName:
			_, _ = w.Write(body)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestInstall(t *testing.T) {
	body := makeZip(t, map[string]string{
		"wordcraft-web-1.0.0/index.html":                       "<!doctype html>",
		"wordcraft-web-1.0.0/w-0123456789abcdef_bg.wasm":       "\x00asm wasm",
		"wordcraft-web-1.0.0/w-0123456789abcdef.js":            "export default 1",
		"wordcraft-web-1.0.0/snippets/e-0123456789abcdef/a.js": "x",
		"wordcraft-web-1.0.0/NOTICE":                           "notice",
		"wordcraft-web-1.0.0/_headers":                         "/*",
		"wordcraft-web-1.0.0/.htaccess":                        "AddType",
		"elsewhere/ignored.txt":                                "not ours",
	})
	r := Release{App: "wordcraft", Version: "1.0.0", SHA256: sum(body)}
	srv := releaseServer(t, r.Zip(), body, r.SHA256)
	dir := filepath.Join(t.TempDir(), "office")
	in := Installer{Dir: dir, Base: func(Release) string { return srv.URL + "/" }}
	if err := in.Install(context.Background(), []Release{r}); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dir, "wordcraft")
	for _, want := range []string{"index.html", "w-0123456789abcdef_bg.wasm.gz", "w-0123456789abcdef_bg.wasm.br", "w-0123456789abcdef.js.gz", "w-0123456789abcdef.js.br", "snippets/e-0123456789abcdef/a.js.gz", "snippets/e-0123456789abcdef/a.js.br", "NOTICE", "version"} {
		if _, err := os.Stat(filepath.Join(app, want)); err != nil {
			t.Errorf("%s: %v", want, err)
		}
	}
	for _, gone := range []string{"_headers", ".htaccess", "w-0123456789abcdef_bg.wasm", "ignored.txt"} {
		if _, err := os.Stat(filepath.Join(app, gone)); err == nil {
			t.Errorf("%s was installed", gone)
		}
	}
	f, err := os.Open(filepath.Join(app, "w-0123456789abcdef_bg.wasm.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(zr); string(b) != "\x00asm wasm" {
		t.Errorf("the wasm unpacks to %q", b)
	}
	bf, err := os.Open(filepath.Join(app, "w-0123456789abcdef_bg.wasm.br"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bf.Close() }()
	if b, _ := io.ReadAll(brotli.NewReader(bf)); string(b) != "\x00asm wasm" {
		t.Errorf("the brotli wasm unpacks to %q", b)
	}
	if v := InstalledVersion(dir, "wordcraft"); v != "1.0.0" {
		t.Errorf("installed version %q", v)
	}
	if v := InstalledVersion(dir, "gridcraft"); v != "" {
		t.Errorf("gridcraft is installed as %q", v)
	}

	// Again, in place of what is there, leaving nothing behind.
	if err := in.Install(context.Background(), []Release{r}); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "wordcraft" {
		t.Errorf("left in %s: %v", dir, entries)
	}

	// From a folder holding the zip, with no network.
	from := t.TempDir()
	if err := os.WriteFile(filepath.Join(from, r.Zip()), body, 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "office")
	if err := (Installer{Dir: other, From: from}).Install(context.Background(), []Release{r}); err != nil {
		t.Fatal(err)
	}
	if InstalledVersion(other, "wordcraft") != "1.0.0" {
		t.Error("not installed from the folder")
	}
}

func TestInstallRefuses(t *testing.T) {
	good := makeZip(t, map[string]string{"gridcraft-web-2.0.0/index.html": "x"})
	r := Release{App: "gridcraft", Version: "2.0.0", SHA256: sum(good)}
	cases := map[string]struct {
		body   []byte
		pinned string
		listed string
		want   string
	}{
		"a zip that is not the pinned one": {good, strings.Repeat("0", 64), strings.Repeat("0", 64), "not the pinned"},
		"a release listing another sum":    {good, r.SHA256, strings.Repeat("1", 64), "SHA256SUMS.txt"},
		"a path out of the folder": {
			makeZip(t, map[string]string{"gridcraft-web-2.0.0/index.html": "x", "gridcraft-web-2.0.0/../../evil": "x"}),
			"", "", "not a plain path",
		},
		"no page": {makeZip(t, map[string]string{"gridcraft-web-2.0.0/a.js": "x"}), "", "", "index.html"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rel := r
			rel.SHA256 = c.pinned
			if rel.SHA256 == "" {
				rel.SHA256 = sum(c.body)
			}
			listed := c.listed
			if listed == "" {
				listed = rel.SHA256
			}
			srv := releaseServer(t, rel.Zip(), c.body, listed)
			dir := filepath.Join(t.TempDir(), "office")
			err := Installer{Dir: dir, Base: func(Release) string { return srv.URL + "/" }}.Install(context.Background(), []Release{rel})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want one about %q", err, c.want)
			}
			if InstalledVersion(dir, "gridcraft") != "" {
				t.Error("installed all the same")
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 0 {
				t.Errorf("left in %s: %v", dir, entries)
			}
		})
	}
}

func TestStatus(t *testing.T) {
	st := Status(t.TempDir())
	if len(st) != len(Pinned) || st[0].App != "wordcraft" || st[0].Version != "" || st[0].Pinned != Pinned[0].Version {
		t.Fatalf("status of an empty folder: %+v", st)
	}
}
