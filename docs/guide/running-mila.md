# Running Mila

Most people use a Mila someone else runs, and can skip this page.

Running Mila means keeping one program going on a machine that is always on, such as a small server or a NAS, reachable at a domain or subdomain of its own over HTTPS. By default it keeps its data in one folder. Email is optional but needed for sign-in links to reach people's inboxes.

If Mila is just for you, on one computer, the [desktop app](desktop-app.md) can keep your work there with no server to run.

## The ways to run it

- On a machine of its own, with Docker or Podman. Caddy comes along and gets the HTTPS certificate.
- Behind a proxy you already run, such as Nginx Proxy Manager, Traefik or nginx. Mila then answers on the machine itself only, and the proxy passes visitors on.
- As the program on its own, with the systemd unit that comes with it, behind your own proxy. The unit keeps Mila's data folder readable by Mila alone, and Mila makes an older install's database private when it starts.

Run on its own, Mila listens on the machine itself only unless you tell it otherwise, so visitors reach it through your proxy. In a container it listens inside the container, and the compose files decide what reaches it.

## First start

On its first start, Mila prints a one-time link in its log. Open it to make the first account, which becomes the instance's admin. After that, people join by invitation.

## Email

Mila sends sign-in links, invitations, reminders and the daily digest through any SMTP service. It insists on an encrypted connection to it. A plain connection is allowed only to a mail server on the same machine, or when you say so in the setting.

Given a mailbox it can read over IMAP, Mila can also turn email into tasks. Without one, Settings, Email to task says the server has no mailbox. See [Email to task](email-to-task.md).

An instance admin can set both up in Settings, Admin, Email, as profiles: sending ones for the SMTP server, receiving ones for the mailbox. One of each is in use, and choosing another takes effect at once, with no restart. The server log can be the sending one, writing each email to the log instead, and Turn off email to task stops reading any mailbox.

![Settings, Admin, Email: the sending profiles with the one in use marked, the receiving profiles, and Export and import.](images/admin-email-light.webp)
 Check signs in to a profile's server without sending or reading anything, and Send a test emails you through a sending profile. Passwords are kept sealed and never shown again; leave the field empty to keep the one saved, which goes only to the host and user name it was saved with. A token a service takes as both user name and password (Postmark's) is kept only as the password, and the user name shows as Same as the password. A Microsoft sign-in goes only with the mailbox and app it was made for, and the mailbox in use can't be disconnected. When Check fails it says which step did, in plain words, and passes on only what a mail server itself answered; checks and tests are limited to ten a minute. Export every profile saves them as a file without their passwords, and Import profiles adds a file's profiles beside the ones there, each needing its password before it can be used. Settings the server was started with show as Server settings, read-only, in use until you choose another. Every change needs a sign-in from the last 10 minutes and goes in your security log.

## Word and Excel editing

An editor for Word and Excel files in the browser is optional, one per Mila: WordCraft and GridCraft, light and served by Mila itself, or a Collabora Online server of its own, for several people editing at once. `MILA_EDITOR` chooses, and is `none` by default. Settings, Admin, Editing shows which is on and the line to change it; with WordCraft it installs and updates the editors and checks their address, and with Collabora, Test fetches its discovery and reports its version and proof key. The compose files take the editor's name in `.env`, the install script asks which you want, and a NAS or a Raspberry Pi has a line or two to add: the self-hosting guide's [Editing Word and Excel files](../self-hosting.md#editing-word-and-excel-files-optional) has the steps for each.

![Settings, Admin, Editing with no editor: This Mila's editor is None, which to choose, and the lines to set for WordCraft and GridCraft or for Collabora Online.](images/admin-editing-light.webp)

## More

[`docs/self-hosting.md`](../self-hosting.md) has the steps: installing, email, email to task, Word and Excel editing, backups, upgrades and settings.
