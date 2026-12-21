<script lang="ts">
	import HelpLink from '../../components/help/HelpLink.svelte';
	import Shot from '../../components/help/Shot.svelte';
	import Keys from '../../components/help/Keys.svelte';
</script>

<h2 id="wikis" tabindex="-1">The workspace's wiki and each project's</h2>
<p>
	A wiki is for what you want to keep that is not a task: how things are done, decisions, lists and
	plans. The workspace has one, under Workspace Wiki in the sidebar<Keys
		id="go.wiki"
		lead=" or with "
		trail=","
		otherwise=","
	/> and each project has one of its own, on the project's Project Wiki tab beside its tasks. A project
	opens on whichever tab you had open last. On a phone, the workspace's wiki is under Wiki in the Browse
	tab.
</p>
<Shot
	name="wiki"
	alt="The workspace's wiki: the tree of pages on the left, and a page with headings, a table and code on the right."
/>
<p>
	Every wiki starts with a main page, named after its workspace or project. Guests see the wikis of
	the projects shared with them, and never the workspace's.
</p>

<h2 id="pages" tabindex="-1">Pages and subpages</h2>
<p>
	The tree beside the page shows every page in the wiki. The add button at the top of the tree, or
	New page under this one in the page's menu, adds a page under the one you are on; type its title
	and press Enter to start writing. The path above the title shows where the page sits.
</p>
<p>
	The button beside it, New page from a template, starts a page from one of the workspace's page
	templates; on a phone it is in More. An empty page offers them too, under Start from a template.
	See
	<HelpLink topic="templates" section="pages">A wiki page from a template</HelpLink>.
</p>
<p>
	Right-click a page in the tree for its menu: Open, Open in a new tab, New page under it, Rename,
	Copy link, History, Lock page, Save as a template, Copy or move to workspace and Delete.
</p>
<p>
	Drag a page in the tree to move it before, after or into another page<Keys
		id="wiki.move"
		lead=", or focus it and move it with "
		otherwise=""
	/>. Up and down move it among its siblings, right puts it under the page above it, and left takes
	it out a level.
</p>
<p>
	The tree folds away when you want the room<Keys
		id="wiki.tree"
		lead=", with its button or "
		otherwise=", with its button"
	/>, and comes back the same way. On a phone, Show pages opens the tree as a sheet, with New page
	at its top and, once the wiki has many pages, a field to find one by its title.
</p>

<h2 id="writing" tabindex="-1">Writing</h2>
<p>
	Pages are written in the same editor as a task's notes, and saved as Markdown. Use the toolbar at
	the top of the page, select text for the formatting bar, or type <code>/</code> at the start of a
	line for lists, checklists, tables, boxes and images. <HelpLink topic="writing"
		>Writing in notes and pages</HelpLink
	> has the details.
</p>
<p>
	Attach from Files, in the page's menu, links files from Files to the page. They are listed under
	Files at the end of the page, always in their newest version, and the cross beside one takes it
	off the page without deleting it. See <HelpLink topic="files" section="attaching"
		>Attaching files to tasks and pages</HelpLink
	>.
</p>
<p>
	On a phone, the bar above the page is one row: Show pages, the page's path, which you can swipe
	sideways to see the pages above it, Comments and More. Markdown and the lock are in More, as Edit
	as Markdown and Lock this page. Tap the page to write in it: it takes the whole screen, with the
	formatting row above the keyboard, until you tap Done.
</p>
<p>
	Several people can write in a page at once, and everything each of them types stays. Their
	pictures show above the page while they have it open, and their cursors show in it as they type.
</p>

<p>
	Beside the panel on its right, a page can be made wider or narrower: drag the grip in its bottom
	right corner, or anywhere along its right edge, as far as leaves the panel its room. The edge of
	the list of pages drags too. You can also focus an edge and use the arrow keys. Double-click the
	page's grip, or press Enter on it, to go back to where it started. Each device remembers its own
	widths.
</p>
<p>
	When there is room to the right of the page, a panel there shows the page's contents, its
	headings, so you can jump to one. Choose Pages at the top of the panel to see the wiki's pages
	instead, or Comments for the page's comments. The button beside them hides the panel, and the page
	then takes all the room there is, with no edge to drag. The same button at the top right of the
	page brings the panel back.
</p>

<h2 id="comments" tabindex="-1">Comments on a page</h2>
<p>
	Select some words in a page and choose Comment in the formatting bar<Keys
		id="doc.comment"
		lead=", or press "
	/>. Write it in the box that opens and choose Comment. It goes in the Comments tab beside the
	page, and the words are highlighted. Selecting a highlight, or moving the cursor into one, picks
	its thread. Anyone who can read the page can comment.
</p>
<p>
	To comment on the page as a whole, choose Comment on the page at the top of the Comments tab or in
	the page's menu<Keys id="doc.comment" lead=", or press " trail=" with no words selected" />. Those
	threads come first in the tab, with no words highlighted.
