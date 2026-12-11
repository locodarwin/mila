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
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/accounts"
	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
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
	// A row of the page's document takes the page for update at once:
	// checkDocRoom holds it so (holdDoc), and two pushes each raising a
	// share lock they both hold would deadlock.
	lock := "FOR SHARE"
	if e.name == "page_update" {
		lock = "FOR UPDATE"
	}
	workspaceID, lockedBy, found, err := pageLock(ctx, tx, dialect, pageID, lock)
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
// had. A file's check-out is stamped the same way (checked_out_at).
func fillLockedAt(r *row, previous map[string]any, atClock string, op Op, accepted *[]string) {
	fillHeldAt(r, previous, atClock, op, accepted, "locked_by", "locked_at")
}

// fillHeldAt is fillLockedAt for any pair of who holds a row and since when.
func fillHeldAt(r *row, previous map[string]any, atClock string, op Op, accepted *[]string, byField, atField string) {
	if op.trusted || op.copied {
		return
	}
	if i := slices.Index(*accepted, atField); i >= 0 {
		*accepted = slices.Delete(*accepted, i, i+1)
		r.values[atField] = previous[atField]
		if atClock == "" {
			delete(r.clocks, atField)
		} else {
			r.clocks[atField] = atClock
		}
	}
	if !slices.Contains(*accepted, byField) {
		return
	}
	var at any
	switch {
	case r.values[byField] == nil:
	case r.exists && previous[byField] == r.values[byField]:
		return // the same holder, written again
	default:
		t := hlcTime(op.HLC).Truncate(time.Microsecond)
		if t.IsZero() {
			return
		}
		at = t
	}
	r.values[atField] = at
	r.clocks[atField] = op.HLC
	*accepted = append(*accepted, atField)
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

// Checked-out files. A file in Files can be checked out by one person at a
// time while they change it elsewhere (in Word, say): until they check it
// in, nobody else adds a version of it, by any route, deletes it or
// deletes or brings back one of its versions, so nobody's work is written
// over. Reading, downloading, renaming, moving and linking it stay open
// to everyone. Anyone who may add a version may check a file out; only
// the holder checks it in, and owners and admins may release someone
// else's check-out, which tells the holder (notify). Unlike a page's
// lock, a check-out guards someone's unsaved work.

// CheckedOutCode tells a refusal for a check-out apart, in a push's
// results, a REST error and an upload's answer.
const CheckedOutCode = "file_checked_out"

// checkCheckout refuses an op that would change what a check-out holds
// for anyone but its holder: a file's new or changed versions, deleting the
// file, a folder deleted with such a file in it, and taking or releasing
// someone else's check-out without the right. The server's own versions
// for an upload are held to it like any write, for the uploader.
func checkCheckout(ctx context.Context, q store.Queries, tx *sql.Tx, dialect db.Dialect, v *viewer, e *entity, r *row, previous map[string]any, accepted []string, op Op, now time.Time) error {
	if op.derived || op.copied && !r.exists {
		return nil
	}
	switch e.name {
	case "file":
		return checkFileCheckout(ctx, q, tx, dialect, v, r, previous, accepted, now)
	case "file_version":
		// A version is made by an upload, and its deleted_at is all anyone
		// writes: deleting one, or bringing it back, changes what the file is.
		if r.exists && !slices.Contains(accepted, "deleted_at") {
			return nil
		}
		fileID, _ := r.values["file_id"].(string)
		workspaceID, holder, at, found, err := fileHolder(ctx, tx, dialect, fileID, "FOR SHARE")
		if err != nil || !found || workspaceID != r.workspaceID || holder == "" || holder == v.userID {
			return err
		}
		then := "A new version can be added once it's checked in."
		if r.exists {
			then = "Its versions can be deleted once it's checked in."
		}
		return checkedOut(ctx, q, "", v.userID, holder, at, now, then)
	case "folder":
		deleting := slices.Contains(accepted, "deleted_at") && r.values["deleted_at"] != nil && previous["deleted_at"] == nil
		if !deleting || !r.exists {
			return nil
		}
		name, holder, at, found, err := checkedOutUnder(ctx, tx, dialect, r.id, v.userID)
		if err != nil || !found {
			return err
		}
		return checkedOutIn(ctx, q, v.userID, name, holder, at, now)
	}
	return nil
}

func checkFileCheckout(ctx context.Context, q store.Queries, tx *sql.Tx, dialect db.Dialect, v *viewer, r *row, previous map[string]any, accepted []string, now time.Time) error {
	if !r.exists {
		return nil
	}
	before, _ := previous["checked_out_by"].(string)
	at := previous["checked_out_at"]
	if dialect == db.Postgres {
		// The file as it is now, held until this op is done: a check-out made
		// since it was read is waited for and counts, and none can be made
		// until this op has landed.
		_, holder, held, _, err := fileHolder(ctx, tx, dialect, r.id, "FOR UPDATE")
		if err != nil {
			return err
		}
		before, at = holder, held
		if !slices.Contains(accepted, "checked_out_by") {
			r.values["checked_out_by"] = nilIfEmpty(holder)
		}
	}
	after, _ := r.values["checked_out_by"].(string)
	if slices.Contains(accepted, "checked_out_by") && before != after {
		switch {
		// Taking someone's check-out, or releasing it without the right.
		case before != "" && before != v.userID && (after != "" || !authz.Can(v.role, authz.ReleaseCheckout)):
			return checkedOut(ctx, q, "checked_out_by", v.userID, before, at, now, "Only they can check it in, or an owner or admin can release it.")
		case after != "" && r.values["deleted_at"] != nil:
			return refuse(apperr.Invalid, "checked_out_by", "This file is in the trash. Bring it back before checking it out.")
		}
	}
	// Deleting it while someone else holds it, before this op and after.
	deleting := slices.Contains(accepted, "deleted_at") && r.values["deleted_at"] != nil && previous["deleted_at"] == nil
	if deleting && before != "" && before != v.userID && after == before {
		return checkedOut(ctx, q, "deleted_at", v.userID, before, at, now, "It can be deleted once it's checked in.")
	}
	return nil
}

// OpenEditors says who has a file open in an editor that saves as they
// work (Collabora Online), by their user IDs.
type OpenEditors interface {
	OpenBy(fileID string) []string
}

// SetOpenEditors connects the editor's record of open files, so a file
// open there is not checked out from under it.
func (s *Service) SetOpenEditors(o OpenEditors) { s.editors = o }

// OpenInEditorCode tells apart a check-out refused because the file is
// open in the editor.
const OpenInEditorCode = "file_open_in_editor"

// checkOpenInEditor refuses a check-out of a file someone has open in the
// editor, while it is open there: the check-out would refuse the editor's
// saves, and the work in them, whoever holds it.
func (s *Service) checkOpenInEditor(ctx context.Context, q store.Queries, v *viewer, e *entity, r *row, previous map[string]any, accepted []string, op Op) error {
	if s.editors == nil || e.name != "file" || !r.exists || op.derived || op.copied || !slices.Contains(accepted, "checked_out_by") {
		return nil
	}
	before, _ := previous["checked_out_by"].(string)
	after, _ := r.values["checked_out_by"].(string)
	if after == "" || after == before {
		return nil
	}
	users := s.editors.OpenBy(r.id)
	if len(users) == 0 {
		return nil
	}
	var names []string
	you := false
	for _, u := range users {
		if u == v.userID {
			you = true
		} else {
			names = append(names, holderName(ctx, q, u))
		}
	}
	if you {
		names = append(names, "you")
	}
	var msg string
	switch {
	case len(names) == 1 && you:
		msg = "You have this file open in the Word and Excel editor. Close it there before checking it out, so the editor's saves aren't refused."
	case len(names) == 1:
		msg = names[0] + " has this file open in the Word and Excel editor, where changes save as they're made. It can be checked out once it's closed there."
	default:
		who := names[0] + " and " + names[1]
		if len(names) > 2 {
			who = fmt.Sprintf("%s and %d others", names[0], len(names)-1)
		}
		msg = who + " have this file open in the Word and Excel editor, where changes save as they're made. It can be checked out once it's closed there."
	}
	rej := refuse(apperr.Conflict, "checked_out_by", "%s", msg).(*rejection)
	rej.code = OpenInEditorCode
	return rej
}

// fileHolder reads who has a file checked out and since when, and its
// workspace, locking the row on Postgres as lock says (FOR SHARE or FOR
// UPDATE).
func fileHolder(ctx context.Context, q querier, dialect db.Dialect, fileID, lock string) (workspaceID, holder string, at any, found bool, err error) {
	query := "SELECT workspace_id, checked_out_by, checked_out_at FROM files WHERE id = ?"
	if dialect == db.Postgres {
		query += " " + lock
	}
	var by sql.NullString
	var when sql.NullTime
	err = q.QueryRowContext(ctx, rebind(dialect, query), fileID).Scan(&workspaceID, &by, &when)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, false, nil
	}
	if when.Valid {
		at = when.Time.UTC()
	}
	return workspaceID, by.String, at, err == nil, err
}

