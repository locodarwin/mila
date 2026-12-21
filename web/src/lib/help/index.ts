// The help topics: their titles, summaries, sections and the words people
// search for. Each topic's text is a Svelte component in ./topics, loaded
// only when it is read, so none of it costs a page that shows no help.
// help/index.spec.ts holds the sections here to the headings in the files.
import type { Component } from 'svelte';

export interface Section {
	/** The heading's id in the topic, and the link's #fragment. */
	id: string;
	title: string;
	keywords?: string[];
}

export interface Topic {
	slug: string;
	title: string;
	summary: string;
	keywords: string[];
	sections: Section[];
	related?: string[];
}

export const HELP: Topic[] = [
	{
		slug: 'quick-add',
		title: 'Quick add',
		summary: 'Type a task with its date, project, priority, people, labels and repeat in one line.',
		keywords: ['add', 'new task', 'syntax', 'natural language', 'type'],
		sections: [
			{ id: 'project', title: 'Projects', keywords: ['#', 'hash', 'tag'] },
			{ id: 'priority', title: 'Priority', keywords: ['!', 'urgent', 'high', 'low'] },
			{ id: 'people', title: 'People', keywords: ['@', 'assign', 'assignee', 'guest'] },
			{ id: 'labels', title: 'Labels', keywords: ['+', 'label', 'tag', 'label group'] },
			{ id: 'dates', title: 'Dates and times', keywords: ['due', 'tomorrow', 'today', 'time'] },
			{ id: 'repeats', title: 'Repeats', keywords: ['every', 'repeat', 'recurring', 'daily'] },
			{ id: 'reminders', title: 'Reminders', keywords: ['remind', 'alert', 'before'] },
			{ id: 'where', title: 'Where the task goes', keywords: ['inbox', 'my day', 'enter'] }
		],
		related: ['recurrence', 'reminders-and-notifications', 'my-day-and-upcoming']
	},
	{
		slug: 'views-and-filters',
		title: 'Views and filters',
		summary:
			'Lists, boards, calendars and tables, statuses, and saved views with their filters, sort and grouping.',
		keywords: [
			'board',
			'kanban',
			'calendar',
			'list',
			'table',
			'filter',
			'view',
			'status',
			'sort',
			'group'
		],
		sections: [
			{
				id: 'layouts',
				title: 'List, board, calendar, table and timeline',
				keywords: ['kanban', 'agenda', 'gantt']
			},
			{
				id: 'tables',
				title: 'Tables',
				keywords: [
					'table',
					'spreadsheet',
					'columns',
					'resize',
					'summary',
					'sum',
					'average',
					'subtasks',
					'rename'
				]
			},
			{ id: 'statuses', title: 'Statuses', keywords: ['column', 'done', 'canceled', 'backlog'] },
			{
				id: 'saved-views',
				title: 'Saved views',
				keywords: ['views', 'my views', 'find a view', 'save', 'share', 'personal', 'guest']
			},
			{
				id: 'display',
				title: 'Sort, group and show',
				keywords: [
					'sort',
					'order',
					'group',
					'group by',
					'columns',
					'board columns',
					'fields',
					'display',
					'show',
					'hide',
					'chip',
					'timeline'
				]
			},
			{
				id: 'label-groups',
				title: 'Label groups',
				keywords: [
					'label group',
					'tag group',
					'tags',
					'labels',
					'complexity',
					'group: value',
					'reorder',
					'label order'
				]
			},
			{
				id: 'filters',
				title: 'Filters',
				keywords: [
					'filter',
					'due',
					'assignee',
					'find',
					'custom field',
					'condition',
					'clear all',
					'chip'
				]
			}
		],
		related: ['my-day-and-upcoming']
	},
	{
		slug: 'writing',
		title: 'Writing in notes and pages',
		summary:
			'Formatting, checklists, tables, images, diagrams, drawings, boxes and Markdown, in task notes and wiki pages.',
		keywords: [
			'notes',
			'editor',
			'format',
			'formatting',
			'markdown',
			'bold',
			'table',
			'checklist',
			'image',
			'picture',
			'code',
			'callout',
			'box'
		],
		sections: [
			{
				id: 'formatting',
				title: 'Formatting',
				keywords: ['bold', 'italic', 'link', 'heading', 'bar', 'highlight', 'font', 'size']
			},
			{
				id: 'toolbar',
				title: 'The toolbar in a page',
				keywords: ['toolbar', 'insert', 'buttons', 'diagram', 'svg', 'hide']
			},
			{
				id: 'blocks',
				title: 'Lists, tables and more',
				keywords: [
					'slash',
					'checklist',
					'table',
					'code',
					'quote',
					'note',
					'tip',
					'warning',
					'divider'
				]
			},
			{
				id: 'columns',
				title: 'Columns and foldable sections',
				keywords: ['columns', 'side by side', 'fold', 'toggle', 'collapse', 'details', 'expand']
			},
			{
				id: 'views',
				title: 'A view in a page',
				keywords: ['view', 'saved view', 'embed', 'tasks', 'board', 'table', 'show as']
			},
			{
				id: 'reports',
				title: 'A report in a page',
				keywords: ['report', 'chart', 'graph', 'burnup', 'embed']
			},
			{
				id: 'diagrams',
				title: 'Diagrams',
				keywords: [
					'diagram',
					'mermaid',
					'flowchart',
					'sequence',
					'org chart',
					'architecture',
					'mind map',
					'gantt',
					'pie'
				]
			},
			{
				id: 'drawings',
				title: 'Drawings',
				keywords: [
					'drawing',
					'draw',
					'sketch',
					'whiteboard',
					'shapes',
					'arrows',
					'flowchart',
					'org chart',
					'pen'
				]
			},
			{
				id: 'images',
				title: 'Images',
				keywords: [
					'picture',
					'photo',
					'upload',
					'attachment',
					'caption',
					'size',
					'resize',
					'width',
					'float',
					'paste',
					'screenshot',
					'link',
					'files',
					'handles',
					'drag',
					'as it is',
					'comment'
				]
			},
			{
				id: 'type',
				title: "A page's font and size",
				keywords: ['font', 'size', 'typeface', 'serif', 'theme', 'pages']
			},
			{
				id: 'links',
				title: 'Links to pages and tasks',
				keywords: ['link', '[[', 'backlinks', 'linked from', 'mention', 'rename']
			},
			{ id: 'markdown', title: 'Markdown', keywords: ['source', 'export', 'api', 'html'] },
			{ id: 'wide', title: 'Room to write', keywords: ['wide', 'expand', 'full'] }
		],
		related: ['wiki', 'offline-and-sync']
	},
	{
		slug: 'templates',
		title: 'Templates',
		summary: 'Save a project, a task or a wiki page as a template, and start new ones from it.',
		keywords: ['template', 'templates', 'copy', 'duplicate', 'reuse', 'checklist', 'onboarding'],
		sections: [
			{
				id: 'saving',
				title: 'Saving a template',
				keywords: ['save', 'replace', 'assignees', 'automations']
			},
			{
				id: 'projects',
				title: 'A project from a template',
				keywords: ['new project', 'start date', 'dates', 'automations', 'switched off']
			},
			{ id: 'tasks', title: 'A task from a template', keywords: ['new task', 'menu', 'palette'] },
			{
				id: 'pages',
				title: 'A wiki page from a template',
				keywords: ['wiki', 'page', 'subpages', 'today', 'date', 'meeting notes']
			},
			{
				id: 'managing',
				title: 'Managing templates',
				keywords: ['rename', 'delete', 'change', 'settings']
			}
		],
		related: ['views-and-filters', 'timeline-and-dependencies']
	},
	{
		slug: 'time-tracking',
		title: 'Time tracking',
		summary:
			'Estimates, logging time and the timer, on tasks and on projects, and the Time page that adds it up.',
		keywords: [
			'time',
			'estimate',
			'estimates',
			'timer',
			'stopwatch',
			'hours',
			'log time',
			'timesheet',
			'report'
		],
		sections: [
			{ id: 'estimates', title: 'Estimates', keywords: ['estimate', 'hours', 'subtasks'] },
			{ id: 'logging', title: 'Logging time', keywords: ['log', 'entry', 'edit', 'delete'] },
			{ id: 'timer', title: 'The timer', keywords: ['start', 'stop', 'running', 'stopwatch'] },
			{
				id: 'project-time',
				title: 'Time on a project itself',
				keywords: ['project', 'meeting', 'planning', 'travel', 'not on a task', 'time tab']
			},
			{ id: 'views', title: 'Time in views', keywords: ['table', 'filter', 'sort', 'board'] },
			{ id: 'report', title: 'The Time page', keywords: ['report', 'export', 'csv', 'week'] }
		],
		related: ['views-and-filters', 'timeline-and-dependencies']
	},
	{
		slug: 'reports',
		title: 'Reports',
		summary:
			'Project status, workload, and throughput and cycle time, for one project or all, with charts, tables and CSV.',
		keywords: [
			'report',
			'reports',
			'chart',
			'charts',
			'burnup',
			'workload',
			'throughput',
			'cycle time',
			'overdue',
			'csv',
			'progress',
			'project',
			'pie',
			'priority',
			'cumulative flow'
		],
		sections: [
			{
				id: 'page',
				title: 'The Reports page',
				keywords: ['offline', 'guest', 'trash', 'reopened']
			},
			{ id: 'project', title: 'One project', keywords: ['project', 'one', 'link'] },
			{
				id: 'filter',
				title: 'The filter and the period',
				keywords: ['filter', 'period', 'weeks', 'work week', 'last week', 'days']
			},
			{
				id: 'status',
				title: 'Project status',
				keywords: ['burnup', 'overdue', 'attention', 'priority', 'label', 'share']
			},
			{ id: 'workload', title: 'Workload', keywords: ['person', 'hours', 'capacity', 'due'] },
			{
				id: 'flow',
				title: 'Throughput and cycle time',
				keywords: ['median', 'made', 'done', 'cumulative flow', 'scatter']
			},
			{
				id: 'saved',
				title: 'Saved reports',
				keywords: ['save as view', 'saved report', 'share', 'view']
			},
			{
				id: 'charts',
				title: 'Charts, tables and CSV',
				keywords: ['table', 'csv', 'download', 'show as table', 'keyboard']
			}
		],
		related: ['views-and-filters', 'time-tracking']
	},
	{
		slug: 'timeline-and-dependencies',
		title: 'Timeline and dependencies',
		summary:
			'Tasks that wait for others: blocked tasks, what holds them up, and the timeline that shows it.',
		keywords: [
			'dependency',
			'dependencies',
			'blocked',
			'blocking',
			'waits',
			'timeline',
			'gantt',
			'schedule'
		],
		sections: [
			{
				id: 'dependencies',
				title: 'Tasks that wait for others',
				keywords: ['blocked by', 'blocking', 'add', 'remove', 'loop']
			},
			{ id: 'blocked', title: 'Blocked tasks', keywords: ['blocked', 'mark', 'filter', 'red'] },
			{
				id: 'conflicts',
				title: 'Dates that clash',
				keywords: ['conflict', 'starts before', 'late']
			},
			{
				id: 'unblocked',
				title: 'When a task can start',
				keywords: ['notification', 'done', 'finished', 'ready']
			},
			{
				id: 'timeline',
				title: 'The timeline',
				keywords: ['gantt', 'bar', 'zoom', 'today', 'group', 'sort']
			},
			{
				id: 'moving',
				title: 'Moving tasks on the timeline',
				keywords: ['drag', 'dates', 'stretch', 'keyboard', 'move later']
			},
			{
				id: 'linking',
				title: 'Linking tasks on the timeline',
				keywords: ['arrow', 'dot', 'dependency', 'wait']
			},
			{ id: 'unscheduled', title: 'Tasks with no dates', keywords: ['tray', 'schedule'] }
		],
		related: ['views-and-filters', 'reminders-and-notifications']
	},
	{
		slug: 'importing',
		title: 'Importing',
		summary:
			'Bring tasks and pages in from a CSV file or from another app, such as GitHub Issues, ClickUp, Asana, Todoist, monday.com, Notion or Confluence, or copy them between your workspaces.',
		keywords: [
			'import',
			'csv',
			'spreadsheet',
			'github',
			'issues',
			'clickup',
			'asana',
			'todoist',
			'monday',
			'excel',
			'notion',
			'confluence',
			'wiki',
			'migrate',
			'move',
			'other app'
		],
		sections: [
			{
				id: 'dry-run',
				title: 'Checking first',
				keywords: ['dry run', 'limit', 'offline', 'twice', 'trash']
			},
			{
				id: 'exports',
				title: 'Bringing back a Mila export',
				keywords: ['json', 'zip', 'export', 'restore', 'ids', 'workspace', 'markdown', 'csv export']
			},
			{
				id: 'csv',
				title: 'A CSV file',
				keywords: [
					'csv',
					'columns',
					'spreadsheet',
					'headings',
					'subtasks',
					'checklist',
					'dependencies'
				]
			},
			{
				id: 'github',
				title: 'GitHub Issues',
				keywords: ['github', 'gh', 'issues', 'labels', 'milestone', 'comments', 'assignees']
			},
			{
				id: 'clickup',
				title: 'ClickUp',
				keywords: ['clickup', 'list', 'space', 'lead', 'account', 'attachments', 'subtasks']
			},
			{
				id: 'asana',
				title: 'Asana',
				keywords: ['asana', 'section', 'tags', 'dependencies', 'subtasks', 'priority']
			},
			{
				id: 'todoist',
				title: 'Todoist',
				keywords: ['todoist', 'template', 'section', 'labels', 'repeat', 'p1', 'comments']
			},
			{
				id: 'monday',
				title: 'monday.com',
				keywords: ['monday', 'excel', 'board', 'group', 'subitems', 'updates', 'xlsx']
			},
			{
				id: 'notion',
				title: 'Notion',
				keywords: ['notion', 'pages', 'wiki', 'database', 'markdown', 'zip', 'callout']
			},
			{
				id: 'confluence',
				title: 'Confluence',
				keywords: ['confluence', 'atlassian', 'pages', 'wiki', 'markdown', 'space']
			},
			{
				id: 'copying',
				title: 'Copying between your workspaces',
				keywords: ['copy', 'move', 'workspace', 'transfer', 'personal', 'duplicate', 'between']
			}
		],
		related: ['templates', 'offline-and-sync']
	},
	{
		slug: 'email-to-task',
		title: 'Email to task',
		summary: 'Forward an email to a private address and it becomes a task.',
		keywords: ['email', 'mail', 'forward', 'inbox', 'address', 'imap', 'capture', 'send'],
		sections: [
			{
				id: 'addresses',
				title: 'Your addresses',
				keywords: ['address', 'copy', 'project', 'inbox', 'new address', 'assign', 'workspace']
			},
			{
				id: 'the-task',
				title: 'What the task holds',
				keywords: ['subject', 'title', 'notes', 'attachment', 'file']
			},
			{
				id: 'senders',
				title: 'Who can send',
				keywords: ['sender', 'forged', 'listed', 'password']
			},
			{
				id: 'refused',
				title: 'Mail that is refused',
				keywords: ['refused', 'missing', 'spam', 'recent', 'limit', 'reply']
			}
		],
		related: ['api', 'reminders-and-notifications', 'email-servers']
	},
	{
		slug: 'email-servers',
		title: 'Email servers',
		summary: 'For admins: the servers Mila sends email through and the mailboxes it reads.',
		keywords: [
			'email',
			'smtp',
			'imap',
			'mail server',
			'profile',
			'admin',
			'sending',
			'receiving',
			'mailbox'
		],
		sections: [
			{
				id: 'profiles',
				title: 'Sending and receiving profiles',
				keywords: [
					'smtp',
					'imap',
					'host',
					'port',
					'starttls',
					'tls',
					'from',
					'folder',
					'token',
					'postmark'
				]
			},
			{
				id: 'in-use',
				title: 'Choosing the one in use',
				keywords: ['use', 'switch', 'restart', 'off', 'delete', 'turn off email to task']
			},
			{
				id: 'server-settings',
				title: "The server's own settings",
				keywords: ['server settings', 'environment', 'startup', 'log', 'server log', 'use the log']
			},
			{
				id: 'passwords',
				title: 'Passwords and sign-ins',
				keywords: ['password', 'sealed', 'microsoft', 'connect', 'secret']
			},
			{
				id: 'checking',
				title: 'Check and Send a test',
				keywords: ['check', 'test', 'try', 'sign in']
			},
			{
				id: 'sharing',
				title: 'Export and import',
				keywords: ['export', 'import', 'file', 'copy', 'security log']
			}
		],
		related: ['email-to-task', 'signing-in']
	},
	{
		slug: 'word-and-excel-editors',
		title: 'Word and Excel editors',
		summary:
			'For admins: choosing an editor for Word and Excel files, installing WordCraft and GridCraft, and testing Collabora.',
		keywords: [
			'editor',
			'word',
			'excel',
			'wordcraft',
			'gridcraft',
			'collabora',
			'admin',
			'office',
			'install'
		],
		sections: [
			{
				id: 'choosing',
				title: 'Which editor',
				keywords: ['none', 'setting', 'environment', 'restart', 'mila_editor', 'choose']
			},
			{
				id: 'wordcraft',
				title: 'WordCraft and GridCraft',
				keywords: ['install', 'update', 'version', 'pinned', 'check', 'address', 'https', 'webgpu']
			},
			{
				id: 'collabora',
				title: 'Collabora Online',
				keywords: ['test', 'discovery', 'proof key', 'allowed hosts', 'aliasgroup', 'version']
			}
		],
		related: ['files', 'email-servers']
	},
	{
		slug: 'desktop-app',
		title: 'The desktop app',
		summary: 'Mila in a window of its own, connected to a server or kept on this computer.',
		keywords: [
			'desktop',
			'app',
			'windows',
			'linux',
			'appimage',
			'install',
			'local',
			'offline',
			'computer'
		],
		sections: [
			{
				id: 'places',
				title: 'Where your work lives',
				keywords: [
					'server',
					'computer',
					'local',
					'switch',
					'menu',
					'places',
					'choose a place',
					'rename'
				]
			},
			{
				id: 'signing-in',
				title: 'Signing in to a server',
				keywords: ['browser', 'passkey', 'sign in']
			},
			{
				id: 'this-computer',
				title: 'Keeping it on this computer',
				keywords: ['local', 'backup', 'export', 'import', 'move', 'folder', 'delete', 'remove']
			},
			{
				id: 'shortcut',
				title: 'Quick add from anywhere',
				keywords: ['shortcut', 'global', 'hotkey', 'wayland']
			},
			{
				id: 'notifications',
				title: 'Desktop notifications',
				keywords: ['notification', 'bell', 'reminder']
			}
		],
		related: ['quick-add', 'offline-and-sync']
	},
	{
		slug: 'automations',
		title: 'Automations',
		summary: 'When something happens to a task, and it fits, Mila makes the changes you chose.',
		keywords: ['automation', 'rule', 'when', 'then', 'trigger', 'action', 'automatic', 'workflow'],
		sections: [
			{ id: 'rules', title: 'Making a rule', keywords: ['when', 'only if', 'then', 'test'] },
			{
				id: 'starts',
				title: 'What can start a rule',
				keywords: ['trigger', 'overdue', 'due', 'blocker', 'email']
			},
			{
				id: 'changes',
				title: 'What a rule can do',
				keywords: ['action', 'assign', 'label', 'move', 'subtask', 'notify']
			},
			{
				id: 'who',
				title: 'Whose rule it is',
				keywords: ['member', 'admin', 'guest', 'runs as', 'permission']
			},
			{
				id: 'limits',
				title: 'What to expect',
				keywords: ['offline', 'undo', 'history', 'paused', 'loop', 'recent runs', 'selected']
			}
		],
		related: ['views-and-filters', 'reminders-and-notifications', 'templates']
	},
	{
		slug: 'api',
		title: 'API tokens and webhooks',
		summary: 'Let a script or another app use Mila as you, or hear when something changes.',
		keywords: [
			'api',
			'token',
			'tokens',
			'webhook',
			'webhooks',
			'integration',
			'script',
			'zapier',
			'bearer',
			'agent'
		],
		sections: [
			{
				id: 'tokens',
				title: 'API tokens',
				keywords: [
					'bearer',
					'revoke',
					'expire',
					'expires',
					'read only',
					'workspaces',
					'reach',
					'change'
				]
			},
			{
				id: 'actions',
				title: 'Actions for scripts and agents',
				keywords: ['agent', 'batch', 'undo', 'find', 'names']
			},
			{
				id: 'this-computer',
				title: 'An agent on this computer',
				keywords: ['desktop', 'local', 'address', 'port', 'mcp', 'agent', '127.0.0.1']
			},
			{
				id: 'webhooks',
				title: 'Webhooks',
				keywords: ['events', 'post', 'json', 'project', 'pause', 'send a test']
			},
			{
				id: 'signatures',
				title: 'Checking a delivery came from Mila',
				keywords: ['hmac', 'signature', 'secret', 'replay']
			},
			{
				id: 'failures',
				title: 'When deliveries fail',
				keywords: ['retry', 'resend', 'log', 'stopped', 'network']
			}
		],
		related: ['bots', 'offline-and-sync']
	},
	{
		slug: 'bots',
		title: 'Bots',
		summary:
			'Members that work through API tokens, for agents and scripts: assign them tasks and mention them.',
		keywords: ['bot', 'bots', 'agent', 'robot', 'automation', 'token', 'larry', 'service account'],
		sections: [
			{ id: 'making', title: 'Making a bot', keywords: ['new bot', 'workspace', 'role', 'guest'] },
			{
				id: 'tokens',
				title: "A bot's tokens",
				keywords: ['token', 'secret', 'reach', 'revoke', 'workspaces']
			},
			{
				id: 'working',
				title: 'Working with a bot',
				keywords: ['assign', 'mention', 'badge', 'history', 'queue', 'notifications']
			},
			{
				id: 'admins',
				title: 'For admins',
				keywords: ['turn off', 'switch', 'give', 'owner', 'convert', 'make-bot']
			}
		],
		related: ['api', 'reminders-and-notifications']
	},
	{
		slug: 'wiki',
		title: 'The wiki',
		summary:
			"Pages for what is not a task: the workspace's wiki, each project's, and their subpages.",
		keywords: [
			'wiki',
			'workspace wiki',
			'page',
			'pages',
			'docs',
			'documents',
			'notes',
			'knowledge',
			'markdown'
		],
		sections: [
			{ id: 'wikis', title: "The workspace's wiki and each project's", keywords: ['tab', 'guest'] },
			{
				id: 'pages',
				title: 'Pages and subpages',
				keywords: ['new page', 'tree', 'move', 'fold', 'template', 'right-click', 'menu']
			},
			{
				id: 'writing',
				title: 'Writing',
				keywords: ['markdown', 'together', 'live', 'format', 'files', 'attach', 'width']
			},
			{
				id: 'comments',
				title: 'Comments on a page',
				keywords: [
					'comment',
					'discuss',
					'highlight',
					'thread',
					'resolve',
					'reopen',
					'review',
					'markdown',
					'whole page'
				]
			},
			{
				id: 'locking',
				title: 'Locking a page',
				keywords: ['lock', 'unlock', 'locked', 'read-only', 'protect', 'freeze', 'finished']
			},
			{ id: 'history', title: 'History', keywords: ['versions', 'restore', 'changes', 'undo'] },
			{ id: 'deleting', title: 'Deleting pages', keywords: ['delete', 'trash', 'restore', 'undo'] },
			{ id: 'finding', title: 'Finding a page', keywords: ['search', 'palette', 'link', 'copy'] },
			{
				id: 'exports',
				title: 'Exports',
				keywords: ['export', 'import', 'backup', 'markdown', 'json']
			}
		],
		related: ['writing', 'offline-and-sync', 'views-and-filters']
	},
	{
		slug: 'files',
		title: 'Files',
		summary:
			"Documents, pictures and other files in folders: the workspace's and each project's, with versions and viewers.",
		keywords: [
			'files',
			'workspace files',
			'folders',
			'documents',
			'upload',
			'pdf',
			'word',
			'excel',
			'pictures',
			'repository'
		],
		sections: [
			{
				id: 'where',
				title: "Workspace Files and each project's",
				keywords: ['tab', 'projects', 'guest']
			},
			{
				id: 'uploading',
				title: 'Uploading',
				keywords: ['drop', 'drag', 'folder', 'photo', 'taken', 'name']
			},
			{
				id: 'folders',
				title: 'Folders, menus and deleting',
				keywords: ['new folder', 'rename', 'delete', 'trash', 'select', 'right-click', 'menu']
			},
			{
				id: 'moving',
				title: 'Moving files and folders',
				keywords: ['move', 'drag', 'drop', 'move to', 'project', 'guest']
			},
			{
				id: 'viewing',
				title: 'Opening a file',
				keywords: ['pdf', 'word', 'excel', 'powerpoint', 'image', 'video', 'viewer']
			},
			{
				id: 'editing',
				title: 'Editing and versions',
				keywords: [
					'edit',
					'markdown',
					'text',
					'version',
					'replace',
					'prune',
					'delete versions',
					'select'
				]
			},
			{
				id: 'checking-out',
				title: 'Checking a file out',
				keywords: [
					'check out',
					'check in',
					'checked out',
					'lock',
					'word',
					'excel',
					'release',
					'reminder',
					'overwrite'
				]
			},
			{
				id: 'office',
				title: 'Editing Word and Excel files',
				keywords: [
					'word',
					'excel',
					'wordcraft',
					'gridcraft',
					'collabora',
					'together',
					'docx',
					'xlsx',
					'office',
					'check out',
					'read only'
				]
			},
			{
				id: 'attaching',
				title: 'Attaching files to tasks and pages',
				keywords: ['attach', 'link', 'used in', 'save to files']
			},
			{ id: 'finding', title: 'Finding a file', keywords: ['search', 'name'] },
			{ id: 'offline', title: 'Offline', keywords: ['offline', 'device', 'cache'] },
			{
				id: 'room',
				title: 'Room for files',
				keywords: ['limit', 'storage', 'quota', 'admin', 'export', 'copy']
			}
		],
		related: ['wiki', 'task-panel', 'offline-and-sync']
	},
	{
		slug: 'my-day-and-upcoming',
		title: 'My Day and Upcoming',
		summary: 'Pick what you will do today, and see what is coming up.',
		keywords: ['today', 'plan', 'my day', 'upcoming', 'week', 'overdue'],
		sections: [
			{ id: 'adding', title: 'Adding to My Day', keywords: ['add', 'today', 'plan'] },
			{ id: 'earlier', title: 'From earlier', keywords: ['yesterday', 'carry over'] },
			{ id: 'due', title: 'Due today or overdue', keywords: ['overdue', 'suggested'] },
			{ id: 'upcoming', title: 'Upcoming', keywords: ['week', 'later', 'next'] },
			{
				id: 'views',
				title: 'Other ways to see them',
				keywords: ['calendar', 'table', 'timeline', 'filter', 'display', 'reset', 'inbox']
			}
		],
		related: ['quick-add', 'touch-gestures']
	},
	{
		slug: 'task-panel',
		title: 'The task panel',
		summary: 'Everything about a task in one place, laid out the way you prefer.',
		keywords: ['task', 'panel', 'details', 'fields', 'sections', 'layout', 'boxes', 'summary'],
		sections: [
			{
				id: 'opening',
				title: 'Opening and closing a task',
				keywords: ['open', 'close', 'click', 'toggle', 'double click']
			},
			{
				id: 'layouts',
				title: 'Labeled boxes or summary lines',
				keywords: ['preference', 'layout', 'boxes', 'summary', 'collapse', 'open', 'close']
			},
			{
				id: 'size',
				title: 'Wider, narrower or the whole page',
				keywords: ['width', 'resize', 'edge', 'drag', 'expand', 'full page', 'beside the list']
			},
			{
				id: 'sections',
				title: 'What each section holds',
				keywords: [
					'schedule',
					'status',
					'priority',
					'assignees',
					'labels',
					'dependencies',
					'time',
					'linked from',
					'files'
				]
			},
			{
				id: 'comments',
				title: 'Comments',
				keywords: [
					'mention',
					'@',
					'slash',
					'/task',
					'/wiki',
					'link',
					'reference',
					'guest',
					'markdown',
					'bold',
					'checklist',
					'formatting',
					'picture',
					'image size'
				]
			},
			{ id: 'help', title: 'The question marks', keywords: ['help', 'question mark'] }
		],
		related: ['recurrence', 'reminders-and-notifications', 'time-tracking']
	},
	{
		slug: 'recurrence',
		title: 'Repeating tasks',
		summary: 'Tasks that come back on a schedule, or a while after you finish them.',
		keywords: ['repeat', 'recurring', 'recurrence', 'every', 'routine'],
		sections: [
			{ id: 'setting', title: 'Setting a repeat', keywords: ['custom', 'weekday', 'monthly'] },
			{
				id: 'modes',
				title: 'On a schedule or after completion',
				keywords: ['after completion', 'schedule']
			},
			{
				id: 'completing',
				title: 'Completing a repeating task',
				keywords: ['next', 'complete', 'start date']
			},
			{ id: 'ending', title: 'Ending a repeat', keywords: ['until', 'stop', 'end'] }
		],
		related: ['quick-add', 'reminders-and-notifications']
	},
	{
		slug: 'reminders-and-notifications',
		title: 'Reminders and notifications',
		summary: 'Reminders on tasks, and where notifications reach you: the app, push and email.',
		keywords: ['remind', 'notification', 'alert', 'push', 'email', 'bell'],
		sections: [
			{ id: 'reminders', title: 'Reminders', keywords: ['remind', 'before', 'due time'] },
			{
				id: 'channels',
				title: 'Where notifications go',
				keywords: ['bell', 'email', 'app', 'clear', 'clear all', 'automations', 'kinds']
			},
			{
				id: 'hide-read',
				title: 'Hiding read notifications',
				keywords: ['hide', 'read', 'unread', 'clean', 'tidy']
			},
			{
				id: 'by-workspace',
				title: 'Notifications by workspace',
				keywords: ['workspace', 'mute', 'quiet', 'silence', 'off']
			},
			{ id: 'push', title: 'Push notifications', keywords: ['phone', 'device', 'browser'] },
			{ id: 'digest', title: 'The daily digest', keywords: ['email', 'summary', 'daily'] },
			{
				id: 'weekly',
				title: 'The weekly report',
				keywords: ['email', 'summary', 'week', 'report']
			},
			{ id: 'mentions', title: 'Mentions', keywords: ['@', 'comment', 'mention', 'wiki page'] },
			{ id: 'bots', title: "Your bots' notifications", keywords: ['bot', 'agent', 'owner'] },
			{ id: 'calendar', title: 'Calendar feeds', keywords: ['google', 'outlook', 'ical'] }
		],
		related: ['recurrence', 'quick-add']
	},
	{
		slug: 'offline-and-sync',
		title: 'Offline and sync',
		summary: 'What the sync dot means, working without a connection, undo and new versions.',
		keywords: ['offline', 'sync', 'connection', 'pending', 'undo', 'update', 'reload'],
		sections: [
			{ id: 'dot', title: 'The sync dot', keywords: ['pending', 'syncing', 'synced'] },
			{
				id: 'offline',
				title: 'Working offline',
				keywords: ['connection', 'airplane', 'picture', 'avatar']
			},
			{
				id: 'workspaces',
				title: 'Switching workspaces',
				keywords: ['workspace', 'switch', 'menu', 'link', 'settings', 'picker']
			},
			{
				id: 'conflicts',
				title: 'When two people edit',
				keywords: ['conflict', 'same task', 'notes', 'merge', 'together', 'live']
			},
			{ id: 'undo', title: 'Undo', keywords: ['undo', 'mistake', 'trash', 'restore'] },
			{ id: 'updates', title: 'New versions', keywords: ['update', 'reload', 'version'] }
		],
		related: ['touch-gestures']
	},
	{
		slug: 'themes',
		title: 'Themes',
		summary:
			'Make a theme of your own: colors, fonts, corners, spacing and motion, with contrast checks; use one a workspace offers.',
		keywords: [
			'theme',
			'color',
			'appearance',
			'dark',
			'dark mode',
			'light',
			'font',
			'custom',
			'look',
			'theme editor'
		],
		sections: [
			{
				id: 'choosing',
				title: 'Choosing a theme',
				keywords: ['preferences', 'switch', 'standard', 'dark mode', 'density', 'font size']
			},
			{
				id: 'omarchy',
				title: 'Themes from Omarchy',
				keywords: ['omarchy', 'tokyo night', 'catppuccin', 'gruvbox', 'nord', 'rose pine']
			},
			{ id: 'making', title: 'Making a theme', keywords: ['new', 'customize', 'copy', 'aaa'] },
			{
				id: 'editing',
				title: 'Editing a theme',
				keywords: ['theme editor', 'editor', 'accent', 'hue', 'hex', 'preview', 'scheme', 'font']
			},
			{ id: 'undo', title: 'Undo and resets', keywords: ['undo', 'redo', 'reset', 'revert'] },
			{
				id: 'contrast',
				title: 'Contrast and Fix',
				keywords: ['contrast', 'fix', 'readable', 'aa']
			},
			{ id: 'sharing', title: 'Sharing themes', keywords: ['export', 'import', 'file', 'share'] },
			{
				id: 'workspace',
				title: 'Workspace themes',
				keywords: [
					'workspace',
					'team',
					'publish',
					'suggest',
					'suggestion',
					'admin',
					'unpublish',
					'settings'
				]
			}
		],
		related: ['offline-and-sync']
	},
	{
		slug: 'touch-gestures',
		title: 'Touch gestures',
		summary:
			'Finding your way around on a phone, and swipes to complete, schedule and close a task.',
		keywords: ['swipe', 'phone', 'tablet', 'touch', 'gesture', 'mobile'],
		sections: [
			{
				id: 'getting-around',
				title: 'Getting around on a phone',
				keywords: [
					'phone',
					'mobile',
					'browse',
					'tabs',
					'tab bar',
					'navigation',
					'sidebar',
					'views on a phone'
				]
			},
			{ id: 'complete', title: 'Swipe right to complete', keywords: ['done', 'reopen'] },
			{ id: 'schedule', title: 'Swipe left to schedule', keywords: ['date', 'later'] },
			{ id: 'sheet', title: 'Closing a task', keywords: ['pull down', 'sheet', 'close'] },
			{ id: 'search', title: 'Search and quick add', keywords: ['search', 'add', 'button'] }
		],
		related: ['my-day-and-upcoming', 'quick-add', 'right-click-menus']
	},
	{
		slug: 'right-click-menus',
		title: 'Right-click menus',
		summary: 'What a right-click, Shift F10 or a held finger offers for a task, view or project.',
		keywords: ['right-click', 'context menu', 'menu', 'long press', 'hold', 'duplicate', 'copy'],
		sections: [
			{
				id: 'menus',
				title: 'What a right-click does',
				keywords: ['where', 'wiki', 'comment', 'file']
			},
			{ id: 'tasks', title: "A task's menu", keywords: ['duplicate', 'copy', 'move', 'priority'] },
			{ id: 'keys', title: 'From the keyboard', keywords: ['shift f10', 'menu key', 'keyboard'] },
			{
				id: 'browser',
				title: "Your browser's own menu",
				keywords: ['shift', 'inspect', 'spelling']
			},
			{ id: 'phones', title: 'On a phone', keywords: ['hold', 'long press', 'touch', 'sheet'] }
		],
		related: ['touch-gestures', 'quick-add', 'selecting-tasks']
	},
	{
		slug: 'selecting-tasks',
		title: 'Selecting several tasks',
		summary: 'Select tasks in a list, board or table and change them all at once.',
		keywords: ['select', 'selection', 'bulk', 'many', 'several', 'multiple', 'shift', 'ctrl'],
		sections: [
			{
				id: 'select',
				title: 'Selecting tasks',
				keywords: ['ctrl', 'command', 'shift', 'click', 'circle']
			},
			{
				id: 'keys',
				title: 'From the keyboard',
				keywords: ['space', 'shift', 'select all', 'escape']
			},
			{
				id: 'bar',
				title: 'The bar',
				keywords: [
					'complete',
					'schedule',
					'labels',
					'assign',
					'move',
					'delete',
					'undo',
					'copy links',
					'workspace'
				]
			},
			{ id: 'stays', title: 'What stays selected', keywords: ['board', 'drag', 'clear'] },
			{
				id: 'others',
				title: 'Rules and other people',
				keywords: ['automation', 'notification', 'push']
			},
			{ id: 'phones', title: 'On a phone', keywords: ['hold', 'tap', 'done', 'all'] }
		],
		related: ['right-click-menus', 'views-and-filters', 'automations']
	},
	{
		slug: 'signing-in',
		title: 'Signing in and your second step',
		summary:
			'A code from an authenticator app, a security key, a passkey or a recovery code after the email link, and what admins can require.',
		keywords: [
			'sign in',
			'second step',
			'two-factor',
			'2fa',
			'mfa',
			'authenticator',
			'totp',
			'code',
			'microsoft authenticator',
			'google authenticator',
			'recovery',
			'passkey',
			'security key',
			'yubikey',
			'security'
		],
		sections: [
			{
				id: 'second-step',
				title: 'A second step after the email link',
				keywords: ['two-factor', '2fa', 'mfa', 'passkey']
			},
			{
				id: 'authenticator',
				title: 'Adding an authenticator app',
				keywords: ['qr', 'scan', 'key', 'microsoft', 'google', '1password', 'totp']
			},
			{
				id: 'security-key',
				title: 'Adding a security key',
				keywords: ['yubikey', 'security key', 'webauthn', 'fido', 'touch', 'usb', 'nfc']
			},
			{
				id: 'using-it',
				title: 'Signing in with it',
				keywords: ['code', 'six digits', 'passkey', 'clock', 'tries']
			},
			{
				id: 'app-code',
				title: 'Signing in with your app, no email',
				keywords: ['code', 'no email', 'without email', 'authenticator', 'totp', 'six digits']
			},
			{
				id: 'recovery',
				title: 'Recovery codes',
				keywords: ['backup codes', 'lost', 'print', 'download', 'new codes']
			},
			{
				id: 'lost',
				title: 'If you lose your phone',
				keywords: ['lost', 'phone stolen', 'reset', 'locked out', 'admin']
			},
			{
				id: 'required',
				title: 'When your Mila requires one',
				keywords: ['required', 'days', 'reminder', 'admin', 'everyone']
			},
			{
				id: 'admins',
				title: 'For admins',
				keywords: ['require', 'reset', 'remind', 'server', 'command']
			}
		],
		related: ['organization-sign-in', 'desktop-app', 'api']
	},
	{
		slug: 'organization-sign-in',
		title: 'Signing in with your organization',
		summary: 'Okta, Microsoft Entra ID, Google Workspace or Authentik: one button to sign in.',
		keywords: [
			'okta',
			'entra',
			'azure',
			'google workspace',
			'authentik',
			'openid connect',
			'oidc',
			'sso',
			'single sign-on',
			'organization',
			'sign in'
		],
		sections: [
			{
				id: 'signing-in',
				title: 'Signing in with your organization',
				keywords: ['button', 'invite', 'desktop', 'oauth']
			},
			{
				id: 'email-link',
				title: 'Addresses at your organization',
				keywords: ['email link', 'domain', 'guests']
			},
			{
				id: 'linked',
				title: 'Your account there',
				keywords: ['link', 'unlink', 'subject', 'refused', 'another account', 'address']
			},
			{
				id: 'setting-up',
				title: 'Setting it up',
				keywords: ['admin', 'issuer', 'client id', 'secret', 'try signing in', 'redirect']
			},
			{
				id: 'turning-off',
				title: 'Turning it off',
				keywords: ['off', 'locked out', 'command', 'server']
			}
		],
		related: ['signing-in', 'desktop-app']
	}
];

