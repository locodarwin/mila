package syncer_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/locodarwin/mila/server/internal/db"
	"github.com/locodarwin/mila/server/internal/dbtest"
	"github.com/locodarwin/mila/server/internal/ids"
	"github.com/locodarwin/mila/server/internal/recur"
	"github.com/locodarwin/mila/server/internal/syncer"
)

// IDs are one space for every workspace, and some are worked out from
// others. Someone who knows a workspace's IDs (a guest, someone who left)
// cannot take those of its rows to come in a workspace of their own, which
// would keep the real rows from ever being made: a label or person on a
// task, a repeating task's next one and what it copies, a wiki's main page.
func TestWorkedOutIDsCannotBeTakenFromElsewhere(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		victim, attacker := newWorld(t, d), newWorld(t, d)
		project, task, label, item := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
		repeating := newTask(project, nil, "Water the plants")
		repeating["recurrence"] = "FREQ=WEEKLY"
		victim.push("owner",
			op("project", project, later(0), newProject("Garden")),
			op("task", task, later(1), repeating),
			op("label", label, later(1), map[string]any{"name": "Urgent", "color": "red", "sort_key": "a0", "deleted_at": nil}),
			op("checklist_item", item, later(2), map[string]any{"task_id": task, "text": "Ferns", "done": false, "sort_key": "a0", "deleted_at": nil}),
		)
		next := recur.NextTaskID(task)
		copied := recur.HashID(next + "/" + item)

		// The attacker's own project and repeating task, to hang rows on.
		mine, own := uuid.NewString(), uuid.NewString()
		ownRepeating := newTask(mine, nil, "Mine")
		ownRepeating["recurrence"] = "FREQ=WEEKLY"
		attacker.push("owner", op("project", mine, later(3), newProject("Mine")), op("task", own, later(3), ownRepeating))

		taking := map[string]syncer.Op{
			"the next task":              op("task", next, later(4), withSeries(newTask(mine, nil, "Squat"), own)),
			"the next task's checklist":  op("checklist_item", copied, later(4), map[string]any{"task_id": own, "text": "x", "done": false, "sort_key": "a0", "deleted_at": nil}),
			"a pair's ID as a task":      op("task", syncer.PairID(task, label), later(4), newTask(mine, nil, "Squat")),
			"the project's main page":    op("page", syncer.MainPageID(project), later(4), newPage(mine, nil, "Squat")),
			"the workspace's main page":  op("page", syncer.MainPageID(victim.ws), later(4), newPage(nil, nil, "Squat")),
			"a main page's ID as a task": op("task", syncer.MainPageID(project), later(4), newTask(mine, nil, "Squat")),
		}
		for what, o := range taking {
			if res := attacker.push("owner", o)[0]; res.Status != "rejected" {
				t.Errorf("taking %s from another workspace: %s", what, res.Status)
			}
		}
		// Two IDs of the attacker's own whose XOR is the victim's pair, as
		// pair IDs once were: their pair's row is another row now.
		ownTask := uuid.NewString()
		ownLabel := ids.XOR(ids.XOR(ownTask, task), label)
		attacker.push("owner",
			op("task", ownTask, later(5), newTask(mine, nil, "Squat")),
			op("label", ownLabel, later(5), map[string]any{"name": "Squat", "color": "red", "sort_key": "a0", "deleted_at": nil}),
			op("task_label", syncer.PairID(ownTask, ownLabel), later(5), map[string]any{"task_id": ownTask, "label_id": ownLabel, "deleted_at": nil}),
		)

		// The victim makes every one of them.
		done := map[string]any{"completed_at": "2026-11-05T10:00:00Z"}
		wantStatus(t, victim.push("owner", op("task", task, later(6), done))[0], "applied")
		// In order: the next task before its checklist.
		for _, m := range []struct {
			what string
			op   syncer.Op
		}{
			{"a label on the task", op("task_label", syncer.PairID(task, label), later(7), map[string]any{"task_id": task, "label_id": label, "deleted_at": nil})},
			{"the next task", op("task", next, later(7), withSeries(newTask(project, nil, "Water the plants"), task))},
			{"its checklist", op("checklist_item", copied, later(8), map[string]any{"task_id": next, "text": "Ferns", "done": false, "sort_key": "a0", "deleted_at": nil})},
			{"the project's wiki", op("page", syncer.MainPageID(project), later(7), newPage(project, nil, "Garden"))},
			{"the workspace's wiki", op("page", syncer.MainPageID(victim.ws), later(7), newPage(nil, nil, "Team"))},
		} {
			if res := victim.push("owner", m.op)[0]; res.Status != "applied" {
				t.Errorf("making %s: %s (%s)", m.what, res.Status, res.Message)
			}
		}
	})
}

