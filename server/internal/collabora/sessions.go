package collabora

import (
	"slices"
	"sync"
	"time"
)

// SessionIdle is how long an editor counts as open with nothing heard from
// it: the app says it is still open every minute (KeepOpen), and
// Collabora's own calls count too.
const SessionIdle = 5 * time.Minute

// Sessions are the editors open on each file that can save, as the access
// tokens that can save show them: one counts from when its token is given
// until the app says the editor closed, its token expires, or nothing has
// been heard from it for SessionIdle. A check-out of a file open here is
// refused while one is, since the check-out would refuse the editor's
// saves and the work in them.
//
// It is kept in memory alone, as Autosaves is: after a restart, editors
// still open count again with the app's next word or Collabora's next
// call. Several Mila servers behind one address would need it in the
// database.
type Sessions struct {
	mu   sync.Mutex
	open map[string]map[string]session // by file ID, then by token
	now  func() time.Time
}

type session struct {
	user          string
	seen, expires time.Time
	// closed is an editor the app said closed, kept a while so that a
	// call from Collabora after it (the save it makes on closing) doesn't
	// count it open again.
	closed bool
}

// NewSessions is a record with no editor open.
func NewSessions() *Sessions {
	return &Sessions{open: map[string]map[string]session{}, now: time.Now}
}

// Seen notes that the editor holding raw, a token that can save, is open:
// it was just given, or the app or Collabora used it.
func (s *Sessions) Seen(raw string, t Token) {
	if !t.Write {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	// Editors gone quiet anywhere go now, so none is kept for long.
	for file := range s.open {
		s.lapse(file, now)
	}
	byToken := s.open[t.File]
	if byToken[raw].closed {
		return
	}
	if byToken == nil {
		byToken = map[string]session{}
		s.open[t.File] = byToken
	}
	byToken[raw] = session{user: t.User, seen: now, expires: t.Expires}
}

// Closed counts the editor holding raw closed: the app says so.
func (s *Sessions) Closed(raw string, t Token) {
	s.mu.Lock()
	defer s.mu.Unlock()
	byToken := s.open[t.File]
	if byToken == nil {
		byToken = map[string]session{}
		s.open[t.File] = byToken
	}
	byToken[raw] = session{user: t.User, seen: s.now(), expires: t.Expires, closed: true}
}

// OpenBy lists who has a file open in an editor that can save, each once,
// in the order of their IDs; nobody when none is open.
func (s *Sessions) OpenBy(fileID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lapse(fileID, s.now())
	var users []string
	for _, e := range s.open[fileID] {
		if !e.closed && !slices.Contains(users, e.user) {
			users = append(users, e.user)
		}
	}
	slices.Sort(users)
	return users
}

// lapse forgets a file's editors not heard from for SessionIdle, or whose
// tokens have expired.
func (s *Sessions) lapse(fileID string, now time.Time) {
	for raw, e := range s.open[fileID] {
		if now.Sub(e.seen) >= SessionIdle || !now.Before(e.expires) {
			delete(s.open[fileID], raw)
		}
	}
	if len(s.open[fileID]) == 0 {
		delete(s.open, fileID)
	}
}
