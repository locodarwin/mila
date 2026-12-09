<script lang="ts">
	import HelpLink from '../../components/help/HelpLink.svelte';
	import Keys from '../../components/help/Keys.svelte';
	import Shot from '../../components/help/Shot.svelte';
	import Tip from '../../components/help/Tip.svelte';
</script>

<h2 id="formatting" tabindex="-1">Formatting</h2>
<p>
	A task's notes and a wiki page are written in the same editor. Select some text and a small bar
	shows over it, with bold, italic, strikethrough, code, link and heading<Keys
		id="doc.toolbar"
		lead=". From the keyboard, "
		trail=" goes to the bar, the arrow keys move along it, and Escape goes back to the text"
		otherwise=""
	/>.
</p>
<p>
	The bar goes when nothing is selected any more, or when you press Escape, in the text or in the
	bar; its lists of fonts, sizes and colors go with it. Select something else and it comes back.
</p>
<p>
	The bar also changes the selected words' font and size, and highlights them in yellow, green,
	blue, pink, red, orange, purple or gray. Highlights are the same colors in every theme, like a
	highlighter pen, with dark words on them, so they read in a dark theme too.
</p>
<p>
	Font lists the fonts themes use, one to a line, each written in its own font, with the one in use
	ticked. The up and down arrows move through the list, Enter picks a font, and Escape goes back to
	Font.
</p>
<p>
	Markdown typed as you write works too: <code>**bold**</code>, <code>*italic*</code>,
	<code>#</code> and a space for a heading, <code>-</code> and a space for a list. The usual keys
	work as well: <Keys id="doc.bold" /> for bold, <Keys id="doc.italic" /> for italic,
	<Keys id="doc.strike" /> for strikethrough and <Keys id="doc.code" /> for code.
</p>
<p>
	Comments, on a task or a wiki page, are written in the same editor with a smaller bar: no font,
	size or highlight. See <HelpLink topic="task-panel" section="comments">Comments</HelpLink> in the task
	panel and <HelpLink topic="wiki" section="comments">Comments on a page</HelpLink>.
</p>

<h2 id="toolbar" tabindex="-1">The toolbar in a page</h2>
<p>
	A wiki page has a toolbar at the top, beside the page's path. It sets the line's style (text or a
	heading), makes words bold, italic, struck through, code or a link, and starts lists, checklists
	and quotes. It also puts in a table, a code block, a divider, an image or SVG file, a diagram or a
	drawing. Insert holds everything the <code>/</code> menu has.
</p>
<Shot
	name="page-toolbar"
	alt="A wiki page with its toolbar above the text, beside the page's path: Text style, the marks, lists, pictures and Insert, then Comments, Markdown and the lock."
/>
<p>
	The toolbar works where the cursor is, and leaves the cursor in the text. A heading, list or box
	changes the line you are on; anything else goes on a line of its own, so the words around the
	cursor stay whole. Link asks for an address: with words selected they become the link, and
	without, the address goes in as one.
</p>
<p>
	When the bar is short of room, the page's path shortens first, and the pages between the top and
	this one go under "…". Then the toolbar puts its rarer buttons away: tables, images, diagrams and
	drawings are still in Insert, and lists and the other marks go under More formatting.
</p>
<p>
	<Keys
		id="doc.toolbar"
		lead="From the text, "
		trail=" goes to the toolbar when no words are selected, and to the bar over them when some are. The arrow keys move along it, and Escape goes back to the text."
		otherwise="The toolbar's buttons can be reached with the arrow keys once one has focus, and Escape goes back to the text."
	/>
</p>
<p>
	On a phone the toolbar sits above the keyboard while you write in a page; swipe it sideways for
	the rest, Undo included. To hide it, clear Show the formatting toolbar in the page's More menu.
	The choice follows you to every device.
</p>

<h2 id="blocks" tabindex="-1">Lists, tables and more</h2>
<p>
	Type <code>/</code> at the start of a line for a menu of what can go there: a heading, a bulleted
	or numbered list, a checklist, a table, two or three columns, a foldable section, a saved view, a
	report, a diagram, a drawing (in a page), a code block, a quote, a note, tip or warning box, an
	image or a divider. Keep typing to narrow it, choose with the arrow keys and Enter, or press
	Escape to keep the <code>/</code> as it is.
