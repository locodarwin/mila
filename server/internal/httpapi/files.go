package httpapi

// Files: uploads to a workspace's Files and a project's, new versions,
// their bytes, Save to Files, and the limits whoever runs the Mila sets.

import (
	"errors"
	"fmt"
	mimelib "mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/files"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// fileInlineTypes are shown in the browser, under a policy that runs and
// loads nothing; everything else downloads. The app reads text, documents
// and PDFs through fetch, whatever the type says.
func fileInline(mime string) bool {
	return inlineTypes[mime] || mime == "application/pdf" ||
		strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/")
}

// sizeWords is a number of bytes as people read it.
func sizeWords(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%d MB", n>>20)
	default:
		return fmt.Sprintf("%d KB", max(1, n>>10))
	}
}

// fileRoom is the most one upload may take: the limit for one file, the
// room left in the workspace's Files, and the disk's room, whichever is
// least; and what to say when it is passed.
func (h *handlers) fileRoom(r *http.Request, workspaceID string) (int64, func() string, error) {
	limits, err := h.sync.FileLimits(r.Context())
	if err != nil {
		return 0, nil, err
	}
	most := h.files.Spare()
	say := func() string { return "The server is almost out of disk space, so it can't take a file this large." }
	if limits.File > 0 && limits.File <= most {
		most = limits.File
		say = func() string { return "Files can be at most " + sizeWords(limits.File) + " here." }
	}
	if limits.Workspace > 0 {
		used, err := h.sync.FilesUsed(r.Context(), workspaceID)
		if err != nil {
			return 0, nil, err
		}
		if left := max(0, limits.Workspace-used); left < most {
			most = left
			say = func() string {
				return "This workspace's files would be over their " + sizeWords(limits.Workspace) + " limit. Delete some files, or old versions, first."
			}
		}
	}
	return most, say, nil
}

// readUpload reads a multipart upload's fields up to its file, lets check
// refuse before any bytes are kept, and saves the file within the room.
// It answers the request itself when it fails, returning ok false.
func (h *handlers) readUpload(w http.ResponseWriter, r *http.Request, userID, workspaceID string, check func(fields map[string]string) error) (fields map[string]string, key, name, mime string, size int64, ok bool) {
	if !h.fileUploadLimit.Allow(userID) {
		w.Header().Set("Retry-After", "120")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many files uploaded. Try again later.")
		return
	}
	done, turn := h.uploadTurn(w, userID)
	if !turn {
		return
	}
	defer done()
	if err := h.files.Room(); err != nil {
		h.fail(w, r, err)
		return
	}
	most, say, err := h.fileRoom(r, workspaceID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, most+1<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "Send the file as multipart/form-data in a field named file.")
		return
	}
	fields = map[string]string{}
	for {
		part, err := reader.NextPart()
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "No file was sent.")
			return
		}
		if part.FormName() != "file" {
			var b strings.Builder
			buf := make([]byte, 4096)
			for b.Len() <= 4096 {
				n, err := part.Read(buf)
				b.Write(buf[:n])
				if err != nil {
					break
				}
			}
			fields[part.FormName()] = b.String()
			continue
		}
		if err := check(fields); err != nil {
			h.fail(w, r, err)
			return
		}
		// A request longer than the room and its form's allowance holds
		// a file past it: refused now rather than once the room is held
		// and filled.
		if most <= 0 || r.ContentLength > most+1<<20 {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", say())
			return
		}
		hold, err := h.files.Hold(userID, heldFor(r, most))
		if err != nil {
			h.fail(w, r, err)
			return
		}
		defer hold.Release()
		k, n, head, err := hold.Save(part, most)
		if errors.Is(err, files.ErrTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", say())
			return
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		name := cleanFilename(part.FileName())
		return fields, k, name, typeOf(part.Header.Get("Content-Type"), head, name), n, true
	}
}

// heldFor is the room to hold for an upload's file of at most most bytes:
// what the request says it sends, when it says, or -1 for not known.
func heldFor(r *http.Request, most int64) int64 {
	if r.ContentLength < 0 {
		return -1
	}
	return min(r.ContentLength, most)
}

// uploadFailed answers an upload whose rows could not be made, and removes
// the bytes saved under key when the rows were refused. Any other failure
// may have come after they were written, so its bytes are left for the
// sweep, which keeps those a row names.
func (h *handlers) uploadFailed(w http.ResponseWriter, r *http.Request, key string, err error) {
	h.dropRefused(key, err)
	switch {
	case errors.Is(err, syncer.ErrOverLimit):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "This workspace's files are at their limit. Delete some files, or old versions, first.")
	case errors.Is(err, syncer.ErrFileTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "That file is larger than this Mila takes for one file.")
	default:
		h.fail(w, r, err)
	}
}

// dropRefused removes the bytes saved under key at once when err refused
// their row (a limit, a permission, an op not taken), which is decided
// before or inside its transaction, so no row names them.
func (h *handlers) dropRefused(key string, err error) {
	if key == "" || !errors.Is(err, syncer.ErrOverLimit) && !errors.Is(err, syncer.ErrFileTooLarge) && apperr.KindOf(err) == 0 {
		return
	}
	h.dropUpload(key)
}

// dropUpload removes an upload's bytes that no row names.
func (h *handlers) dropUpload(key string) {
	if err := h.files.Remove(key); err != nil {
		h.log.Warn("remove an upload's bytes", "err", err)
	}
}

