package httpapi

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/files"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
	"github.com/locodarwin/mila/server/internal/linkimage"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// An image put in a page or notes by its link is fetched once, here, and
// kept as an attachment, so pages only ever load images from Mila itself.

func (h *handlers) FetchLinkedImage(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, taskID api.TaskId) {
	a := h.requireUser(w, r)
	var body api.LinkedImage
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	if err := h.sync.CanEditTask(r.Context(), a.User.ID, workspaceID, taskID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.fetchImage(w, r, a.User.ID, workspaceID, body.Url, syncer.NewAttachment{TaskID: taskID})
}

func (h *handlers) FetchPageLinkedImage(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, pageID api.PageId) {
	a := h.requireUser(w, r)
	var body api.LinkedImage
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	if err := h.sync.CanEditPage(r.Context(), a.User.ID, workspaceID, pageID); err != nil {
		h.fail(w, r, err)
		return
	}
	h.fetchImage(w, r, a.User.ID, workspaceID, body.Url, syncer.NewAttachment{PageID: pageID})
}

// fetchImage fetches the image at address into the files store and adds it
// to the task or page, as an upload of it would.
func (h *handlers) fetchImage(w http.ResponseWriter, r *http.Request, userID, workspaceID, address string, to syncer.NewAttachment) {
	if !h.linkImageLimit.Allow(userID) {
		w.Header().Set("Retry-After", "120")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many images fetched. Try again later.")
		return
	}
	done, ok := h.uploadTurn(w, userID)
	if !ok {
		return
	}
	defer done()
	if err := h.files.Room(); err != nil {
		h.fail(w, r, err)
		return
	}
	img, cancel, err := h.linkImages.Fetch(r.Context(), address)
	if err != nil {
		h.linkImageFailed(w, r, err)
		return
	}
	defer cancel()
	defer func() { _ = img.Body.Close() }()
	hold, err := h.files.Hold(userID, -1)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer hold.Release()
	key, size, _, err := hold.Save(img.Body, MaxUpload)
	if errors.Is(err, files.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "The image is larger than 25 MB.")
		return
	}
	if err != nil {
		h.linkImageFailed(w, r, err)
		return
	}
	to.ID, to.Filename, to.Mime, to.StorageKey, to.Size = uuid.NewString(), img.Name, img.Mime, key, size
	row, err := h.sync.CreateAttachment(r.Context(), userID, workspaceID, to)
	if err != nil {
		h.dropRefused(key, err)
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, row)
}

// linkImageFailed answers a fetch that failed, in words for people.
func (h *handlers) linkImageFailed(w http.ResponseWriter, r *http.Request, err error) {
	var e *linkimage.Error
	switch {
	case errors.As(err, &e) && e.Code == "invalid":
		writeError(w, http.StatusBadRequest, "invalid", e.Message)
	case errors.As(err, &e):
		writeError(w, http.StatusUnprocessableEntity, e.Code, e.Message)
	case r.Context().Err() != nil:
		h.fail(w, r, err)
	default:
		// The site stopped sending, or took too long: said no more precisely.
		writeError(w, http.StatusUnprocessableEntity, "unfetchable", "Mila couldn't fetch an image from that address.")
	}
}
