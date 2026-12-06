# Filters

Filter, at the top of a [saved view](saved-views.md), narrows what the view shows. The filter saves with the view as you change it, and a number on the button says how many parts are set. What the view shows changes as you set each part, in every layout.

Inbox, My Day and Upcoming have the same Filter, kept on this device. There it narrows what the list holds and never adds to it. See [Other ways to see them](daily-lists.md#other-ways-to-see-them).

A project's own page always shows all its tasks. To filter a project, save it as a view with the bookmark button.

## What you can filter by

The panel puts its rows in three parts, with each row's name on the left:

- Words, Project, Status and Priority.
- Labels: Label, then a row for each label group.
- People and time: Assignee, Dependencies, Time, Due (with In my My Day and Show finished tasks beside it), and Fields, for conditions on custom fields.

Its top line says how many parts are set, such as 3 active, and Clear all takes every one of them away at once. In a saved view that is one step you can undo. `Escape` closes the panel.

![The Filter panel open on a view across projects: Words, Project, Status and Priority, then Labels, then People and time, with Urgent and High picked under Priority, Has an estimate under Time, and 2 active beside Clear all.](images/filter-panel-light.webp)

| Part | Finds |
|---|---|
| Words | Words in the title or notes, matched as one phrase |
| Status | The kind of status (Backlog, To do, In progress, Done or Canceled), each covering every project's statuses of that kind, then the projects' own statuses by name, such as Waiting on review. A status several projects have is one choice. A task matches a kind or a status picked |
| Priority | The priorities you pick, or No priority |
| Label | Tasks with the labels you pick |
| A label group | Each [label group](saved-views.md#label-groups), such as Complexity, has a row: tasks with any of the values you pick, Any Complexity for tasks with one of its values, or No Complexity for tasks with none |
| Assignee | Tasks assigned to the people you pick |
| Due | Any time, Overdue, Due today or before, Due within a week, Has a due date, or No due date |
| Dependencies | Is blocked: tasks waiting for one not done. Is blocking: unfinished tasks that hold others up |
| Time | Has an estimate, No estimate, Over the estimate, Logged in the last 7 days, or Logged by me |
| Project | In a view across every project, the projects you pick. Inbox stands for the tasks with no project |
| In my My Day | The tasks you picked for [My Day](daily-lists.md#my-day), today or on an earlier day. Each person sees their own picks |

## How the parts combine

Where you pick from chips, a task matches if it has any of the chips you picked. Time is the exception: a task must have every one you picked.

A task must match every part you set. So "Priority: High or Urgent" and "Label: Client" finds high or urgent tasks that also carry that label.

## Finished tasks

Finished tasks stay out unless you turn on Show finished tasks, or pick the Done or Canceled status.

## Custom fields

Choose Add a field condition, in the Fields row, to filter on a custom field. What you can ask depends on its type:

| Type | Conditions |
|---|---|
| Text, Link | Contains words, or does not |
| Number | Is, is less than, is at most, is more than, or is at least a number |
| Date | Is on, before, after or between days, each given as a date or as today, tomorrow, a week from now or a week ago |
| Select, Person | Any or none of those you pick |
| Multi-select | Any, none, or all of those you pick |
| Checkbox | Checked or not |

Any field except a checkbox can also be empty or not empty.

A condition on a field that was deleted, or that you cannot see, treats every task as having no value there. It shows as A deleted field, with a Remove button.

A choice that was deleted, or a person who left, stays in the condition as its own chip until you take it out.

A condition on a label group that no label has any more shows as Not available, with a Remove button.

## Next

- [Search and the command palette](search-and-palette.md)
- [Calendar feeds](calendar-feeds.md)