// splitPath is an upload's path as folders and a name, each cleaned as a
// file's name is; empty parts and "." go, and ".." is refused.
func splitPath(p string) ([]string, string, error) {
	var parts []string
	for _, part := range strings.Split(strings.ReplaceAll(p, "\\", "/"), "/") {
		part = strings.TrimSpace(part)
		switch part {
		case "", ".":
			continue
		case "..":
			return nil, "", apperr.New(apperr.Invalid, "A path cannot go up a folder.")
		}
		parts = append(parts, files.CleanName(part))
	}
	if len(parts) == 0 {
		return nil, "", nil
	}
	if len(parts) > 20 {
		return nil, "", apperr.New(apperr.Invalid, "A path goes 20 folders deep at most.")
	}
	return parts[:len(parts)-1], parts[len(parts)-1], nil
}

func (h *handlers) UploadFile(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	var dirs []string
	var named string
	fields, key, name, mime, size, ok := h.readUpload(w, r, a.User.ID, workspaceID, func(f map[string]string) error {
		var err error
		if dirs, named, err = splitPath(f["path"]); err != nil {
			return err
		}
		return h.sync.CanAddFile(r.Context(), a.User.ID, workspaceID, f["project_id"], f["folder_id"])
	})
	if !ok {
		return
	}
	if named != "" {
		name = named
	}
	limits, err := h.sync.FileLimits(r.Context())
	if err != nil {
		h.dropUpload(key)
		h.fail(w, r, err)
		return
	}
	out, err := h.sync.CreateFile(r.Context(), a.User.ID, workspaceID, syncer.NewFile{
		ProjectID: fields["project_id"], FolderID: fields["folder_id"], Dirs: dirs, Name: name,
		Mime: mime, StorageKey: key, Size: size,
	}, limits)
	if err != nil {
		h.uploadFailed(w, r, key, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) UploadFileVersion(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, fileID api.FileId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	fields, key, _, mime, size, ok := h.readUpload(w, r, a.User.ID, workspaceID, func(map[string]string) error {
		return h.sync.CanAddVersion(r.Context(), a.User.ID, workspaceID, fileID)
	})
	if !ok {
		return
	}
	limits, err := h.sync.FileLimits(r.Context())
	if err != nil {
		h.dropUpload(key)
		h.fail(w, r, err)
		return
	}
	// check_in, sent before the file, ends the uploader's check-out with it.
	checkIn := fields["check_in"] == "true"
	out, err := h.sync.AddFileVersion(r.Context(), a.User.ID, workspaceID, fileID, mime, key, size, limits, checkIn)
	if err != nil {
		h.uploadFailed(w, r, key, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// typeOf is a file's type as sent when it says one, else as its name says,
// else as its bytes look: a document a browser sent as bytes still opens
// in its viewer.
func typeOf(declared string, head []byte, name string) string {
	if t, _, err := mimelib.ParseMediaType(declared); err == nil && t != "application/octet-stream" && len(t) <= 255 {
		return t
	}
	if t := mimelib.TypeByExtension(strings.ToLower(path.Ext(name))); t != "" {
		if base, _, err := mimelib.ParseMediaType(t); err == nil && len(base) <= 255 {
			return base
		}
	}
	return mediaType("", head)
}

func (h *handlers) DownloadFileVersion(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId, versionID api.FileVersionId, params api.DownloadFileVersionParams) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	row, name, err := h.sync.FileVersion(r.Context(), a.User.ID, workspaceID, versionID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f, err := h.files.Open(row.Fields["storage_key"].(string))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	mime, _ := row.Fields["mime"].(string)
	hdr := w.Header()
	if mime == "image/svg+xml" {
		hdr.Set("Content-Security-Policy", svgCSP)
	} else {
		hdr.Set("Content-Security-Policy", fileCSP)
	}
	// A version's bytes never change under its ID.
	hdr.Set("Cache-Control", "private, max-age=86400")
	disposition := "attachment"
	if fileInline(mime) && (params.Download == nil || !*params.Download) {
		disposition = "inline"
		hdr.Set("Content-Type", mime)
	} else {
		hdr.Set("Content-Type", "application/octet-stream")
	}
	hdr.Set("Content-Disposition", mimelib.FormatMediaType(disposition, map[string]string{"filename": name}))
	http.ServeContent(w, r, "", time.Time{}, f)
}

func (h *handlers) SaveToFiles(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	var body api.SaveToFilesJSONRequestBody
	if !h.decode(w, r, &body) {
		return
	}
	limits, err := h.sync.FileLimits(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	out, err := h.sync.SaveToFiles(r.Context(), a.User.ID, workspaceID, body.AttachmentId, str(body.ProjectId), str(body.FolderId), limits)
	if err != nil {
		h.uploadFailed(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) GetFilesUsage(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if _, err := h.sync.Rows(r.Context(), a.User.ID, workspaceID); err != nil {
		h.fail(w, r, err) // not a member
		return
	}
	limits, err := h.sync.FileLimits(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	used, err := h.sync.FilesUsed(r.Context(), workspaceID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.FilesUsage{Used: used, WorkspaceLimit: limits.Workspace, FileLimit: limits.File})
}

func (h *handlers) GetFileLimits(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if err := h.acc.InstanceAccess(r.Context(), a.User.ID, authz.LimitFiles); err != nil {
		h.fail(w, r, err)
		return
	}
	limits, err := h.sync.FileLimits(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.FileLimits{Workspace: limits.Workspace, File: limits.File})
}

func (h *handlers) SetFileLimits(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if err := h.acc.InstanceAccess(r.Context(), a.User.ID, authz.LimitFiles); err != nil {
		h.fail(w, r, err)
		return
	}
	var body api.FileLimits
	if !h.decode(w, r, &body) {
		return
	}
	if body.Workspace < 0 || body.File < 0 {
		writeError(w, http.StatusBadRequest, "invalid", "A limit is 0 (none) or more bytes.")
		return
	}
	if err := h.sync.SetFileLimits(r.Context(), syncer.Limits{Workspace: body.Workspace, File: body.File}); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, body)
}
