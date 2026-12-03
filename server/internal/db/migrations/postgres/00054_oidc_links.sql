-- +goose Up
-- Which account at the organization's OpenID Connect provider each account
-- here is linked to: the provider's own name for the person (subject, the ID
-- token's sub), under the connection it came through (issuer and client ID,
-- since some providers, Microsoft Entra ID among them, give each app its own
-- subjects). The first organization sign-in to an account links it, and from
-- then on only that subject signs in to it, so an email address alone never
-- decides who someone is. An account has one link per connection, and a
-- subject is linked to one account. An admin removes a link to let another
-- subject in. Column order and types match the SQLite migration.
CREATE TABLE oidc_links (
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    issuer     TEXT NOT NULL,
    client_id  TEXT NOT NULL,
    subject    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, issuer, client_id)
);
CREATE UNIQUE INDEX oidc_links_subject ON oidc_links (issuer, client_id, subject);

-- +goose Down
DROP TABLE oidc_links;
