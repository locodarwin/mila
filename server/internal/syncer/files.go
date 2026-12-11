package syncer

// Files: a workspace's folders and files, and each project's, in one tree.
// Workspace Files (project_id null) is for members; a project's files are
// its Files tab, and guests see those of the projects shared with them. A
// folder's parent and a file's folder are in the same project as it. A
// file's bytes are its versions: the server makes a file with its first
// version on an upload, and a version for each upload after; the newest
// live one is the file's current. Tasks and pages link to files
// (task_file, page_file) and show the current version. The bytes live in
// the files store beside attachments', and a version made from an
// attachment (Save to Files) or by a copy shares the attachment's.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/store"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// maxFolderDepth bounds how deep folders go, and how far a check walks up.
const maxFolderDepth = 32

// checkFileName refuses a folder's or file's name that could not be a
// name on a computer's disk: one holding a slash or a control character,
// or one that means "here" or "up".
func checkFileName(name string) error {
	if name == "." || name == ".." {
		return errors.New("cannot be a dot or two dots")
	}
	if strings.ContainsAny(name, "/\\") {
		return errors.New("cannot hold a slash")
	}
	for _, r := range name {
		if r < 32 || r == 127 {
			return errors.New("cannot hold control characters")
		}
	}
	return nil
}

// checkFolder holds a folder to the tree: its parent is in the same
// project, and is not the folder itself or inside it.
func (s *Service) checkFolder(ctx context.Context, tx *sql.Tx, r *row, accepted []string, workspaceID string) error {
	if r.exists && !slices.Contains(accepted, "parent_id") && !slices.Contains(accepted, "project_id") {
		return nil
	}
	parent, _ := r.values["parent_id"].(string)
	if parent == "" {
		return nil
	}
	d := s.st.DB()
	at := parent
	for depth := range maxFolderDepth + 1 {
		if at == r.id {
			return refuse(apperr.Invalid, "parent_id", "A folder cannot go inside itself.")
		}
		if depth == maxFolderDepth {
			return refuse(apperr.Invalid, "parent_id", "Folders go %d deep at most.", maxFolderDepth)
		}
		f, err := loadRow(ctx, tx, d.Dialect, entities["folder"], at)
		if err != nil {
			return err
		}
		if !f.exists || f.workspaceID != workspaceID {
			return refuse(apperr.Invalid, "parent_id", "parent_id points at a folder that does not exist.")
		}
		if at == parent && f.values["project_id"] != r.values["project_id"] {
			return refuse(apperr.Invalid, "parent_id", "A folder's parent must be in the same project's files.")
		}
		next, _ := f.values["parent_id"].(string)
		if next == "" {
			return nil
		}
		at = next
	}
	return nil
}

// checkFileFolder holds a file to its folder's project, when either is set.
func (s *Service) checkFileFolder(ctx context.Context, tx *sql.Tx, r *row, accepted []string) error {
	if r.exists && !slices.Contains(accepted, "folder_id") && !slices.Contains(accepted, "project_id") {
		return nil
	}
	folder, _ := r.values["folder_id"].(string)
	if folder == "" {
		return nil
	}
	d := s.st.DB()
	f, err := loadRow(ctx, tx, d.Dialect, entities["folder"], folder)
	if err != nil {
		return err
	}
	if f.values["project_id"] != r.values["project_id"] {
		return refuse(apperr.Invalid, "folder_id", "A file's folder must be in the same project's files.")
	}
	return nil
}

// Limits are what whoever runs the Mila allows for files: the bytes a
// workspace's Files may hold in all, old versions included, and the
// largest one file may be. Zero is no limit.
type Limits struct {
	Workspace int64 `json:"workspace"`
	File      int64 `json:"file"`
}

// FilesUsed is the bytes a workspace's Files hold: every version not
// deleted, of files in the trash too until they are purged.
func (s *Service) FilesUsed(ctx context.Context, workspaceID string) (int64, error) {
	return filesUsed(ctx, s.st.DB(), s.st.DB().Dialect, workspaceID)
}

func filesUsed(ctx context.Context, q querier, dialect db.Dialect, workspaceID string) (int64, error) {
	var used sql.NullInt64
	err := q.QueryRowContext(ctx, rebind(dialect, "SELECT SUM(size) FROM file_versions WHERE workspace_id = ? AND deleted_at IS NULL"), workspaceID).Scan(&used)
	return used.Int64, err
}