</p>
<p>
	Comments take Markdown, as a task's comments do: bold, italic, lists, checklists, quotes, code
	blocks, mentions, and /task and /wiki to refer to a task or page. You can tick the boxes in a
	comment you wrote. Pictures pasted or dropped in go on the page's files and show in the comment.
</p>
<Shot
	name="wiki-comments"
	alt="A wiki page with highlighted words, and the Comments tab beside it: a thread on those words with a reply box, and Comment on the page at the top."
/>
<p>
	Edit and Delete under a comment of yours change or remove it. The workspace's owners and admins
	can delete other people's comments too.
</p>
<p>
	The comments button above the page opens the tab. When there is no room beside the page it opens
	over the page's edge, and on a phone as a sheet.
</p>
<p>
	A highlight follows its words as people edit around them. If the words are deleted, the thread
	stays and shows what it was on. Highlights are never part of the page's text, so they stay out of
	its Markdown and its history.
</p>
<p>
	Resolve a thread when it is settled: its highlight goes and it moves to Resolved, where anyone can
	reopen it. People you mention are told, and so is everyone already in the thread.
</p>

<h2 id="locking" tabindex="-1">Locking a page</h2>
<p>
	Lock a page when it is finished and should stay as it is. The lock button, right after Markdown
	above the page, locks it and unlocks it again. Lock page and Unlock page are also in the page's
	menu, and in the menu you get by right-clicking a page in the tree. On a phone they are in More.
</p>
<p>
	While a page is locked, nobody can change its title, text, font, files or drawings, move it,
	delete it, or comment on it. It shows as it is, with a line under its title saying who locked it
	and when, and a lock beside it in the tree. You can still read its comments, whose words stay
	highlighted in the page, open its history and add a subpage under it.
</p>
<Shot
	name="wiki-locked"
	alt="A locked wiki page: the lock button pressed above it, Locked by and a date under its title, and a lock beside it in the tree."
/>
<p>
	A page with a locked page anywhere under it cannot be moved or deleted either, since that would
	take the locked page along. In the tree's menu, Rename and Delete stay listed and say why they
	can't be done, and dragging or moving the page with the keys says why too.
</p>
<p>
	A lock guards against accidents; it is not a permission. Anyone who can change the page can lock
	or unlock it, guests included in the projects shared with them. Locking and unlocking show in the
	page's history, with who did it and when.
</p>
<p>
	If you changed a page while offline and someone locked it meanwhile, your changes are taken back
	when they reach the server. A message says so, and Copy my changes copies what you had written, as
	Markdown, so nothing is lost.
</p>
<p>
	A file from Files shown on a locked page still belongs to Files. It can get new versions, be
	renamed or be deleted there, and the page shows it as it is then.
</p>
<p>
	Deleting a project puts its wiki in the trash, locked pages too. Restoring the project brings them
	back, still locked.
</p>
<p>
	Exports and imports keep a page's lock, and so do copies to another workspace. A template saved
	from a locked page makes pages that are not locked.
</p>
<p>
	A copy never changes a locked page in the workspace it goes to. If the wiki's main page there is
	locked, the main page copied comes as a page under it. A copy that moves leaves a locked page
	where it is, with the pages above it and its project, and says so when it is done.
</p>

<h2 id="history" tabindex="-1">History</h2>
<p>
	History, in a page's menu, lists a version of the page for each time someone wrote in it: the same
	person's writing counts as one version until they stop for five minutes. Each version shows who
	wrote it and when, with the words it added underlined and those it removed struck through.
</p>
<p>Locking and unlocking the page are listed among the versions too, with who did it and when.</p>
<p>
	Restore this version puts a page back as it was then. The page as it was before stays in the
	history too, so a restore can be undone, or restored over in turn. History needs a connection.
</p>
<p>
	A page keeps its newest 500 versions. On a very long page it keeps fewer, the oldest going first.
	Locking and unlocking are kept apart, their newest 100, so they never push out a version.
</p>

<h2 id="deleting" tabindex="-1">Deleting pages</h2>
<p>
	Delete is in the page's menu. A deleted page takes its subpages with it, and a message offers
	Undo. Deleted pages wait in the trash for 30 days, where Restore brings a page back with its
	subpages. A main page cannot be deleted: it goes with its project or workspace.
</p>

<h2 id="finding" tabindex="-1">Finding a page</h2>
<p>
	The command palette finds pages by their titles and by what they say, beside tasks and projects.
	Copy link, in a page's menu, gives an address that opens the page for anyone who can see it.
</p>

<h2 id="exports" tabindex="-1">Exports</h2>
<p>
	Exports, in Settings, Import and export, hold the wikis you can see. A JSON export keeps every
	page with its history and files, and brings them back when imported, links and images pointing at
	the pages, tasks and files that came in with them. A Markdown export writes a Wiki folder for each
	wiki, a file per page and a folder for each page's subpages, with links between pages and tasks
	pointing at their files. Both hold a page's comments, the Markdown under Comments at the end of
	its file.
</p>
