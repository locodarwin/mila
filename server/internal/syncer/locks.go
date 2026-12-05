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
// merged rows, links renamed for a page renamed elsewhere) and a copy's
// rows, which bring a lock along with the page, go through.
func checkLock(ctx context.Context, tx *sql.Tx, dialect db.Dialect, e *entity, r *row, previous map[string]any, accepted []string, op Op) error {
	if op.derived || op.copied {
		return nil
	}
	if e.name == "page" {
		return checkPageLock(ctx, tx, dialect, r, previous, accepted, op)
	}
	if e.parentEntity != "page" {
		return nil
	}
	pageID, _ := r.values["page_id"].(string)
	if pageID == "" {
		return nil
	}
	page, err := loadRow(ctx, tx, dialect, entities["page"], pageID)
	if err != nil {
		return err
	}
	if page.exists && page.values["locked_by"] != nil {
		return lockRefusal("", "%s", LockedMessage)
	}
	return nil
}

func checkPageLock(ctx context.Context, tx *sql.Tx, dialect db.Dialect, r *row, previous map[string]any, accepted []string, op Op) error {
	// The two go together: a write gives both or neither.
	_, by := op.Fields["locked_by"]
	_, at := op.Fields["locked_at"]
	if by != at {
		return refuse(apperr.Invalid, "locked_at", "locked_by and locked_at are written together.")
	}
	if (r.values["locked_by"] == nil) != (r.values["locked_at"] == nil) {
		return refuse(apperr.Invalid, "locked_at", "locked_at is set while locked_by is, and only then.")
	}
	others := slices.DeleteFunc(slices.Clone(accepted), func(name string) bool { return slices.Contains(lockFields, name) })
	if len(others) == 0 || !r.exists {
		return nil
	}
	// Locked before this op and still locked after it: unlocking and
	// changing in one op is an unlock first.
	if previous["locked_by"] != nil && r.values["locked_by"] != nil {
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

// lockedUnder finds a locked page anywhere under a page, among those not
// in the trash, and gives its title.
func lockedUnder(ctx context.Context, q querier, dialect db.Dialect, pageID string) (string, bool, error) {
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
	return q.InsertPageVersion(ctx, sqlitedb.InsertPageVersionParams{
		ID: uuid.Must(uuid.NewV7()).String(), WorkspaceID: workspaceID, PageID: pageID,
		ActorID: sql.NullString{String: actor, Valid: actor != ""}, Event: event, Now: now,
	})
}