// NewFile is a file uploaded to Files: where it goes (a project's files or,
// with no ProjectID, Workspace Files; a folder there or the top), the
// folders below that it comes in (made where none of the name is), its
// name, and its bytes as the store keeps them.
type NewFile struct {
	ProjectID, FolderID string
	Dirs                []string
	Name                string
	Mime, StorageKey    string
	Size                int64
}

// Upload is what an upload made: the file's row and its new version's.
type Upload struct {
	File    Row `json:"file"`
	Version Row `json:"version"`
	// At is when the version was made, for the Word and Excel editor.
	At time.Time `json:"-"`
}

// ErrOverLimit is an upload past a workspace's Files limit, and
// ErrFileTooLarge one file larger than one may be.
var (
	ErrOverLimit    = errors.New("over the workspace's files limit")
	ErrFileTooLarge = errors.New("larger than one file may be")
)

// CanAddFile reports whether someone may put files in a project's files
// (or Workspace Files) and a folder there, before the bytes are read.
func (s *Service) CanAddFile(ctx context.Context, userID, workspaceID, projectID, folderID string) error {
	v, err := s.viewer(ctx, s.st, userID, workspaceID)
	if err != nil {
		return err
	}
	var project any
	if projectID != "" {
		project = projectID
		d := s.st.DB()
		p, err := loadRow(ctx, d, d.Dialect, entities["project"], projectID)
		if err != nil {
			return err
		}
		if !p.exists || p.workspaceID != workspaceID || p.values["deleted_at"] != nil || !v.sees(projectID) {
			return apperr.New(apperr.NotFound, "No such project.")
		}
	}
	if !v.sees(project) {
		return apperr.New(apperr.Forbidden, "Workspace Files are for the workspace's members; guests add files to the projects shared with them.")
	}
	if !v.guest() && !authz.Can(v.role, authz.EditContent) {
		return apperr.New(apperr.Forbidden, "Your role does not allow changes here.")
	}
	if folderID != "" {
		d := s.st.DB()
		f, err := loadRow(ctx, d, d.Dialect, entities["folder"], folderID)
		if err != nil {
			return err
		}
		if !f.exists || f.workspaceID != workspaceID || f.values["deleted_at"] != nil || f.values["project_id"] != project {
			return apperr.New(apperr.NotFound, "No such folder.")
		}
	}
	return nil
}

// CanAddVersion reports whether someone may upload a new version of a file:
// they may add files where it is, and nobody else has it checked out.
func (s *Service) CanAddVersion(ctx context.Context, userID, workspaceID, fileID string) error {
	f, err := s.liveFile(ctx, userID, workspaceID, fileID)
	if err != nil {
		return err
	}
	project, _ := f.values["project_id"].(string)
	folder, _ := f.values["folder_id"].(string)
	if err := s.CanAddFile(ctx, userID, workspaceID, project, folder); err != nil {
		return err
	}
	if holder, _ := f.values["checked_out_by"].(string); holder != "" && holder != userID {
		err := checkedOut(ctx, s.st, "", userID, holder, f.values["checked_out_at"], s.now(), "A new version can be added once it's checked in.")
		return rejectionError(err)
	}
	return nil
}

