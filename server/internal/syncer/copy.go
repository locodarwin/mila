package syncer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/apperr"
	"github.com/locodarwin/mila/server/internal/authz"
	"github.com/locodarwin/mila/server/internal/store/sqlitedb"
)

// Where single tasks or pages of a copy go (CopyRequest.Into), besides a
// project of the workspace copied to.
const (
	// IntoSame puts them where they are now: a project of the same name
	// (joined, or made), the Inbox, or the workspace's wiki.
	IntoSame = ""
	// IntoInbox puts tasks in the Inbox.
	IntoInbox = "inbox"
	// IntoWiki puts pages in the workspace's own wiki.
	IntoWiki = "wiki"
)

// MaxCopyRows bounds what one copy writes.
const MaxCopyRows = 200_000

// CopyRequest says what to copy from one workspace into another, both the
// caller's as a member (not a guest).
type CopyRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Everything is every project (archived ones too), the Inbox and the
	// workspace's wiki.
	Everything bool     `json:"everything,omitempty"`
	Inbox      bool     `json:"inbox,omitempty"`
	Wiki       bool     `json:"wiki,omitempty"`
	Projects   []string `json:"projects,omitempty"`
	// Tasks are single tasks, each with its subtasks, and Pages single
	// wiki pages, each with its subpages. They go where Into says.
	Tasks []string `json:"tasks,omitempty"`
	Pages []string `json:"pages,omitempty"`
	Into  string   `json:"into,omitempty"`
	// Move sends the originals to the trash once the copy is complete.
	Move bool `json:"move,omitempty"`
}

// CopyReport says what a copy brings, or would bring.
type CopyReport struct {
	// Copied counts rows by entity made in the workspace copied to, and
	// Left those left out: assignments and time of people who are not in
	// it, dependencies on tasks that do not come, rows that do not fit.
	Copied map[string]int `json:"copied"`
	Left   map[string]int `json:"left"`
	// Credited counts rows by people who are not in the workspace copied
	// to, credited to the person copying.
	Credited int `json:"credited"`
	// Joined names the projects joined by name, and Made those made.
	Joined []string `json:"joined"`
	Made   []string `json:"made"`
	// Views and Automations count what stays behind with the projects copied.
	Views       int `json:"views"`
	Automations int `json:"automations"`
	// Moved counts what goes to the trash of the workspace copied from:
	// projects, tasks, pages and Workspace Files' folders and files, each
	// with what is under it.
	Moved int `json:"moved"`
	// Locked counts the originals a moving copy leaves where they are,
	// since they are, or hold, a locked page: a project whose wiki has
	// one, or a page that is locked or has one under it.
	Locked int `json:"locked,omitempty"`
}

// copySpace makes a copy's IDs from its seed and the rows copied.
var copySpace = uuid.MustParse("9b2d3e0c-6f15-4a1e-8c55-2f0a7b4e1d93")

func copyID(seed, what string) string {
	return uuid.NewSHA1(copySpace, []byte(seed+"/"+what)).String()
}

// copyNames are the entities a copy reads from the workspace copied from.
var copyNames = []string{"project", "status", "label", "custom_field", "saved_view", "task", "task_label", "task_dependency",
	"task_assignee", "checklist_item", "comment", "page", "page_thread", "page_comment", "attachment", "page_attachment",
	"page_drawing", "drawing_shape", "folder", "file", "file_version", "task_file", "page_file", "my_day_entry", "reminder",
	"custom_field_value", "time_entry", "project_time_entry", "automation"}