export interface HelpGroup {
	id: string;
	title: string;
	/** Its topics' slugs, in the order they are read. */
	topics: string[];
}

/** How Help lays out its topics; going through them in order is its reading order. */
export const HELP_GROUPS: HelpGroup[] = [
	{
		id: 'in',
		title: 'Getting work in',
		topics: ['quick-add', 'email-to-task', 'templates', 'recurrence', 'importing']
	},
	{
		id: 'seeing',
		title: 'Seeing your work',
		topics: [
			'views-and-filters',
			'selecting-tasks',
			'my-day-and-upcoming',
			'timeline-and-dependencies',
			'task-panel',
			'time-tracking',
			'reports'
		]
	},
	{ id: 'writing', title: 'Writing', topics: ['writing', 'wiki', 'files'] },
	{
		id: 'step',
		title: 'Staying in step',
		topics: ['automations', 'reminders-and-notifications', 'offline-and-sync']
	},
	{
		id: 'yours',
		title: 'Making it yours',
		topics: ['themes', 'touch-gestures', 'right-click-menus']
	},
	{
		id: 'beyond',
		title: 'Beyond the browser',
		topics: ['desktop-app', 'api', 'bots', 'email-servers', 'word-and-excel-editors']
	},
	{ id: 'account', title: 'Your account', topics: ['signing-in', 'organization-sign-in'] }
];

