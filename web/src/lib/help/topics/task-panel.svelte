<script lang="ts">
	import HelpLink from '../../components/help/HelpLink.svelte';
	import Keys from '../../components/help/Keys.svelte';
	import Shot from '../../components/help/Shot.svelte';
</script>

<h2 id="opening" tabindex="-1">Opening and closing a task</h2>
<p>
	Click a task in any view (a list, board, table, timeline or calendar, Inbox, My Day, Upcoming, or
	a view in a page) to open it in the panel on the right. Click the same task again to close the
	panel<Keys id="panel.close" lead=", as " trail=" does" otherwise="" />; click another task to open
	that one instead.
</p>
<p>
	A double click leaves the task open. Holding Ctrl, Command or Shift as you click selects tasks
	instead of opening them.
</p>

<h2 id="layouts" tabindex="-1">Labeled boxes or summary lines</h2>
<p>
	The task panel can show its sections two ways. Choose between them in Settings, Preferences, under
	Task panel. Your choice follows you to every device.
</p>
<p>
	Labeled boxes show everything at once, grouped under clear names, so you can see every field a
	task has.
</p>
<p>
	Summary lines put Status, Priority, Assignees and Labels on top, then give each other section one
	line that says what is inside. Select a line to open it in place. Each device remembers which
	lines you left open.
</p>
<div class="pictures">
	<Shot
		name="task-boxes"
		alt="A task panel as labeled boxes: its Details and Schedule in boxes under those names, every field showing."
	/>
	<Shot
		name="task-summary"
		alt="The same task as summary lines: status, priority, assignees and labels on top, then Schedule, Notes and more as lines that open in place."
	/>
</div>

<h2 id="size" tabindex="-1">Wider, narrower or the whole page</h2>
<p>
	Drag the panel's edge to make it wider or narrower, or focus the edge and use the arrow keys. It
	goes from 320 pixels up to all but 264 pixels kept for the list. A smaller window shows it
	narrower, and it goes back to your width when there is room again. Each device remembers its own.
</p>
<p>
	Expand to the full page, at the top of the panel, gives the task the list's place<Keys
		id="panel.expand"
		lead=", and so does "
		otherwise=""
	/>. Show beside the list<Keys id="panel.expand" lead=", or " trail=" again," otherwise="" /> puts it
	back. On a phone the task always fills the screen.
</p>

<h2 id="sections" tabindex="-1">What each section holds</h2>
<ul>
	<li>Details: the task's status, priority, assignees and labels.</li>
	<li>Schedule: its start and due dates, how it repeats, and your reminders.</li>
	<li>Fields: the custom fields of its project and workspace, when there are any.</li>
	<li>Notes, Subtasks and Checklist: what the work is.</li>
	<li>Dependencies: the tasks it waits for, and the tasks waiting for it.</li>
	<li>Time: its estimate, the time logged on it, and the timer.</li>
	<li>Linked from: the pages and tasks that link to it, when any do.</li>
	<li>
		Files: what is attached to it, and the files from Files linked to it, which From Files adds.
		<HelpLink topic="files" section="attaching">More about files on tasks</HelpLink>
	</li>
	<li>Comments and History: what has been said about it and changed on it.</li>
</ul>

<h2 id="comments" tabindex="-1">Comments</h2>
<p>
	Comments come near the end of the panel, oldest first, with a box under them for yours. They take
	Markdown, as notes do. Select some words for the bar with bold, italic, a link, a heading, lists,
	a checklist, a quote and a code block, or type the Markdown as you write: two asterisks around
	bold words, a hyphen and a space for a list, brackets with a space between and then a space for a
	checklist. A line break stays a line break, and older comments show as they did.
</p>
<p>
	You can tick the checklist boxes in a comment you wrote, right where it shows. Other people see
	the boxes, and cannot change them.
</p>
<p>
	Type @ in a comment to choose from the people who can reach this task: the workspace's members,
	and any guests the project is shared with. The person you pick is told about it.
</p>
<p>
	Type /task to refer to another task, or /wiki to refer to a wiki page. At the start of a line, /
	alone also offers the lists and other blocks. Choose a page and you can then choose one of its
	sections, or the whole page. The reference is a link, and it follows the title if the task or page
	is renamed. Someone who cannot open what you referred to sees that it is a task or a page, and not
	its name.
</p>
<p>
	A web address you type or paste becomes a link when the comment shows. An address of this Mila,
	such as a project, a page or a task, opens here in the app; any other opens in a new tab.
</p>
<p>
	Paste a picture or drop image files in a comment, and they are attached to the task and show in
	the comment, at their own size and at the left, each with a new line after it for what you type
	next. A comment shows only pictures attached to its own task. Paste an image's address and Mila
	keeps a copy of the image, as in notes.
</p>
<p>
	Click a picture in the comment box to give it a size, as in notes: drag its handles, or choose
	Image size in the bar for a quarter, half, three quarters or the full width, or type any whole
	percent from 10 to 100 in its Size field<Keys
		id={['doc.image-grow', 'doc.image-shrink']}
		lead=". With the picture selected, "
		trail=" make it 5 points bigger or smaller"
		otherwise=""
	/>. The height follows the width.
</p>

<Shot
	name="task-comments"
	alt="A task's Comments: two comments, one naming a person with an at sign, and the comment box under them with its formatting bar."
/>

<h2 id="help" tabindex="-1">The question marks</h2>
<p>
	A question mark after a name opens the help for that part of the panel. Rest the pointer on it to
	see what it explains.
</p>