// fold is a name as a copy matches it: trimmed, any case.
func fold(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func strOf(r *row, k string) string { v, _ := r.values[k].(string); return v }

// nilIfEmpty is a reference that may be empty, as a row holds it.
func nilIfEmpty(id string) any {
	if id == "" {
		return nil
	}
	return id
}

// copying is a copy as it is worked out.
type copying struct {
	s      *Service
	ctx    context.Context
	userID string
	req    CopyRequest
	seed   string
	items  bool // single tasks or pages

	rows map[string][]*row
	byID map[string]map[string]*row
	dest map[string][]*row

	projectSel, taskSel, pageSel map[string]bool
	taskRoot, pageRoot           map[string]bool
	inbox, wiki                  bool
	intoProject                  string

	// destOf is the project there a project here joins; newProject marks
	// those made.
	destOf     map[string]string
	newProject map[string]bool
	include    map[string][]*row
	// pre maps IDs here to rows there, and IDs there to themselves.
	pre   map[string]string
	stubs []*restoring
	// mains are the main pages there, by the wiki's project there ("" for
	// the workspace's), once looked at; nil where there is none.
	mains map[string]*row
	ids   *idMap
	rep   *CopyReport
	// fields are the choice fields matched to one there; valueOK marks the
	// field values that come.
	fields  map[string]*fieldMatch
	valueOK map[string]bool

	members map[string]bool
	// bytes are the files' versions copied, which the workspace copied to
	// must have room for.
	bytes int64
	// made are the pages the copy makes there, by ID.
	made map[string]bool
}

// Copy copies projects, the Inbox, the wiki, or single tasks and pages from
// one workspace into another, giving every row a new ID made from seed (so
// a copy cut short and run again with the same seed meets the rows it made
// rather than making them twice). Projects join one of the same name or
// come new; statuses, labels and fields are matched by name, made where
// missing. People who are in both workspaces keep their work; anyone
// else's is credited to the caller, and their assignments and time stay
// behind. With dry it only reports what would happen.
func (s *Service) Copy(ctx context.Context, userID string, req CopyRequest, seed string, dry bool) (CopyReport, error) {
	rep := CopyReport{Copied: map[string]int{}, Left: map[string]int{}, Joined: []string{}, Made: []string{}}
	c := &copying{s: s, ctx: ctx, userID: userID, req: req, seed: seed, rep: &rep,
		items: len(req.Tasks) > 0 || len(req.Pages) > 0,
		rows:  map[string][]*row{}, byID: map[string]map[string]*row{}, dest: map[string][]*row{},
		projectSel: map[string]bool{}, taskSel: map[string]bool{}, pageSel: map[string]bool{},
		taskRoot: map[string]bool{}, pageRoot: map[string]bool{},
		destOf: map[string]string{}, newProject: map[string]bool{}, include: map[string][]*row{},
		pre: map[string]string{}, mains: map[string]*row{}, members: map[string]bool{userID: true},
		fields: map[string]*fieldMatch{}, valueOK: map[string]bool{}}
	if req.From == req.To {
		return rep, apperr.New(apperr.Invalid, "Choose two different workspaces.")
	}
	src, err := s.viewer(ctx, s.st, userID, req.From)
	if err != nil {
		return rep, err
	}
	dst, err := s.viewer(ctx, s.st, userID, req.To)
	if err != nil {
		return rep, err
	}
	if src.guest() || dst.guest() {
		return rep, apperr.New(apperr.Forbidden, "Copying needs you to be a member of both workspaces, not a guest.")
	}
	if !authz.Can(dst.role, authz.EditContent) || (req.Move && !authz.Can(src.role, authz.EditContent)) {
		return rep, apperr.New(apperr.Forbidden, "Your role in one of the workspaces does not allow that.")
	}
	if !c.items && !req.Everything && !req.Inbox && !req.Wiki && len(req.Projects) == 0 {
		return rep, apperr.New(apperr.Invalid, "Choose what to copy.")
	}
	if len(req.Tasks) > 0 && req.Into == IntoWiki {
		return rep, apperr.New(apperr.Invalid, "Tasks go to the Inbox or a project, not a wiki.")
	}
	if len(req.Pages) > 0 && req.Into == IntoInbox {
		return rep, apperr.New(apperr.Invalid, "Pages go to a wiki, not the Inbox.")
	}
	err = s.visible(ctx, src, req.From, copyNames, false, func(e *entity, r *row) {
		c.rows[e.name] = append(c.rows[e.name], r)
		if c.byID[e.name] == nil {
			c.byID[e.name] = map[string]*row{}
		}
		c.byID[e.name][r.id] = r
	})
	if err != nil {
		return rep, err
	}
	err = s.visible(ctx, dst, req.To, []string{"project", "status", "label", "custom_field"}, false, func(e *entity, r *row) {
		c.dest[e.name] = append(c.dest[e.name], r)
	})
	if err != nil {
		return rep, err
	}
	if err := c.choose(); err != nil {
		return rep, err
	}
	c.ids = &idMap{fresh: true, people: map[string]string{}, memo: map[string]string{}, derive: map[string]func() string{},
		busy: map[string]bool{}, workspace: req.To, gen: func(old string) string { return copyID(seed, old) }}
	c.matchProjects()
	c.matchStatuses()
	c.matchLabels()
	updates, err := c.matchFields()
	if err != nil {
		return rep, err
	}
	c.attached()
	byEntity, err := c.read()
	if err != nil {
		return rep, err
	}
	mainUpdates, err := c.wikis(byEntity)
	if err != nil {
		return rep, err
	}
	updates = append(updates, mainUpdates...)
	for k, v := range c.pre {
		c.ids.memo[k] = v
	}
	ids := c.ids
	ids.deriveFrom(byEntity)
	for _, name := range syncOrder {
		for _, r := range byEntity[name] {
			if !r.paired && !r.existing {
				ids.of(r.id)
			}
		}
	}
	for _, name := range syncOrder {
		for _, r := range byEntity[name] {
			if !r.existing {
				ids.rewrite(entities[name], r)
			}
		}
	}
	text := func(r *restoring, field string) {
		if t, ok := r.values[field].(string); ok {
			r.values[field] = ids.text(t, req.From, req.To)
		}
	}
	for _, k := range docKinds {
		for _, r := range byEntity[k.target] {
			text(r, k.field)
		}
	}
	for _, name := range []string{"comment", "page_comment"} {
		for _, r := range byEntity[name] {
			text(r, "body")
		}
	}
	for _, r := range updates {
		text(r, "body")
	}
	for _, r := range c.stubs {
		byEntity[r.e.name] = append(byEntity[r.e.name], r)
	}
	ordered, err := settle(byEntity, func(name string) { rep.Left[name]++ })
	if err != nil {
		return rep, err
	}
	if len(ordered) > MaxCopyRows {
		return rep, apperr.New(apperr.Invalid, "That is more than one copy takes (%d rows). Copy a project at a time.", MaxCopyRows)
	}
	if c.bytes > 0 {
		limits, err := s.FileLimits(ctx)
		if err != nil {
			return rep, err
		}
		used, err := s.FilesUsed(ctx, req.To)
		if err != nil {
			return rep, err
		}
		if limits.Workspace > 0 && used+c.bytes > limits.Workspace {
			return rep, apperr.New(apperr.Invalid, "The files that would come take more room than the workspace copied to has left for files.")
		}
	}
	moves := c.moves()
	if dry {
		for _, r := range ordered {
			rep.Copied[r.e.name]++
		}
		if req.Move {
			rep.Moved = len(moves)
			for _, m := range moves {
				if held, err := c.heldByLock(m); err != nil {
					return rep, err
				} else if held {
					rep.Moved--
					if m.counts {
						rep.Locked++
					}
				}
			}
		}
		return rep, nil
	}

	// Written as the caller, or as the person whose work a row is. Who
	// locked a page is not who made it: a copy of a locked page is the
	// caller's, and keeps its lock.
	actor := func(r *restoring) *viewer {
		for _, f := range r.e.fields {
			if f.name == "locked_by" {
				continue
			}
			if u, ok := r.values[f.name].(string); ok && f.kind == kSelf && u != userID {
				return &viewer{userID: u, role: authz.Owner, server: true}
			}
		}
		return dst
	}
	// The pages the copy makes: what hangs off one comes with its lock.
	made := map[string]bool{}
	for _, r := range ordered {
		if r.e.name == "page" {
			made[r.id] = true
		}
	}
	c.made = made
	for _, r := range append(ordered, updates...) {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		key := "row/" + r.id
		if r.exists {
			key = "update/" + r.e.name + "/" + r.id
		}
		ok, err := c.write(req.To, actor(r), r, key, true)
		if err != nil {
			return rep, err
		}
		switch {
		case !ok:
			rep.Left[r.e.name]++
		case !r.exists:
			rep.Copied[r.e.name]++
		}
	}
	if err := s.changed(ctx, req.To); err != nil {
		return rep, err
	}
	if !req.Move {
		return rep, nil
	}
	at := s.now()
	for _, m := range moves {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		// A locked page stays where it is, with what holds it: the pages
		// above it, and its project.
		if held, err := c.heldByLock(m); err != nil {
			return rep, err
		} else if held {
			if m.counts {
				rep.Locked++
			}
			continue
		}
		r := &restoring{row: &row{id: m.id, values: map[string]any{"deleted_at": at}, exists: true}, e: entities[m.entity], given: []string{"deleted_at"}}
		ok, err := c.write(req.From, src, r, "move/"+m.id, false)
		if err != nil {
			return rep, err
		}
		if ok && m.counts {
			rep.Moved++
		}
	}
	return rep, s.changed(ctx, req.From)
}

// heldByLock says an original a moving copy would send to the trash is, or
// holds, a locked page: a project whose wiki has one, or a page that is
// locked or has one under it. It stays where it is.
func (c *copying) heldByLock(m move) (bool, error) {
	d := c.s.st.DB()
	switch m.entity {
	case "project":
		var n int
		err := d.QueryRowContext(c.ctx, rebind(d.Dialect, `SELECT COUNT(*) FROM pages
			WHERE project_id = ? AND deleted_at IS NULL AND locked_by IS NOT NULL`), m.id).Scan(&n)
		return n > 0, err
	case "page":
		_, locked, _, err := pageLock(c.ctx, d, d.Dialect, m.id, "")
		if err != nil || locked {
			return locked, err
		}
		_, under, err := lockedUnder(c.ctx, d, d.Dialect, m.id)
		return under, err
	}
	return false, nil
}

// write applies one row of a copy as an op of the server's: one of many
// made at once, so (copied) nobody is told and no rule starts. Its op's ID
// is made from the seed, so writing it again is no change.
func (c *copying) write(workspace string, v *viewer, r *restoring, key string, copied bool) (bool, error) {
	fields := make(map[string]json.RawMessage, len(r.given))
	for _, name := range r.given {
		raw, err := json.Marshal(jsonValue(r.values[name]))
		if err != nil {
			return false, err
		}
		fields[name] = raw
	}
	op := Op{OpID: copyID(c.seed, key), Entity: r.e.name, ID: r.id, HLC: serverHLC(c.s.now()), Fields: fields,
		trusted: true, copied: copied, Bulk: copied}
	if copied {
		op.copyPages = c.made
	}
	res, _, err := c.s.apply(c.ctx, v, workspace, op)
	if err != nil {
		return false, err
	}
	if res.Status == "rejected" {
		c.s.log.Info("copy: a row left out", "entity", r.e.name, "why", res.Message)
		return false, nil
	}
	return true, nil
}

// changed tells the workspace's devices and the watchers that its log grew.
func (s *Service) changed(ctx context.Context, workspaceID string) error {
	seq, err := s.st.GetChangeSeq(ctx, workspaceID)
	if err != nil {
		return err
	}
	if s.notify != nil {
		s.notify.Changed(workspaceID, seq)
	}
	if s.watch != nil {
		s.watch.Committed()
	}
	return nil
}

// there says whether a task or page is out of the trash: everything above
// it is too, and its project.
func (c *copying) there(entity string) func(r *row) bool {
	memo := map[string]bool{}
	var f func(r *row, depth int) bool
	f = func(r *row, depth int) bool {
		if v, ok := memo[r.id]; ok {
			return v
		}
		ok := depth < 100
		if p := strOf(r, "project_id"); ok && p != "" && c.byID["project"][p] == nil {
			ok = false
		}
		if parent := strOf(r, "parent_id"); ok && parent != "" {
			up := c.byID[entity][parent]
			ok = up != nil && f(up, depth+1)
		}
		memo[r.id] = ok
		return ok
	}
	return func(r *row) bool { return f(r, 0) }
}

// choose works out the projects, tasks and pages chosen, and checks Into.
func (c *copying) choose() error {
	req := c.req
	c.inbox, c.wiki = req.Inbox || req.Everything, req.Wiki || req.Everything
	if req.Everything {
		for _, p := range c.rows["project"] {
			c.projectSel[p.id] = true
		}
	}
	for _, id := range req.Projects {
		if c.byID["project"][id] == nil {
			return apperr.New(apperr.NotFound, "One of the projects chosen is not there any more.")
		}
		c.projectSel[id] = true
	}
	taskThere, pageThere := c.there("task"), c.there("page")
	for _, t := range c.rows["task"] {
		p := strOf(t, "project_id")
		if taskThere(t) && ((p != "" && c.projectSel[p]) || (p == "" && c.inbox)) {
			c.taskSel[t.id] = true
		}
	}
	for _, pg := range c.rows["page"] {
		p := strOf(pg, "project_id")
		if pageThere(pg) && ((p != "" && c.projectSel[p]) || (p == "" && c.wiki)) {
			c.pageSel[pg.id] = true
		}
	}
	under := func(entity string) map[string][]*row {
		out := map[string][]*row{}
		for _, r := range c.rows[entity] {
			out[strOf(r, "parent_id")] = append(out[strOf(r, "parent_id")], r)
		}
		return out
	}
	subtasks, subpages := under("task"), under("page")
	var tree func(sel map[string]bool, under map[string][]*row, r *row)
	tree = func(sel map[string]bool, under map[string][]*row, r *row) {
		if sel[r.id] {
			return
		}
		sel[r.id] = true
		for _, x := range under[r.id] {
			tree(sel, under, x)
		}
	}
	for _, id := range req.Tasks {
		t := c.byID["task"][id]
		if t == nil || !taskThere(t) {
			return apperr.New(apperr.NotFound, "One of the tasks chosen is not there any more.")
		}
		tree(c.taskSel, subtasks, t)
	}
	for _, id := range req.Pages {
		pg := c.byID["page"][id]
		if pg == nil || !pageThere(pg) {
			return apperr.New(apperr.NotFound, "One of the pages chosen is not there any more.")
		}
		tree(c.pageSel, subpages, pg)
	}
	if c.items {
		for id := range c.taskSel {
			if !c.taskSel[strOf(c.byID["task"][id], "parent_id")] {
				c.taskRoot[id] = true
			}
		}
		for id := range c.pageSel {
			if !c.pageSel[strOf(c.byID["page"][id], "parent_id")] {
				c.pageRoot[id] = true
			}
		}
		if req.Into != IntoSame && req.Into != IntoInbox && req.Into != IntoWiki {
			for _, p := range c.dest["project"] {
				if p.id == req.Into {
					c.intoProject = p.id
				}
			}
			if c.intoProject == "" {
				return apperr.New(apperr.NotFound, "The project to copy into is not there any more.")
			}
		}
	}
	return nil
}

// rootOf is the top of a single task's or page's tree, or nil.
func (c *copying) rootOf(entity string, r *row) *row {
	roots := c.taskRoot
	if entity == "page" {
		roots = c.pageRoot
	}
	for depth := 0; r != nil && depth < 100; depth++ {
		if roots[r.id] {
			return r
		}
		r = c.byID[entity][strOf(r, "parent_id")]
	}
	return nil
}

// stub marks a row already there, so references to it hold.
func (c *copying) stub(entity, id string, values map[string]any) {
	c.pre[id] = id
	c.stubs = append(c.stubs, &restoring{row: &row{id: id, values: values, exists: true}, e: entities[entity], existing: true})
}

// matchProjects joins each project needed to the one of its name there
// (one not archived first), or makes it.
func (c *copying) matchProjects() {
	byName := map[string]*row{}
	for _, p := range c.dest["project"] {
		k := fold(strOf(p, "name"))
		if q := byName[k]; q == nil || (q.values["archived_at"] != nil && p.values["archived_at"] == nil) {
			byName[k] = p
		}
		c.stub("project", p.id, map[string]any{})
	}
	needed := map[string]bool{}
	for id := range c.projectSel {
		needed[id] = true
	}
	if c.items && c.req.Into == IntoSame {
		for id := range c.taskRoot {
			if p := strOf(c.byID["task"][id], "project_id"); p != "" {
				needed[p] = true
			}
		}
		for id := range c.pageRoot {
			if p := strOf(c.byID["page"][id], "project_id"); p != "" {
				needed[p] = true
			}
		}
	}
	for _, p := range c.rows["project"] {
		if !needed[p.id] {
			continue
		}
		if d := byName[fold(strOf(p, "name"))]; d != nil {
			c.destOf[p.id] = d.id
			c.pre[p.id] = d.id
			c.rep.Joined = append(c.rep.Joined, strOf(d, "name"))
			continue
		}
		c.newProject[p.id] = true
		c.include["project"] = append(c.include["project"], p)
		c.rep.Made = append(c.rep.Made, strOf(p, "name"))
	}
}

// taskGoes is where a task goes: a project here that comes new or joins
// (here), or a project there (there), or the Inbox (both empty).
func (c *copying) taskGoes(t *row) (here, there string) {
	if top := c.rootOf("task", t); c.items && top != nil {
		switch {
		case c.req.Into == IntoInbox:
			return "", ""
		case c.intoProject != "":
			return "", c.intoProject
		}
		t = top
	}
	p := strOf(t, "project_id")
	if d := c.destOf[p]; d != "" {
		return "", d
	}
	return p, ""
}

// matchStatuses: a new project brings its own; a task going to a project
// there gets the status of the same name there, made if missing.
func (c *copying) matchStatuses() {
	byName := map[string]map[string]string{}
	for _, st := range c.dest["status"] {
		p := strOf(st, "project_id")
		if byName[p] == nil {
			byName[p] = map[string]string{}
		}
		if byName[p][fold(strOf(st, "name"))] == "" {
			byName[p][fold(strOf(st, "name"))] = st.id
		}
		c.stub("status", st.id, map[string]any{"project_id": p})
	}
	made := map[string]bool{}
	for _, st := range c.rows["status"] {
		if c.newProject[strOf(st, "project_id")] {
			c.include["status"] = append(c.include["status"], st)
			made[st.id] = true
		}
	}
	for _, t := range c.rows["task"] {
		if !c.taskSel[t.id] {
			continue
		}
		c.include["task"] = append(c.include["task"], t)
		st := c.byID["status"][strOf(t, "status_id")]
		_, there := c.taskGoes(t)
		if st == nil || there == "" || made[st.id] || c.pre[st.id] != "" {
			continue
		}
		if id := byName[there][fold(strOf(st, "name"))]; id != "" {
			c.pre[st.id] = id
			continue
		}
		// Made in the project there.
		cp := &row{id: st.id, values: cloneValues(st.values), clocks: st.clocks}
		cp.values["project_id"] = there
		c.include["status"] = append(c.include["status"], cp)
		made[st.id] = true
	}
}

func cloneValues(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// matchLabels matches the labels the tasks copied carry by name, and
// makes those missing.
func (c *copying) matchLabels() {
	byName := map[string]string{}
	for _, l := range c.dest["label"] {
		if byName[fold(strOf(l, "name"))] == "" {
			byName[fold(strOf(l, "name"))] = l.id
		}
		c.stub("label", l.id, map[string]any{})
	}
	used := map[string]bool{}
	for _, tl := range c.rows["task_label"] {
		if c.taskSel[strOf(tl, "task_id")] {
			used[strOf(tl, "label_id")] = true
		}
	}
	for _, l := range c.rows["label"] {
		if !used[l.id] {
			continue
		}
		if id := byName[fold(strOf(l, "name"))]; id != "" {
			c.pre[l.id] = id
			continue
		}
		c.include["label"] = append(c.include["label"], l)
	}
}

// fieldMatch is a field here matched to one there.
type fieldMatch struct {
	// options maps a choice here to the one of its name there.
	options map[string]string
}

// matchFields matches the fields the tasks copied have values for, by
// name and type, in the workspace or the project they go to; those
// missing are made. A new project brings all of its own. A matched
// choice field gains the choices it lacks; the updates say so.
func (c *copying) matchFields() ([]*restoring, error) {
	type key struct{ project, name, kind string }
	there := map[key]*row{}
	for _, f := range c.dest["custom_field"] {
		k := key{strOf(f, "project_id"), fold(strOf(f, "name")), strOf(f, "type")}
		if there[k] == nil {
			there[k] = f
		}
		c.stub("custom_field", f.id, map[string]any{"project_id": f.values["project_id"]})
	}
	done := map[string]bool{}
	for _, f := range c.rows["custom_field"] {
		if c.newProject[strOf(f, "project_id")] {
			c.include["custom_field"] = append(c.include["custom_field"], f)
			done[f.id] = true
		}
	}
	var updates []*restoring
	for _, v := range c.rows["custom_field_value"] {
		t := c.byID["task"][strOf(v, "task_id")]
		f := c.byID["custom_field"][strOf(v, "field_id")]
		if t == nil || f == nil || !c.taskSel[t.id] {
			continue
		}
		here, to := c.taskGoes(t)
		scope := ""
		if fp := strOf(f, "project_id"); fp != "" {
			if here == "" && to == "" {
				continue // to the Inbox, where a project's field doesn't apply
			}
			if here != "" {
				// With its project, made whole.
				c.valueOK[v.id] = true
				continue
			}
			scope = to
		}
		c.valueOK[v.id] = true
		if done[f.id] {
			continue
		}
		done[f.id] = true
		m := there[key{scope, fold(strOf(f, "name")), strOf(f, "type")}]
		if m == nil {
			cp := &row{id: f.id, values: cloneValues(f.values), clocks: f.clocks}
			cp.values["project_id"] = nilIfEmpty(scope)
			c.include["custom_field"] = append(c.include["custom_field"], cp)
			continue
		}
		c.pre[f.id] = m.id
		if kind := strOf(f, "type"); kind == "select" || kind == "multi_select" {
			mapped, list, added := matchOptions(f, m, func(id string) string { return copyID(c.seed, f.id+"/"+id) })
			c.fields[f.id] = &fieldMatch{options: mapped}
			if added {
				updates = append(updates, &restoring{row: &row{id: m.id, values: map[string]any{"options": list}, exists: true},
					e: entities["custom_field"], given: []string{"options"}})
			}
		}
	}
	return updates, nil
}

func choicesOf(r *row) []map[string]any {
	var out []map[string]any
	if t, ok := r.values["options"].(jsonText); ok {
		_ = json.Unmarshal([]byte(t), &out)
	}
	return out
}

// matchOptions maps a choice field's choices here to those of the same
// name there, and adds the ones missing there, under their own IDs unless
// taken. It returns the choices there as they become.
func matchOptions(here, there *row, fresh func(id string) string) (map[string]string, jsonText, bool) {
	mine, theirs := choicesOf(here), choicesOf(there)
	byName, taken := map[string]string{}, map[string]bool{}
	for _, o := range theirs {
		id, _ := o["id"].(string)
		name, _ := o["name"].(string)
		taken[id] = true
		if byName[fold(name)] == "" {
			byName[fold(name)] = id
		}
	}
	mapped := map[string]string{}
	added := false
	for _, o := range mine {
		id, _ := o["id"].(string)
		name, _ := o["name"].(string)
		if to := byName[fold(name)]; to != "" {
			mapped[id] = to
			continue
		}
		to := id
		if taken[to] {
			to = fresh(id)
		}
		taken[to], byName[fold(name)], mapped[id] = true, to, to
		o["id"] = to
		theirs = append(theirs, o)
		added = true
	}
	raw, _ := json.Marshal(theirs)
	return mapped, jsonText(raw), added
}

// attached gathers what hangs off the tasks and pages copied, and counts
// the views and rules that stay behind.
func (c *copying) attached() {
	for _, name := range []string{"task_label", "task_dependency", "task_assignee", "checklist_item", "comment", "attachment",
		"task_file", "my_day_entry", "reminder", "custom_field_value", "time_entry"} {
		for _, r := range c.rows[name] {
			if !c.taskSel[strOf(r, "task_id")] || (name == "custom_field_value" && !c.valueOK[r.id]) {
				continue
			}
			c.include[name] = append(c.include[name], r)
		}
	}
	for _, pg := range c.rows["page"] {
		if c.pageSel[pg.id] {
			c.include["page"] = append(c.include["page"], pg)
		}
	}
	for _, name := range []string{"page_thread", "page_comment", "page_attachment", "page_drawing", "drawing_shape", "page_file"} {
		for _, r := range c.rows[name] {
			if c.pageSel[strOf(r, "page_id")] {
				c.include[name] = append(c.include[name], r)
			}
		}
	}
	// A project's files come with it, and with everything Workspace
	// Files too; the versions share the bytes stored here.
	files := map[string]bool{}
	for _, name := range []string{"folder", "file"} {
		for _, r := range c.rows[name] {
			if c.filesSel(strOf(r, "project_id")) {
				c.include[name] = append(c.include[name], r)
				files[r.id] = name == "file"
			}
		}
	}
	for _, r := range c.rows["file_version"] {
		if files[strOf(r, "file_id")] {
			c.include["file_version"] = append(c.include["file_version"], r)
			c.bytes += r.values["size"].(int64)
		}
	}
	for _, r := range c.rows["project_time_entry"] {
		if c.projectSel[strOf(r, "project_id")] {
			c.include["project_time_entry"] = append(c.include["project_time_entry"], r)
		}
	}
	for _, v := range c.rows["saved_view"] {
		if p := strOf(v, "project_id"); (p != "" && c.projectSel[p]) || (p == "" && c.req.Everything) {
			c.rep.Views++
		}
	}
	for _, a := range c.rows["automation"] {
		if p := strOf(a, "project_id"); (p != "" && c.projectSel[p]) || (p == "" && c.req.Everything) {
			c.rep.Automations++
		}
	}
}

// filesSel says whether the files of a project, or with "" Workspace
// Files, come: a project's with it, and Workspace Files with everything.
// Single tasks and pages bring none, so their links stay behind.
func (c *copying) filesSel(project string) bool {
	if c.items {
		return false
	}
	if project == "" {
		return c.req.Everything
	}
	return c.projectSel[project]
}

// member says whether someone is in the workspace copied to.
func (c *copying) member(id string) (bool, error) {
	if v, ok := c.members[id]; ok {
		return v, nil
	}
	_, err := c.s.st.GetMembership(c.ctx, sqlitedb.GetMembershipParams{WorkspaceID: c.req.To, UserID: id})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	c.members[id] = err == nil
	return err == nil, nil
}

// read reads each row as an export's would be read, then its people: work
// by someone in both workspaces stays theirs; anyone else's is the
// caller's, and their assignments, time and field values stay behind.
func (c *copying) read() (map[string][]*restoring, error) {
	now := c.s.now()
	nowHLC := serverHLC(now)
	byEntity := map[string][]*restoring{}
	for _, name := range syncOrder {
		e := entities[name]
	rows:
		for _, r := range c.include[name] {
			rr, ok := checkRow(e, r.snapshot(e), now, nowHLC)
			if !ok {
				c.rep.Left[name]++
				continue
			}
			if name == "file" {
				// A copy is a file of its own, which nobody has checked out.
				rr.values["checked_out_by"], rr.values["checked_out_at"] = nil, nil
			}
			for _, f := range e.fields {
				u, ok := rr.values[f.name].(string)
				if !ok || (f.kind != kSelf && f.kind != kMember) || u == c.userID {
					continue
				}
				in, err := c.member(u)
				if err != nil {
					return nil, err
				}
				switch {
				case in:
				case f.kind == kMember || name == "time_entry" || name == "project_time_entry":
					c.rep.Left[name]++
					continue rows
				default:
					rr.values[f.name] = c.userID
					c.rep.Credited++
				}
			}
			rr.values["deleted_at"] = nil
			switch name {
			case "custom_field_value":
				keep, err := c.value(rr)
				if err != nil {
					return nil, err
				}
				if !keep {
					c.rep.Left[name]++
					continue rows
				}
			case "task":
				here, there := c.taskGoes(r)
				switch {
				case here == "" && there == "":
					rr.values["project_id"], rr.values["status_id"] = nil, nil
				case there != "":
					rr.values["project_id"] = there
				}
				if c.taskRoot[r.id] {
					rr.values["parent_id"] = nil
				}
			case "project":
				if c.items {
					rr.values["archived_at"] = nil
				}
			case "page_thread":
				// Found again by its words, as an import's are.
				rr.values["anchor"] = ""
			}
			byEntity[name] = append(byEntity[name], rr)
		}
	}
	return byEntity, nil
}

// value points a field's value at the choices there, and keeps a person's
// only if they are there.
func (c *copying) value(r *restoring) (bool, error) {
	fieldID, _ := r.values["field_id"].(string)
	f := c.byID["custom_field"][fieldID]
	raw, _ := r.values["value"].(jsonText)
	if f == nil {
		return false, nil
	}
	switch strOf(f, "type") {
	case "user":
		var u string
		if json.Unmarshal([]byte(raw), &u) != nil {
			return false, nil
		}
		return c.member(u)
	case "select", "multi_select":
		m := c.fields[f.id]
		if m == nil {
			return true, nil
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			return false, nil
		}
		switch x := v.(type) {
		case string:
			v = m.options[x]
		case []any:
			for i := range x {
				if s, ok := x[i].(string); ok {
					x[i] = m.options[s]
				}
			}
		}
		out, err := json.Marshal(v)
		if err != nil {
			return false, err
		}
		r.values["value"] = jsonText(out)
	}
	return true, nil
}

// wikis puts the pages copied in their wikis there. A wiki copied whole
// brings its main page's text to the main page there (made if missing),
// or, when that one has text of its own, as a page under it named after
// the wiki. Single pages go under the main page of the wiki they go to.
// It returns the main pages there given text.
func (c *copying) wikis(byEntity map[string][]*restoring) ([]*restoring, error) {
	var updates []*restoring
	from, err := c.s.st.GetWorkspace(c.ctx, c.req.From)
	if err != nil {
		return nil, err
	}
	nameOf := func(pg *row) string {
		if p := c.byID["project"][strOf(pg, "project_id")]; p != nil {
			return strOf(p, "name")
		}
		return from.Name
	}
	// The wiki a page goes to: a project here (new, read through the IDs)
	// or there, "" for the workspace's.
	wikiOf := func(pg *row) (here, there string) {
		if top := c.rootOf("page", pg); c.items && top != nil {
			switch {
			case c.req.Into == IntoWiki:
				return "", ""
			case c.intoProject != "":
				return "", c.intoProject
			}
			pg = top
		}
		p := strOf(pg, "project_id")
		if c.newProject[p] {
			return p, ""
		}
		return "", c.destOf[p]
	}
	// The main page there, if any and not made by this copy.
	mainThere := func(there string) (*row, error) {
		if r, ok := c.mains[there]; ok {
			return r, nil
		}
		scope := there
		if scope == "" {
			scope = c.req.To
		}
		d := c.s.st.DB()
		r, err := loadRow(c.ctx, d, d.Dialect, entities["page"], MainPageID(scope))
		if err != nil {
			return nil, err
		}
		if !r.exists || r.values["deleted_at"] != nil || r.workspaceID != c.req.To {
			r = nil
		} else {
			c.stub("page", r.id, map[string]any{"project_id": r.values["project_id"], "parent_id": nil})
		}
		c.mains[there] = r
		return r, nil
	}
	made := map[string]bool{}
	var mains []*restoring
	// madeMain makes the main page of a wiki there that has none, by its
	// project there ("" for the workspace's), unless made already.
	madeMain := func(key, project string) {
		if made[key] {
			return
		}
		made[key] = true
		id := MainPageID(orWorkspace(project, c.req.To))
		c.pre[id] = id
		if project != "" {
			c.pre[project] = project
		}
		mains = append(mains, &restoring{row: &row{id: id,
			values: map[string]any{"project_id": nilIfEmpty(project), "parent_id": nil, "title": "", "body": "", "sort_key": "a0", "deleted_at": nil}},
			e: entities["page"], given: []string{"project_id", "parent_id", "title", "body", "sort_key", "deleted_at"}})
	}
	kept := byEntity["page"][:0]
	for _, r := range byEntity["page"] {
		pg := c.byID["page"][r.id]
		here, there := wikiOf(pg)
		if there != "" {
			r.values["project_id"] = there
		} else if here == "" {
			r.values["project_id"] = nil
		}
		main := strOf(pg, "parent_id") == ""
		root := c.items && c.pageRoot[pg.id]
		var have *row
		if here == "" {
			if have, err = mainThere(there); err != nil {
				return nil, err
			}
		}
		if main && !root {
			// A wiki copied whole: its main page.
			body := strings.TrimSpace(strOf(pg, "body"))
			switch {
			case have == nil && here != "":
				// A new project's: the main page of its wiki, by its new ID.
				c.pre[r.id] = MainPageID(copyID(c.seed, here))
				made["new/"+here] = true
				kept = append(kept, r)
				continue
			case have == nil:
				c.pre[r.id] = MainPageID(orWorkspace(there, c.req.To))
				made[there] = true
				kept = append(kept, r)
				continue
			case have.values["locked_by"] != nil:
				// A locked main page there is left as it is: this one
				// comes as a page under it, as when both have text.
			case body == "":
				c.pre[r.id] = have.id
				continue
			case strings.TrimSpace(strOf(have, "body")) == "":
				c.pre[r.id] = have.id
				updates = append(updates, &restoring{row: &row{id: have.id, values: map[string]any{"body": r.values["body"]}, exists: true},
					e: entities["page"], given: []string{"body"}})
				continue
			}
			// Both have text: it comes as a page under the one there.
			r.values["title"], r.values["parent_id"] = nameOf(pg), have.id
			kept = append(kept, r)
			continue
		}
		if root {
			if main {
				r.values["title"] = nameOf(pg)
			}
			switch {
			case here != "":
				// Under the main page of a new project's wiki, made with it.
				newProject := copyID(c.seed, here)
				madeMain("new/"+here, newProject)
				r.values["parent_id"] = MainPageID(newProject)
			case have != nil:
				r.values["parent_id"] = have.id
			default:
				madeMain(there, there)
				r.values["parent_id"] = MainPageID(orWorkspace(there, c.req.To))
			}
		}
		kept = append(kept, r)
	}
	byEntity["page"] = append(kept, mains...)
	return updates, nil
}

func orWorkspace(project, workspace string) string {
	if project == "" {
		return workspace
	}
	return project
}

// move is an original a moving copy sends to the trash; counts marks the
// ones chosen (rather than a subpage going with its page).
type move struct {
	entity, id string
	counts     bool
}

// moves are the originals a moving copy sends to the trash: the projects
// (their tasks and wikis go with them), the Inbox's tasks and the
// workspace wiki's pages, or the single tasks and pages; a page takes its
// subpages, as deleting one in the app does. A wiki's main page stays.
func (c *copying) moves() []move {
	var out []move
	if c.items {
		for _, t := range c.rows["task"] {
			if c.taskRoot[t.id] {
				out = append(out, move{"task", t.id, true})
			}
		}
		for _, pg := range c.rows["page"] {
			if c.pageSel[pg.id] && strOf(pg, "parent_id") != "" {
				out = append(out, move{"page", pg.id, c.pageRoot[pg.id]})
			}
		}
		return out
	}
	for _, p := range c.rows["project"] {
		if c.projectSel[p.id] {
			out = append(out, move{"project", p.id, true})
		}
	}
	if c.inbox {
		for _, t := range c.rows["task"] {
			if c.taskSel[t.id] && strOf(t, "project_id") == "" && strOf(t, "parent_id") == "" {
				out = append(out, move{"task", t.id, true})
			}
		}
	}
	if c.req.Everything {
		for _, name := range []string{"folder", "file"} {
			parent := map[string]string{"folder": "parent_id", "file": "folder_id"}[name]
			for _, r := range c.rows[name] {
				// Each goes, as deleting a folder in the app takes what it holds.
				if strOf(r, "project_id") == "" {
					out = append(out, move{name, r.id, strOf(r, parent) == ""})
				}
			}
		}
	}
	if c.wiki {
		main := MainPageID(c.req.From)
		for _, pg := range c.rows["page"] {
			if c.pageSel[pg.id] && strOf(pg, "project_id") == "" && strOf(pg, "parent_id") != "" {
				out = append(out, move{"page", pg.id, strOf(pg, "parent_id") == main})
			}
		}
	}
	return out
}
