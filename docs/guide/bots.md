# Bots

A bot is a member of a workspace that works through API tokens, for an agent or a script. It has a name and a picture, can be assigned tasks and mentioned like anyone else, and its comments and changes show under its own name. It never signs in and gets no email.

Give a program that works for you a bot of its own, rather than one of your own tokens. Its work then shows as the bot's, not yours, and it reaches only the workspaces and projects you give it.

## Making a bot

Anyone who is a member of a shared workspace can make bots, up to 25. A guest can't.

1. Open Settings, Bots, and choose New bot.
2. Give it a name.
3. Under Workspaces, tick the ones it joins, and choose Member or Guest for each. Only workspaces where you may add people are offered, so those where you are an owner or admin, and never a Personal workspace (except on this computer, below).
4. Leave Make a token now ticked, choose Read only or Read and write, and choose Make bot.
5. Copy the token: Mila shows it only this once.

![Settings, Bots: the bots you own, each with its workspaces, how many tokens it has, when it was last used and Manage.](images/bots-light.webp)

The first token reaches all the bot's workspaces and never expires. To make one that reaches fewer or ends, use New token on the bot's page.

As a guest, a bot sees only the projects shared with it. Share them as you would with a person, from the project's Share with guests button. See [Sharing a project with a guest](people-and-roles.md#sharing-a-project-with-a-guest).

## A bot's page

In Settings, Bots, choose Manage beside a bot, or anywhere in its row, to open its page.

![A bot's page: its name and owner, its workspaces with their roles, and its tokens with Change and Revoke.](images/bot-page-light.webp)

- Rename or change picture gives it another name or a picture.
- Workspaces lists where it is and its role there. Add to a workspace adds it to another where you may add people; Remove takes it out of one.
- Tokens lists its tokens. New token makes another: give it a name, choose Read only or Read and write, where it reaches (all its workspaces, and any it joins later, or just the ones you tick) and when it expires, then choose Make a token.
- Delete bot, with a second click to confirm.

Change, beside a token, picks the workspaces it reaches without a new secret, so whatever uses it keeps working. Revoke stops a token at once. Making a token needs a sign-in from the last 10 minutes, as for your own. Each of these goes in your security log, and a new token emails you.

## Where a bot reaches

A bot never reaches further than you could put it. It can be in a workspace only while you are an owner or admin there. Leave a workspace, or stop being an owner or admin in it, and your bots leave it too, their tokens no longer reaching it.

A token reaches only the workspaces it was given, and only while the bot is in them. Within a workspace, a bot can do what its role allows, like anyone: a member works on every project, and a guest only on those shared with it.

An admin signing you out everywhere ends your bots' tokens as well.

## Who sees a bot

Everyone in a workspace the bot is in sees it, with a Bot badge beside its name wherever people are shown: assignees, the `@` list, comments and task history among them. Settings, People lists bots under their own heading, with their owner. A bot's owner is named only where the owner is in that workspace too.

Only its owner manages a bot: its name, picture, workspaces and tokens. A workspace's owners and admins can remove it from their workspace, as they remove anyone, and change its role between member and guest. A bot is never an admin or an owner.

## Bots on this computer

A place the [desktop app](desktop-app.md#an-agent-on-this-computer) keeps on this computer has bots too, for an agent working there. A bot joins as a member, since there are no guests there, and may join Personal too, since nobody else is there. Making its tokens asks for no sign-in and emails nothing, and each still goes in Recent activity, in Settings, Security. Settings, API tokens shows the address an agent uses to reach the place.

## Hearing about your bots

A bot gets no notifications, email or push. To hear when someone assigns one of your bots a task or mentions it, turn on Tell me about my bots' assignments and mentions, under Your bots in [Settings, Notifications](notifications.md#your-bots). They then reach you as your own assignments and mentions do.

## Deleting a bot

Delete bot, on its page, stops its tokens at once and takes it out of every workspace. Tasks, comments and history keep its name.

Deleting your account deletes your bots too, unless an instance admin gives them to someone else first.

## For instance admins

Settings, Admin, Bots lists every bot on this Mila, with its owner, how many workspaces it is in and when it was last used.

![Settings, Admin, Bots: People may make bots, every bot with Give to and Delete, and Turn an account into a bot.](images/admin-bots-light.webp)

- People may make bots turns bots on or off. Off, nobody can make one, and every bot's tokens stop working until it is on again.
- Give to, then Give, hands a bot to another owner. The new owner must be able to add it to each of its workspaces, so an owner or admin wherever it is. Its tokens stop, and the new owner makes their own.
- Delete deletes a bot, with a second click to confirm.

Each goes in the owner's security log.

### Turning an account into a bot

An account made for an agent before bots came can become a bot. Choose Turn an account into a bot, pick the account and who owns it, type its name to confirm, and choose Turn into a bot. Whoever runs the server can do the same with `mila user make-bot <email> --owner <email>`.

- It keeps its name, picture, workspaces, and every task, comment and change it made.
- It loses its email address, passkeys, second step and the tokens apps were given through OAuth. It is signed out everywhere and can never sign in again.
- Its own API tokens stop working, unless you check Keep its API tokens working (or add `--keep-tokens` at the server). Keep them only for an account an agent used: a person's tokens, wherever they were left, would go on working as the bot.
- What was the person's alone goes, as when an account is deleted: their My Day, reminders, personal views and exports. The bot's new owner never sees them.
- An admin or owner role becomes member. Its own Personal workspace goes to the new owner, and must be empty first, trash included.

The new owner must be an owner or admin of every shared workspace it is in, and it must own no bots of its own. The person is emailed at the address they had, and each of those workspaces' owners and admins is told.

## Next

- [API tokens and webhooks](api-and-webhooks.md)
- [People and roles](people-and-roles.md)
