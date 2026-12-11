<script lang="ts">
	import Shot from '../../components/help/Shot.svelte';
	import Tip from '../../components/help/Tip.svelte';
</script>

<h2 id="signing-in" tabindex="-1">Signing in with your organization</h2>
<p>
	When your Mila's admins have set it up, the sign-in page has a button with your organization's
	name on it, such as Sign in with Okta. It takes you to your organization's own sign-in, and back
	to Mila signed in, to the page you were going to.
</p>
<p>
	It's for people already on this Mila with an address at your organization's domains. Your
	organization tells Mila your email address, and Mila finds whoever here has it. If nobody does,
	you're told to ask someone here to invite you; once you've joined, the button works for you. An
	address anywhere else is told to sign in with the email link instead.
</p>
<p>
	Mila asks for nothing more afterward, not even a second step it requires after the email link:
	your organization's own sign-in, with whatever it asks of you, is enough. The desktop app and apps
	you connect over OAuth sign in through your browser, so the button works for them too.
</p>

<h2 id="email-link" tabindex="-1">Addresses at your organization</h2>
<p>
	An address at your organization's domain signs in with the button only, not by email link or
	passkey: Mila says to use the button instead. An invitation to such an address makes the account
	and then sends you to the button.
</p>
<p>
	A sign-in with the button lasts at most 7 days, however much you use Mila, and then you sign in
	again; a desktop app signed in through it ends with it. So when your organization turns you off,
	your access here ends within a week. API tokens keep working, since agents use them: when someone
	leaves, an admin removes their tokens, or them, in Mila.
</p>
<p>
	While it's on, an address can't be changed into or out of your organization's domains here.
	Everyone else keeps the email link and passkeys: guests, and people with an address somewhere
	else.
</p>

<h2 id="linked" tabindex="-1">Your account there</h2>
<p>
	Your organization also tells Mila which of its accounts you are. The first time you sign in with
	the button, your account here is linked to your account at your organization, and from then on
	only that account signs in to it. Someone else there who changes their address to yours, or is
	given it after you leave, can't sign in to your account.
</p>
<p>
	If you're told that your Mila account signs in with another account at your organization, or that
	your account there signs in to another account here, ask an admin of this Mila. That happens when
	your account there was made anew, when your address belonged to someone else before you, or when
	your address changed there and someone here already has the new one.
</p>
<p>
	Admins see who is linked under People's second steps in Settings, Admin, Sign-in. Unlink, beside
	someone there, removes the link, and their next sign-in with the button links it again: make sure
	the right person signs in first, since until then whoever signs in with that address gets the
	account. Unlinking needs a sign-in from the last 10 minutes, and is written to both of your
	security logs. Whoever runs Mila's server can do the same with
	<code>mila user unlink-organization</code>, for an admin whose own sign-in is refused.
</p>
<p>
	Accounts from before Mila linked them are linked at their next sign-in with the button. A new
	issuer or client ID starts afresh: each account is linked again at its next sign-in.
</p>

<h2 id="setting-up" tabindex="-1">Setting it up</h2>
<p>
	Admins set it up in Settings, Admin, Sign-in. It works with Okta, Microsoft Entra ID, Google
	Workspace, Authentik and any other OpenID Connect provider.
</p>
<ol>
	<li>
		At the provider, make a web app that signs in with OpenID Connect, and give it the sign-in
		address the page shows (Copy copies it) as its redirect address.
	</li>
	<li>
		Back in Mila, choose the provider, then fill in the issuer, the client ID and the client secret
		the provider gave you. Change the button's words if you like.
	</li>
	<li>
		Under Email addresses at, enter your organization's domain, such as example.com, or several
		separated by commas. At least one: only addresses there sign in this way.
	</li>
	<li>
		Choose Try signing in. A new tab goes through the whole sign-in without saving anything, and
		says whom the provider signed in and who that is on this Mila.
	</li>
	<li>Once the try works, choose Save.</li>
</ol>
<Shot
	name="org-sign-in"
	alt="Sign in with your organization in Settings, Admin, Sign-in: the sign-in address to copy, the provider, the button's words, issuer, client ID, client secret and the domains, with Try signing in and Save."
/>
<p>
	Save asks for a try of the same provider, issuer, client ID, secret and domains that worked within
	the hour; only the button's words change without one. If your own address is at one of the
	domains, it asks for a try as yourself, since from then on you sign in this way too. That way a
	mistake can't lock anyone out.
</p>
<p>
	Trying and saving need a sign-in from the last 10 minutes. Every admin is emailed when it's turned
	on or off, or its issuer, client ID or domains change. Once it's on, or its domains change, people
	at the domains who were signed in by email link or passkey are signed out, and sign in with the
	button next time.
</p>
<p>
	The client secret is kept sealed, and never shown again. Leave its field empty to keep the one
	saved; type it again if you change the issuer or client ID.
</p>
<Tip
	>For Microsoft Entra ID, add the optional claim xms_edov to the app's ID token. Without it Entra
	ID doesn't say an address is verified, and Mila won't sign anyone in with it.</Tip
>
<p>
	The provider must be on the internet, not inside the network of the server Mila runs on. For a
	provider there, such as your own Keycloak or Authentik, whoever runs the server turns on its
	<code>MILA_OIDC_ALLOW_PRIVATE</code> setting; Try signing in says so when that's what's missing. If
	it was saved before Mila refused such providers, Settings, Admin, Sign-in says so, and until the setting
	is on, the button is gone and people at your domains sign in with the email link or a passkey.
</p>
<p>
	Mila checks that when it starts and when the settings are saved. If the provider leads inside the
	network only as someone signs in, that sign-in fails and every admin gets an email, but signing in
	with your organization stays required. If the provider really is inside the network now, have Mila
	restarted, or save the settings again.
</p>
<p>
	For Google Workspace, Mila signs in only accounts your Workspace manages: Google's hosted domain
	for the account must be one of the domains entered.
</p>

<h2 id="turning-off" tabindex="-1">Turning it off</h2>
<p>
	Turn off, on the same page, takes the button away and gives everyone the email link back. It needs
	no recent sign-in. The settings stay, for turning it on again after another try.
</p>
<p>
	If the provider stops working and nobody can get in, whoever runs Mila's server can turn it off
	there with <code>mila oidc off</code>.
</p>
