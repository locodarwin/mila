// Where work can come from (Import and export, From a spreadsheet or
// another app): for each source, what to do there, the file, what comes in,
// what stays behind and where it lands, for its steps and the table of
// every source.

export type SourceId =
	| 'csv'
	| 'milacsv'
	| 'github'
	| 'clickup'
	| 'asana'
	| 'todoist'
	| 'monday'
	| 'notion'
	| 'confluence';

export interface Source {
	id: SourceId;
	name: string;
	/** Under its name on its tile. */
	short: string;
	/** In the table. */
	fileShort: string;
	get: string;
	file: string;
	comesIn: string;
	stays: string;
	lands: string;
	/** Tasks, subtasks, comments and wiki pages: whether each comes in, in the table's words. */
	has: [string, string, string, string];
}

export const SOURCES: Source[] = [
	{
		id: 'csv',
		name: 'A CSV file',
		short: 'Any spreadsheet or app',
		fileShort: '.csv',
		get: 'Save or export as CSV, from any spreadsheet or app.',
		file: 'A .csv, up to 20 MB and 5,000 rows, headings in the first row.',
		comesIn:
			'Tasks. You say what each column means: status, dates, priority, labels, assignees, estimates, checklist items, comments, links to files, your custom fields. Subtasks and dependencies from ID columns.',
		stays: 'Nothing for being a CSV. Rows with no title are left out.',
		lands: 'The projects a Project column names, or one place you choose',
		has: ['Yes', 'Yes', 'A column', 'No']
	},
	{
		id: 'milacsv',
		name: 'A Mila CSV export',
		short: 'The whole zip',
		fileShort: '.zip',
		get: 'Export a workspace as CSV under Import and export.',
		file: 'The .zip of a CSV export, from this Mila or another.',
		comesIn:
			"Each spreadsheet as a project, with Mila's columns matched for you: statuses, dates, priority, labels, subtasks, dependencies, estimates, notes, fields.",
		stays:
			"Comments, checklists, attachments and wiki pages, which a CSV export doesn't hold. Repeats and time logged.",
		lands: 'Each spreadsheet in a project of its name; Inbox.csv in the Inbox',
		has: ['Yes', 'Yes', 'No', 'No']
	},
	{
		id: 'github',
		name: 'GitHub Issues',
		short: 'issues.json from the gh tool',
		fileShort: 'issues.json',
		get: "GitHub's site has no export for issues. Install gh, sign in, and run the command shown here in the repository's folder.",
		file: "issues.json, written by GitHub's gh tool.",
		comesIn:
			'Each issue as a task, open ones to do and closed ones done. Labels and milestones as labels. Comments, each starting with who wrote it and when. Assignees by GitHub username. Notes link back to the issue.',
		stays: 'Pull requests, reactions and project boards.',
		lands: 'A new project named after the repository',
		has: ['Yes', 'No', 'Yes', 'No']
	},
	{
		id: 'clickup',
		name: 'ClickUp',
		short: 'CSV of the Workspace',
		fileShort: '.csv',
		get: "Workspace settings, Import and export, export task data as CSV (the Workspace owner only). For one List with its custom fields, export that List's view as CSV.",
		file: "A .csv of the whole Workspace, or of one List's view.",
		comesIn:
			'Each List as a project. Statuses by name, subtasks, priorities, tags as labels, checklists, time estimated, comments with who wrote them. Assignees by name or email. Notes link back to ClickUp.',
		stays:
			'Time tracked, and the attachments themselves (listed as links). Leads, Accounts and other item types.',
		lands: 'Each List in a project of its name',
		has: ['Yes', 'Yes', 'Yes', 'No']
	},
	{
		id: 'asana',
		name: 'Asana',
		short: 'CSV, one per project',
		fileShort: '.csv per project',
		get: 'Open the project, the menu beside its name, Export/Print, CSV. Export each project you want.',
		file: 'A .csv per project.',
		comesIn:
			"Tasks in a project of Asana's name. Sections as statuses, subtasks, dependencies, tags as labels, priority. Assignees by email. Notes link back to Asana.",
		stays: "Comments and attachments, which Asana's file doesn't hold.",
		lands: "A project named after Asana's",
		has: ['Yes', 'Yes', 'No', 'No']
	},
	{
		id: 'todoist',
		name: 'Todoist',
		short: 'Templates, one per project',
		fileShort: '.csv per project',
		get: 'Open the project, the three dots at its top right, Export as a template, Export as a file.',
		file: 'A .csv per project; choose them all at once.',
		comesIn:
			'A project per file. Sections as statuses, indented tasks as subtasks, labels, p1 to p3, due dates and repeats, comments with who wrote them. The assignee by name.',
		stays: 'Completed tasks and reminders.',
		lands: 'A project per file',
		has: ['Yes', 'Yes', 'Yes', 'No']
	},
	{
		id: 'monday',
		name: 'monday.com',
		short: 'Excel, one per board',
		fileShort: '.xlsx per board',
		get: 'Open the board, the three dots beside its name, export the board to Excel. Tick updates and subitems.',
		file: 'An Excel .xlsx per board; choose them all at once.',
		comesIn:
			'A project per board. Items and subitems, groups and tags as labels, Status as statuses, Owner, dates, priority, notes, files as links, updates as comments.',
		stays: 'Updates on subitems.',
		lands: 'A project per board',
		has: ['Yes', 'Yes', 'Yes', 'No']
	},
	{
		id: 'notion',
		name: 'Notion',
		short: 'Pages and databases, .zip',
		fileShort: '.zip, up to 500 MB',
		get: 'Settings, General, Export all workspace content (or one page from its menu). Markdown & CSV, with subpages and files.',
		file: 'The .zip Notion makes, as it downloaded.',
		comesIn:
			'Pages in the wiki, as the same tree, with their images and files. Each database as tasks in a project of its name, or as pages.',
		stays: 'Comments and page history. Files over 25 MB.',
		lands: 'The wiki, under a page called Notion',
		has: ['Databases', 'No', 'No', 'Yes']
	},
	{
		id: 'confluence',
		name: 'Confluence',
		short: 'Markdown, one per page',
		fileShort: '.md per page',
		get: 'Open a page, its three dots, Export, Export to Markdown. Each file holds one page, without the pages under it.',
		file: 'A Markdown file per page; choose them all at once.',
		comesIn: 'Each page with its text, headings, tables and links, titled by its first heading.',
		stays: 'Pictures and attached files. Which page was under which: they come in side by side.',
		lands: 'The wiki, under a page called Confluence',
		has: ['No', 'No', 'No', 'Yes']
	}
];
