package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	mimelib "mime"
	"net/http"
	"strconv"

	"slices"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/httpapi/api"
	"github.com/locodarwin/mila/server/internal/ownership"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// Settings, Import and export (exports, imports) and Profile (deleting an account).

func exportJSON(e ownership.Export) api.Export {
	out := api.Export{
		Id: e.ID, WorkspaceId: e.WorkspaceID, WorkspaceName: e.WorkspaceName, Format: api.ExportFormat(e.Format),
		Status: api.JobStatus(e.Status), FileName: e.FileName, Size: e.Size, CreatedAt: e.CreatedAt, ExpiresAt: e.ExpiresAt,
	}
	if e.Error.Valid {
		out.Error = &e.Error.String
	}
	if e.FinishedAt.Valid {
		out.FinishedAt = &e.FinishedAt.Time
	}
	return out
}

func importJSON(i ownership.Import) api.Import {
	out := api.Import{Id: i.ID, FileName: i.FileName, KeepIds: i.KeepIds, Status: api.JobStatus(i.Status), CreatedAt: i.CreatedAt}
	if i.Status == "ready" && i.WorkspaceID.Valid {
		out.WorkspaceId, out.WorkspaceName = &i.WorkspaceID.String, &i.WorkspaceName
	}
	var rep api.ImportReport
	if i.FinishedAt.Valid && json.Unmarshal([]byte(i.Report), &rep) == nil && rep.Restored != nil {
		out.Report = &rep
	}
	if i.Error.Valid {
		out.Error = &i.Error.String
	}
	if i.FinishedAt.Valid {
		out.FinishedAt = &i.FinishedAt.Time
	}
	return out
}

func (h *handlers) StartExport(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	var body api.StartExportJSONBody
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	if !h.exportLimit.Allow(a.User.ID) {
		w.Header().Set("Retry-After", "360")
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many exports started. Try again later.")
		return
	}
	e, err := h.data.StartExport(r.Context(), a.User.ID, workspaceID, string(body.Format))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, exportJSON(e))
}

func (h *handlers) ListExports(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.data.Exports(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]api.Export, len(list))
	for i, e := range list {
		out[i] = exportJSON(e)
	}
	// A token for chosen workspaces sees those ones'.
	out = slices.DeleteFunc(out, func(e api.Export) bool { return !a.Reaches(e.WorkspaceId) })
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) DownloadExport(w http.ResponseWriter, r *http.Request, exportID api.ExportId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	f, e, err := h.data.OpenExport(r.Context(), a.User.ID, exportID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer func() { _ = f.Close() }()
	if !a.Reaches(e.WorkspaceID) {
		writeError(w, http.StatusNotFound, "not_found", "No such export.")
		return
	}
	hdr := w.Header()
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hdr.Set("Cache-Control", "private, no-store")
	hdr.Set("Content-Type", "application/zip")
	hdr.Set("Content-Disposition", mimelib.FormatMediaType("attachment", map[string]string{"filename": e.FileName}))
	http.ServeContent(w, r, "", e.CreatedAt, f)
}

func (h *handlers) DeleteExport(w http.ResponseWriter, r *http.Request, exportID api.ExportId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	if err := h.data.DeleteExport(r.Context(), a.User.ID, exportID); err != nil {
		h.fail(w, r, err)
		return
	}
	noContent(w)
}

func (h *handlers) ListImports(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.data.Imports(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]api.Import, len(list))
	for i, im := range list {
		out[i] = importJSON(im)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) StartImport(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	limit := h.data.ImportMax()
	r.Body = http.MaxBytesReader(w, r.Body, limit+1<<20)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "Send the export as multipart/form-data in a field named file.")
		return
	}
	keep, name := false, ""
	for {
		part, err := reader.NextPart()
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid", "No file was sent.")
			return
		}
		switch part.FormName() {
		case "ids":
			b, _ := io.ReadAll(io.LimitReader(part, 16))
			switch string(b) {
			case string(api.StartImportMultipartBodyIdsKeep):
				keep = true
			case string(api.StartImportMultipartBodyIdsFresh):
			default:
				writeError(w, http.StatusBadRequest, "invalid", "ids must be keep or fresh.")
				return
			}
			continue
		case "name":
			b, _ := io.ReadAll(io.LimitReader(part, 1024))
			name = string(b)
			continue
		case "file":
		default:
			continue
		}
		im, err := h.data.StartImportAs(r.Context(), a.User.ID, part, cleanFilename(part.FileName()), keep, name)
		var tooBig *http.MaxBytesError
		if errors.Is(err, ownership.ErrTooLarge) || errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large",
				"That file is larger than this instance imports ("+mib(limit)+"). An admin can raise MILA_IMPORT_MAX_MB.")
			return
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, importJSON(im))
		return
	}
}