const loaders = import.meta.glob<{ default: Component }>('./topics/*.svelte');

/** The slug a topic file is for: ./topics/quick-add.svelte is quick-add. */
export const slugOf = (path: string) => path.replace(/^.*\//, '').replace(/\.svelte$/, '');

const bySlug = new Map(HELP.map((t) => [t.slug, t]));
const loaderBySlug = new Map(Object.entries(loaders).map(([path, load]) => [slugOf(path), load]));

/** A topic by its slug, if there is one. */
export function topic(slug: string): Topic | undefined {
	return bySlug.get(slug);
}

/** The group a topic is in. */
export function groupOf(slug: string): HelpGroup | undefined {
	return HELP_GROUPS.find((g) => g.topics.includes(slug));
}

/** The topics before and after one, in reading order. */
export function neighbors(slug: string): { previous?: Topic; next?: Topic } {
	const order = HELP_GROUPS.flatMap((g) => g.topics);
	const at = order.indexOf(slug);
	if (at < 0) return {};
	return { previous: topic(order[at - 1]), next: topic(order[at + 1]) };
}

/** Loads a topic's text; undefined for a slug that names none. */
export async function loadTopic(slug: string): Promise<Component | undefined> {
	const load = bySlug.has(slug) ? loaderBySlug.get(slug) : undefined;
	return load ? (await load()).default : undefined;
}

/** The slugs of the topic files there are, for the tests. */
export const topicFiles = () => [...loaderBySlug.keys()];
