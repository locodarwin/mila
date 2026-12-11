# Signing in

Mila has no passwords. You sign in with a link sent to your email, with a passkey on a device you have set up, with your address and a code from your authenticator app once you have added one, or, where your Mila's admins have set it up, with your organization's own sign-in.

## Getting an account

Accounts come by invitation. Someone who runs a workspace sends an invitation to your email address, and the link in it works for 7 days.

What happens when you open it depends on who you are:

- If you are new to this Mila, you give your name and choose Join. You are signed in straight away, with an account for the address the invitation went to.
- If you have an account and this browser is signed in, you join as that account, whichever address the invitation named. The page says who you will join as.
- An invitation to be an admin or an owner is the exception: it is for the address it was sent to. If this browser is signed in to another address, Mila says so and asks you to sign in as the invited address, or to ask for an invitation to your own.
- If you have an account and this browser is not signed in, you join, and then sign in the usual way.

An invitation stops working if it is canceled, or if the person who sent it can no longer invite you. Ask them for a new one.

## Signing in with an email link

1. On the sign-in page, type your address and choose Email me a sign-in link.
2. Open the link in the email.

![The sign-in page: Sign in with a passkey at the top, then the email address field, Email me a sign-in link and Use my authenticator app.](images/sign-in-light.webp)

The link works once and expires after 15 minutes. Five links an hour go to an address, and the fifth says it is the last. Past that, the page looks the same but no email goes out, so wait a while before trying again. A browser you have signed in on before has five links an hour of its own, so someone else asking for links with your address can't keep you from signing in there.

The page gives the same answer whether or not the address has an account. If no email arrives, check that you typed the address you were invited with, and look in your spam folder.

A link opened in the browser that asked for it in the last 15 minutes signs you in as it opens. Anywhere else, such as another browser or a link someone sent you, the page asks "Sign in to Mila?" and names the account, with a button to sign in to it. Choose it only if you asked for that link yourself.

If the browser is already signed in to a different account, the page asks "Switch accounts?" first. Switching deletes what this device holds for the account signed in now, as signing out does, and the page says how many of its changes are not sent yet. Choose Stay signed in to keep that account, and nothing changes.

## Passkeys

A passkey lets a device sign you in with your fingerprint, face or screen lock. Once you have one, Sign in with a passkey shows on the sign-in page. A passkey always checks it's you this way, so a security key used as a passkey needs a PIN: one with no PIN can't be added or sign in until you sign in with an email link and set a PIN on the key.

