<script lang="ts">
	import Shot from '../../components/help/Shot.svelte';
	import Keys from '../../components/help/Keys.svelte';
</script>

<h2 id="where" tabindex="-1">Workspace Files and each project's</h2>
<p>
	Files keeps the documents, pictures and other files your work needs, in folders. The workspace's
	are under Workspace Files in the sidebar<Keys
		id="go.files"
		lead=" or with "
		trail=","
		otherwise=","
	/> and each project's are on its Files tab, beside its tasks and its wiki. On a phone, the workspace's
	are under Files in the Browse tab.
</p>
<Shot
	name="files"
	alt="Workspace Files: the folders on the left, and a folder's files with what they are used in, when they changed and their size."
/>
<p>
	It is one tree. Under Workspace Files, Projects holds a folder for each project, made with the
	project, and that folder is the project's Files tab: a file put in one is in the other. Guests see
	the folders of the projects shared with them, and never the workspace's own.
</p>

<h2 id="uploading" tabindex="-1">Uploading</h2>
<p>
	Drop files or whole folders anywhere on a folder's page, or choose Upload for files or a folder
	from your computer. A folder keeps everything in it, folders and all. On a phone, Upload can also
	take a photo.
</p>
<p>
	Uploads go two at a time, in a list in the corner showing how far each has gone. Hide puts the
	list away until the next upload.
</p>
<p>
	When a file of the same name is already there, Mila asks: make it the new version of that file,
	keep both (the new one gets a number after its name), or skip it. Do this for the other files with
	taken names answers once for the rest of the upload.
</p>

<h2 id="folders" tabindex="-1">Folders, menus and deleting</h2>
<p>
	New folder makes a folder where you are. Each folder and file has a menu: right-click it<Keys
		id="menu.context"
		lead=", press "
		trail=" with it focused,"
		otherwise=","
	/> or hold a finger on it on a phone, where a file's More button opens it too. The folders on the left
	have the same menu as the list.
</p>
<p>
	A file's menu opens, downloads, copies a link to, attaches, renames, moves or deletes it, and
	Upload a new version replaces it from your computer. A folder's menu opens it, makes a folder
	inside it, uploads into it, renames, moves or deletes it. Right-click the empty space around the
	list for New folder and Upload where you are.
</p>
<Shot
	name="files-menu"
	alt="A file's menu in Workspace Files: Open, Download, Copy link, Attach to a task or page, Upload a new version, Rename, Move to and Delete."
/>
<p>
	Tick the boxes beside several files and folders to act on them together, from the bar above the
	list or the menu of any of them: download, move, attach, copy links or delete.
</p>
<p>
	On a phone, choose Select from More at the top, or from a file's menu, and tap the files and
	folders you want. The bar at the bottom then downloads, moves or deletes them, and its More
	attaches them or copies their links. Tap the cross at the top when you're done.
</p>
<p>
	Deleting a folder takes what it holds with it. Deleted folders and files wait in the trash for 30
	days, where Restore brings a folder back with everything it held. A file that a task or page uses
	asks first, since they will show it as deleted.
</p>

<h2 id="moving" tabindex="-1">Moving files and folders</h2>
<p>
	Drag files and folders onto a folder, in the list, in the folders on the left, or in the path
	above the list. Drag one that is ticked to take all the ticked ones along. The folder they will go
	in is outlined, and a note beside the pointer says where, or why they can't go there. A closed
	folder on the left opens when you hold them over it. Escape stops the drag.
</p>
<p>
	Move to, in the menu or the bar, does the same from a list of folders, and works with the keyboard
	and on a phone. A folder takes everything in it along, and can't go inside itself. Each move has
	Undo.
</p>
<p>
	From Workspace Files, anything can go anywhere, into a project's folders too, and the people who
	see that project then see it. On a project's Files tab, moves stay within that project: Move to
	lists only its folders. Guests move things among the projects shared with them.
