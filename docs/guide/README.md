# Using Mila

This guide is for people who use Mila: someone meeting it for the first time, someone running a workspace, and someone invited to one project as a guest. It describes the app as it works today.

Read it from start to finish, or go straight to what you need. Each page stands on its own and links to the others.

## Where to start

- New to Mila? Read [What Mila is](what-is-mila.md), then follow [Your first project](first-project.md).
- Invited as a guest? Read [If you are a guest](guests.md).
- Running a workspace? Read [People and roles](people-and-roles.md), then [Notifications](notifications.md).

## Contents

### Getting started

1. [What Mila is](what-is-mila.md): workspaces, projects, tasks, views, wikis, members and guests
2. [Signing in](signing-in.md): email links, passkeys, a second step with an authenticator app or security key, your organization's sign-in, how long you stay signed in
3. [Your first project](first-project.md): a short walk through the app
4. [Offline and sync](offline-and-sync.md): working without a connection, the sync dot, when two people edit
5. [The desktop app](desktop-app.md): Mila in a window on Windows and Linux, connected to a server or kept on your own computer

### Tasks

6. [Tasks](tasks.md): making them, the task panel and its two layouts, subtasks, checklists, labels and label groups, assignees, custom fields, files
7. [Quick add](quick-add.md): a whole task in one line of text
8. [Dates, repeats and reminders](schedule.md): the schedule section
9. [Comments](comments.md): formatting, mentions, links, images, `/task` and `/wiki`
10. [Dependencies](dependencies.md): tasks that wait for others
11. [Time tracking](time-tracking.md): estimates, logging time, the timer, the Time page
12. [Right-click menus](menus.md): what a task, view or project offers, from the mouse, the keyboard or a held finger
13. [Selecting tasks](selecting-tasks.md): changing several tasks at once from the bar

### Seeing your work

14. [Inbox, My Day and Upcoming](daily-lists.md): the three lists, each as a list, board, calendar, table or timeline
15. [Projects](projects.md): a project's page, its statuses, its wiki tab
16. [Layouts](layouts.md): list, board, calendar, table and timeline
17. [Saved views](saved-views.md): saving a layout, sharing it, the Display panel: sorting, grouping and what rows show
18. [Filters](filters.md): what a saved view or one of the three lists shows
19. [Reports](reports.md): project status, workload, throughput and cycle time, periods, saved reports
20. [Search and the command palette](search-and-palette.md): finding anything and running commands by typing

### The wiki

21. [The wiki](wiki.md): pages, the tree, locking a page, comments on a page, page templates, history
22. [Writing in notes and pages](writing.md): the editor, links, images and their size, diagrams, drawings, Markdown

### Files

23. [Files](files.md): Workspace Files and each project's, uploads, versions, the viewers, attaching files to tasks and pages

### Working together

24. [People and roles](people-and-roles.md): inviting, roles and what each can do, who can see whom
25. [If you are a guest](guests.md): what a guest sees and can do
26. [Notifications](notifications.md): the bell, hiding read ones, each workspace's choice, email, the daily digest and weekly report, phone push

### Routine work

27. [Automations](automations.md): rules that change tasks when something happens to them
28. [Email to task](email-to-task.md): turning email into tasks from your own private addresses

### Making it yours

29. [Preferences](preferences.md): appearance, dates, lists, the task panel, the sidebar
30. [Keyboard shortcuts](keyboard.md): the default keys, and changing them
31. [Themes](themes.md): built-in, your own, and a workspace's
32. [Templates](templates.md): starting projects, tasks and wiki pages from a copy

### Your data

33. [Exports and imports](exports-and-imports.md): JSON, CSV and Markdown
34. [The trash and the archive](trash-and-archive.md)
35. [Calendar feeds](calendar-feeds.md)
36. [API tokens and webhooks](api-and-webhooks.md): tokens and the workspaces they reach, webhooks
37. [Bots](bots.md): members that work through tokens, for agents and scripts
38. [Your account and backups](account-and-backups.md): deleting your account, and what backups mean for you

### Running Mila

39. [Running Mila](running-mila.md): what it involves, in brief, and setting up email from Settings, Admin

Scripts and other programs can use Mila's API. The reference is in the app at `/api/docs`, on your own Mila's address, and it is readable without signing in.

## How this guide writes things

Names of screens and buttons are written as the app shows them. "Settings, Preferences" means the Preferences page in Settings. Your name at the foot of the sidebar opens Settings, and on a phone so does the gear in the top bar.

Settings lists its pages in three sections, each page with an icon beside its name:

- You: your profile, appearance, preferences, keyboard, notifications, security, API tokens and bots.
- Workspace: the pages of the workspace picked in the menu beside that heading. Those under For everyone in it, such as People, Labels and fields, and Automations, change the workspace for all its people. Those under Just yours, such as Calendar feeds and Email to task, are your own in that workspace.
- This Mila: Import and export, for everyone, and Admin, for the people who run this Mila.

Which pages you see depends on your role. A guest sees fewer.

![Settings: the rail on the left with the You, Workspace and This Mila sections and a workspace picked beside the Workspace heading, and the workspace's General page beside it.](images/settings-light.webp)

Picking a workspace there changes only Settings, not the workspace you have open. It lasts while you move between Settings' pages, and each time you open Settings from elsewhere it starts on the workspace you have open. A workspace's page names the workspace under the Settings heading. When it is not the one you have open, a line says so, with a button that shows the same page for yours.

Keys are shown as they come out of the box. You can change most of them in Settings, Keyboard, and a setting there turns off the single keys that work anywhere, so yours may differ. The app always shows your own keys, and the rest of this guide does not repeat this. `Ctrl` means `Cmd` on a Mac. `g` then `i` means press `g`, let go, and press `i`.

Mila also has its own help, under Help in the sidebar. A question mark beside a name in the app opens the help for that part.
