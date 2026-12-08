package notify

// Check-outs of files (syncer/locks.go): the holder hears when an owner or
// admin releases their check-out, and once when they have had one for
// checkoutDue, in the app only. Neither asks anything of them at once, and
// a check-out never ends by itself, so nothing goes by push or email.

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// kindReleased is a change saying someone else's check-out of a file was
// released: UserID held it, FileID names the file.
const kindReleased = "released"

// checkoutDue is how long a file stays checked out before its holder is
// reminded, once; checkoutPoll is how often that is looked for.
const (
	checkoutDue  = 3 * 24 * time.Hour
	checkoutPoll = 15 * time.Minute
)

// checkoutBatch is the most reminders one look sends; the next look sends
// the rest.
const checkoutBatch = 200

// FilePath is where a file opens in the app: in its project's Files tab,
// or Workspace Files.
func FilePath(f syncer.FileBrief) string {
	q := url.Values{}
	q.Set("file", f.ID)
	q.Set("ws", f.WorkspaceID)
	if f.ProjectID == "" {
		return "/files?" + q.Encode()
	}
	q.Set("tab", "files")
	return "/projects/" + url.PathEscape(f.ProjectID) + "?" + q.Encode()
}

// released tells the holder of a check-out that an owner or admin released it.
func (s *Service) released(ctx context.Context, c change) error {
	f, ok, err := s.tasks.File(ctx, c.FileID)
	if err != nil || !ok || f.Deleted {
		return err
	}
	who := s.nameOf(ctx, c.ActorID)
	err = s.st.InTx(ctx, func(q store.Queries) error {
		return s.informFile(ctx, q, c.UserID, c.ActorID, f,
			who+" released your check-out of "+f.Name,
			"Others can add versions of it now. If you still have changes to it on your computer, check it out again before uploading them.")
	})
	if err == nil {
		s.poke(c.UserID)
	}
	return err
}

// RemindCheckouts tells each person who has had a file checked out for
// checkoutDue, once for that check-out, that they still have it.
func (s *Service) RemindCheckouts(ctx context.Context) error {
	now := s.now()
	due, err := s.tasks.CheckoutsDue(ctx, now.Add(-checkoutDue), checkoutBatch)
	if err != nil {
		return err
	}
	for _, f := range due {
		err := s.st.InTx(ctx, func(q store.Queries) error {
			if err := q.MarkCheckoutReminded(ctx, sqlitedb.MarkCheckoutRemindedParams{FileID: f.ID, Now: now}); err != nil {
				return err
			}
			return s.informFile(ctx, q, f.CheckedOutBy, "", f,
				"You still have "+f.Name+" checked out",
				"Nobody else can add versions of it until you check it in. Check it in when you're done, with your changes or without.")
		})
		if err != nil {
			return err
		}
		s.poke(f.CheckedOutBy)
	}
	return nil
}

// informFile puts a notice about a file in someone's list, in the app only,
// inside the caller's transaction (who then tells their open apps),
// as Inform does: not to a bot, nor from a workspace they set to tell them
// nothing, nor about a file they can no longer see.
func (s *Service) informFile(ctx context.Context, q store.Queries, userID, actorID string, f syncer.FileBrief, title, body string) error {
	prefs, u, err := s.Prefs(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if accounts.IsBot(u) || prefs.Level(f.WorkspaceID) == WorkspaceOff {
		return nil
	}
	if sees, err := s.tasks.SeesProject(ctx, userID, f.WorkspaceID, f.ProjectID); err != nil || !sees {
		return err
	}
	params := sqlitedb.InsertNotificationParams{
		ID: uuid.Must(uuid.NewV7()).String(), UserID: userID, WorkspaceID: f.WorkspaceID, Kind: string(FileCheckout),
		FileID: sql.NullString{String: f.ID, Valid: true}, Title: title, Body: body, InApp: true, Now: s.now(),
	}
	if actorID != "" {
		params.ActorID = sql.NullString{String: actorID, Valid: true}
	}
	return q.InsertNotification(ctx, params)
}
