// A picture shown over the page, inside Mila: a task's image attachment, or a
// link to one of this Mila's pictures that the desktop app would otherwise
// open in its one window, where nothing leads back. Loaded when a picture is
// opened, never with a page: the viewer mounts itself on the document.
import { mount, unmount } from 'svelte';
import ImagePeek from './components/ImagePeek.svelte';

let shown: ReturnType<typeof mount> | null = null;

/** Shows a picture over the page until Escape, Close or a click outside it. */
export function peekImage(src: string, name: string) {
	closePeek();
	shown = mount(ImagePeek, { target: document.body, props: { src, name, onclose: closePeek } });
}

/** Takes the picture away, giving focus back to what opened it. */
export function closePeek() {
	if (!shown) return;
	const was = shown;
	shown = null;
	void unmount(was);
}
