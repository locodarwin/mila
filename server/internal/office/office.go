// Package office installs the editors Files opens Word and Excel files in:
// the web builds of WordCraft and GridCraft, pinned here by version and
// sha256. mila office install puts them in <data_dir>/office/<app>, and the
// server serves what is there on the address MILA_OFFICE_ORIGIN names
// (httpapi/officehost.go). Nothing is installed unless asked, and nothing is
// served unless that address is set.
package office

import (
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
)

// Release is one editor's web build, as its GitHub release offers it.
type Release struct {
	App     string // the folder it is served from, and its repository's name
	Version string
	SHA256  string // of the zip
}

// Pinned are the builds mila office install fetches. To move to a newer
// release, change its version and sha256 here (from the release's
// SHA256SUMS.txt) and try both editors.
var Pinned = []Release{
	{App: "wordcraft", Version: "0.21.0", SHA256: "56bb1f196094694004d5439115df44375d40f852d810f1506e2b443fa4451b3f"},
	{App: "gridcraft", Version: "0.20.0", SHA256: "0ae1cc078775c692fcdb1f034367024d56f41cd143d9e47086f1b63796f07e4e"},
}

// Apps are the editors Mila knows, in the order it lists them.
func Apps() []string {
	out := make([]string, len(Pinned))
	for i, r := range Pinned {
		out[i] = r.App
	}
	return out
}

// Zip is the name of the release's web build.
func (r Release) Zip() string { return r.App + "-web-" + r.Version + ".zip" }

// GitHub is where a release's files are downloaded from.
func GitHub(r Release) string {
	return "https://github.com/storytold/" + r.App + "/releases/download/v" + r.Version + "/"
}

// Dir is where the editors are installed in a data directory.
func Dir(dataDir string) string { return filepath.Join(dataDir, "office") }

// The largest zip taken, and the most its files may unpack to.
const (
	maxZip      = 256 << 20
	maxUnpacked = 512 << 20
)

// Installer puts pinned releases in Dir.
type Installer struct {
	Dir string
	// From is a folder holding the zips already, instead of downloading them.
	From string
	// Base is where a release's files are downloaded from: GitHub when nil.
	Base   func(Release) string
	Client *http.Client
	Log    io.Writer
	// Progress hears how each release is going: its step (Downloading,
	// Unpacking or Done) and, while downloading, the bytes so far and
	// the whole (0 when the server doesn't say).
	Progress func(r Release, step Step, done, total int64)
}

// Step is where an install of one release has got to.
type Step string

const (
	Downloading Step = "downloading"
	Unpacking   Step = "unpacking"
	Done        Step = "done"
)

func (in Installer) step(r Release, s Step, done, total int64) {
	if in.Progress != nil {
		in.Progress(r, s, done, total)
	}
}

func (in Installer) say(format string, a ...any) {
	if in.Log != nil {
		_, _ = fmt.Fprintf(in.Log, format+"\n", a...)
	}
}

// Install fetches each release, checks it, unpacks it with its wasm and
// scripts compressed, and puts it in place of what was there. A release whose
// zip does not have the pinned sha256 is refused, and so is a download that
// the release's SHA256SUMS.txt lists with another.
func (in Installer) Install(ctx context.Context, releases []Release) error {
	if err := os.MkdirAll(in.Dir, 0o755); err != nil {
		return err
	}
	for _, r := range releases {
		if err := in.install(ctx, r); err != nil {
			return fmt.Errorf("%s %s: %w", r.App, r.Version, err)
		}
	}
	return nil
}

func (in Installer) install(ctx context.Context, r Release) error {
	zipPath, cleanup, err := in.fetch(ctx, r)
	if err != nil {
		return err
	}
	defer cleanup()
	got, err := fileSHA256(zipPath)
	if err != nil {
		return err
	}
	if got != r.SHA256 {
		return fmt.Errorf("%s has sha256 %s, not the pinned %s", r.Zip(), got, r.SHA256)
	}
	in.step(r, Unpacking, 0, 0)
	work := filepath.Join(in.Dir, ".unpack-"+r.App+"-"+randomName())
	defer func() { _ = os.RemoveAll(work) }()
	if err := unpack(zipPath, r.App+"-web-"+r.Version+"/", work); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(work, "version"), []byte(r.Version+"\n"), 0o644); err != nil {
		return err
	}
	dest := filepath.Join(in.Dir, r.App)
	old := filepath.Join(in.Dir, ".old-"+r.App+"-"+randomName())
	if err := os.Rename(dest, old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(work, dest); err != nil {
		_ = os.Rename(old, dest)
		return err
	}
	_ = os.RemoveAll(old)
	in.say("Installed %s %s in %s", r.App, r.Version, dest)
	in.step(r, Done, 0, 0)
	return nil
}