</p>
<p>
	A name already taken where things go gets a number after it, as an upload's Keep both does. Tasks
	and pages that use a file keep it wherever it goes, and links to it still open it.
</p>

<h2 id="viewing" tabindex="-1">Opening a file</h2>
<p>
	A file opens in Mila, with its details, where it is used and its versions beside it. On a phone it
	fills the screen, and More at the top holds what the buttons do, with Versions and details for the
	rest. Mila shows PDFs page by page, Word documents and Excel workbooks as they were last saved,
	pictures, Markdown, text and code with line numbers, spreadsheets saved as CSV as a table, and
	audio and video in the browser's own player. A picture has arrows to the previous and next picture
	in its folder, and two fingers zoom it on a phone. On a phone a Word document starts as its text
	across the screen; Page view shows its pages, scaled to fit.
</p>
<Shot
	name="file-viewer"
	alt="A Word document open in Files, drawn as it was saved, with its details, where it is used and its versions beside it."
/>
<p>
	Word and Excel files are drawn as closely as a browser can: fonts and some layouts may differ from
	the app that made them. Mila doesn't show PowerPoint decks yet: download one to open it. Anything
	else shows its details and Download.
</p>

<h2 id="editing" tabindex="-1">Editing and versions</h2>
<p>
	Text and Markdown files can be changed in Mila: choose Edit, and Save as a new version when you
	are done. Markdown is edited the way the wiki is, text as text.
</p>
<p>
	Word documents and Excel workbooks can be changed in Mila too, when your Mila has an editor for
	them: see Editing Word and Excel files, below.
</p>
<p>
	Each upload of a taken name and each save makes a new version, which the file shows from then on.
	Older versions stay under Versions, where Open shows one and Delete removes it. Upload a new
	version there to replace a file from your computer.
</p>
<p>
	A file saved often has a long list: past ten versions it scrolls in place, and its heading says
	how many there are. To delete several at once, choose Select…, tick the old versions to go (or
	pick all but the newest five, or your own), and choose Delete. The current version always stays,
	the others keep their numbers, and Undo brings back all of them.
</p>
<p>
	While someone else has a file checked out, Edit and new versions wait until it's checked in. See
	Checking a file out, below.
</p>

<h2 id="checking-out" tabindex="-1">Checking a file out</h2>
<p>
	Check a file out while you change it, so nobody else's new version overwrites your work. Until you
	check it in, only you can add a version of it, delete it or delete its versions. Anyone can still
	open it, download it, rename it, move it and attach it.
</p>
<p>
	To work on a Word or Excel file on your computer, choose Check out and download, in the file's
	menu or at the top of the file. Edit the copy you downloaded in Word or Excel. When you're done,
	open the file in Files and choose Check in: upload the copy you edited, which becomes the new
	version and checks the file in, or check in without changes.
</p>
<Shot
	name="file-checked-out"
	alt="A Word document you have checked out, with a line at the top saying since when and that others can't save over it, and Check in."
/>
<p>
	When your Mila edits Word and Excel files with WordCraft and GridCraft, Edit checks the file out
	too, and Done checks it in. With Collabora, a file checked out opens read only. See Editing Word
	and Excel files, below.
</p>
<p>
	A lock and a name beside a file, in Files and in the lists of files on tasks and pages, say who
	has it checked out; You means you. Hover over it to see since when. Open the file to read the same
	at its top.
</p>
<p>
	Nothing checks a file in by itself. After three days you get one reminder that you still have it.
	If someone is away with a file checked out, a workspace owner or admin can choose Release on it.
	The person who had it is told, and anything they changed stays on their computer.
</p>
<p>
	Checking out and checking in need a connection. A file you open or download while offline isn't
	checked out.
</p>

