# Saved views

A saved view keeps a layout, a filter and how tasks are arranged under a name in the sidebar. Use one for a question you ask often: "my open tasks", "what is blocked", "everything for this client by due date".

## Making a view

The plus beside Views in the sidebar makes a new view across every project, named New view. It starts out showing the tasks assigned to you.

![A saved view named Pipeline: the accounts in the Clients project as a board by status, with two filters set, and the other views listed in the sidebar.](images/saved-view-light.webp)

The bookmark button on a project saves that project and its current layout as a view, named after them, such as "Kitchen board". A table or timeline brings its layout from this device with it.

Save as view, at the top of Inbox, My Day or Upcoming, saves what you set up there as a view, such as "Upcoming table". See [Kept on this device](daily-lists.md#kept-on-this-device).

Save as view, on the Reports page, saves the report as it is set up (the tab, the period, the project and the filter) as a report view, such as "Website launch report". It opens as the Reports page does, under its own name, and what a member changes there is saved to it. A report of one project always reports on that project.

Duplicate, in a view's right-click menu, makes a copy named like it with "(copy)" after it. A copy of your own view is yours, and a copy of a shared view is shared.

Click a view's name at the top of its page to rename it. Choose the trash button to delete it. A message offers Undo.

## A view's menu

Right-click a view in the sidebar, or its name at the top of its page, for Open, Open in a new tab, Rename, Filters and display, Share with the workspace, Duplicate, Copy link and Delete. You see only what you may do to that view. On a phone, hold your finger still on it. See [Right-click menus](menus.md).

## The sidebar

Views sit under Views in the sidebar. The arrow beside Views folds the list away, and each device remembers whether it is folded. The plus beside it opens the list again as it makes a new view.

On a phone, views are in the Browse tab, each with its layout beside its name, and Views there has the same arrow and plus.

## Layouts in a view

The buttons at the top switch a view between [layouts](layouts.md). A view across every project can take any of them. Its board has a column for each priority, or for the choices of a select or person field every project shares, since statuses are a project's own. A report view has no layouts to switch between; it shows the Reports page's tabs.

The line beside the name says what a view covers and who has it: `All projects · Only you`, or `Kitchen · Shared`.

## Sharing a view

A new view is yours alone. Share with the workspace, at the top of the view, makes it a shared view that everyone who can see its tasks finds in their sidebar.

Changes to a shared view, its filter and how it is shown, are saved for everyone as you make them.

A guest can change a shared view too, but only on their own screen. A note says "Changes here are only for you and are not saved", and Reset puts the view back. Guests cannot make their own views.

## Sort, group and show

Display, at the top of a view, chooses how its tasks are laid out. A calendar has no Display: it always puts tasks on their due dates, in order of time. A dot on the button means the view differs from the defaults.

The panel has up to three parts, each row's name on the left:

- Sort, then Group by for a list, table or timeline, or Columns for a board.
- Show, for a list, board or table. A timeline has no Show.
- Columns, for a table: Reset order and widths, once you have dragged a heading or an edge.

`Escape` closes the panel.

![The Display panel open on a view: two sort rules, Group by set to Assignee, and the Show chips with those shown marked with a check.](images/display-panel-light.webp)

### Sort

Sort orders tasks by up to three things in turn, such as due date and then priority. Add a sort adds the next, the menu beside each says which way it runs, and the X removes it. With no sort, the row says Manual order. You can sort by title, priority, due date, start date, when a task was made, last changed or completed, status, project, estimate, time logged, time remaining, one of your custom fields, or a [label group](#label-groups). Multi-select fields cannot be sorted, since they hold no one value.

Tasks with nothing to sort by, such as no due date, always come last. Without a sort, tasks keep the order you give them.

A sorted view has no order of its own to change, so moving a task up or down does nothing there except say so. Remove the sort to move tasks by hand again.

Each project keeps its own order, so in a view across projects you can move tasks up or down only when it is grouped by project.

### Group by

Group by puts a list, a table or a timeline under headings: project, status, priority, assignee, label, due date (Overdue, Today, Tomorrow, This week, Later and No date), a select or person field, or a label group.

A task with two labels or two assignees shows under each of them.

Subtasks are grouped by their own values, not their parent's. A subtask sits under its parent where the parent is in the same group. Where it is not, the subtask is a row of its own, with its parent's name beside it in a table or timeline, or above it in a list.

### Columns

Columns sets a board's columns: the project's statuses, the priorities, the due date, the choices of a select or person field, or the values of a label group. A board across projects has no Status choice, and only the fields every project shares. By due date, the columns are Earlier, Today, Tomorrow, the next five days by name, Later and No date; nothing moves into Earlier, and a card moved to Later is due the day after the week.

![A saved board of the Clients project whose columns are the Account owner field: a column for each person who owns accounts, each card showing its account's details.](images/board-by-field-light.webp)

Moving a card to another column gives it that status, priority or choice, and a task added in a column starts with it. On a sorted board, cards move between columns but not up or down within one.

### Show

Show chooses what rows or cards carry beside the title, or a table's columns: status, project, priority, labels, subtasks, checklist, comments, repeat, reminders, assignees, start date, due date, estimate, time logged, remaining, your label groups, and your custom fields. Each is a chip: click it to show or hide it, and the ones shown are marked with a check.

A table shows every custom field until you hide it. A row with its due date hidden still has its schedule button.

## Label groups

A label named as a group and a value, with a colon and a space between, belongs to that group: Complexity: Low, Complexity: Medium and Complexity: High make the group Complexity. Capitals and spaces around the group's name don't matter, and a group of one label is still a group. A label such as Size:Big, with no space after the colon, is in no group.

A group's values are in the order of their labels in Settings, Labels and fields, so sorting by Complexity puts Low first and High last. A task with two labels of the group sorts by the first of them, and tasks with none come last. To change the order, drag a label there by its handle, use its arrows, or press `Alt+Up` and `Alt+Down` in any of its fields. The order is the whole workspace's.

Grouped by a label group, a list, table or timeline has a heading for each value and one called None; a task with two of its labels shows under each. On a board with a label group's columns, a task with two of them is in the first one's column. Moving a card to another column takes off its other labels of the group and puts on that column's; moving it to None takes them all off. Dropping a table row under another heading does the same.

Shown on its own, under Show, a label group's labels have their own place on rows and cards, and a table gets a column named for the group with each task's value, which sorts and can sum up as a count of each value. The view's Labels then leave those labels out.

Renaming a label moves it to the group its new name says. A view that names a group no label has any more shows it as Not available and otherwise leaves it out.

## Calendar apps

Subscribe in a calendar app, at the top of a view, makes a [calendar feed](calendar-feeds.md) of it. The feed follows the view's filter, field conditions included, but not its sort or grouping.

## A view in a wiki page

A shared view can show inside a wiki page, as a list, a board or a table, and stays current as its tasks change. Everyone sees only the tasks they could see anyway. Personal views cannot go in a page. See [Writing in notes and pages](writing.md). A shared report view can show one of its charts in a page the same way.

## Next

- [Filters](filters.md)
- [Search and the command palette](search-and-palette.md)