// checkedOutUnder finds a live file anywhere under a folder that someone
// other than who checked it out, and gives its name and holder.
func checkedOutUnder(ctx context.Context, q querier, dialect db.Dialect, folderID, userID string) (name, holder string, at any, found bool, err error) {
	lock := ""
	if dialect == db.Postgres {
		// Held until this op is done, so that none is checked out while
		// its folder goes to the trash.
		lock = " FOR SHARE OF f"
	}
	var when sql.NullTime
	err = q.QueryRowContext(ctx, rebind(dialect, `WITH RECURSIVE under(id) AS (
			SELECT CAST(? AS TEXT) AS id
			UNION
			SELECT c.id FROM folders c JOIN under u ON c.parent_id = u.id WHERE c.deleted_at IS NULL
		)
		SELECT f.name, f.checked_out_by, f.checked_out_at FROM files f JOIN under u ON f.folder_id = u.id
		WHERE f.deleted_at IS NULL AND f.checked_out_by IS NOT NULL AND f.checked_out_by <> ?
		ORDER BY f.name, f.id LIMIT 1`+lock), folderID, userID).Scan(&name, &holder, &when)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", nil, false, nil
	}
	if when.Valid {
		at = when.Time.UTC()
	}
	return name, holder, at, err == nil, err
}