<h2 id="office" tabindex="-1">Editing Word and Excel files</h2>
<p>
	Whoever runs your Mila chooses whether Word and Excel files can be edited in it, and with which
	editor: WordCraft and GridCraft, or Collabora Online. Without one, Edit isn't on these files, and
	Check out and download still lets you change them in Word or Excel on your computer.
</p>
<p>
	With WordCraft and GridCraft, choose Edit and the file opens in WordCraft (Word) or GridCraft
	(Excel), which take the whole viewer. Each Save there makes a new version. Save As and exports,
	such as a PDF, go to your downloads instead. Done goes back to the file as Mila shows it, and Mila
	asks first if a change isn't saved.
</p>
<p>
	Edit checks the file out to you first, so nobody else adds a version while you work, and Done
	checks it in again. If someone else has it checked out, Edit isn't there: the top of the file says
	who has it, and since when. If someone checked it out just before you chose Edit, Mila says so and
	the editor doesn't open.
</p>
<p>
	Closing the tab, or going elsewhere in Mila, without Done leaves the file checked out to you. Open
	it again and it says you have it checked out: Edit carries on, and Check in ends it, as on any
	file you've checked out.
</p>
<p>
	If a new version comes in while you edit anyway (someone released your check-out, say), Mila says
	so above the editor. Your next save still becomes a new version, after theirs, and doesn't hold
	their changes: open theirs under Versions to compare. WordCraft and GridCraft need a connection,
	and a browser with WebGPU or WebGL2.
</p>
<p>
	With Collabora, Edit opens the file in Collabora, inside Mila, and Done or Collabora's own Close
	goes back to the file. Several people can edit the same file at once, and each sees the others'
	changes as they type. Each Save, and the save as the last person closes the file, becomes a new
	version. Collabora also saves every few minutes, and those saves fold into one recent version, so
	a long session doesn't leave dozens.
</p>
<p>
	Editing in Collabora doesn't check the file out: everyone with it open edits it together. A file
	someone has checked out to change in Word or Excel opens read only in Collabora, for them too,
	until it's checked in, so Edit becomes Open read only.
</p>
<p>
	While anyone has a file open in Collabora with Edit, it can't be checked out, since that would
	stop their saves. Check out and download then says who has it open. Once they close it, with Done
	or Collabora's own Close, it can be checked out.
</p>

<h2 id="attaching" tabindex="-1">Attaching files to tasks and pages</h2>
<p>
	Attach to a task or page, in a file's menu, links the file to a task or a wiki page by name. From
	Files, in a task's Files section, and Attach from Files, in a page's menu, do the same from the
	other side. A linked file always shows its newest version, and its Used in list names every task
	and page that uses it.
</p>
<p>
	A task's own attachments stay with the task. Save to Files, in an attachment's menu, puts a copy
	in the task's project's files (or Workspace Files, for the Inbox).
</p>
<p>
	A picture attached to a task opens over the page, with Download beside its name. Escape, Close or
	a click outside the picture takes you back to the task. In a browser, a picture opened with Ctrl
	(or the middle button) gets a tab of its own instead. Other attachments download.
</p>

<h2 id="finding" tabindex="-1">Finding a file</h2>
<p>
	Search files, above the list, finds files and folders by name, in every folder you can see from
	there, and shows where each one is.
</p>

<h2 id="offline" tabindex="-1">Offline</h2>
<p>
	The folders and the lists of files are on your device, so they show offline. A file's contents are
	kept once you have opened it, and open offline after that; one you have never opened needs a
	connection.
</p>

<h2 id="room" tabindex="-1">Room for files</h2>
<p>
	Whoever runs your Mila can limit how much each workspace's files hold and how large one file can
	be, in Settings, Admin, General, under Files. Old versions count toward a workspace's room until
	they are deleted, and deleted files until the trash lets them go. Where there is a limit, the room
	used shows under the folders.
</p>
<p>
	Exports in JSON keep every folder, file and version, and an import brings them back. Copying a
	project to another workspace takes its files along.
</p>
