<script lang="ts">
	import Shot from '../../components/help/Shot.svelte';
</script>

<h2 id="second-step" tabindex="-1">A second step after the email link</h2>
<p>
	An email link signs you in to Mila by proving you can read your email. A second step asks for one
	more thing after the link: a code from an authenticator app on your phone, a security key you
	touch, or one of your passkeys. Then someone who gets into your email still can't get into Mila.
</p>
<p>
	Set it up in Settings, Security, under Second step. Once you have one, every sign-in by email link
	asks for it. Signing in with a passkey doesn't ask: a passkey is a second step already. Where your
	Mila has a button to sign in with your organization, such as Sign in with Okta, that doesn't ask
	either: your organization's own sign-in counts.
</p>
<Shot
	name="second-step"
	alt="Second step in Settings, Security: an authenticator app that is set up, with Rename and Remove, then Add an authenticator app, Add a security key and the recovery codes left."
/>

<h2 id="authenticator" tabindex="-1">Adding an authenticator app</h2>
<p>
	Choose Add an authenticator app. Any app that makes 6-digit codes works: Microsoft Authenticator,
	Google Authenticator, 1Password and many others.
</p>
<p>
	In the app, add an account and scan the QR code Mila shows. If you can't scan it, type the key
	shown beside it instead, or, on the phone with the app, choose Open in an authenticator app on
	this device. The app then shows Mila with your email address.
</p>
<p>
	Type the code the app shows, give it a name if you like, and choose Turn it on. You can add more
	than one app, and rename or remove each one. Removing one takes a second click, and Mila emails
	you about each one added or removed.
</p>
<p>Adding or removing one needs a sign-in from the last 10 minutes, as adding a passkey does.</p>

<h2 id="security-key" tabindex="-1">Adding a security key</h2>
<p>
	A security key, such as a YubiKey, is a small device you plug in or hold to your phone and touch.
	Choose Add a security key, name it if you like, choose Add, and touch the key when it blinks.
</p>
<p>
	If you're asked for a PIN, it's the security key's own PIN, set on the key itself, not your
	computer's or your Windows PIN. Windows asks for it whenever the key has one, even though Mila
	doesn't need it, and its prompt may say Save your passkey. Don't guess: after 8 wrong tries the
	key locks, and the only way back erases every sign-in stored on it. A YubiKey's PIN can be checked
	or changed in Yubico's Yubico Authenticator app, under Passkeys.
</p>
<p>
	It works only as your second step, never as a sign-in by itself, so older keys, and keys with no
	room left for passkeys, work too. You can add several, and rename or remove each one.
</p>
<p>
	A key that can hold passkeys, such as a YubiKey 5, can sign you in on its own instead: add it
	under Passkeys, not Security keys. Then Sign in with a passkey asks you to touch it and type its
	PIN, with no email link at all. A passkey has to check it's you, so a key with no PIN can't be
	added or sign in this way: sign in with an email link and set a PIN on the key first.
</p>

<h2 id="using-it" tabindex="-1">Signing in with it</h2>
<p>
	After you open an email link, Mila shows One more step. Type the code your app shows now and
	choose Continue. On the phone with the app, the keyboard often offers the code for you.
</p>
<p>
	Each code works once. If a code doesn't work, wait for the next one, and check that your phone's
	clock is right. After five wrong codes, or ten minutes, ask for a new email link.
</p>
<p>
	With a security key, Mila shows Touch your security key: choose Use my security key and touch it.
	The page also offers the other ways you have set up: a code, a passkey, or a recovery code. The
	one you used last comes first.
</p>

<h2 id="app-code" tabindex="-1">Signing in with your app, no email</h2>
<p>
	Once you have an authenticator app, you can sign in without an email link. On the sign-in page,
	type your email address, choose Use my authenticator app, type the code the app shows, and choose
	Continue. Mila sends no email, and this counts as your second step.
</p>
<p>
	Any of your authenticator apps works, and each code works once, here or after an email link.
	Recovery codes don't work here: use them after an email link. If you have just asked for a link,
	Check your email offers Use its code instead.
</p>
<p>
	Signing in with only the code doesn't let you change your email address, how you sign in, or your
	tokens. For that, sign in with an email link or a passkey.
