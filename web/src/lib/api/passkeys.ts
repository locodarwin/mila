// Passkey ceremonies: the server sends options, the browser asks the
// authenticator, the server checks the answer.
import {
	browserSupportsWebAuthn,
	startAuthentication,
	startRegistration,
	type PublicKeyCredentialCreationOptionsJSON,
	type PublicKeyCredentialRequestOptionsJSON
} from '@simplewebauthn/browser';
import { api, call, type User } from './client';

export { browserSupportsWebAuthn };

type Credential = Record<string, unknown>;

/**
 * Turns the browser's refusals into something a person can act on. `hint`
 * follows the words for a request canceled or refused.
 */
function explain(err: unknown, hint = ''): never {
	const name = err instanceof Error ? err.name : '';
	if (name === 'NotAllowedError' || name === 'AbortError') {
		throw new Error(`The passkey request was canceled or timed out.${hint}`);
	}
	if (name === 'InvalidStateError') {
		throw new Error('This device already has a passkey for your account.');
	}
	throw err;
}

// A passkey must check it's the person; a security key with no PIN can't,
// and the browser then refuses as it does for a cancel.
const NEEDS_PIN =
	' A security key needs a PIN to sign in with a passkey: without one, sign in with an email link and set a PIN on the key.';
const ADD_NEEDS_PIN = ' A security key needs a PIN to hold a passkey: set one on the key first.';

/** Adds a passkey for the signed-in user on this device. */
export async function registerPasskey(name: string) {
	const ceremony = await call(api.POST('/me/passkeys/begin'));
	const options = ceremony.options.publicKey as PublicKeyCredentialCreationOptionsJSON;
	const credential = await startRegistration({ optionsJSON: options }).catch((err) =>
		explain(err, ADD_NEEDS_PIN)
	);
	return call(
		api.POST('/me/passkeys/finish', {
			body: {
				ceremonyId: ceremony.ceremonyId,
				credential: credential as unknown as Credential,
				name
			}
		})
	);
}

/** Signs in with whichever of this site's passkeys the browser offers. */
export async function signInWithPasskey(): Promise<User> {
	const ceremony = await call(api.POST('/auth/passkey/begin'));
	const options = ceremony.options.publicKey as PublicKeyCredentialRequestOptionsJSON;
	const credential = await startAuthentication({ optionsJSON: options }).catch((err) =>
		explain(err, NEEDS_PIN)
	);
	return call(
		api.POST('/auth/passkey/finish', {
			body: { ceremonyId: ceremony.ceremonyId, credential: credential as unknown as Credential }
		})
	);
}

/**
 * The second step after an email link, with one of the person's security keys
 * (`key`: the browser is told to ask for a key) or passkeys (`passkey`).
 */
export async function secondStepWithKey(kind: 'key' | 'passkey'): Promise<User> {
	const ceremony = await call(
		api.POST('/auth/second-step/key/begin', { params: { query: { kind } } })
	);
	const options = ceremony.options.publicKey as PublicKeyCredentialRequestOptionsJSON;
	const credential = await startAuthentication({ optionsJSON: options }).catch(explain);
	return call(
		api.POST('/auth/second-step/key/finish', {
			body: { ceremonyId: ceremony.ceremonyId, credential: credential as unknown as Credential }
		})
	);
}

/**
 * Adds a security key as a second step: one it need not keep, touched to use.
 * The options name a cross-platform authenticator and carry the `security-key`
 * hint, which reach `navigator.credentials.create` as they are.
 */
export async function registerSecurityKey(name: string) {
	const ceremony = await call(api.POST('/me/second-step/keys/begin'));
	const options = ceremony.options.publicKey as PublicKeyCredentialCreationOptionsJSON;
	const credential = await startRegistration({ optionsJSON: options }).catch((err) => {
		if (err instanceof Error && err.name === 'InvalidStateError')
			throw new Error(
				'That key is set up for your account already, as a passkey or a security key.'
			);
		return explain(err);
	});
	return call(
		api.POST('/me/second-step/keys/finish', {
			body: {
				ceremonyId: ceremony.ceremonyId,
				credential: credential as unknown as Credential,
				name
			}
		})
	);
}
