package collabora

import (
	"slices"
	"testing"
	"time"
)

func TestSessions(t *testing.T) {
	now := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	s := NewSessions()
	s.now = func() time.Time { return now }
	token := func(user, file string, write bool) Token {
		return Token{User: user, Session: "s-" + user, Workspace: "w", File: file, Write: write, Expires: now.Add(TokenLife)}
	}
	open := func(file string, want ...string) {
		t.Helper()
		if got := s.OpenBy(file); !slices.Equal(got, want) {
			t.Fatalf("open on %s = %v, want %v", file, got, want)
		}
	}

	// Only editors that can save count, each person once.
	ann, bob := token("ann", "f", true), token("bob", "f", true)
	s.Seen("ann-1", ann)
	s.Seen("ann-2", ann)
	s.Seen("bob-1", bob)
	s.Seen("cy-1", token("cy", "f", false))
	open("f", "ann", "bob")
	open("g")

	// Closing one of two leaves the other; a call after closing (the save
	// Collabora makes on closing) doesn't open it again.
	s.Closed("ann-1", ann)
	s.Seen("ann-1", ann)
	open("f", "ann", "bob")
	s.Closed("ann-2", ann)
	open("f", "bob")

	// Not heard from for SessionIdle, an editor counts as closed; heard
	// from, it stays open.
	now = now.Add(SessionIdle - time.Second)
	s.Seen("bob-1", bob)
	now = now.Add(SessionIdle - time.Second)
	open("f", "bob")
	now = now.Add(time.Second)
	open("f")
	if len(s.open) != 0 {
		t.Fatalf("kept after lapsing: %v", s.open)
	}

	// An expired token counts as closed, however recently heard from.
	short := token("dee", "h", true)
	short.Expires = now.Add(time.Minute)
	s.Seen("dee-1", short)
	open("h", "dee")
	now = now.Add(time.Minute)
	s.Seen("dee-1", short)
	open("h")

	// Editors gone quiet on other files go when any is seen.
	s.Seen("eve-1", token("eve", "i", true))
	now = now.Add(SessionIdle)
	s.Seen("fay-1", token("fay", "j", true))
	if _, ok := s.open["i"]; ok {
		t.Fatalf("a quiet editor on another file was kept: %v", s.open)
	}
}
