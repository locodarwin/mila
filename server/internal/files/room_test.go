package files

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// nearlyFull is a store on a disk with room bytes past MinFree before its
// own files, which take from the room as they are written, as on a disk.
func nearlyFull(t *testing.T, room int64) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.SetFree(func() (uint64, error) { return uint64(MinFree + room - stored(t, s)), nil })
	return s
}

// stored is the bytes in the store's folder, saves under way included.
func stored(t *testing.T, s *Store) int64 {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		t.Error(err)
	}
	var n int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			n += info.Size()
		}
	}
	return n
}

// settle waits for what a save running beside the test has read to be
// written: a pipe's writer returns once its bytes are read.
func settle(t *testing.T, done func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it never settled")
		}
	}
}

// Saves under way together never take more than the room: what each may
// still write is counted before the next is given any, and what they
// wrote is the disk's own business once it is written.
func TestHoldsShareTheRoom(t *testing.T) {
	const mb = 1 << 20
	s := nearlyFull(t, 10*mb)
	a, err := s.Hold("a", 6*mb)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Spare(); got != 4*mb {
		t.Fatalf("spare with 6 MB held = %d", got)
	}
	// Another person's 6 MB does not fit beside it, however it is sent.
	if _, err := s.Hold("b", 6*mb); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("a second 6 MB = %v", err)
	}
	// Written through the hold, a's bytes move from held to the disk.
	pr, pw := io.Pipe()
	saved := make(chan error, 1)
	go func() {
		_, _, _, err := a.Save(pr, 6*mb)
		saved <- err
	}()
	if _, err := pw.Write(make([]byte, 2*mb)); err != nil {
		t.Fatal(err)
	}
	settle(t, func() bool { return stored(t, s) == 2*mb })
	if got := s.Spare(); got != 4*mb {
		t.Fatalf("spare with 2 MB written of 6 held = %d", got)
	}
	// b, sending with no size, gets what is left a step at a time, and is
	// stopped where the room ends, its bytes gone.
	b, err := s.Hold("b", -1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := b.Save(bytes.NewReader(make([]byte, 5*mb)), 1<<40); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("5 MB with 4 MB left = %v", err)
	}
	b.Release()
	if got := s.Spare(); got != 4*mb {
		t.Fatalf("spare after b was refused = %d", got)
	}
	// 3 MB fits beside a, and a finishes.
	if _, size, _, err := s.Save(bytes.NewReader(make([]byte, 3*mb)), 1<<40); err != nil || size != 3*mb {
		t.Fatalf("3 MB with 4 MB left = %d %v", size, err)
	}
	if _, err := pw.Write(make([]byte, 4*mb)); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	a.Release()
	if got, used := s.Spare(), stored(t, s); got != 1*mb || used != 9*mb {
		t.Fatalf("spare %d with %d stored, want 1 MB with 9 MB", got, used)
	}
}

// A save gives back its room however it ends: kept, too large, cut off
// by its sender, or by a panic.
func TestHoldsAreGivenBack(t *testing.T) {
	const mb = 1 << 20
	s := nearlyFull(t, 10*mb)
	if _, _, _, err := s.Save(strings.NewReader("hello"), 100); err != nil {
		t.Fatal(err)
	}
	if got := s.Spare(); got != 10*mb-5 {
		t.Fatalf("after a kept save, spare = %d", got)
	}
	if _, _, _, err := s.Save(bytes.NewReader(make([]byte, 101)), 100); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("too large = %v", err)
	}
	cut := io.MultiReader(bytes.NewReader(make([]byte, mb)), &failing{})
	if _, _, _, err := s.Save(cut, 1<<40); err == nil {
		t.Fatal("a save cut off was kept")
	}
	func() {
		defer func() { _ = recover() }()
		_, _, _, _ = s.Save(io.MultiReader(bytes.NewReader(make([]byte, mb)), &failing{panics: true}), 1<<40)
		t.Error("no panic")
	}()
	// The panic's half-written file is the sweep's; its room is back.
	if got := s.Spare(); got != 10*mb-stored(t, s) || s.held != 0 || len(s.heldBy) != 0 {
		t.Fatalf("spare %d with %d stored, %d still held", got, stored(t, s), s.held)
	}
	h, err := s.Hold("a", 4*mb)
	if err != nil {
		t.Fatal(err)
	}
	h.Release()
	h.Release()
	if s.held != 0 || len(s.heldBy) != 0 {
		t.Fatalf("released twice, %d held %v", s.held, s.heldBy)
	}
}

type failing struct{ panics bool }

func (f *failing) Read([]byte) (int, error) {
	if f.panics {
		panic("the save broke")
	}
	return 0, errors.New("the sender went away")
}

// One person's holds may take half the room there is without them; past
// that they get a step and grow as their bytes come, so others still fit.
func TestOnePersonHoldsHalf(t *testing.T) {
	const mb = 1 << 20
	s := nearlyFull(t, 100*mb)
	a, err := s.Hold("a", 40*mb)
	if err != nil {
		t.Fatal(err)
	}
	// 40 + 30 is past half of 100: a step, not 30 MB.
	a2, err := s.Hold("a", 30*mb)
	if err != nil || a2.left != step {
		t.Fatalf("a's second = %v, holding %d", err, a2.left)
	}
	b, err := s.Hold("b", 20*mb)
	if err != nil || b.left != 20*mb {
		t.Fatalf("b beside a = %v", err)
	}
	// The server's own work is no one's.
	server, err := s.Hold("", 2*mb)
	if err != nil || server.left != 2*mb {
		t.Fatalf("the server's = %v", err)
	}
	for _, h := range []*Hold{a, a2, b, server} {
		h.Release()
	}
	if s.held != 0 || len(s.heldBy) != 0 {
		t.Fatalf("%d still held: %v", s.held, s.heldBy)
	}
}

// A disk whose free space cannot be read is no limit, as before.
func TestUnreadableDiskIsNoLimit(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.SetFree(func() (uint64, error) { return 0, errors.New("no statfs here") })
	if got := s.Spare(); got != 1<<62 {
		t.Fatalf("spare = %d", got)
	}
	if err := s.Room(); err != nil {
		t.Fatalf("room = %v", err)
	}
	h, err := s.Hold("a", 1<<50)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Release()
	if _, size, _, err := s.Save(bytes.NewReader(make([]byte, 2*step)), 1<<40); err != nil || size != 2*step {
		t.Fatalf("save = %d %v", size, err)
	}
}

func TestRemove(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key, _, _, err := s.Save(strings.NewReader("refused"), 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(key); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open after remove = %v", err)
	}
	if err := s.Remove(key); err != nil {
		t.Fatalf("removing what is gone = %v", err)
	}
	if err := s.Remove("../x"); err == nil {
		t.Fatal("a key must not reach outside the store")
	}
}