func withSeries(task map[string]any, series string) map[string]any {
	task["series_id"] = series
	return task
}

// An import that keeps its IDs cannot take them either: an export can be
// anyone's making. A row under an ID that rows here work out (a task's next
// one, even some occurrences on along a series, the copy of its checklist
// item or reminder, a project's or workspace's main page), which nothing in
// the export works out, gets a fresh one; what the export does work out (a
// repeating task's next one and its checklist) keeps its own, as does a
// hashed ID nothing works out (a REST create's); and a pair from an export
// made when pair IDs were XORs is named by its hash.
func TestAnImportKeepingIDsCannotTakeWorkedOutOnes(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		victim := newWorld(t, d)
		project, task, series, item, reminder := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
		repeating := newTask(project, nil, "Water the plants")
		repeating["recurrence"] = "FREQ=DAILY"
		victim.push("owner",
			op("project", project, later(0), newProject("Garden")),
			op("task", task, later(1), newTask(project, nil, "Paint")),
			op("task", series, later(1), repeating),
			op("checklist_item", item, later(2), map[string]any{"task_id": task, "text": "Ferns", "done": false, "sort_key": "a0", "deleted_at": nil}),
			op("reminder", reminder, later(2), map[string]any{"task_id": task, "user_id": victim.users["owner"], "remind_at": "2026-12-01T09:00:00Z", "offset_minutes": nil, "deleted_at": nil}),
		)
		ahead := series
		for range 3 {
			ahead = recur.NextTaskID(ahead)
		}

		f := fill(t, d)
		owner := f.users["owner"]
		dump, err := f.svc.Dump(ctx, owner, f.ws)
		must(t, err)
		must(t, f.st.PurgeWorkspace(ctx, f.ws))
		add := func(entity, id string, fields map[string]any) {
			dump.Rows = append(dump.Rows, syncer.Row{Entity: entity, ID: id, Fields: fields, Clocks: map[string]string{}})
		}
		// The export's own wiki, for the planted pages to hang in.
		wiki := syncer.MainPageID(f.ws)
		add("page", wiki, newPage(nil, nil, ""))
		taken := map[string]string{
			recur.NextTaskID(task):     "task",
			ahead:                      "task",
			syncer.MainPageID(project): "task",
			recur.HashID(recur.NextTaskID(task) + "/" + item):     "checklist_item",
			recur.HashID(recur.NextTaskID(task) + "/" + reminder): "reminder",
			syncer.MainPageID(victim.ws):                          "page",
		}
		// Hashed, and nothing works it out: a REST create's, say.
		free := recur.HashID("nothing here")
		taken[free] = "task"
		for id, entity := range taken {
			switch entity {
			case "task":
				add(entity, id, newTask(nil, nil, "Squat"))
			case "checklist_item":
				add(entity, id, map[string]any{"task_id": f.task, "text": "Squat", "done": false, "sort_key": "a0", "deleted_at": nil})
			case "reminder":
				add(entity, id, map[string]any{"task_id": f.task, "user_id": owner, "remind_at": "2026-12-01T09:00:00Z", "offset_minutes": nil, "deleted_at": nil})
			case "page":
				add(entity, id, newPage(nil, wiki, "Squat"))
			}
		}
		legacy := 0
		for i, r := range dump.Rows {
			if r.Entity == "task_assignee" || r.Entity == "task_label" {
				a, _ := r.Fields["task_id"].(string)
				b, _ := r.Fields["user_id"].(string)
				if r.Entity == "task_label" {
					b, _ = r.Fields["label_id"].(string)
				}
				dump.Rows[i].ID = syncer.LegacyPairID(a, b)
				legacy++
			}
		}
		if legacy == 0 {
			t.Fatal("the export holds no pairs to name the old way")
		}
		into := newHidden(t, f.st)
		_, err = f.svc.Restore(ctx, into, dump.Rows, dump.Activity, syncer.RestoreOptions{FreshIDs: false, Owner: owner, Exporter: owner, From: f.ws})
		must(t, err)
		rows, err := f.svc.Restored(ctx, into)
		must(t, err)
		got := map[string]bool{}
		squats := map[string]int{}
		for _, r := range rows {
			got[r.ID] = true
			if r.Fields["title"] == "Squat" || r.Fields["text"] == "Squat" || r.Entity == "reminder" && r.Fields["remind_at"] == "2026-12-01T09:00:00Z" {
				squats[r.Entity]++
			}
			if r.Entity == "task_assignee" || r.Entity == "task_label" {
				a, _ := r.Fields["task_id"].(string)
				b, _ := r.Fields["user_id"].(string)
				if r.Entity == "task_label" {
					b, _ = r.Fields["label_id"].(string)
				}
				if r.ID != syncer.PairID(a, b) {
					t.Errorf("a %s from an export of XORed pairs is %s, not its pair's hash", r.Entity, r.ID)
				}
			}
		}
		// Every planted row came in, under an ID of its own.
		if want := map[string]int{"task": 4, "checklist_item": 1, "reminder": 1, "page": 1}; !equalCounts(squats, want) {
			t.Errorf("planted rows restored %v, want %v", squats, want)
		}
		for id, entity := range taken {
			if id == free {
				continue
			}
			if got[id] {
				t.Errorf("the import kept %s, the ID of a %s Mila works out for another workspace's row", id, entity)
			}
		}
		for what, id := range map[string]string{"the next task": f.next, "its checklist": f.nextItem, "a hashed ID nothing works out": free} {
			if !got[id] {
				t.Errorf("%s did not keep its ID %s", what, id)
			}
		}
	})
}