</p>
<p>
	A checklist's boxes tick as you click them. They are part of the text: the task's own Checklist,
	further down the task, is still the one counted on rows and cards.
</p>
<p>
	In a table, Tab goes to the next cell, and from the last cell makes a new row. Select words in a
	table and the bar also adds rows and columns and deletes them, or the whole table<Keys
		id="doc.toolbar"
		lead="; with the cursor in a table, "
		trail=" brings the bar too"
		otherwise=""
	/>. Code blocks are highlighted in the language named after the opening backticks, such as
	<code>```python</code>.
</p>

<h2 id="columns" tabindex="-1">Columns and foldable sections</h2>
<p>
	Columns put text, lists, images, boxes and tables side by side. Where there is no room, on a phone
	or in a task's panel, they show one under another. With the cursor in two columns, the bar makes
	one of them wider, or takes the columns out and keeps what was in them.
</p>
<p>
	A foldable section is a title with anything under it. The arrow beside the title opens and closes
	it for you alone: nobody else's page changes. Whoever writes it chooses how it starts, with Starts
	open in the bar over words selected in its title<Keys
		id="doc.toolbar"
		lead=" (or "
		trail=" with the cursor there)"
		otherwise=""
	/>. A link to a heading inside one, or a comment in it, opens it.
</p>

<h2 id="views" tabindex="-1">A view in a page</h2>
<p>
	Choose View from the <code>/</code> menu to show a shared saved view's tasks where you are writing.
	They are always as they are now, and work offline. Check one off or open it from there, or open the
	whole view. Everyone sees only the tasks they could see anyway.
</p>
<p>
	Only shared views can go in a page, since someone's own view would show everyone else nothing.
</p>
<p>
	A view shows the way it's laid out: a board view as a board and a table view as a table. Calendar
	and timeline views show as a list. To show one differently in this page only, click it and choose
	Show as in the formatting bar: As the view, List, Board or Table.
</p>
<p>
	Drag a card to another column to move its task, just as on the board. A table's cells can't be
	changed in a page; open the task, or the view, for that. On a phone, a board scrolls sideways and
	a table shows as a list.
</p>
<p>
	Lists and tables show the first ten tasks, with Show all for the rest. A board's columns show five
	cards each, with a button for the rest.
</p>

<h2 id="reports" tabindex="-1">A report in a page</h2>
<p>
	Choose Report from the <code>/</code> menu, then a shared saved report, to show one of its charts where
	you are writing. To show another, click it and choose Chart in the formatting bar: any chart of any
	of its tabs, or the numbers at the top of one.
</p>
<p>
	The chart is worked out on each reader's device, so it is always current and works offline, and it
	counts only the tasks that reader can see. It follows the saved report: change the report's period
	or filter, and every page showing it changes too. Point at it or tap it for the numbers, as on the
	Reports page.
</p>
<p>
	Only shared reports can go in a page. Save one from the Reports page with Save as view, and share
	it.
</p>

<h2 id="diagrams" tabindex="-1">Diagrams</h2>
<p>
	Choose Diagram from the <code>/</code> menu, then a kind: a flowchart, sequence diagram, state
	diagram, class diagram, entity relationship diagram, org chart, architecture diagram, mind map,
	timeline, Gantt chart or pie chart. Each starts as a small example to change. Typing a kind's name
	after the <code>/</code> finds it too.
</p>
<p>
	A diagram is drawn from text in Mermaid's language, described at mermaid.js.org. While the cursor
	is in a diagram, its text shows under the drawing, or beside it on a wide page, and the drawing
	changes as you type. If the text has a mistake, the last drawing stays, dimmed, with the mistake
	and its line under the text. Escape leaves the text, and Edit on the diagram goes back to it.
</p>
<p>
	A line such as <code>accTitle: Request flow</code> names the diagram, for screen readers, full
	screen and downloads, and <code>accDescr:</code> describes it.
</p>
<p>
	The buttons on a diagram show it full screen, where you can zoom and move it, copy its text, or
	download it as an SVG or PNG picture. Its colors come from your theme.
</p>
<p>
	A diagram is kept as a code block in the language <code>mermaid</code>, which GitHub, Obsidian and
	Notion draw too. People can change one together, and a page's history shows what changed in its
	text. Diagrams are drawn on your device, so they work offline: the common kinds always, and the
	others once one has been drawn while connected.
</p>

<h2 id="drawings" tabindex="-1">Drawings</h2>
<p>
	Choose Drawing from the <code>/</code> menu in a wiki page, then how it starts: blank, a flowchart,
	an org chart or an architecture. The drawing opens full screen to draw in, and Done puts it back in
	the page. Edit, on the drawing, opens it again. Drawings are for pages; a task's notes don't offer them.
</p>
<p>
	The tools along the top draw boxes, ellipses, diamonds, cylinders, text, sticky notes, arrows,
	lines and pen strokes, and place a picture from the page's files. Click to put a shape down at its
	usual size, or drag to size it. Double-click a shape to write in it; it grows taller for its
	words.
</p>
<p>
	Drag from one shape to another with the arrow or line tool to join them. A joined line follows its
	shapes wherever they go. Drag either end of a picked line to join it somewhere else.
</p>
<p>
	The panel at the side changes what is picked: its fill and edge color (from your theme's soft
	label colors and chart colors), the size and weight of its words, a line's route (straight, elbow
	or curved), its arrowheads and dashes. It also brings shapes to the front, sends them to the back,
	lines several up and spaces them out.
</p>
<p>
	Shapes snap to the grid and to each other's edges and middles while they move. The magnet button
	turns snapping off, and holding Alt while dragging moves a shape freely.
</p>
<p>
	From the keyboard, Tab goes from shape to shape, the arrow keys move the one picked (Shift for a
	single pixel), Enter writes in it and Delete removes it. Undo and redo take back the last changes
	made in the drawing.
</p>
<p>
	Everyone who can edit the page can change a drawing at the same time, and changes to different
	shapes all count. Anyone who can read the page can open it full screen. In the page a drawing
	takes your theme's colors, and Drawing size in the formatting bar makes it narrower.
</p>
<p>
	The page also keeps a picture of the drawing, made when you choose Done, so exports and other
	Markdown apps show it as an image.
</p>

<h2 id="images" tabindex="-1">Images</h2>
<p>
	Choose Image from the <code>/</code> menu to open Insert an image. This task, or This page, shows the
	images already attached to pick from, and Upload an image adds a new one, which is attached for you.
	You can also drop image files from your computer on that window, several at once if you like, and they
	go in in the order you picked them. Images can be PNG, JPEG, GIF, WebP or SVG, up to 25 MB, and adding
	one needs a connection.
</p>
<p>
	However it goes in, an image arrives at its own size, at the left. Each image gets a line of its
	own after it, and the cursor waits at the start of that line, so what you type or paste next goes
	under the image. Words that were after the cursor move down to that line too.
</p>
<Shot
	name="insert-image"
	alt="Insert an image, open on Files: a search, then the Brand folder of Workspace Files with a picture to pick, and From a link and Upload an image under them."
/>
<p>
	Paste a picture, such as a screenshot, or drop image files straight into the text, and they are
	attached and go in where the cursor is. If you have moved the cursor or typed while a picture
	uploads, the cursor stays where you put it. Offline, Mila says so and leaves your text as it was.
</p>
<p>
	Files, in the same window, shows the images in the workspace's Files and, for a task or page in a
	project, the project's, with their folders and a search. The one you pick is copied onto the task
	or page as it is now, so a later version of the file leaves the picture as it was.
</p>
<p>
	Mila never shows a picture straight from another site, since that would tell the site who reads
	the page and when. Put an address in From a link, paste an image's address, or write
	<code>![](https://...)</code> in the Markdown view, and Mila fetches the image once and keeps a copy
	on the task or page. If it can't, the address stays a link and Mila says why. A picture from another
	site that is already in the text, from an import say, shows as a link with its words.
</p>
<p>
	Click an image and the bar gives it a size, a place and a caption under it. Image size has a
	quarter, half, three quarters, the full width and As it is, and a Size field for any whole percent
	from 10 to 100: type it and choose Set. A new size leaves the image where it is, so one at the
	left stays at the left.
</p>
<p>
	Where it sits has On the left and On the right, with the text beside the image, and In the middle.
	Choose the one already chosen to take it off, and the image goes back to the left with the text
	above and below it. Changing the size, the place or the caption leaves the other two as they were.
</p>
<p>
	A selected image also has handles on its corners and its outer edge. Drag one to make the image
	any size, with a finger or a pen as well as a mouse: its height follows, and the size shows as you
	drag. It settles on a quarter, half, three quarters or the full width when you come within 2
	points of one. Undo puts back the size from before the drag<Keys
		id="doc.image-grow"
		lead=". From the keyboard, "
		trail=" makes the selected image 5 points bigger"
		otherwise=""
	/><Keys id="doc.image-shrink" lead=" and " trail=" 5 points smaller" otherwise="" />.
</p>
<p>
	<Shot
		name="image-resize"
		alt="A picture selected in a wiki page: handles on its corners and edge, and the bar over it with Image size, Where it sits and Caption."
	/>
</p>
<p>
	A size is a share of the width the image sits in, a column or the page, so an image fits a phone
	too. On a narrow screen an image On the left or On the right goes in the middle, with the text
	under it. One with no place chosen stays at the left.
</p>
<p>
	In a comment, paste or drop a picture, or paste an image's address, and it goes on the task's or
	page's files and into the comment. A comment's bar sizes an image too. A comment shows only
	pictures of its own task or page; any other stays as words.
</p>

<h2 id="type" tabindex="-1">A page's font and size</h2>
<p>
	A page shows in your theme's page font and size, which the theme editor's Pages group sets. The
	same group colors headings, links, code, quotes and tables, in pages and task notes alike. To give
	one page a font and size for everyone who reads it, choose Font and size from the page's menu.
	Words picked out with the bar keep their own.
</p>

<h2 id="links" tabindex="-1">Links to pages and tasks</h2>
<p>
	Type <code>[[</code> anywhere in the text for a menu of pages and tasks to link to, narrowed as you
	type their name. Its last choice makes a new page with the name typed and links to it: under the page
	you are on, or from a task's notes in its project's wiki (the workspace's for a task in the Inbox).
</p>
<p>
	A link to a task shows the task's status beside it, and a link to a page or task in the trash says
	so. Click a link to follow it: a task opens beside the page you are on. When a page or task is
	renamed, links that showed its old name show the new one, wherever they are. Renaming a project
	does the same for links to its wiki's main page.
</p>
<p>
	A link in something a guest can read keeps its old name if the guest cannot see what it links to,
	so the new name stays with the people who can.
</p>
<p>
	A page ends with what links to it, and a task lists the pages and notes that link to it, under
	Linked from.
</p>

<h2 id="markdown" tabindex="-1">Markdown</h2>
<Tip>Everything is kept as Markdown, which is what exports and the API get.</Tip>
<p>
	Markdown, beside the notes or above a page, shows the text as Markdown to read or edit; press it
	again to go back to the formatted text. Boxes are written the way GitHub writes them, starting
	with a line such as
	<code>&gt; [!NOTE]</code>.
</p>
<p>
	What Markdown has no way to say is written so that other Markdown apps still show the words. A
	foldable section is <code>&lt;details&gt;</code>, as the web writes one. Highlights, fonts and
	sizes are a little HTML around the words. Columns, a view, an image's size and place and the
	page's font are short notes such as <code>&lt;!-- mila:columns --&gt;</code>, which other apps
	leave out, so there the columns are one under another and a view is a link to it.
</p>
<p>Other HTML typed into the text stays as text: nothing anyone writes is shown as HTML.</p>

<h2 id="wide" tabindex="-1">Room to write</h2>
<p>
	The button beside a task's notes opens them wide, with the rest of the task put aside for long
	writing. Press it again, or Escape, to bring the rest back.
</p>
