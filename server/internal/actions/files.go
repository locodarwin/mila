package actions

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// CheckOut is what check-out-file takes: the file's ID.
type CheckOut struct {
	File string `json:"file"`
}

// CheckIn is what check-in-file takes: the file's ID, and release to end
// someone else's check-out, which only owners and admins may.
type CheckIn struct {
	File    string `json:"file"`
	Release bool   `json:"release"`
}

// Held is a file after its check-out changed, with the version it shows.
type Held struct {
	File    *syncer.Record
	Version *syncer.Record
	Batch   string
	Said    string
}

// CheckOutFile checks a file out in the caller's name, as the app's Check
// out does: until they check it in, only they add versions of it. A file
// they have checked out already stays as it is.
func (s *Service) CheckOutFile(ctx context.Context, c Caller, in CheckOut) (Held, error) {
	r, rec, err := s.heldFile(ctx, c, in.File)
	if err != nil {
		return Held{}, err
	}
	name := str(*rec, "name")
	if str(*rec, "checked_out_by") == c.User {
		return r.held(rec, "You have "+name+" checked out already")
	}
	// The server sets checked_out_at, and refuses a check-out someone
	// else holds, naming them.
	rec, err = r.write(syncer.Write{Entity: "file", ID: rec.ID, Mode: syncer.Update,
		Fields: map[string]json.RawMessage{"checked_out_by": raw(c.User)}})
	if err != nil {
		return Held{}, err
	}
	return r.held(rec, "Checked out "+name)
}

// CheckInFile ends the caller's check-out of a file, or with release
// someone else's. A file nobody has checked out stays as it is.
func (s *Service) CheckInFile(ctx context.Context, c Caller, in CheckIn) (Held, error) {
	r, rec, err := s.heldFile(ctx, c, in.File)
	if err != nil {
		return Held{}, err
	}
	name := str(*rec, "name")
	holder := str(*rec, "checked_out_by")
	said := "Checked in " + name
	switch {
	case holder == "":
		return r.held(rec, name+" wasn't checked out")
	case holder != c.User && !in.Release:
		who := "Someone else"
		if u, err := s.st.GetUser(ctx, holder); err == nil && u.Name != "" {
			who = u.Name
		}
		return Held{}, &apperr.Error{Kind: apperr.Conflict, Code: syncer.CheckedOutCode, Field: "release",
			Message: who + " has this file checked out, so only they can check it in. An owner or admin may release it with release true; they are told."}
	case holder != c.User:
		said = "Released the check-out of " + name + "; whoever had it is told"
	}
	rec, err = r.write(syncer.Write{Entity: "file", ID: rec.ID, Mode: syncer.Update,
		Fields: map[string]json.RawMessage{"checked_out_by": raw(nil)}})
	if err != nil {
		return Held{}, err
	}
	return r.held(rec, said)
}

// heldFile starts an action on a file, which must be live.
func (s *Service) heldFile(ctx context.Context, c Caller, id string) (*run, *syncer.Record, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, nil, &apperr.Error{Kind: apperr.Invalid, Field: "file", Message: "Give the file's ID."}
	}
	r, err := s.start(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	rec, err := s.sync.Get(ctx, c.User, c.Workspace, "file", id)
	if err != nil {
		return nil, nil, err
	}
	if !live(*rec) {
		return nil, nil, &apperr.Error{Kind: apperr.Invalid, Field: "file", Message: "That file is in the trash. Bring it back first."}
	}
	return r, rec, nil
}

// held answers with the file and the version it shows: its newest live one.
func (r *run) held(rec *syncer.Record, said string) (Held, error) {
	versions, err := r.all("file_version", map[string]string{"file_id": rec.ID})
	if err != nil {
		return Held{}, err
	}
	out := Held{File: rec, Batch: r.batch, Said: said}
	for i := range versions {
		v := &versions[i]
		if !live(*v) {
			continue
		}
		if out.Version == nil || versionNumber(*v) > versionNumber(*out.Version) {
			out.Version = v
		}
	}
	return out, nil
}

func versionNumber(rec syncer.Record) int64 {
	if n := number(rec.Fields["number"]); n != nil {
		return *n
	}
	return 0
}
