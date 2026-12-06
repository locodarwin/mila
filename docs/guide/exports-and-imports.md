# Exports and imports

Settings, Import and export, under This Mila, is where work comes into Mila and goes out of it. It has four ways, each saying where it comes from and where it goes:

- Export a workspace: from a workspace you're in, to a file you download.
- Bring back a Mila export: from a Mila export, to a new workspace of yours, or, for a CSV export, projects of one you have.
- From a spreadsheet or another app: from a CSV file or another app's file, to a workspace and a project or wiki in it.
- Copy between your workspaces: from one workspace you're in to another, without a file in between.

Each page has its own choice of workspace; the one picked under Workspace in Settings is only where it starts. Under the four ways, Recent lists your exports, imports and copies, what each was, where from and to, when, and how it went.

![Settings, Import and export, From a spreadsheet or another app: where your work can come from, and for each what to do there, the file, what comes in and what stays behind.](images/import-apps-light.webp)

## Exporting

Choose Export a workspace, then the workspace and a format; each format says what it holds, whether it comes back into Mila, and what it is for. Choose Export, followed by the workspace's name.

![Export a workspace: the workspace under From, and under To a file, as, the three formats, each with what it holds, whether it comes back into Mila and what it is for.](images/export-light.webp)
 The export is made in the background on the server, so it needs a connection. You get a notification when it is ready, and you can download it for 7 days from Recent, where you can also delete it.

There are limits, each with its own message:

- Three exports can be on the way at once.
- You keep up to 10 exports. Delete one you have downloaded to make room, or wait for one to expire.
- You can start 10 exports an hour.
- No export starts while the server is almost out of disk space. Tell whoever runs it.

Your exports of a workspace are deleted if you leave it or become a guest in it. A guest's exports go too when a project is taken away from them.

An export holds the workspace as you see it. A guest's export holds only the projects shared with them. It has names but no addresses, and says "Someone" for another guest they share no project with.