To add one, go to Settings, Security and choose Add a passkey. The same page lets you rename or remove your passkeys. Removing one takes a second click to confirm, needs a recent sign-in (see [Signing in again for sensitive changes](#signing-in-again-for-sensitive-changes)), and sends you an email saying it is gone.

Email links work too, so removing a passkey doesn't lock you out. Where your Mila requires a second step and a passkey is your only one, it stays until you add another.

A passkey also works as the second step after an email link.

Passkeys need your Mila to have a domain name. If it is reached by an IP address, Settings, Security says they are off.

## A second step after the email link

An email link proves only that you can read your email. A second step asks for one more thing after the link, so someone who gets into your email still can't get into Mila: a code from an authenticator app on your phone, a security key you touch, or one of your passkeys. Signing in with a passkey never asks for it, since a passkey is a second step already, and neither does signing in with your organization's button (see [Signing in with your organization](#signing-in-with-your-organization)), since your organization's own sign-in stands for one.

### Adding an authenticator app

1. Go to Settings, Security and choose Add an authenticator app.
2. In Microsoft Authenticator, Google Authenticator, 1Password or any app that makes 6-digit codes, add an account and scan the QR code. If you can't scan it, type the key shown beside it. On the phone with the app, Open in an authenticator app on this device does it for you.
3. Type the code the app shows, name it if you like (Phone, say), and choose Turn it on.

![The second step in Settings, Security](images/second-step-light.webp)

Your first second step comes with ten recovery codes, shown once. Each signs you in once in place of your app, for the day your phone is lost or flat. Download, copy or print them, keep them away from your phone, check I've saved them, and choose Done.

You can add more apps, and rename or remove each one. Adding or removing one needs a recent sign-in (see [Signing in again for sensitive changes](#signing-in-again-for-sensitive-changes)), and Mila emails you about each. Removing the last turns the second step off, and its recovery codes stop working.

### Adding a security key

A security key, such as a YubiKey, is a small device you plug in or hold to your phone and touch. In Settings, Security, choose Add a security key, name it if you like (YubiKey on my keyring, say), choose Add, and touch the key when it blinks. It works only as your second step, never as a sign-in on its own, so older keys and keys with no room left for passkeys work too. Add as many as you like; each can be renamed or removed. A key needs your Mila to have a domain name, as passkeys do.

If you're asked for a PIN, it's the security key's own PIN, set on the key itself, not your computer's or your Windows PIN. Windows asks for it whenever the key has one, even though Mila doesn't need it, and its prompt may say Save your passkey. Don't guess: after 8 wrong tries the key locks, and the only way back erases every sign-in stored on it. A YubiKey's PIN can be checked or changed in Yubico's Yubico Authenticator app, under Passkeys.

A key that can hold passkeys, such as a YubiKey 5, can sign you in on its own instead: add it under Passkeys (Add a passkey), not Security keys. Then Sign in with a passkey asks you to touch the key and type its PIN, with no email link at all. Under Security keys, a key is only ever your second step.

### Signing in with it

After you open an email link, Mila shows One more step. Type the code your app shows now and choose Continue. Each code works once; if one fails, wait for the next and check your phone's clock. After five wrong codes, or ten minutes, ask for a new link.

![One more step, after the email link](images/second-step-code-light.webp)

With a security key, the page says Touch your security key: choose Use my security key and touch it when it blinks. The page offers your other ways too: Use a code instead, Use a passkey instead, Use a security key instead, or Use a recovery code. The one you used last comes first. A recovery code is used up, Mila emails you that it was, and Settings, Security shows how many are left. Make new codes there; the old ones stop working.

### Signing in with your app, no email

Once you have an authenticator app, you can sign in without an email link. On the sign-in page, type your address, choose Use my authenticator app, type the code the app shows, and choose Continue. Mila sends no email, and this counts as your second step, so your Mila's rule asks nothing more of it.

Any of your apps works, and each code works once, here or after an email link. Recovery codes don't work here; use them after an email link. If you have just asked for a link, Check your email offers Use its code instead, and the code page has Email me a sign-in link instead.

Signing in with only the code doesn't let you change your email address, how you sign in, or your tokens: sign in with the email link or a passkey for that (see [Signing in again for sensitive changes](#signing-in-again-for-sensitive-changes)).

A code that doesn't work gets the same answer whether or not the address has an account or an app, so the page tells nobody who is on your Mila. After 5 wrong codes in a row, Mila pauses signing in this way, emails you, and notes it in Recent activity; until you sign in once with an email link (and your second step), a passkey or your organization's button, even the right code gets the same answer. It also refuses more than 30 wrong codes a day this way. None of that stops the email link or your passkeys.

### If you lose your phone

Sign in with an email link and a recovery code, a security key or a passkey, then remove the lost phone's app and add one on the new phone. A lost key goes the same way. With neither, ask an admin of your Mila to reset your second step: your apps, keys and recovery codes go, and an email link alone signs you in until you set up a new second step or add a passkey. Your passkeys stay, and still sign you in on their own, unless the admin removed them too. Signed in by that email link, you can set up a new second step or passkey, and remove the lost device's passkey, without signing in with a passkey first. That lasts for your days to set up a second step if your Mila requires one, or 14 days if it doesn't; after that your passkeys count as a second step again.

Mila asks you to wait after a few wrong codes, and takes no more than 30 wrong codes for your account in a day. After 5 in a row it emails you, since whoever is trying them has your email link.

### When your Mila requires one

An admin can require a second step of the admins, or of everyone, guests included. Mila emails you when that starts, with the date to set one up by, and Settings, Security shows it as Required by this Mila. Until then, each sign-in by email link reminds you, with Set one up now and Later. After that date, an email link alone no longer signs you in; a passkey, or your organization's button where your Mila has one, still does.

While it is required, your only second step can't be removed, and neither can a passkey that is your only one: add another first.

### For admins

Settings, Admin has five tabs: General, Sign-in, Email (the servers Mila sends email through and email to task's mailbox; see [Running Mila](running-mila.md#email)), Editing (the editor for Word and Excel files; see [Running Mila](running-mila.md#word-and-excel-editing)) and Bots. Sign-in holds Require a second step, People's second steps and, below them, Sign in with your organization (see [Setting it up](#setting-it-up)). Require a second step offers three choices: not required, required for admins, or required for everyone, with the days people have to set one up (1 to 90). Choose Save. Everyone it newly asks, who has none yet, is emailed, and their days begin then; every admin is emailed of the change. Saving it, and Reset, need a sign-in from the last 10 minutes. While signing in with your organization is on, the rule asks nothing of addresses at its domains, since they sign in with the organization; if it is turned off, their days begin at their next email link.

![Settings, Admin, Sign-in, with who must use a second step and everyone's](images/admin-sign-in-light.webp)

People's second steps lists each person with what they have set up and how many recovery codes are left. Remind emails someone who has none yet (once an hour at most). Reset takes away someone's authenticator apps, security keys and recovery codes, for a lost phone, and gives them the days to set one up again. Their passkeys stay, unless you check Remove their passkeys too (for a lost device that held one); until they set up a new second step or add a passkey, an email link signs them in without one and lets them set one up, for the days the rule gives them, or 14 days if it asks nothing of them. It takes a second click, and goes in both of your security logs. Signing someone out everywhere takes their second step away too, since whoever took the account may have added one of their own.

If the admins themselves are locked out, someone at the server can run `mila user reset-second-step` with the person's email address, adding `--remove-passkeys` when the lost device held a passkey (see [the self-hosting notes](../self-hosting.md#the-first-account)).

## Signing in with your organization

If your Mila's admins have set it up, the sign-in page has a button with your organization's name, such as Sign in with Okta, above the email link. It takes you to your organization's sign-in (Okta, Microsoft Entra ID, Google Workspace, Authentik or another) and back to Mila, signed in, to the page you were going to. Your organization's own sign-in, with whatever it asks of you, is all Mila asks for.

It works for people already on this Mila with an address at your organization's domains: your organization gives Mila your email address, and Mila finds whoever here has it. If nobody does, the page says to ask someone here to invite you. If your organization hasn't verified your address, it says that instead. An address anywhere else is told to use the email link.

Your organization also tells Mila which of its accounts you are. Your first sign-in with the button links your account here to your account there, and from then on only that account signs in to it, so someone else there who changes their address to yours, or is given it after you leave, can't. If the page says your Mila account signs in with another account at your organization, or that your account there signs in to another account here, ask an admin of this Mila: it happens when your account there was made anew, or your address belonged to someone else before you. People's second steps, under Settings, Admin, Sign-in, shows who is linked, and Unlink beside someone removes the link, so their next sign-in with the button links it again; make sure the right person signs in first. Unlink takes a second click, needs a sign-in from the last 10 minutes, and goes in both of your security logs. Whoever runs the server can do the same with `mila user unlink-organization` and the address. A new issuer or client ID starts afresh, each account linked again at its next sign-in.

An address at your organization's domain signs in with the button only: ask for an email link, use a passkey, or type an authenticator app's code, and the page says to use the button. An invitation to such an address makes your account and then points you to the button. A sign-in with the button lasts at most 7 days, and the desktop app signed in through it ends with it, so when your organization turns you off, your access to Mila ends within a week. Your address can't be changed into or out of the domains here while it is on. API tokens keep working; when someone leaves, an admin removes their tokens, or them, in Mila. Guests and people with an address elsewhere keep the email link, passkeys and their authenticator apps.

The [desktop app](desktop-app.md) and apps that connect over OAuth sign in through your browser, so the button works for them as well. Recent activity in Settings, Security names a sign-in this way, such as Signed in with Okta.

### Setting it up

Instance admins set it up in Settings, Admin, Sign-in:

![Settings, Admin, Sign-in, with an Okta app's issuer, client ID and secret filled in and the organization's domain](images/org-sign-in-light.webp)

1. At the provider, make a web app that signs in with OpenID Connect, with the sign-in address shown on the page (Copy copies it) as its redirect address.
2. Choose the provider, and fill in the issuer, the client ID and the client secret the provider gave. The button's words start as Sign in with and the provider's name; change them if you like.
3. Under Email addresses at, enter your organization's domain, or several separated by commas. At least one: only addresses there sign in this way.
4. Choose Try signing in. A new tab goes through the whole sign-in without saving anything, and says whom the provider signed in and who that is on this Mila. If something is wrong, it says what: a wrong secret, an issuer that doesn't match, an address the provider hasn't verified, a provider inside the server's own network (which whoever runs the server allows with `MILA_OIDC_ALLOW_PRIVATE`).
5. Choose Save. It asks for a try of the same provider, issuer, client ID, secret and domains that worked within the hour, and if your own address is at one of the domains, a try as yourself, so a mistake can't lock anyone out. Changing only the button's words needs no new try.

Trying and saving need a sign-in from the last 10 minutes. Once it is on, or its domains change, people at the domains who were signed in by email link or passkey are signed out, and every admin is emailed when it is turned on or off, or its issuer, client ID or domains change.

The secret is kept sealed and never shown again; leave its field empty to keep it, or type it again if you change the issuer or client ID. Turn off takes the button away and gives everyone the email link back, keeping the settings. If the provider stops working and nobody can get in, whoever runs the server can run `mila oidc off` there. [Self-hosting](../self-hosting.md#signing-in-with-your-organization) has each provider's settings.

## How long you stay signed in

A sign-in on a device lasts 30 days from the last time you used Mila there. Each use starts the 30 days again, up to 90 days after you signed in. After 90 days you sign in again, however often you use it. A sign-in with your organization's button lasts 7 days from when you signed in, and doesn't start again with use.

When a session ends, push notifications to that device stop too. See [Phone push and the 30-day rule](notifications.md#phone-push-and-the-30-day-rule).

## Signing in again for sensitive changes

Some actions need a sign-in from the last 10 minutes:

- adding or removing a passkey, an authenticator app, a security key or recovery codes
- changing your email address
- deleting your account
- making a calendar feed or an API token, or letting a token reach more workspaces
- making a token for one of your [bots](bots.md), a bot with its first token, or letting a bot's token reach more workspaces
- adding a webhook, giving it a new signing secret, or turning it back on
- making an email-to-task address, giving it a new one, or adding senders to it
- signing in the [desktop app](desktop-app.md)
- making someone an instance admin, or signing someone out everywhere
- changing someone's role in a workspace, removing someone from it, inviting someone as an owner or an admin, or deleting a workspace
- changing the second step rule, or resetting someone's second step
- unlinking someone from their account at your organization
- changing the email servers in Settings, Admin, Email
- giving a bot to another owner, or turning an account into a bot

If your account has a passkey, that sign-in must have been with a passkey, your organization's button, or an email link and your second step. A sign-in with only your authenticator app's code never counts here, passkey or not: sign in again with the email link or a passkey.

If you were signed in longer ago, Mila refuses and says why. The message offers Sign in again, which brings you back to where you were. Making someone an instance admin shows the message without that button: sign in again, then come back to Settings, Admin.

## Signing out

Sign out is at the foot of the sidebar. It needs a connection.

Signing out deletes this device's copy of your workspaces and the files kept for offline use, and turns off push here. It also clears everything else Mila kept in this browser: preferences, themes and layouts. Your preferences and themes come back when you sign in again, since they are kept on the server, but what each device remembers on its own does not. See [What stays with each device](preferences.md#what-stays-with-each-device).

Changes that have not been sent yet are deleted with it. Mila tries to send them first, and if it cannot, it says how many there are and offers Sign out anyway.

If your session ends, from another device, by an admin signing you out everywhere, or because it ran out, the device's copy is deleted the same way: at once if Mila is open there, or else the next time Mila or its sign-in page opens there and reaches the server. Opened without a connection, Mila keeps working from the copy until then. Your unsent changes alone stay on the device. Mila tells you how many, and sends them when you sign in again. If someone else signs in on that browser instead, they are deleted.

## Seeing where you are signed in

Settings, Security lists your signed-in devices, with when each was last active and from what address. Sign out beside a device ends its session at once, and that device deletes its copy as soon as Mila there hears of it.

![Settings, Security: your signed-in devices with Sign out beside each, and Recent activity below them.](images/security-devices-light.webp)

Recent activity on the same page lists sign-ins and changes to how you sign in, for the past year. A sign-in from a browser you have not used before is also emailed to you. If something there was not you, sign that device out.

The [desktop app](desktop-app.md) shows in the list like any other device.

If an instance admin signs you out everywhere, every session ends at once. So do your API tokens and your [bots](bots.md)' tokens, calendar feeds and email-to-task addresses, any change of address or sign-in link you had asked for, any app's sign-in you said yes to that it hasn't finished, your passkeys and your second step. Invitations you sent that nobody has accepted yet are canceled, the webhooks you set up are paused until someone turns them back on, and the browsers you signed in on before count as new ones, so your next sign-in on each is emailed to you. Mila emails you to say so. Sign in again with an email link, then add your passkeys and second step again.

## Your name, picture and address

Settings, Profile holds your name and picture. Your picture can be chosen, dropped or pasted, and you crop it before it is saved. Changing it needs a connection.

To change your email address, type the new one under Email address and choose Send link. Open the link sent to the new address within 24 hours, in a browser signed in to your account (if it isn't, the page asks you to sign in first). The page names your account and the new address; choose the button to confirm. Until you do, nothing changes, so a mistyped address cannot lock you out. Mila tells your old address about the change.

Opened anywhere else, the link changes nothing: signed out it asks for a sign-in, and signed in to another account it says the link isn't for that account. So someone who asks for a link to your address can't put their account on it, and a mail program that opens links to check them can't use it up. The email names the account by its current address, so you can tell whether it's yours.

The link works only while the session that asked for it lasts. If you sign out on that device, or sign it out from Settings, Security, the link stops working, and you ask for a new one.

## Next

- [Your first project](first-project.md)
- [Offline and sync](offline-and-sync.md)
