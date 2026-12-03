package httpapi

import (
	"net/http"
	"sync"
)

// uploading bounds how many uploads each person has under way at once,
// apart from how many they start an hour: each holds room on the disk
// while its bytes come (files.Hold), and many sent slowly together would
// hold it from everyone else. One past the bound is answered at once, as
// the hourly limit answers, rather than kept waiting.
type uploading struct {
	mu   sync.Mutex
	busy map[string]int
	most int
}

func newUploading(most int) *uploading {
	return &uploading{busy: map[string]int{}, most: most}
}

// uploadTurn takes one of userID's uploads under way, or answers the
// request and gives false. The caller runs the returned function when the
// upload's bytes are read.
func (h *handlers) uploadTurn(w http.ResponseWriter, userID string) (done func(), ok bool) {
	u := h.uploading
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.busy[userID] >= u.most {
		w.Header().Set("Retry-After", "5")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many files uploading at once. Wait for some to finish, then try again.")
		return nil, false
	}
	u.busy[userID]++
	return func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.busy[userID]--; u.busy[userID] <= 0 {
			delete(u.busy, userID)
		}
	}, true
}
