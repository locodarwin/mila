-- +goose Up
-- Signing in with an organization's OpenID Connect provider (Okta, Microsoft
-- Entra ID, Google Workspace, Authentik): one row for each sign-in on its way,
-- from leaving Mila for the provider until it comes back. state_hash is the
-- hash of the state sent to the provider, browser_hash the hash of the cookie
-- that ties the sign-in to the browser that began it, nonce and verifier what
-- the ID token and the code are checked with (PKCE), and next the page to go
-- to after. A row is used once (used_at) and lasts minutes. An admin's Try
-- signing in carries the settings being tried, sealed (trial), with user_id
-- the admin and trial_hash the hash of its connection; tried_at and
-- tried_email say it worked and who it signed in, which saving them asks for.
CREATE TABLE oidc_signins (
    state_hash   TEXT PRIMARY KEY,
    browser_hash TEXT NOT NULL,
    nonce        TEXT NOT NULL,
    verifier     TEXT NOT NULL,
    next         TEXT NOT NULL DEFAULT '',
    trial        TEXT NOT NULL DEFAULT '',
    trial_hash   TEXT NOT NULL DEFAULT '',
    user_id      TEXT REFERENCES users (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ,
    tried_at     TIMESTAMPTZ,
    tried_email  TEXT NOT NULL DEFAULT ''
);
CREATE INDEX oidc_signins_tries ON oidc_signins (user_id, trial_hash);
CREATE INDEX oidc_signins_created ON oidc_signins (created_at);

-- +goose Down
DROP TABLE oidc_signins;
