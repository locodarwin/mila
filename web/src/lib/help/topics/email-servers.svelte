<script lang="ts">
	import HelpLink from '../../components/help/HelpLink.svelte';
	import Shot from '../../components/help/Shot.svelte';
	import Tip from '../../components/help/Tip.svelte';
</script>

<p>
	Admins of this Mila set up how it reaches email in Settings, Admin, Email: the server it sends
	email through, such as sign-in links and reminders, and the mailbox <HelpLink
		topic="email-to-task">email to task</HelpLink
	> reads. Each is a profile, and you can keep several of each kind.
</p>
<p>
	Settings, Admin has five tabs: General, Sign-in, Email, Editing and Bots. Email has a section for
	Sending, one for Receiving, and Export and import.
</p>
<Shot
	name="email-servers"
	alt="Settings, Admin, Email: the Sending profiles with the one in use marked, and the Receiving profiles below, each with Use, Check, Change and Export."
/>

<h2 id="profiles" tabindex="-1">Sending and receiving profiles</h2>
<p>
	Add a sending profile, or Add a receiving profile, opens the form under its section. Give the
	profile a name you'll know it by.
</p>
<p>
	A sending profile names an SMTP server: its host, port, security, user name, password and the From
	address on everything Mila sends. Leave the user name empty for a relay that asks no sign-in.
</p>
<p>
	Some services, such as Postmark, take one token as both the user name and the password. Enter it
	in both, and Mila keeps it only as the password: the user name shows as Same as the password, and
	is never shown or exported. A new password then changes both; type a user name to use another.
</p>
<p>
	A receiving profile names an IMAP mailbox: its host, port, security, user name and folder, and
	signs in with a password or, for Outlook.com and Microsoft 365, through Microsoft. It also says
	what each person's address looks like, with {'{token}'} where their own part goes, how often to check,
	and whether mail dealt with stays or is deleted.
</p>
<Shot
	name="email-server-form"
	alt="The form for a new sending profile: profile name, host, security, port, user name, password and the From address, with Add and Cancel."
/>
<p>
	Security is TLS or STARTTLS. None sends in plain text, so it is only for a relay on a network you
	trust, and Mila signs in that way only to a server on the same computer.
</p>

<h2 id="in-use" tabindex="-1">Choosing the one in use</h2>
<p>
	One profile of each kind is in use, marked In use. Choose Use on another, and Mila switches to it
	at once, with no restart. Email already on its way finishes through the one it started on. A
	profile that still needs a password or a Microsoft sign-in says so, and can't be used until it has
	one.
</p>
<p>
	Turn off email to task, under Receiving, stops reading any mailbox: email to task is off, and
	people's addresses stop working until a receiving profile is in use again. A profile in use can't
	be deleted; choose another first. Delete asks once more, since its password or sign-in goes with
	it.
</p>

<h2 id="server-settings" tabindex="-1">The server's own settings</h2>
<p>
	When Mila was started with an email server or a mailbox in its settings, they show as a profile
	named Server settings, marked From how Mila was started. They are in use until you choose another
	profile, and choosing them again goes back. You can't change them here; whoever runs the server
	changes them there.
</p>
<p>
	Without them, Sending lists The server log instead: with it in use, no email is sent, and each one
	is written to the server's log. Use the log puts it back in use.
</p>

<h2 id="passwords" tabindex="-1">Passwords and sign-ins</h2>
<p>
	A password is kept sealed with a key in Mila's data directory and is never shown again. The form
	says when one is saved; leave the field empty to keep it.
</p>
<p>
	A saved password goes only to the host and user name it was saved with. Change either, and type
	the password again, so it never reaches another server.
</p>
<p>
	For a Microsoft mailbox, choose Microsoft under Sign in with, and save the profile. Then choose
	Connect a Microsoft mailbox under it, Copy the code, and enter it at Microsoft. Each profile keeps
	its own sign-in.
</p>
<p>
	A sign-in goes only with the mailbox and app it was made for. Change the mailbox's address or
	host, or the app's client or tenant ID, and connect again, even if a code was waiting to be
	entered.
</p>
<p>
	The mailbox in use can't be disconnected. Choose another mailbox first, or turn off email to task.
</p>

<h2 id="checking" tabindex="-1">Check and Send a test</h2>
<p>
	Check connects to the server and signs in, without sending or reading anything, and says what it
	found or what failed. Send a test sends you an email through a sending profile, right away.
</p>
<p>
	When something fails, it says which step: Mila couldn't reach the host and port, what answered
	there wasn't a mail server, TLS failed, or the server refused, with what the server said. The
	server's log has the rest. You can check or send a test ten times a minute.
</p>
<Tip>Check a profile before you put it in use, so nobody misses a sign-in link.</Tip>

<h2 id="sharing" tabindex="-1">Export and import</h2>
<p>
	Export saves one profile, or every one, as a file to bring into another Mila. The file never holds
	a password or a Microsoft sign-in, nor a user name that is the password.
</p>
<p>
	Import adds the file's profiles beside the ones here. One with the same name as a profile here
	gets a number after its name, and never replaces it. Each needs its password, or a Microsoft
	sign-in, before it can be used.
</p>
<p>
	Every change here asks for a recent sign-in, and goes in your security log under Settings,
	Security.
</p>
