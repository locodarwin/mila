# Comments

Comments are at the end of a task's panel. Type in the box and choose Comment, or press `Ctrl+Enter`.

![A task's comments in its panel, from two people: one mentions a teammate and links to a section of a wiki page. Under them, the box to write a new one.](images/comments-light.webp)

Comments take Markdown, written as in [notes](writing.md). You can also mention people, refer to tasks and pages, and paste web addresses.

Below your own comments are Edit and Delete. Owners and admins also have Delete on other people's comments, with Undo on the toast it shows. An edited comment says so.

Right-click a comment for Copy text and Copy link to the task, with Edit and Delete where you have them. See [Right-click menus](menus.md).

Wiki pages have comments too, pinned to the words they are about. See [Comments on wiki pages](#comments-on-wiki-pages).

## Formatting

Select some words and the same bar as in notes shows over them, with bold, italic, strikethrough, code, link and heading, then a bulleted list, numbered list, checklist, quote and code block.

![A comment being written, with words selected and the formatting bar over them, ending in the lists, checklist, quote and code block.](images/comment-formatting-light.webp)

From the keyboard, `Alt+F10` goes to the bar, the arrow keys move along it, and `Escape` goes back to the text.

Markdown typed as you write works too: `**bold**`, `*italic*`, `#` and a space for a heading, `-` or `1.` and a space for a list, `[ ]` and a space for a checklist, `>` and a space for a quote, and three backticks and a space for a code block. At the start of an empty line, `/` also offers a heading, the lists, the quote and a code block.

A line break you type stays a line break, as it always has, and comments written before they took Markdown show as they did. Nothing in a comment is HTML: tags show as the words you typed.

Whoever wrote a comment can tick its checklist boxes right where it shows, without opening Edit. Ticking one is an edit of the comment. Everyone else sees the boxes ticked or not, and cannot change them.

## Mentioning someone

Type `@` and choose from the list, which narrows as you type. Use the arrow keys, then `Enter` or `Tab` to pick. A long list scrolls, keeping your choice in view. `Escape` closes the list.

![The comment box with @ typed and the list of people who can reach the task open under it.](images/comment-mention-light.webp)

The list shows who can reach this task: the workspace's members, and any guests the project is shared with. For a task in the Inbox, that means members only. You are not in the list. A guest the project is not shared with does not appear.

The person you pick gets a [notification](notifications.md) that links to the task. Adding a new mention when you edit a comment tells that person too. People already mentioned are not told again.

## Referring to a task or page

Type `/task` or `/wiki` at the start of a line or after a space, then a space and part of a title. Pick from the list. At the start of a line, `/` alone lists both, with the lists and other blocks after them.

```
/task prep the walls
/wiki paint colors
```

The reference goes in as a link to the task or page, showing its title.

If a wiki page has headings, Mila then asks for a section, or The whole page. A link to a section goes straight there.

A reference follows its target: rename the task or page, and the comment shows the new title. A notification about the comment names it the same way, and only to someone who can open it.

Someone who cannot open what you referred to sees "a task" or "a page" in its place, and never the title. A guest reading your comment sees it that way for anything outside the projects shared with them.

`[[` works in a comment too, as in notes and pages. See [Links to pages and tasks](writing.md#links-to-pages-and-tasks).

## Web addresses

An address starting with `http://`, `https://` or `www.` becomes a link when the comment shows. So do links made with the bar's Link or written as Markdown, `[words](https://example.com)`. Only web and email addresses become links.

An address of this Mila, such as a project, a wiki page or a task copied from the address bar, opens right here in the app. Any other address opens in a new tab.

## Pictures

Paste a picture, such as a screenshot, or drop image files in a comment. They are attached to the task, or to the page for a page's comment, and show in the comment at their own size, at the left, each with a new line after it for what you type next. Paste an image's address and Mila keeps a copy of the image, as in [notes and pages](writing.md#images).

A comment shows only pictures attached to its own task or page. Any other image written in it stays as the words written, so no other site learns who reads the comment.

Click a picture in the comment box to size it as in [notes and pages](writing.md#images): drag its handles, or choose Image size in the bar for a quarter, half, three quarters, the full width or any whole percent from 10 to 100. The height follows the width.

## Comments on wiki pages

In a wiki page, select some words and choose Comment in the formatting bar, or press `Ctrl+Shift+M`. The comment goes in the Comments tab beside the page, and the words are highlighted. With no words selected, the same key, or Comment on the page, starts a thread on the page as a whole. Anyone who can read the page can comment, guests included.

Page comments are written and shown just as a task's are: Markdown, mentions, `/task`, `/wiki`, checklists and web addresses all do the same. Each thread can also take replies, and is resolved when it is settled. See [Comments on a page](wiki.md#comments-on-a-page).

## Who hears about a comment

The person who made the task and the people assigned to it get a Comments notification, along with anyone mentioned. A notification and its email quote the comment's words without its formatting, with a checklist's boxes as ☐ and ☑. You are never told about your own comment. People choose where these go in [Settings, Notifications](notifications.md).

On a wiki page, the people you mention get a Mentions notification, and everyone already in the thread gets one under Comments on pages.

## Next

- [Dependencies](dependencies.md)
- [Notifications](notifications.md)