// A workspace made through the REST API with Idempotency-Keys, as agents
// make theirs, has hashed IDs nearly throughout. Moved to another Mila with
// its IDs kept, every row keeps its own, and the links in notes and pages
// still point at their rows; with new IDs, every row gets a new one and the
// links follow.
func TestAnImportKeepsTheIDsOfRowsMadeThroughREST(t *testing.T) {
	dbtest.Each(t, func(t *testing.T, d *db.DB) {
		ctx := context.Background()
		w := newWorld(t, d)
		owner := w.users["owner"]
		n := 0
		create := func(entity string, values map[string]any) string {
			t.Helper()
			n++
			return w.mustWrite("owner", syncer.Write{Entity: entity, Mode: syncer.Create, Key: fmt.Sprintf("key-%d", n), Fields: fields(values)}).ID
		}
		project := create("project", map[string]any{"name": "Garden"})
		status := create("status", map[string]any{"project_id": project, "name": "To do", "category": "todo"})
		other := create("task", map[string]any{"title": "Buy seeds", "project_id": project, "status_id": status})
		sub := create("task", map[string]any{"title": "Compare prices", "project_id": project, "parent_id": other})
		// Main pages are named after their wikis, as the app makes them.
		w.mustWrite("owner", syncer.Write{Entity: "page", Mode: syncer.Create, ID: syncer.MainPageID(project), Fields: fields(map[string]any{"project_id": project, "title": ""})})
		w.mustWrite("owner", syncer.Write{Entity: "page", Mode: syncer.Create, ID: syncer.MainPageID(w.ws), Fields: fields(map[string]any{"title": ""})})
		plan := create("page", map[string]any{"project_id": project, "parent_id": syncer.MainPageID(project), "title": "Plan"})
		planHref := "/projects/" + project + "?tab=wiki&page=" + plan
		notes := "See [Buy seeds](/?task=" + other + "), [Plan](" + planHref + ") and [Home](/wiki?page=" + syncer.MainPageID(w.ws) + ")"
		task := create("task", map[string]any{"title": "Plant", "project_id": project, "status_id": status, "notes": notes})
		body := "Do [Plant](/projects/" + project + "?task=" + task + ") first."
		guide := create("page", map[string]any{"parent_id": syncer.MainPageID(w.ws), "title": "Guide", "body": body})
		item := create("checklist_item", map[string]any{"task_id": task, "text": "Water"})
		comment := create("comment", map[string]any{"task_id": task, "body": "Done"})
		label := create("label", map[string]any{"name": "outside"})
		w.mustWrite("owner", syncer.Write{Entity: "task_label", Mode: syncer.Upsert, Fields: fields(map[string]any{"task_id": task, "label_id": label})})
		made := map[string]string{"project": project, "status": status, "task": task, "other task": other, "subtask": sub,
			"page": plan, "workspace page": guide, "checklist item": item, "comment": comment, "label": label}
		for what, id := range made {
			if ids.ShapeOf(id) != ids.Hashed {
				t.Fatalf("the %s made through REST has ID %s, not a hashed one", what, id)
			}
		}

		dump, err := w.svc.Dump(ctx, owner, w.ws)
		must(t, err)
		must(t, w.st.PurgeWorkspace(ctx, w.ws))

		// Another workspace on the Mila it moves to, with rows of its own.
		there := newWorld(t, d)
		repeating := newTask(nil, nil, "Water the plants")
		repeating["recurrence"] = "FREQ=DAILY"
		there.push("owner", op("task", uuid.NewString(), later(0), repeating), op("task", uuid.NewString(), later(0), newTask(nil, nil, "Paint")))

		restore := func(fresh bool) (string, map[string]syncer.Row) {
			t.Helper()
			into := newHidden(t, w.st)
			_, err := w.svc.Restore(ctx, into, dump.Rows, dump.Activity, syncer.RestoreOptions{FreshIDs: fresh, Owner: owner, Exporter: owner, From: w.ws})
			must(t, err)
			rows, err := w.svc.Restored(ctx, into)
			must(t, err)
			byTitle := map[string]syncer.Row{}
			for _, r := range rows {
				key := r.Entity
				for _, f := range []string{"title", "name", "text", "body"} {
					if s, ok := r.Fields[f].(string); ok {
						key += ":" + s
						break
					}
				}
				byTitle[key] = r
			}
			return into, byTitle
		}
		into, got := restore(false)
		kept := map[string]string{"project:Garden": project, "status:To do": status, "task:Plant": task, "task:Buy seeds": other,
			"task:Compare prices": sub, "page:Plan": plan, "page:Guide": guide, "checklist_item:Water": item, "comment:Done": comment,
			"label:outside": label, "task_label": syncer.PairID(task, label)}
		for key, id := range kept {
			if r, ok := got[key]; !ok || r.ID != id {
				t.Errorf("%s came in as %s, not under its own ID %s", key, r.ID, id)
			}
		}
		if got["task:Compare prices"].Fields["parent_id"] != other || got["task:Plant"].Fields["status_id"] != status {
			t.Error("references moved")
		}
		wantNotes := "See [Buy seeds](/?task=" + other + "), [Plan](" + planHref + ") and [Home](/wiki?page=" + syncer.MainPageID(into) + ")"
		if n := got["task:Plant"].Fields["notes"]; n != wantNotes {
			t.Errorf("the notes read\n%v\nwant\n%s", n, wantNotes)
		}
		if b := got["page:Guide"].Fields["body"]; b != body {
			t.Errorf("the page reads %v, want %s", b, body)
		}

		// New IDs: none is kept, and the links follow.
		_, again := restore(true)
		for key, id := range kept {
			if r := again[key]; r.ID == "" || r.ID == id {
				t.Errorf("%s with new IDs is %q", key, r.ID)
			}
		}
		newPlan := "/projects/" + again["project:Garden"].ID + "?tab=wiki&page=" + again["page:Plan"].ID
		if n, _ := again["task:Plant"].Fields["notes"].(string); !strings.Contains(n, "(/?task="+again["task:Buy seeds"].ID+")") || !strings.Contains(n, "("+newPlan+")") {
			t.Errorf("with new IDs the notes read %s", n)
		}
		if b := again["page:Guide"].Fields["body"]; b != "Do [Plant](/projects/"+again["project:Garden"].ID+"?task="+again["task:Plant"].ID+") first." {
			t.Errorf("with new IDs the page reads %v", b)
		}
	})
}
