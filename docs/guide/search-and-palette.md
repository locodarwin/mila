# Search and the command palette

The command palette finds things and does things by typing. Open it with `Ctrl+K` or `/`, from anywhere. On a phone it is the Search tab.

`Ctrl+K` works while you are typing in a field. `/` does not, since it would type a slash.

## What it finds

Type part of a name. Results come from:

![The command palette over a project, with roast typed: the project, saved views, wiki pages, a theme and tasks that match.](images/palette-light.webp)

- Tasks, by title and by what their notes say. Finished tasks rank lower and say Done
- Projects and saved views, by name
- Wiki pages, by title and by what they say
- Templates, except for guests, as New project from a template, New task from a template or New page from a template, followed by the name. Choosing a page template makes a new page from it under the wiki page you are on, or else under the main page of the wiki of the project on screen, or of the Workspace Wiki when no project is on screen. Manage templates opens Settings, Templates
- Help topics and their sections, up to five
- Commands

It shows the best 30. It searches this device's copy of the workspace you are in, so it works offline, and it does not reach other workspaces. Tasks and wiki pages of archived projects are left out.

Move with the arrow keys and press `Enter`. `Escape` closes it.

## Commands

With nothing typed, the palette lists its commands, and each shows its key if it has one:

- Add a task
- Go to Inbox, My Day, Upcoming, Projects, the Workspace Wiki, Workspace Files, Time or Reports
- Open the trash, settings, preferences or keyboard settings
- Switch to dark or light, or follow the system light or dark
- Theme, Density and Font size choices. The themes include the built-in ones, those made from Omarchy's, your workspace's and your own
- Customize this theme
- Show the keyboard shortcuts, and open help
- Stop the timer on the task or project it runs on, while one runs

![The command palette with nothing typed, listing its commands, each with its key where it has one.](images/palette-commands-light.webp)

## Acting on a task

If a task is focused in a list, or open in the panel, its commands come first:

- Start a timer on the task, or Stop the timer
- Log time on the task
- Complete the task, or Reopen the task
- Move the task to a project, which then asks where
- Due today, Due tomorrow, Clear the due date
- Add the task to My Day, or take it out
- Priority: Urgent, High, Medium, Low, None

The change shows a message with Undo.

## On a project's page

While a project is on screen, the palette also has Log time to and Start a timer for, each followed by the project's name. Log time opens the project's Time tab ready to log. These are for time on the project itself, not one of its tasks. See [Time on a project itself](time-tracking.md#time-on-a-project-itself).

A task's [right-click menu](menus.md) has most of these too, and to change several tasks at once, [select them](selecting-tasks.md). Results in the palette have no right-click menu.

## The shortcut sheet

`?` or `Ctrl+/` opens a quick sheet of the keys that work anywhere and where your focus is. It links to the full list at Help, Keyboard shortcuts. See [Keyboard shortcuts](keyboard.md).

## What it does not search

The palette does not search comments, custom fields or files. A [filter](filters.md#custom-fields) can find custom field values, and [Files](files.md#finding-a-file) has its own search.

## Next

- [The wiki](wiki.md)
- [Keyboard shortcuts](keyboard.md)
