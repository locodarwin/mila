package collabora

import (
	"sync"
	"time"
)

// FoldWithin is how recent an autosave must be for the next one by the same
// person to take its place.
const FoldWithin = 10 * time.Minute

// Autosaves remembers the versions Collabora's autosaves made, so that a
// long session leaves one recent autosave rather than one every few
// minutes: when an autosave comes in and the file's current version is an
// autosave the same person made through the editor less than FoldWithin
// before, that version goes once the new one is in. Explicit saves and
// saves on closing are never remembered, so they always stay.
//
// It is kept in memory alone, which is enough for a trial: after a restart
// the first autosave of a session in progress is kept as an ordinary
// version. The per-file locks and the fold records are this process's
// alone, so they hold for one Mila server; several behind one address
// would need them in the database.
type Autosaves struct {
	mu    sync.Mutex
	saves map[string]autosave // by version ID
	files map[string]*fileLock
	now   func() time.Time
}

// fileLock is one file's lock, kept while anyone holds or waits for it.
type fileLock struct {
	mu    sync.Mutex
	users int
}

type autosave struct {
	user string
	at   time.Time
}

// NewAutosaves is an empty record.
func NewAutosaves() *Autosaves {
	return &Autosaves{saves: map[string]autosave{}, files: map[string]*fileLock{}, now: time.Now}
}

// Lock holds a file's saves to one at a time, from the check of what is
// current to the new version made; the func it returns lets go. A file's
// lock is forgotten once nobody holds or waits for it.
func (a *Autosaves) Lock(fileID string) func() {
	a.mu.Lock()
	l, ok := a.files[fileID]
	if !ok {
		l = &fileLock{}
		a.files[fileID] = l
	}
	l.users++
	a.mu.Unlock()
	l.mu.Lock()
	return func() {
		l.mu.Unlock()
		a.mu.Lock()
		if l.users--; l.users == 0 {
			delete(a.files, fileID)
		}
		a.mu.Unlock()
	}
}

// Foldable says whether version, a file's current one, is an autosave
// user made through the editor less than FoldWithin ago.
func (a *Autosaves) Foldable(version, user string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.saves[version]
	return ok && s.user == user && a.now().Sub(s.at) < FoldWithin
}

// Made records an autosave's new version, and forgets a folded one.
func (a *Autosaves) Made(version, user string, folded string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	for id, s := range a.saves {
		if now.Sub(s.at) >= FoldWithin {
			delete(a.saves, id)
		}
	}
	if folded != "" {
		delete(a.saves, folded)
	}
	a.saves[version] = autosave{user: user, at: now}
}
