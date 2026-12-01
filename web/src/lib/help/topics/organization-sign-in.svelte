<script lang="ts">
	import Tip from '../../components/help/Tip.svelte';
</script>

<h2 id="signing-in" tabindex="-1">Signing in with your organization</h2>
<p>
	When your Mila's admins have set it up, the sign-in page has a button with your organization's
	name on it, such as Sign in with Okta. It takes you to your organization's own sign-in, and back
	to Mila signed in, to the page you were going to.
</p>
<p>
	It's for people already on this Mila. Your organization tells Mila your email address, and Mila
	signs in whoever here has it. If nobody does, you're told to ask someone here to invite you; once
	you've joined, the button works for you.
</p>
<p>
	Mila asks for nothing more afterward, not even a second step it requires after the email link:
	your organization's own sign-in, with whatever it asks of you, is enough. The desktop app and apps
	you connect over OAuth sign in through your browser, so the button works for them too.
</p>

<h2 id="email-link" tabindex="-1">Addresses at your organization</h2>
<p>
	An address at your organization's domain signs in with the button only. Ask for an email link with
	one and Mila says to use the button instead. When your organization turns you off, your access
	here ends with it.
</p>
<p>
	Everyone else keeps the email link: guests, and people with an address somewhere else. Passkeys
	work for everyone.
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
		separated by commas. Leave it empty if everyone should keep the email link.
	</li>
	<li>
		Choose Try signing in. A new tab goes through the whole sign-in without saving anything, and
		says whom the provider signed in and who that is on this Mila.
	</li>
	<li>Once the try works, choose Save.</li>
</ol>
<p>
	Save asks for a try of the same issuer, client ID and secret that worked within the hour. If your
	own address is at one of the domains, it asks for a try as yourself, since from then on you sign
	in this way too. That way a mistake can't lock anyone out.
</p>
<p>
	The client secret is kept sealed, and never shown again. Leave its field empty to keep the one
	saved.
</p>
<Tip
	>For Microsoft Entra ID, add the optional claim xms_edov to the app's ID token. Without it Entra
	ID doesn't say an address is verified, and Mila won't sign anyone in with it.</Tip
>

<h2 id="turning-off" tabindex="-1">Turning it off</h2>
<p>
	Turn off, on the same page, takes the button away and gives everyone the email link back. The
	settings stay, for turning it on again after another try.
</p>
<p>
	If the provider stops working and nobody can get in, whoever runs Mila's server can turn it off
	there with <code>mila oidc off</code>.
</p>