func (h *handlers) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.DeleteAccountJSONBody
	if a == nil || !h.requireRecentSignIn(w, r, a) || !h.decode(w, r, &body) {
		return
	}
	if err := h.acc.DeleteAccount(r.Context(), a.User.ID, body.Email); err != nil {
		h.fail(w, r, err)
		return
	}
	h.clearSessionCookie(w)
	clearSiteCache(w)
	noContent(w)
}

func (h *handlers) ListWorkspacePeople(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.acc.People(r.Context(), a.User.ID, workspaceID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]api.WorkspacePerson, len(list))
	for i, p := range list {
		out[i] = api.WorkspacePerson{
			UserId: p.ID, Name: p.Name, Avatar: avatarPath(p.Avatar), Guest: p.Guest,
			Projects: append([]string{}, p.Projects...),
		}
		if p.Bot {
			bot := true
			out[i].Bot = &bot
			if p.Owner != "" {
				owner := p.Owner
				out[i].Owner = &owner
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) ListFormerMembers(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.acc.FormerMembers(r.Context(), a.User.ID, workspaceID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]api.FormerMember, len(list))
	for i, m := range list {
		out[i] = api.FormerMember{UserId: m.ID, Name: m.Name, Deleted: m.DeletedAt.Valid}
		if m.Kind == accounts.KindBot {
			bot := true
			out[i].Bot = &bot
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) GetThemeUse(w http.ResponseWriter, r *http.Request, workspaceID api.WorkspaceId) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	counts, err := h.acc.ThemeUse(r.Context(), a.User.ID, workspaceID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, api.ThemeUse{Counts: counts})
}

func mib(n int64) string { return strconv.FormatInt(n>>20, 10) + " MB" }

func copyRequest(b api.CopyRequest) syncer.CopyRequest {
	list := func(p *[]string) []string {
		if p == nil {
			return nil
		}
		return *p
	}
	yes := func(p *bool) bool { return p != nil && *p }
	req := syncer.CopyRequest{From: b.From, To: b.To, Everything: yes(b.Everything), Inbox: yes(b.Inbox), Wiki: yes(b.Wiki),
		Projects: list(b.Projects), Tasks: list(b.Tasks), Pages: list(b.Pages), Move: yes(b.Move)}
	if b.Into != nil {
		req.Into = *b.Into
	}
	return req
}

func copyReportJSON(r syncer.CopyReport) api.CopyReport {
	return api.CopyReport{Copied: r.Copied, Left: r.Left, Credited: r.Credited, Joined: r.Joined, Made: r.Made,
		Views: r.Views, Automations: r.Automations, Moved: r.Moved}
}

func copyJSON(c ownership.Copy) api.Copy {
	var req syncer.CopyRequest
	_ = json.Unmarshal([]byte(c.Request), &req)
	body := api.CopyRequest{From: req.From, To: req.To, Everything: &req.Everything, Inbox: &req.Inbox, Wiki: &req.Wiki,
		Projects: &req.Projects, Tasks: &req.Tasks, Pages: &req.Pages, Into: &req.Into, Move: &req.Move}
	out := api.Copy{Id: c.ID, FromName: c.FromNow, ToName: c.ToNow, Request: body, Status: api.JobStatus(c.Status), CreatedAt: c.CreatedAt}
	if c.FromWorkspaceID.Valid {
		out.FromWorkspaceId = &c.FromWorkspaceID.String
	}
	if c.ToWorkspaceID.Valid {
		out.ToWorkspaceId = &c.ToWorkspaceID.String
	}
	var rep syncer.CopyReport
	if c.FinishedAt.Valid && json.Unmarshal([]byte(c.Report), &rep) == nil && rep.Copied != nil {
		r := copyReportJSON(rep)
		out.Report = &r
	}
	if c.Error.Valid {
		out.Error = &c.Error.String
	}
	if c.FinishedAt.Valid {
		out.FinishedAt = &c.FinishedAt.Time
	}
	return out
}

func (h *handlers) StartCopy(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	var body api.CopyRequest
	if a == nil || !h.decode(w, r, &body) {
		return
	}
	req := copyRequest(body)
	if body.Check != nil && *body.Check {
		rep, err := h.data.CheckCopy(r.Context(), a.User.ID, req)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, copyReportJSON(rep))
		return
	}
	c, err := h.data.StartCopy(r.Context(), a.User.ID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, copyJSON(c))
}

func (h *handlers) ListCopies(w http.ResponseWriter, r *http.Request) {
	a := h.requireUser(w, r)
	if a == nil {
		return
	}
	list, err := h.data.Copies(r.Context(), a.User.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]api.Copy, len(list))
	for i, c := range list {
		out[i] = copyJSON(c)
	}
	writeJSON(w, http.StatusOK, out)
}
