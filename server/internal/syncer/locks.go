package syncer

// Locked pages. A wiki page can be locked against accidents: while its
// locked_by names someone, nobody changes its title, text, font or place,
// deletes it, adds or takes away its files and drawings, or comments on
// it, until someone unlocks it. It is not a permission: anyone who may
// edit the page may lock or unlock it. A subpage may still be made under
// a locked page, since that leaves the page as it is; but a page with a
// locked page anywhere under it is not moved or deleted, since that would
// take the locked one with it.

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// LockedMessage is what a change to a locked page is refused with,
// everywhere: sync, REST, the MCP tools and mila api.
const LockedMessage = "This page is locked. Unlock it to change it."

// LockedCode tells a refusal for a lock apart, in a push's results and a
// REST error: the app offers to copy what was typed.
const LockedCode = "page_locked"

// lockFields are a page's lock, written together.
var lockFields = []string{"locked_by", "locked_at"}

// Page history events for a lock (page_versions.event).
const (
	eventLocked   = "locked"
	eventUnlocked = "unlocked"
)

func lockRefusal(field, format string, args ...any) error {
	r := refuse(apperr.Conflict, field, format, args...).(*rejection)
	r.code = LockedCode
	return r
}

// checkLock refuses an op that would change a locked page, or something
// that hangs off one (its document, threads, comments, files and
// drawings). The server's own follow-ups (a document's rendered body, its
// merged rows, links renamed for a page renamed elsewhere) go through, and
// so do the rows a copy makes, which bring a lock along with the page: a
// page it makes, and what hangs off one. A copy's change to a row there
// already, or a row it adds to a page locked before it ran, is held by the
// lock as any other write is.
func checkLock(ctx context.Context, tx *sql.Tx, dialect db.Dialect, e *entity, r *row, previous map[string]any, accepted []string, op Op) error {
	if op.derived {
		return nil
	}
	if e.name == "page" {
		if op.copied && !r.exists {
			return nil
		}
		return checkPageLock(ctx, tx, dialect, r, previous, accepted, op)
	}
	if e.parentEntity != "page" {
		return nil
	}
	pageID, _ := r.values["page_id"].(string)
	if pageID == "" || op.copied && !r.exists && op.copyPages[pageID] {
		return nil
	}
	// Read for share on Postgres, so that a lock being made meanwhile is
	// waited for and seen; SQLite's write transactions take turns already.
	workspaceID, lockedBy, found, err := pageLock(ctx, tx, dialect, pageID, "FOR SHARE")
	if err != nil {
		return err
	}
	// A page of another workspace is no page here, which checkRefs says:
	// whether it is locked is not this workspace's to know.
	if found && workspaceID == r.workspaceID && lockedBy {
		return lockRefusal("", "%s", LockedMessage)
	}
	return nil
}

// pageLock reads whether a page is locked, and its workspace, locking the
// row on Postgres as lock says (FOR SHARE or FOR UPDATE).
func pageLock(ctx context.Context, q querier, dialect db.Dialect, pageID, lock string) (workspaceID string, locked, found bool, err error) {
	query := "SELECT workspace_id, locked_by FROM pages WHERE id = ?"
	if dialect == db.Postgres {
		query += " " + lock
	}
	var by sql.NullString
	err = q.QueryRowContext(ctx, rebind(dialect, query), pageID).Scan(&workspaceID, &by)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, false, nil
	}
	return workspaceID, by.Valid, err == nil, err
}

func checkPageLock(ctx context.Context, tx *sql.Tx, dialect db.Dialect, r *row, previous map[string]any, accepted []string, op Op) error {
	others := slices.DeleteFunc(slices.Clone(accepted), func(name string) bool { return slices.Contains(lockFields, name) })
	if len(others) == 0 || !r.exists {
		return nil
	}
	wasLocked, isLocked := previous["locked_by"] != nil, r.values["locked_by"] != nil
	if dialect == db.Postgres {
		// The page as it is now, held until this op is done: a lock made
		// since it was read is waited for and counts, and none can be made
		// until this op has landed.
		_, locked, _, err := pageLock(ctx, tx, dialect, r.id, "FOR UPDATE")
		if err != nil {
			return err
		}
		wasLocked = locked
		if !slices.Contains(accepted, "locked_by") {
			isLocked = locked
		}
	}
	// Locked before this op and still locked after it: unlocking and
	// changing in one op is an unlock first.
	if wasLocked && isLocked {
		return lockRefusal(others[0], "%s", LockedMessage)
	}
	// Moving or deleting a page takes its subpages with it.
	moving := slices.Contains(others, "parent_id") || slices.Contains(others, "sort_key")
	deleting := slices.Contains(others, "deleted_at") && r.values["deleted_at"] != nil
	if !moving && !deleting {
		return nil
	}
	title, found, err := lockedUnder(ctx, tx, dialect, r.id)
	if err != nil || !found {
		return err
	}
	if title == "" {
		title = "Untitled"
	}
	what := "move"
	if deleting {
		what = "delete"
	}
	return lockRefusal(others[0], "The page %q under this one is locked. Unlock it to %s this page.", title, what)
}

