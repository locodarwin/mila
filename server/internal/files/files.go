// Package files keeps uploaded attachment files and people's pictures on
// local disk, each under a random key. Rows in the database name the
// keys; files nothing names are swept away.
package files

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// ErrTooLarge means an upload passed the size limit.
var ErrTooLarge = errors.New("the file is too large")

var keyPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Store is a directory of files named by key.
type Store struct {
	dir string
	mu  sync.Mutex
	// free reads the disk's free bytes.
	free func() (uint64, error)
	// held is what the saves under way may still write, and heldBy the
	// same for each person's.
	held   int64
	heldBy map[string]int64
}

// New opens (creating if needed) a store in dir.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return &Store{dir: dir, free: func() (uint64, error) { return freeBytes(dir) }, heldBy: map[string]int64{}}, nil
}

// Save writes r to a new file of at most max bytes and returns its key,
// its size and its first 512 bytes (for sniffing the type). It holds room
// for the bytes as they come, refusing with ErrNoRoom when there is none.
func (s *Store) Save(r io.Reader, max int64) (key string, size int64, head []byte, err error) {
	held := int64(-1)
	if max <= step {
		held = max
	}
	h, err := s.Hold("", held)
	if err != nil {
		return "", 0, nil, err
	}
	defer h.Release()
	return h.Save(r, max)
}

// Save is Store.Save in the room the hold holds, growing it as the bytes
// come. The caller releases the hold.
func (h *Hold) Save(r io.Reader, max int64) (key string, size int64, head []byte, err error) {
	s := h.s
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	key = hex.EncodeToString(b)
	tmp, err := os.CreateTemp(s.dir, ".upload-*")
	if err != nil {
		return "", 0, nil, err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	head = make([]byte, 512)
	n, _ := io.ReadFull(r, head)
	head = head[:n]
	if int64(n) > max {
		return "", 0, nil, ErrTooLarge
	}
	// Only bytes within max are written, so the hold is never asked for
	// room past them.
	w := h.Writer(tmp)
	if _, err = w.Write(head); err != nil {
		return "", 0, nil, err
	}
	rest, err := io.Copy(w, io.LimitReader(r, max-int64(n)))
	if err != nil {
		return "", 0, nil, err
	}
	size = int64(n) + rest
	// A byte more is a file past max.
	if more, err := io.ReadFull(r, make([]byte, 1)); more > 0 {
		return "", 0, nil, ErrTooLarge
	} else if !errors.Is(err, io.EOF) {
		return "", 0, nil, err
	}
	if err = tmp.Sync(); err != nil {
		return "", 0, nil, err
	}
	if err = tmp.Close(); err != nil {
		return "", 0, nil, err
	}
	if err = os.Rename(tmp.Name(), filepath.Join(s.dir, key)); err != nil {
		return "", 0, nil, err
	}
	return key, size, head, nil
}

// Open opens the file for a key.
func (s *Store) Open(key string) (*os.File, error) {
	if !keyPattern.MatchString(key) {
		return nil, fmt.Errorf("invalid file key %q", key)
	}
	return os.Open(filepath.Join(s.dir, key))
}

// Remove deletes the file for a key at once: one saved for a row that was
// refused, which Sweep would otherwise leave for its grace.
func (s *Store) Remove(key string) error {
	if !keyPattern.MatchString(key) {
		return fmt.Errorf("invalid file key %q", key)
	}
	err := os.Remove(filepath.Join(s.dir, key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// Sweep deletes files no row refers to, sparing anything younger than
// grace so an upload whose row is being written is not caught mid-way.
func (s *Store) Sweep(keep map[string]bool, grace time.Duration) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || keep[e.Name()] || time.Since(info.ModTime()) < grace {
			continue
		}
		if err := os.Remove(filepath.Join(s.dir, e.Name())); err == nil {
			removed++
		}
	}
	return removed, nil
}
