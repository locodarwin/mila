package files

import (
	"fmt"
	"io"

	"github.com/locodarwin/mila/server/internal/apperr"
)

// MinFree is the disk space below which uploads and imports are refused,
// so that people's files cannot fill the disk the database, backups and,
// on a home server, other services need.
const MinFree = 1 << 30

// step is how far ahead of its bytes a save of unknown size holds room:
// it holds this much, and a step more each time its bytes pass what it
// holds, so a slow upload holds little room it has not used.
const step = 8 << 20

// ErrNoRoom refuses bytes the disk has no room for: past MinFree, once the
// room the saves under way hold is counted.
var ErrNoRoom = apperr.New(apperr.Unavailable, "The server is almost out of disk space, so it can't take this file now. Tell whoever runs it.")

// CheckRoom refuses, with a message to show, when the disk holding dir
// has less than MinFree left. A disk whose space cannot be read is let be.
func CheckRoom(dir string) error {
	free, err := freeBytes(dir)
	return roomIn(free, err)
}

func roomIn(free uint64, err error) error {
	if err != nil || free >= MinFree {
		return nil
	}
	return apperr.New(apperr.Unavailable, "The server is almost out of disk space (%s left), so it is not taking files now. Tell whoever runs it.", humanBytes(free))
}

func humanBytes(n uint64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	return fmt.Sprintf("%d KB", n>>10)
}

// Room is CheckRoom for the store's own disk.
func (s *Store) Room() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return roomIn(s.free())
}

// SetFree reads the disk's free space through f rather than from the disk,
// for tests of a disk nearly full.
func (s *Store) SetFree(f func() (uint64, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.free = f
}

// spare is the room past MinFree that no save under way holds, and false
// when the disk's space cannot be read. s.mu is held.
func (s *Store) spare() (int64, bool) {
	free, err := s.free()
	if err != nil {
		return 0, false
	}
	return max(0, int64(min(free, 1<<62))-MinFree-s.held), true
}

// Spare is how many bytes one upload may take before the disk would be
// below MinFree, counting what the saves under way may still write: the
// most a file can be when nothing else limits it. A disk whose space
// cannot be read gives no limit.
func (s *Store) Spare() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.spare()
	if !ok {
		return 1 << 62
	}
	return n
}

// Hold is room held on the store's disk for bytes about to be written, so
// that saves under way together never take the disk below MinFree: each
// counts what it may still write against the room before another is given
// any. Its bytes are counted as they are written, after which the disk's
// own free space shows them. Release it when the save ends, however it ends.
type Hold struct {
	s   *Store
	who string
	// left is held and not yet written.
	left int64
}

// Hold holds room for size bytes for who (a person's ID, or "" for the
// server's own work), or refuses with ErrNoRoom. A size below zero is not
// known: a step is held, and more as the bytes come. One person's holds
// together may take at most half the room there is without them, so one
// person sending slowly cannot hold all of it: past that a hold starts at
// a step and grows as the bytes come, as one of unknown size does. A disk
// whose space cannot be read refuses nothing.
func (s *Store) Hold(who string, size int64) (*Hold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	spare, ok := s.spare()
	want := size
	switch {
	case !ok:
		if size < 0 {
			want = step
		}
	case size < 0:
		if spare <= 0 {
			return nil, ErrNoRoom
		}
		want = min(step, spare)
	case size > spare:
		return nil, ErrNoRoom
	case who != "" && size > step:
		mine := s.heldBy[who]
		if mine+size > (spare+mine)/2 {
			want = step
		}
	}
	h := &Hold{s: s, who: who}
	h.add(want)
	return h, nil
}

// add holds n more bytes (gives back -n for a negative n). s.mu is held.
func (h *Hold) add(n int64) {
	s := h.s
	h.left += n
	s.held += n
	if h.who != "" {
		s.heldBy[h.who] += n
		if s.heldBy[h.who] == 0 {
			delete(s.heldBy, h.who)
		}
	}
}

// use counts n bytes about to be written, holding more first when they
// pass what is held, or refuses with ErrNoRoom.
func (h *Hold) use(n int64) error {
	s := h.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if n > h.left {
		need := n - h.left
		more := max(need, step)
		if spare, ok := s.spare(); ok && more > spare {
			if need > spare {
				return ErrNoRoom
			}
			more = need
		}
		h.add(more)
	}
	h.add(-n)
	return nil
}

// Release gives back the room the hold has not used. It may be called
// more than once.
func (h *Hold) Release() {
	h.s.mu.Lock()
	defer h.s.mu.Unlock()
	h.add(-h.left)
}

// Writer is w with every byte written through it counted by the hold.
func (h *Hold) Writer(w io.Writer) io.Writer { return heldWriter{h, w} }

type heldWriter struct {
	h *Hold
	w io.Writer
}

func (hw heldWriter) Write(p []byte) (int, error) {
	if err := hw.h.use(int64(len(p))); err != nil {
		return 0, err
	}
	return hw.w.Write(p)
}