</p>
<p>
	If a code doesn't work, Mila only says so: it never says whether an address has an account or an
	app. After 5 wrong codes in a row, Mila pauses signing in this way and emails you. Sign in once
	with an email link or a passkey to start it again. It also refuses more than 30 wrong codes a day
	this way. None of that stops the email link or your passkeys.
</p>

<h2 id="recovery" tabindex="-1">Recovery codes</h2>
<p>
	Your first second step comes with ten recovery codes. Each signs you in once, in place of your
	app. They are shown only once: download, copy or print them, and keep them away from your phone.
</p>
<p>
	Settings, Security shows how many are left. Make new codes there whenever you like; the old ones
	stop working. Mila emails you each time one is used.
</p>

<h2 id="lost" tabindex="-1">If you lose your phone</h2>
<p>
	Sign in with an email link and a recovery code, a security key or a passkey, then remove the lost
	phone's app in Settings, Security and add one on your new phone. A lost key goes the same way.
</p>
<p>
	With no recovery codes and no passkey to hand, ask an admin of your Mila to reset your second
	step. That takes away your authenticator apps, security keys and recovery codes, so an email link
	alone signs you in until you set up a new second step or add a passkey. Your passkeys stay, and
	still sign you in on their own, unless the admin removed them too. Signed in by that email link,
	you can set up a new second step or passkey, and remove a passkey that was on the lost device,
	without signing in with a passkey first.
</p>
<p>
	That lasts for your days to set up a second step if your Mila requires one, or 14 days if it
	doesn't. After that, your passkeys count as a second step again: sign in with one, or ask for
	another reset.
</p>
<p>
	Codes are tried a few at a time: after too many wrong ones, Mila asks you to wait, and refuses
	more than 30 in a day. After 5 wrong codes in a row it emails you, since whoever is trying has
	your email link.
</p>

<h2 id="required" tabindex="-1">When your Mila requires one</h2>
<p>
	An admin can require a second step of admins, or of everyone. Mila emails you when it starts, and
	says how many days you have to set one up. Settings, Security says it too.
</p>
<p>
	Until then, each sign-in by email link reminds you, with Set one up now and Later. After the last
	day, an email link alone no longer signs you in. A passkey still does, and counts as your second
	step, and so does your organization's button where your Mila has one.
</p>
<p>While it is required, you can't remove your only second step: add another first.</p>

<h2 id="admins" tabindex="-1">For admins</h2>
<p>
	Settings, Admin, Sign-in holds Require a second step: not required, required for admins, or
	required for everyone, guests included, with the days people have to set one up. Choose Save; the
	people it newly asks are emailed.
</p>
<p>
	While signing in with your organization is on, it asks nothing of addresses at your organization's
	domains: they sign in with the organization, which counts. If you turn that off, their days to set
	one up begin at their next email link.
</p>
<p>
	People's second steps lists what each person has, and how many recovery codes are left. Remind
	emails someone who has none yet. Reset takes away someone's authenticator apps, security keys and
	recovery codes, for a lost phone, and gives them the days to set one up again. Their passkeys
	stay, unless you check Remove their passkeys too, for a lost device that held one. Until they set
	up a new second step or add a passkey, an email link signs them in without one and lets them set
	one up, for the days the rule gives them, or 14 days if it asks nothing of them. It goes in both
	of your security logs.
</p>
<p>
	Changing who must use a second step, and Reset, need a sign-in from the last 10 minutes. So do
	making someone an admin or taking it away, and Sign out everywhere in Settings, Admin, which takes
	away the person's passkeys and second step too, cancels the invitations they sent that nobody has
	accepted, pauses the webhooks they set up, and makes the browsers they signed in on new devices
	again. Every admin is emailed when the requirement changes.
</p>
<p>
	If someone got into an account and changed its email address, press Sign out everywhere, and
	choose the address the person had before you confirm. That works for 30 days after the change.
</p>
<p>
	If every admin is locked out, someone at the server can run
	<code>mila user reset-second-step</code> with the person's email address. Add
	<code>--remove-passkeys</code> when the lost device held a passkey.
</p>