// checkedOut is the refusal for a change a check-out holds, naming who has
// the file and since when, in the words and time zone of whoever is refused.
func checkedOut(ctx context.Context, q store.Queries, field, userID, holder string, at any, now time.Time, then string) error {
	r := refuse(apperr.Conflict, field, "%s has this file checked out%s. %s", holderName(ctx, q, holder), since(ctx, q, userID, at, now), then).(*rejection)
	r.code = CheckedOutCode
	return r
}

// checkedOutIn is checkedOut for a folder holding a file someone has.
func checkedOutIn(ctx context.Context, q store.Queries, userID, name, holder string, at any, now time.Time) error {
	r := refuse(apperr.Conflict, "deleted_at", "%s has %q in this folder checked out%s. The folder can be deleted once it's checked in.",
		holderName(ctx, q, holder), name, since(ctx, q, userID, at, now)).(*rejection)
	r.code = CheckedOutCode
	return r
}

func holderName(ctx context.Context, q store.Queries, holder string) string {
	if u, err := q.GetUser(ctx, holder); err == nil && u.Name != "" {
		return u.Name
	}
	return "Someone"
}

// since is " since Mon, Dec 7, 2:14 PM" as someone reads dates, or nothing
// when the time is not known.
func since(ctx context.Context, q store.Queries, userID string, at any, now time.Time) string {
	t, ok := at.(time.Time)
	if !ok || t.IsZero() {
		return ""
	}
	u, err := q.GetUser(ctx, userID)
	if err != nil {
		return ""
	}
	return " since " + CheckedOutSince(u, t, now)
}

// CheckedOutSince writes when a file was checked out as someone reads
// dates: "Mon, Dec 7, 2:14 PM" in their time zone.
func CheckedOutSince(u store.User, at, now time.Time) string {
	loc := accounts.Location(u)
	style := accounts.DateStyleOf(u)
	local := at.In(loc)
	return style.Day(local, true, now.In(loc)) + ", " + style.Time(local.Format("15:04"))
}