| Format | Holds | Mila can import it |
|---|---|---|
| JSON | Everything, the wikis too, with attachments and history | Yes |
| CSV | A spreadsheet per project, a row per task, a column per field. Tasks in the Inbox have their own, and time logged goes in `Time logged.csv` | As projects of a workspace you choose, [brought back](#bringing-back-a-csv-export) |
| Markdown | A folder per project and for the Inbox, a file per task and per wiki page, for Obsidian or any editor | No |

Each wiki in a Markdown export is a Wiki folder, with a file per page and a folder for each page's subpages. Links between pages and tasks point at their files.

## Bringing back a JSON export

Choose Bring back a Mila export, then the `.zip` file. Mila reads it first and says what it is: whose export, when it was made and what it holds. A JSON export, from this Mila or another, comes back as a new workspace that you own. It can be up to 256 MB unless whoever runs your Mila changed that. A zip that unpacks into far more than its own size, its files included, is refused. Exports Mila makes always fit.

1. Name the new workspace. It starts as the exported one's name.
2. Check the IDs choice.
3. Choose Import as a new workspace.

The IDs choice is made for you, and you can change it:

- Keep the original IDs, chosen when the workspace isn't one of yours here: for moving a workspace to this Mila, so links, scripts and notes that name a task or page keep working. It is refused if any of them is already here.
- New IDs, chosen when the original is still here: a second copy beside it. It always works.

The import runs in the background, and the new workspace appears when it is complete. Recent shows how it went.

What comes across:

- Your own My Day, reminders and views come with it.
- Other people's assignments do not, and what others wrote is credited to you.
- Links and images in notes and wiki pages point at what came in with them.
- [Automations](automations.md) come across switched off. Turn on the ones you want.

A zip that isn't a JSON export gets its own answer: a CSV export can come back as projects (below), a Markdown export is for other editors and can't come back, and anything else belongs under From a spreadsheet or another app. The server says the same to a script that sends one.

This is also how to move a workspace from the [desktop app](desktop-app.md) on your own computer to a server, or back: export it in one place and import it in the other. The two are not kept in step afterward.

## Bringing back a CSV export

A CSV export can't become a workspace, but its spreadsheets can come in as projects of one you have. Choose it under Bring back a Mila export, or as A Mila CSV export under From a spreadsheet or another app (which takes every spreadsheet in it).

1. Choose the workspace it goes to.
2. Choose which spreadsheets come in. `Time logged.csv` stays out.
3. Check the columns, which are matched for you, then choose Check the import, and Import.

Each spreadsheet becomes a project of its name, or joins one you have of that name, and `Inbox.csv` goes to the Inbox. Tasks come with their status, dates, priority, labels, subtasks, dependencies, estimates, notes and fields. Comments, checklists, attachments and wiki pages are not in a CSV export, and repeats and time logged stay out: export as JSON to keep them.

## From a spreadsheet or another app

From a spreadsheet or another app brings in work from somewhere else, into a workspace you are a member of. Pick where your work is now, and Mila says what to export there, what file it wants, what comes in and what stays behind. It runs in your browser, with a dry run before anything changes, and takes up to 5,000 tasks at a time. Guests cannot use it.

| From | The file | Comes in as |
|---|---|---|
| A CSV file | A `.csv` from any spreadsheet or app | Tasks, with columns you match (below) |
| A Mila CSV export | The `.zip` of a CSV export | Projects, [as above](#bringing-back-a-csv-export) |
| GitHub Issues | `issues.json`, written by GitHub's `gh` tool | A project named after the repository: issues as tasks, labels and milestones as labels, and comments |
| ClickUp | A `.csv` of the Workspace or of one List's view | Each List as a project, with statuses, subtasks, tags as labels, checklists, estimates and comments |
| Asana | A `.csv` per project | A project per file, sections as statuses, with subtasks, dependencies and tags as labels |
| Todoist | A `.csv` per project, exported as a template | A project per file, sections as statuses, with subtasks, labels, due dates, repeats and comments |
| monday.com | An Excel `.xlsx` per board | A project per board, with items and subitems, groups and tags as labels, statuses, files as links and updates as comments |
| Notion | The `.zip` Notion makes, up to 500 MB | Pages in the wiki, under a page called Notion, as the same tree with their images and files, and each database as tasks or pages |
| Confluence | A Markdown file per page | Pages in the wiki, under a page called Confluence, side by side |

Each app's own steps are on the page once you pick it. What stays behind differs from app to app: Asana's file has no comments, Notion's no comments or history, and Confluence's no pictures or files, for instance.

## Importing a CSV file

A CSV import brings in tasks from a spreadsheet or another app, into a workspace you choose. It runs on your device, so it works offline. Choose From a spreadsheet or another app, then A CSV file. Guests cannot use it.

The file can be up to 20 MB and 5,000 rows, and must have headings in its first row.

1. Choose the file, and the workspace it goes to.
2. Under Columns, say what each column means. Mila guesses from the headings, and from your custom fields' names, and shows sample values.
3. Choose where rows with no project go: a new project, one you have, or the Inbox.
4. Choose Check the import.
5. Read the result, then choose Import.

A column can be Title, Notes, Project, Status, Priority, Start date, Due date, Due time, Completed, Labels, Assignees, Estimate, Checklist, Comments, Files, as links, Link back, Made on, Type, one of your custom fields, or Leave out. ID, for subtasks and Parent's ID make subtasks, and Blocked by and Blocking make dependencies, naming rows by their ID. One column must be the title.

![A CSV import's Columns: each heading in the file with sample values and what it means in Mila, then where rows with no project go.](images/csv-import-light.webp)


Check the import changes nothing. It says how many tasks would come in and where, which projects, statuses, labels and field choices it would make, which rows it would leave out and why, and anything else to warn you about, row by row. A row with no title is left out.

Dates are read in the form `2026-11-03`.

If it was not what you wanted, Move them to the trash appears once it finishes, and takes all the imported tasks out in one go.

## Copying between your workspaces

Copy between your workspaces copies work from one workspace you're in to another on the same Mila, without a file in between: for moving a project into Personal, say. You need to be a member of both, not a guest, and a connection, since the server does the copying.

![Copy between your workspaces: what to copy from one workspace, where it goes, Keep the originals or Move them, and the check of what would come.](images/copy-workspaces-light.webp)

1. Choose the workspace to copy from, and what: everything, the Inbox, any of the projects, the archived ones, or the workspace wiki.
2. Choose the workspace to copy into.
3. Choose Keep the originals, or Move them, which puts the originals in the trash once the copy is complete.
4. Choose Check the copy, read what would come and what wouldn't, then choose Copy.

To copy single tasks or pages, choose Copy or move to workspace in a task's or a page's menu, or in the menu of several selected tasks. Each comes with its subtasks or subpages, and goes where it is now (a project of the same name, the Inbox or the workspace wiki), to the Inbox, or to a project you pick.

What comes across:

- Each project joins one of the same name, or comes new with its wiki. Statuses, labels, fields and their choices are matched by name, and made where missing.
- Tasks come with their subtasks, checklists, comments, files, dependencies, repeats, reminders, dates and time logged; pages with their comments, files and drawings.
- What someone wrote stays theirs if they are in both workspaces, and becomes yours if not. Their assignments and time stay behind.
- Each copy has a new ID and starts its history afresh. Links from elsewhere still go to the originals.
- A project brings its files, with their folders and versions; copying everything brings Workspace Files too. Single tasks and pages bring none of the files in Files they link to.
- Automations and saved views stay where they are.

The copy runs in the background, and a notification says when it is done.

## The API

Scripts and other apps can read and change your workspaces through Mila's API, as you, with the same rules as the app. The reference, at `/api/docs` on your Mila, lists every endpoint and lets you try them.

## Next

- [The trash and the archive](trash-and-archive.md)
- [Your account and backups](account-and-backups.md)