// liveFile is a file someone may see, not in the trash.
func (s *Service) liveFile(ctx context.Context, userID, workspaceID, fileID string) (*row, error) {
	v, err := s.viewer(ctx, s.st, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	d := s.st.DB()
	f, err := loadRow(ctx, d, d.Dialect, entities["file"], fileID)
	if err != nil {
		return nil, err
	}
	if !f.exists || f.workspaceID != workspaceID || f.values["deleted_at"] != nil || !v.sees(f.values["project_id"]) {
		return nil, apperr.New(apperr.NotFound, "No such file.")
	}
	return f, nil
}

// CreateFile makes the rows for a file just uploaded: the folders it came
// in (each found by its name, any case, or made), the file and its first
// version, in one transaction, as ops of the server's for the uploader.
func (s *Service) CreateFile(ctx context.Context, userID, workspaceID string, f NewFile, limits Limits) (*Upload, error) {
	v, err := s.viewer(ctx, s.st, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	fileID, versionID := uuid.NewString(), uuid.NewString()
	var made []Op
	err = s.applyTogether(ctx, v, workspaceID, func(q store.Queries, tx *sql.Tx, add func(Op) error) error {
		if err := s.withinLimit(ctx, tx, workspaceID, f.Size, limits); err != nil {
			return err
		}
		folder := f.FolderID
		for _, name := range f.Dirs {
			id, err := s.childFolder(ctx, tx, workspaceID, f.ProjectID, folder, name)
			if err != nil {
				return err
			}
			if id == "" {
				id = uuid.NewString()
				op := s.serverOp("folder", id, map[string]any{
					"project_id": nilIfEmpty(f.ProjectID), "parent_id": nilIfEmpty(folder), "name": name,
					"made_by": userID, "deleted_at": nil,
				})
				if err := add(op); err != nil {
					return err
				}
				made = append(made, op)
			}
			folder = id
		}
		if err := add(s.serverOp("file", fileID, map[string]any{
			"project_id": nilIfEmpty(f.ProjectID), "folder_id": nilIfEmpty(folder), "name": f.Name,
			"uploaded_by": userID, "deleted_at": nil,
		})); err != nil {
			return err
		}
		return add(s.serverOp("file_version", versionID, map[string]any{
			"file_id": fileID, "number": 1, "mime": f.Mime, "size": f.Size, "storage_key": f.StorageKey,
			"uploaded_by": userID, "deleted_at": nil,
		}))
	})
	if err != nil {
		return nil, err
	}
	return s.upload(ctx, fileID, versionID)
}

// AddFileVersion makes a new version of a file from bytes just uploaded,
// which becomes its current one. With checkIn, the holder's check-out of
// it ends with the upload, in the same transaction.
func (s *Service) AddFileVersion(ctx context.Context, userID, workspaceID, fileID, mime, storageKey string, size int64, limits Limits, checkIn bool) (*Upload, error) {
	return s.AddFileVersionOver(ctx, userID, workspaceID, fileID, mime, storageKey, size, limits, "", checkIn)
}

// ErrVersionChanged is a new version made over one that is no longer the
// file's current: another came in, or it was deleted.
var ErrVersionChanged = errors.New("the file's current version has changed")

// AddFileVersionOver is AddFileVersion for a save made over the version
// over (any, when empty): when that is not the file's current version as
// the transaction finds it, nothing is kept and the answer is
// ErrVersionChanged. The Upload's At is when the new version was made.
// When only reading the new version back fails, the error comes with an
// Upload naming the version made.
func (s *Service) AddFileVersionOver(ctx context.Context, userID, workspaceID, fileID, mime, storageKey string, size int64, limits Limits, over string, checkIn bool) (*Upload, error) {
	v, err := s.viewer(ctx, s.st, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if _, err := s.liveFile(ctx, userID, workspaceID, fileID); err != nil {
		return nil, err
	}
	versionID := uuid.NewString()
	var at time.Time
	err = s.applyTogether(ctx, v, workspaceID, func(q store.Queries, tx *sql.Tx, add func(Op) error) error {
		d := s.st.DB()
		// On Postgres, saves of one file take turns from here, so each
		// sees the one before it; SQLite's write transactions do already.
		if d.Dialect == db.Postgres {
			var id string
			if err := tx.QueryRowContext(ctx, rebind(d.Dialect, "SELECT id FROM files WHERE id = ? FOR UPDATE"), fileID).Scan(&id); err != nil {
				return err
			}
		}
		if err := s.withinLimit(ctx, tx, workspaceID, size, limits); err != nil {
			return err
		}
		if over != "" {
			var current string
			err := tx.QueryRowContext(ctx, rebind(d.Dialect, currentVersionQuery), fileID).Scan(&current)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if current != over {
				return ErrVersionChanged
			}
		}
		var last sql.NullInt64
		if err := tx.QueryRowContext(ctx, rebind(d.Dialect, "SELECT MAX(number) FROM file_versions WHERE file_id = ?"), fileID).Scan(&last); err != nil {
			return err
		}
		if err := add(s.serverOp("file_version", versionID, map[string]any{
			"file_id": fileID, "number": last.Int64 + 1, "mime": mime, "size": size, "storage_key": storageKey,
			"uploaded_by": userID, "deleted_at": nil,
		})); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, rebind(d.Dialect, "SELECT created_at FROM file_versions WHERE id = ?"), versionID).Scan(&at); err != nil || !checkIn {
			return err
		}
		if _, holder, _, _, err := fileHolder(ctx, tx, d.Dialect, fileID, "FOR UPDATE"); err != nil || holder != userID {
			return err
		}
		f, err := loadRow(ctx, tx, d.Dialect, entities["file"], fileID)
		if err != nil {
			return err
		}
		// After the check-out it ends, by whatever clock that was made.
		op := s.serverOp("file", fileID, map[string]any{"checked_out_by": nil, "checked_out_at": nil})
		op.HLC = stampAfter(s.now(), f.clocks, []string{"checked_out_by", "checked_out_at"})
		return add(op)
	})
	if err != nil {
		return nil, err
	}
	up, err := s.upload(ctx, fileID, versionID)
	if err != nil {
		// The version is made; only reading it back failed. Say what was
		// made as well as the error, for a caller that must not make it twice.
		return &Upload{Version: Row{Entity: "file_version", ID: versionID}, At: at.UTC()}, fmt.Errorf("read back the new version: %w", err)
	}
	up.At = at.UTC()
	return up, nil
}

// currentVersionQuery is a file's current version: the newest not deleted.
const currentVersionQuery = "SELECT id FROM file_versions WHERE file_id = ? AND deleted_at IS NULL ORDER BY number DESC, created_at DESC LIMIT 1"

// SaveToFiles puts a copy of a task's or a page's attachment in Files,
// sharing its stored bytes: Save to Files.
func (s *Service) SaveToFiles(ctx context.Context, userID, workspaceID, attachmentID, projectID, folderID string, limits Limits) (*Upload, error) {
	a, err := s.Attachment(ctx, userID, workspaceID, attachmentID)
	if err != nil {
		return nil, err
	}
	if err := s.CanAddFile(ctx, userID, workspaceID, projectID, folderID); err != nil {
		return nil, err
	}
	size, _ := a.Fields["size"].(int64)
	if limits.File > 0 && size > limits.File {
		return nil, ErrFileTooLarge
	}
	name, _ := a.Fields["filename"].(string)
	mime, _ := a.Fields["mime"].(string)
	key, _ := a.Fields["storage_key"].(string)
	return s.CreateFile(ctx, userID, workspaceID, NewFile{
		ProjectID: projectID, FolderID: folderID, Name: name, Mime: mime, StorageKey: key, Size: size,
	}, limits)
}

// FileVersion returns a version of a file someone may see, for its bytes:
// neither it nor its file deleted.
func (s *Service) FileVersion(ctx context.Context, userID, workspaceID, versionID string) (*Row, string, error) {
	d := s.st.DB()
	ver, err := loadRow(ctx, d, d.Dialect, entities["file_version"], versionID)
	if err != nil {
		return nil, "", err
	}
	if !ver.exists || ver.workspaceID != workspaceID || ver.values["deleted_at"] != nil {
		return nil, "", apperr.New(apperr.NotFound, "No such file.")
	}
	fileID, _ := ver.values["file_id"].(string)
	f, err := s.liveFile(ctx, userID, workspaceID, fileID)
	if err != nil {
		return nil, "", err
	}
	name, _ := f.values["name"].(string)
	snap := ver.snapshot(entities["file_version"])
	return &snap, name, nil
}

// withinLimit refuses bytes that would take a workspace's Files past
// its limit.
func (s *Service) withinLimit(ctx context.Context, tx *sql.Tx, workspaceID string, size int64, limits Limits) error {
	if limits.Workspace <= 0 {
		return nil
	}
	used, err := filesUsed(ctx, tx, s.st.DB().Dialect, workspaceID)
	if err != nil {
		return err
	}
	if used+size > limits.Workspace {
		return ErrOverLimit
	}
	return nil
}

// childFolder is the live folder of a name (any case) in a folder, or at
// the top of a project's files or Workspace Files; "" if there is none.
func (s *Service) childFolder(ctx context.Context, tx *sql.Tx, workspaceID, projectID, parentID, name string) (string, error) {
	d := s.st.DB()
	q := "SELECT id, name FROM folders WHERE workspace_id = ? AND deleted_at IS NULL"
	args := []any{workspaceID}
	if projectID == "" {
		q += " AND project_id IS NULL"
	} else {
		q += " AND project_id = ?"
		args = append(args, projectID)
	}
	if parentID == "" {
		q += " AND parent_id IS NULL"
	} else {
		q += " AND parent_id = ?"
		args = append(args, parentID)
	}
	rows, err := tx.QueryContext(ctx, rebind(d.Dialect, q+" ORDER BY created_at, id"), args...)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, have string
		if err := rows.Scan(&id, &have); err != nil {
			return "", err
		}
		if strings.EqualFold(have, name) {
			return id, nil
		}
	}
	return "", rows.Err()
}

// serverOp is an op of the server's making a row with these fields.
func (s *Service) serverOp(entity, id string, fields map[string]any) Op {
	raw := make(map[string]json.RawMessage, len(fields))
	for k, v := range fields {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	return Op{OpID: uuid.NewString(), Entity: entity, ID: id, HLC: serverHLC(s.now()), Fields: raw, trusted: true}
}

// applyTogether applies the ops build adds, all in one transaction: any
// refused undoes the rest, and comes back as an error for people.
func (s *Service) applyTogether(ctx context.Context, v *viewer, workspaceID string, build func(q store.Queries, tx *sql.Tx, add func(Op) error) error) error {
	now := s.now()
	changed := false
	var reset []string
	err := s.st.InTxConn(ctx, func(q store.Queries, tx *sql.Tx) error {
		reset = nil
		return build(q, tx, func(op Op) error {
			res := Result{OpID: op.OpID, Status: "applied"}
			var ch, created bool
			if err := s.applyIn(ctx, q, tx, v, workspaceID, op, now, &res, &ch, &created); err != nil {
				return err
			}
			changed = changed || ch
			reset = append(reset, res.reset...)
			return nil
		})
	})
	if err = rejectionError(err); err != nil {
		return err
	}
	s.tellAccessChanged(workspaceID, reset)
	if changed {
		return s.changed(ctx, workspaceID)
	}
	return nil
}

// rejectionError turns a refused op into an error for people, keeping its
// code (a check-out's, a lock's); anything else comes back as it was.
func rejectionError(err error) error {
	var rej *rejection
	if errors.As(err, &rej) {
		return &apperr.Error{Kind: rej.kind, Message: rej.msg, Code: rej.code}
	}
	return err
}

// upload reads back the rows an upload made.
func (s *Service) upload(ctx context.Context, fileID, versionID string) (*Upload, error) {
	d := s.st.DB()
	f, err := loadRow(ctx, d, d.Dialect, entities["file"], fileID)
	if err != nil {
		return nil, err
	}
	ver, err := loadRow(ctx, d, d.Dialect, entities["file_version"], versionID)
	if err != nil {
		return nil, err
	}
	return &Upload{File: f.snapshot(entities["file"]), Version: ver.snapshot(entities["file_version"])}, nil
}

// The instance settings that hold the limits, in bytes.
const (
	workspaceLimitKey = "files.workspace_limit"
	fileLimitKey      = "files.file_limit"
)

// FileLimits reads the limits whoever runs the Mila set: none by default.
func (s *Service) FileLimits(ctx context.Context) (Limits, error) {
	var out Limits
	for key, to := range map[string]*int64{workspaceLimitKey: &out.Workspace, fileLimitKey: &out.File} {
		v, err := s.st.GetInstanceSetting(ctx, key)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return out, err
		}
		*to, _ = strconv.ParseInt(v, 10, 64)
	}
	return out, nil
}

// SetFileLimits keeps new limits; the caller has checked that whoever asks
// may (an instance admin). Zero or less is no limit.
func (s *Service) SetFileLimits(ctx context.Context, l Limits) error {
	return s.st.InTx(ctx, func(q store.Queries) error {
		for key, v := range map[string]int64{workspaceLimitKey: l.Workspace, fileLimitKey: l.File} {
			if v <= 0 {
				if err := q.DeleteInstanceSetting(ctx, key); err != nil {
					return err
				}
				continue
			}
			if err := q.UpsertInstanceSetting(ctx, sqlitedb.UpsertInstanceSettingParams{Key: key, Value: strconv.FormatInt(v, 10), UpdatedAt: store.Now()}); err != nil {
				return err
			}
		}
		return nil
	})
}

// FileBrief is what a notification needs of a file in Files.
type FileBrief struct {
	ID, ProjectID, WorkspaceID, Name string
	// CheckedOutBy is who has it checked out, if anyone, and since when.
	CheckedOutBy string
	CheckedOutAt time.Time
	// Deleted is true for a file in the trash, or in a project that is.
	Deleted bool
}

// File describes a file in Files, and reports false if there is no such file.
func (s *Service) File(ctx context.Context, fileID string) (FileBrief, bool, error) {
	d := s.st.DB()
	f, err := loadRow(ctx, d, d.Dialect, entities["file"], fileID)
	if err != nil || !f.exists {
		return FileBrief{}, false, err
	}
	b := FileBrief{ID: f.id, WorkspaceID: f.workspaceID}
	b.ProjectID, _ = f.values["project_id"].(string)
	b.Name, _ = f.values["name"].(string)
	b.CheckedOutBy, _ = f.values["checked_out_by"].(string)
	b.CheckedOutAt, _ = f.values["checked_out_at"].(time.Time)
	b.Deleted = f.values["deleted_at"] != nil
	if b.ProjectID != "" {
		project, err := loadRow(ctx, d, d.Dialect, entities["project"], b.ProjectID)
		if err != nil {
			return FileBrief{}, false, err
		}
		b.Deleted = b.Deleted || project.values["deleted_at"] != nil
	}
	return b, true, nil
}

// CheckoutsDue lists the live files checked out since before a time whose
// holder has not been reminded of that check-out yet (RemindedOfCheckout),
// oldest first, at most limit of them.
func (s *Service) CheckoutsDue(ctx context.Context, before time.Time, limit int) ([]FileBrief, error) {
	d := s.st.DB()
	ids, err := queryIDs(ctx, d, rebind(d.Dialect, `SELECT f.id FROM files f
		WHERE f.checked_out_by IS NOT NULL AND f.checked_out_at <= ? AND f.deleted_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM file_checkout_reminders r WHERE r.file_id = f.id AND r.reminded_at >= f.checked_out_at)
		ORDER BY f.checked_out_at, f.id LIMIT ?`), before, limit)
	if err != nil {
		return nil, err
	}
	out := make([]FileBrief, 0, len(ids))
	for _, id := range ids {
		b, ok, err := s.File(ctx, id)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, b)
		}
	}
	return out, nil
}

