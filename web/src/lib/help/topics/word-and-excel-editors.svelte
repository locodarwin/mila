<script lang="ts">
	import HelpLink from '../../components/help/HelpLink.svelte';
	import Shot from '../../components/help/Shot.svelte';
</script>

<p>
	Admins of this Mila choose whether Word and Excel files can be edited in the browser, and with
	which editor, in Settings, Admin, Editing. Without one, people still change these files in Word
	and Excel on their own computers, with <HelpLink topic="files" section="checking-out"
		>Check out and download</HelpLink
	>.
</p>

<h2 id="choosing" tabindex="-1">Which editor</h2>
<p>
	Editing shows which editor is on (none, WordCraft and GridCraft, or Collabora Online) and the
	setting that chose it. The choice lives with the server's other settings, in its environment, so
	the page gives the exact line to set, such as MILA_EDITOR=wordcraft. Set it, then restart Mila.
	With Mila's compose files, the editor's name in .env sets it instead, and the install script asks
	which editor you want.
</p>
<Shot
	name="word-and-excel-editors"
	alt="Settings, Admin, Editing with no editor: This Mila's editor is None, Which to choose describes each editor, and To change it gives the lines to set for WordCraft and GridCraft or for Collabora Online, each with Copy."
/>
<p>
	WordCraft and GridCraft are light: Mila serves them itself, and one person edits a file at a time,
	since Edit checks it out. They are young, so a file may not look or save quite as it does in Word
	or Excel.
</p>
<p>
	Collabora Online lets several people edit a file at once. It is mature, and heavier: it runs on a
	server of its own beside Mila.
</p>
<p>
	The self-hosting guide that comes with Mila, docs/self-hosting.md, has the steps for each, under
	Editing Word and Excel files.
</p>

<h2 id="wordcraft" tabindex="-1">WordCraft and GridCraft</h2>
<p>
	Editing lists both editors, each with the version installed and the version this Mila was tested
	with. Install downloads them from GitHub, checks them against the checksums this Mila pins, and
	puts them in Mila's data folder. The page shows how it's going, and Files offers Edit as soon as
	it's done. When a newer Mila pins newer versions, the button says Update.
</p>
<p>
	If an install fails, the page says why, such as the server not reaching GitHub. Whoever runs the
	server can then install from a folder holding the two downloads, with mila office install --from
	and the folder.
</p>
<p>
	The editors have an address of their own, apart from Mila's. Check asks for it from the server and
	says whether it answers. A warning shows when the editors are on plain HTTP, where browsers turn
	off WebGPU and the clipboard: the editors then draw more slowly, and copying and pasting with
	other apps may not work.
</p>

<h2 id="collabora" tabindex="-1">Collabora Online</h2>
<p>
	Editing shows the Collabora server's address. Test asks Collabora from the server and reports its
	version, whether it edits Word and Excel files, and whether it publishes a proof key, which lets
	Mila refuse calls that aren't Collabora's. Problems are said in plain words, such as Collabora not
	answering.
</p>
<p>
	Collabora must also be told that this Mila may use it, in its allowed hosts. Test can't see that
	list, so it says instead whether Collabora has called Mila back since Mila started, which it does
	only when the list allows it. Open a Word file in Files once to find out.
</p>