// fetch gives the path of the release's zip: from From, or downloaded and
// checked against the release's SHA256SUMS.txt.
func (in Installer) fetch(ctx context.Context, r Release) (string, func(), error) {
	if in.From != "" {
		return filepath.Join(in.From, r.Zip()), func() {}, nil
	}
	base := GitHub
	if in.Base != nil {
		base = in.Base
	}
	client := in.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Minute}
	}
	sums, err := get(ctx, client, base(r)+"SHA256SUMS.txt", 1<<20)
	if err != nil {
		return "", nil, err
	}
	listed := ""
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == r.Zip() {
			listed = strings.ToLower(f[0])
		}
	}
	if listed != r.SHA256 {
		return "", nil, fmt.Errorf("the release's SHA256SUMS.txt lists %s as %q, not the pinned %s", r.Zip(), listed, r.SHA256)
	}
	in.say("Downloading %s", base(r)+r.Zip())
	f, err := os.CreateTemp(in.Dir, ".download-"+r.App+"-*.zip")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.Remove(f.Name()) }
	in.step(r, Downloading, 0, 0)
	err = download(ctx, client, base(r)+r.Zip(), f, func(done, total int64) { in.step(r, Downloading, done, total) })
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return f.Name(), cleanup, nil
}

func request(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp, nil
}

func get(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	resp, err := request(ctx, client, url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

func download(ctx context.Context, client *http.Client, url string, to io.Writer, progress func(done, total int64)) error {
	resp, err := request(ctx, client, url)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	total := max(resp.ContentLength, 0)
	var from io.Reader = &counting{r: io.LimitReader(resp.Body, maxZip+1), each: func(n int64) { progress(n, total) }}
	n, err := io.Copy(to, from)
	if err != nil {
		return err
	}
	if n > maxZip {
		return fmt.Errorf("%s is larger than %d MB", url, maxZip>>20)
	}
	return nil
}

// counting is a reader that says how much has been read, at most once a
// megabyte.
type counting struct {
	r       io.Reader
	n, told int64
	each    func(n int64)
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n-c.told >= 1<<20 || (err != nil && c.n != c.told) {
		c.told = c.n
		c.each(c.n)
	}
	return n, err
}

func fileSHA256(name string) (string, error) {
	f, err := os.Open(name)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// skipped are the sample header rules for other hosts; Mila sets its own.
var skipped = map[string]bool{"_headers": true, ".htaccess": true}

// unpack writes the files under prefix in the zip to dir, the wasm and
// scripts compressed, refusing anything that would land outside dir.
func unpack(zipPath, prefix, dir string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer func() { _ = zr.Close() }()
	var total int64
	index := false
	for _, f := range zr.File {
		name, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || name == "" || f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() {
			return fmt.Errorf("%s is not a plain file", f.Name)
		}
		clean := path.Clean(name)
		if clean != name || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "\\") {
			return fmt.Errorf("%s is not a plain path", f.Name)
		}
		if skipped[clean] {
			continue
		}
		if clean == "index.html" {
			index = true
		}
		n, err := unpackFile(f, filepath.Join(dir, filepath.FromSlash(clean)), maxUnpacked-total)
		if err != nil {
			return err
		}
		total += n
	}
	if !index {
		return fmt.Errorf("the zip holds no %sindex.html", prefix)
	}
	return nil
}

// compressed are the files kept only compressed: the large ones, sent
// with Content-Encoding. Each is kept twice, as .gz for every browser and
// as .br, about a third smaller, for those that take brotli (over HTTPS).
func compressed(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".wasm" || ext == ".js"
}

// brotliQuality is 9 with a 16 MB window: within a few percent of 11 on
// the editors' wasm, in a fraction of the time, which matters on a Pi.
const brotliQuality, brotliWindow = 9, 24

func unpackFile(f *zip.File, dest string, room int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return 0, err
	}
	src, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer func() { _ = src.Close() }()
	if !compressed(f.Name) {
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return 0, err
		}
		n, err := copyAtMost(out, src, room)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		return n, err
	}
	gzOut, err := os.OpenFile(dest+".gz", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	brOut, err := os.OpenFile(dest+".br", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		_ = gzOut.Close()
		return 0, err
	}
	zw, _ := gzip.NewWriterLevel(gzOut, gzip.BestCompression)
	bw := brotli.NewWriterOptions(brOut, brotli.WriterOptions{Quality: brotliQuality, LGWin: brotliWindow})
	n, err := copyAtMost(io.MultiWriter(zw, bw), src, room)
	for _, c := range []io.Closer{zw, bw, gzOut, brOut} {
		if cerr := c.Close(); err == nil {
			err = cerr
		}
	}
	return n, err
}

// copyAtMost copies src to w, failing once it is more than room bytes.
func copyAtMost(w io.Writer, src io.Reader, room int64) (int64, error) {
	n, err := io.Copy(w, io.LimitReader(src, room+1))
	if err == nil && n > room {
		err = fmt.Errorf("the zip unpacks to more than %d MB", maxUnpacked>>20)
	}
	return n, err
}

func randomName() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Installed is an editor found in Dir.
type Installed struct {
	App     string
	Version string // "" when it is not installed
	Pinned  string // the version this Mila installs
}

// Status says which editors are installed in dir, and in which versions.
func Status(dir string) []Installed {
	out := make([]Installed, 0, len(Pinned))
	for _, r := range Pinned {
		out = append(out, Installed{App: r.App, Version: InstalledVersion(dir, r.App), Pinned: r.Version})
	}
	return out
}

// InstalledVersion is the version of the app installed in dir, or "".
func InstalledVersion(dir, app string) string {
	if _, err := os.Stat(filepath.Join(dir, app, "index.html")); err != nil {
		return ""
	}
	v, err := os.ReadFile(filepath.Join(dir, app, "version"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(v))
}