// FileState is a file as the Word and Excel editor reads and saves it: its
// name and who first uploaded it, and its current version.
type FileState struct {
	Name, OwnerID string
	// UserName is the name of whoever asks, for the editor to show others.
	UserName string
	// The current version: the newest one not deleted.
	VersionID, StorageKey, Mime, UploadedBy string
	Size                                    int64
	// At is when the current version was made.
	At time.Time
	// CheckedOutBy is who has it checked out, if anyone.
	CheckedOutBy string
}

// CurrentFile is a file someone may see, not in the trash, with its
// current version; NotFound when there is none.
func (s *Service) CurrentFile(ctx context.Context, userID, workspaceID, fileID string) (*FileState, error) {
	f, err := s.liveFile(ctx, userID, workspaceID, fileID)
	if err != nil {
		return nil, err
	}
	u, err := s.st.GetUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := &FileState{UserName: u.Name}
	out.Name, _ = f.values["name"].(string)
	out.OwnerID, _ = f.values["uploaded_by"].(string)
	out.CheckedOutBy, _ = f.values["checked_out_by"].(string)
	d := s.st.DB()
	err = d.QueryRowContext(ctx, rebind(d.Dialect, "SELECT id, storage_key, mime, size, uploaded_by, created_at FROM file_versions WHERE file_id = ? AND deleted_at IS NULL ORDER BY number DESC, created_at DESC LIMIT 1"), fileID).
		Scan(&out.VersionID, &out.StorageKey, &out.Mime, &out.Size, &out.UploadedBy, &out.At)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.New(apperr.NotFound, "This file has no version.")
	}
	if err != nil {
		return nil, err
	}
	out.At = out.At.UTC()
	return out, nil
}