// fillLockedAt gives a page's lock its time: the server sets locked_at,
// as it does a task's started_at, under the edit's own clock, whenever
// locked_by comes to name someone (no one, or someone else, before), and
// clears it with the lock. Whatever time a write gave is not taken. Rows
// the server brings from elsewhere (an import, a copy) keep the time they
// had.
func fillLockedAt(r *row, previous map[string]any, atClock string, op Op, accepted *[]string) {
	if op.trusted || op.copied {
		return
	}
	if i := slices.Index(*accepted, "locked_at"); i >= 0 {
		*accepted = slices.Delete(*accepted, i, i+1)
		r.values["locked_at"] = previous["locked_at"]
		if atClock == "" {
			delete(r.clocks, "locked_at")
		} else {
			r.clocks["locked_at"] = atClock
		}
	}
	if !slices.Contains(*accepted, "locked_by") {
		return
	}
	var at any
	switch {
	case r.values["locked_by"] == nil:
	case r.exists && previous["locked_by"] == r.values["locked_by"]:
		return // the same lock, written again
	default:
		t := hlcTime(op.HLC).Truncate(time.Microsecond)
		if t.IsZero() {
			return
		}
		at = t
	}
	r.values["locked_at"] = at
	r.clocks["locked_at"] = op.HLC
	*accepted = append(*accepted, "locked_at")
}

// lockedUnder finds a locked page anywhere under a page, among those not
// in the trash, and gives its title.
func lockedUnder(ctx context.Context, q querier, dialect db.Dialect, pageID string) (string, bool, error) {
	if dialect == db.Postgres {
		// Every page under it held as it is until this op is done, so that
		// none is locked while it moves or goes to the trash.
		var held int
		if err := q.QueryRowContext(ctx, rebind(dialect, `WITH RECURSIVE under(id) AS (
				SELECT id FROM pages WHERE parent_id = ? AND deleted_at IS NULL
				UNION
				SELECT p.id FROM pages p JOIN under u ON p.parent_id = u.id WHERE p.deleted_at IS NULL
			)
			SELECT COUNT(*) FROM (SELECT p.id FROM pages p JOIN under u ON p.id = u.id FOR SHARE OF p) held`), pageID).Scan(&held); err != nil {
			return "", false, err
		}
	}
	var title string
	err := q.QueryRowContext(ctx, rebind(dialect, `WITH RECURSIVE under(id) AS (
			SELECT id FROM pages WHERE parent_id = ? AND deleted_at IS NULL
			UNION
			SELECT p.id FROM pages p JOIN under u ON p.parent_id = u.id WHERE p.deleted_at IS NULL
		)
		SELECT p.title FROM pages p JOIN under u ON p.id = u.id
		WHERE p.locked_by IS NOT NULL ORDER BY p.sort_key, p.id LIMIT 1`), pageID).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return title, err == nil, err
}

// recordLock puts a lock or unlock in the page's history, as who and when.
func recordLock(ctx context.Context, q store.Queries, workspaceID, pageID, actor string, locked bool, now time.Time) error {
	event := eventUnlocked
	if locked {
		event = eventLocked
	}
	if err := q.InsertPageVersion(ctx, sqlitedb.InsertPageVersionParams{
		ID: uuid.Must(uuid.NewV7()).String(), WorkspaceID: workspaceID, PageID: pageID,
		ActorID: sql.NullString{String: actor, Valid: actor != ""}, Event: event, Now: now,
	}); err != nil {
		return err
	}
	return q.PrunePageEvents(ctx, sqlitedb.PrunePageEventsParams{PageID: pageID, Keep: maxEvents})
}
