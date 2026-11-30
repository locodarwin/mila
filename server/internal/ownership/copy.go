package ownership

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/jobs"
	"github.com/locodarwin/mila/server/internal/notify"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

const jobCopy = jobs.SlowLane + "copy"

// Copy is one copy between workspaces as its owner sees it.
type Copy = sqlitedb.ListCopiesRow

// CheckCopy says what a copy would bring, writing nothing.
func (s *Service) CheckCopy(ctx context.Context, userID string, req syncer.CopyRequest) (syncer.CopyReport, error) {
	return s.sync.Copy(ctx, userID, req, uuid.NewString(), true)
}

// StartCopy checks a copy and queues it. One runs at a time per person.
func (s *Service) StartCopy(ctx context.Context, userID string, req syncer.CopyRequest) (Copy, error) {
	n, err := s.st.CountUnfinishedCopies(ctx, userID)
	if err != nil {
		return Copy{}, err
	}
	if n > 0 {
		return Copy{}, apperr.New(apperr.Conflict, "A copy is on its way already. Wait for it to finish.")
	}
	// Refused now, rather than in the background, if it cannot be done.
	if _, err := s.sync.Copy(ctx, userID, req, uuid.NewString(), true); err != nil {
		return Copy{}, err
	}
	from, err := s.st.GetWorkspace(ctx, req.From)
	if err != nil {
		return Copy{}, err
	}
	to, err := s.st.GetWorkspace(ctx, req.To)
	if err != nil {
		return Copy{}, err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return Copy{}, err
	}
	now := s.now()
	c := Copy{ID: uuid.Must(uuid.NewV7()).String(), UserID: userID,
		FromWorkspaceID: sql.NullString{String: req.From, Valid: true}, ToWorkspaceID: sql.NullString{String: req.To, Valid: true},
		FromName: from.Name, ToName: to.Name, FromNow: from.Name, ToNow: to.Name, Request: string(raw), Status: "queued", Report: "{}", CreatedAt: now}
	err = s.st.InTx(ctx, func(q store.Queries) error {
		if err := q.InsertCopy(ctx, sqlitedb.InsertCopyParams{ID: c.ID, UserID: userID, FromWorkspaceID: c.FromWorkspaceID,
			ToWorkspaceID: c.ToWorkspaceID, FromName: c.FromName, ToName: c.ToName, Request: c.Request, Now: now}); err != nil {
			return err
		}
		return jobs.Enqueue(ctx, q, jobCopy, ref{ID: c.ID}, now, now)
	})
	if err != nil {
		return Copy{}, err
	}
	s.jobs.Wake()
	return c, nil
}

// Copies lists the user's copies, newest first.
func (s *Service) Copies(ctx context.Context, userID string) ([]Copy, error) {
	return s.st.ListCopies(ctx, userID)
}

// handleCopy runs a queued copy. Its rows' IDs are made from the copy's
// own, so a copy the server stopped under, run again, finishes what it
// started rather than making anything twice.
func (s *Service) handleCopy(ctx context.Context, payload []byte) error {
	var r ref
	if err := json.Unmarshal(payload, &r); err != nil {
		return err
	}
	c, err := s.st.GetCopy(ctx, r.ID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && c.Status != "queued" && c.Status != "running") {
		return nil
	}
	if err != nil {
		return err
	}
	var req syncer.CopyRequest
	if err := json.Unmarshal([]byte(c.Request), &req); err != nil {
		return err
	}
	if err := s.st.StartCopy(ctx, c.ID); err != nil {
		return err
	}
	rep, err := s.sync.Copy(ctx, c.UserID, req, c.ID, false)
	if err != nil && ctx.Err() != nil {
		if qerr := s.st.RequeueCopy(context.WithoutCancel(ctx), c.ID); qerr != nil {
			s.log.Warn("queue a copy again", "copy", c.ID, "err", qerr)
		}
		return ctx.Err()
	}
	raw, _ := json.Marshal(rep)
	now := sql.NullTime{Time: s.now(), Valid: true}
	if err != nil {
		if apperr.KindOf(err) == 0 {
			s.log.Error("copy failed", "copy", c.ID, "err", err)
		}
		return s.st.FailCopy(ctx, sqlitedb.FailCopyParams{ID: c.ID, Report: string(raw), Now: now,
			Error: sql.NullString{String: message(err, "The copy failed on the server. Try again, or tell your admin."), Valid: true}})
	}
	if err := s.st.FinishCopy(ctx, sqlitedb.FinishCopyParams{ID: c.ID, Report: string(raw), Now: now}); err != nil {
		return err
	}
	tasks, pages := rep.Copied["task"], rep.Copied["page"]
	body := fmt.Sprintf("%d %s and %d %s came across.", tasks, plural(tasks, "task", "tasks"), pages, plural(pages, "page", "pages"))
	if req.Move {
		body += " The originals are in the trash of " + c.FromName + "."
	}
	if left := sum(rep.Left); left > 0 {
		body += fmt.Sprintf(" %d %s left out; Settings, Import and export, says why.", left, plural(left, "thing was", "things were"))
	}
	if err := s.tell.Inform(ctx, c.UserID, req.To, notify.ImportDone, "Copied into "+c.ToName, body); err != nil {
		s.log.Warn("tell about copy", "copy", c.ID, "err", err)
	}
	return nil
}
