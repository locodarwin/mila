<script lang="ts">
	import HelpLink from '../../components/help/HelpLink.svelte';
	import Shot from '../../components/help/Shot.svelte';
	import Tip from '../../components/help/Tip.svelte';
</script>

<p>
	A bot is a member that works through API tokens: an agent, or a script that takes on tasks. It has
	a name and a picture, and you can assign it tasks and mention it like anyone else. Its comments
	and changes show under its own name, with a Bot badge beside it. A bot never signs in and gets no
	email.
</p>

<h2 id="making" tabindex="-1">Making a bot</h2>
<p>
	Make one in Settings, Bots, with New bot. Give it a name, and choose the workspaces it joins and
	its role in each: Member, Guest, or Not added. You can add it only to workspaces where you may add
	people, which means you are an owner or admin there; never to a Personal workspace, except on this
	computer.
</p>
<p>
	As a guest, a bot sees only the projects shared with it, as any guest does. Share one from the
	project's Share. A bot is never an admin or owner of a workspace.
</p>
<p>
	The bot is yours: only you change its name, picture, workspaces and tokens. Choose Manage beside
	it in Settings, Bots to open its page. You can have up to 25.
</p>
<p>
	In a place the desktop app keeps on this computer, a bot joins as a member, since there are no
	guests, and it may join Personal too, since nobody else is there. Making its tokens there asks for
	no sign-in and emails nothing. See
	<HelpLink topic="api" section="this-computer">an agent on this computer</HelpLink>.
</p>
<Shot
	name="bots"
	alt="Settings, Bots: New bot, and your bots listed with their Bot badge, the workspaces each is in, its tokens, when it was last used and Manage."
/>
<p>
	A bot never reaches further than you could put it. If you leave a workspace, or are no longer an
	owner or admin there, your bots leave it too and their tokens stop reaching it. An admin signing
	you out everywhere ends your bots' tokens as well.
</p>

<h2 id="tokens" tabindex="-1">A bot's tokens</h2>
<p>
	A bot acts only through its tokens. Tick Make a token now as you make the bot, and its first token
	reaches all its workspaces and never expires; choose fewer on its page. Make more there with New
	token. Mila shows a token once, so copy it then.
</p>
<p>
	On the bot's page, each token is read only or read and write, and reaches all the bot's workspaces
	(and any it joins later), or just the ones you choose. Change sets which, without a new token;
	reaching more than before asks for a recent sign-in and emails you, as making one does, except on
	this computer. Revoke one and it stops at once; the bot and everything it did stay.
</p>
<Shot
	name="bot-page"
	alt="A bot's own page in Settings, Bots: its name and picture, the workspaces it is in with their roles, and its tokens with Change and Revoke."
/>
<p>
	Making, changing and revoking a bot's tokens go in your security log, and making one emails you. A
	bot's own token can never make or manage bots or tokens.
</p>
<Tip>
	To move an agent from one computer to another, make it a new token and revoke the old one. Its
	name and its history stay the same.
</Tip>

<h2 id="working" tabindex="-1">Working with a bot</h2>
<p>
	Assign a bot a task from the assignee list, where bots come under their own heading with their
	owner's name. Mention one with @ in a comment the same way.
</p>
<p>
	A bot finds its work through the API: its assigned tasks, its mentions, webhooks, or
	<code>mila queue</code>, which hands each task assigned to it to a command. See
	<HelpLink topic="api" section="actions">actions for scripts and agents</HelpLink>.
</p>
<p>
	Nobody is told by email or push of what a bot is given. To hear of your bots' assignments and
	mentions yourself, turn on "Tell me about my bots' assignments and mentions" in Settings,
	Notifications.
</p>
<p>
	Delete a bot on its page. Its tokens stop at once and it leaves every workspace, while its tasks,
	comments and history keep its name. Deleting your account deletes your bots too, unless an admin
	gives them to someone else first.
</p>

<h2 id="admins" tabindex="-1">For admins</h2>
<p>
	An instance admin finds every bot in Settings, Admin, Bots, with its owner, its workspaces and
	when it was last used, and can give a bot to another owner or delete it. The new owner must be
	able to add it to each of its workspaces, and its tokens stop: they make their own. Turning off
	"People may make bots" stops anyone making one, and every bot's tokens stop working until it is on
	again.
</p>
<p>
	An account made for an agent before bots can be turned into one there, with Turn an account into a
	bot, or at the server with <code>mila user make-bot</code>. It keeps its name, picture, history
	and workspaces. Its email address, passkeys, second step and apps' tokens go, and so does what was
	the person's alone: their My Day, reminders, personal views and exports. Its own API tokens stop
	too, unless you check Keep its API tokens working (<code>--keep-tokens</code> at the server), for an
	account an agent used. It is signed out everywhere, an admin or owner role becomes member, and its own
	Personal workspace goes to its new owner. Its new owner must be an owner or admin wherever it is, it
	must own no bots itself, and its Personal workspace must be empty, with nothing in its trash either:
	what's there is the person's alone. The person is emailed at the address they had, and each workspace's
	owners and admins are told.
</p>
