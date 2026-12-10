# The staging server

Staging runs the newest commit on main whose tests passed, at the address
in its `.env`'s `MILA_DOMAIN`, with test data only. In
`.github/workflows/ci.yml`, once the Go, web and browser tests pass, the
`image` job builds the image (`image.yml`) and the `staging` job deploys it;
this is the server's side of that.

The server is a Fedora Server VPS with Docker CE and Compose from Docker's
repository. It is reached over SSH by key only, with root login off, and the
firewall (firewalld) lets in SSH, HTTP and HTTPS. `dnf5-automatic` installs
updates every morning and reboots when one needs it; the containers come
back on their own.

The server also runs ExoZen (`ez.locodarwin.com`), and one Caddy, the edge,
serves both. Mila runs without a Caddy of its own, as
`deploy/compose.proxy.yaml` describes, and the edge sends its names to it.

## Layout

- `/srv/mila`, owned by the `deploy` user: `compose.yaml`, a copy of
  `deploy/compose.proxy.yaml`, and `.env` (mode 600) with `MILA_DOMAIN`,
  `MILA_IMAGE` (written by each deploy), the mail settings, and the editor's
  `MILA_EDITOR=wordcraft` and `MILA_OFFICE_DOMAIN`. Mila answers on
  127.0.0.1:8080 only. (The `Caddyfile` there is left from before the edge
  and is no longer used.)
- `/srv/edge`, root's: the edge, the shared Caddy, on the host's network.
  Its files come from ExoZen's repository (`deploy/staging-edge/`, with the
  runbook in its `docs/runbooks/edge.md`): `compose.yaml`, the Caddyfile in
  `conf/`, and `reload.sh`. The Caddyfile has three sites: `MILA_DOMAIN`
  and `MILA_OFFICE_DOMAIN` (the WordCraft and GridCraft editors, which Mila
  serves itself) to 127.0.0.1:8080, and ExoZen's to 127.0.0.1:8081. The edge
  keeps Mila's certificates in the `mila_caddy-data` volume, from when Mila
  had its own Caddy.
- The names are A records at Cloudflare to the server's address, DNS only
  (not proxied), so the edge gets its own certificates.
- `/usr/local/bin/mila-deploy` and `/usr/local/bin/mila-set-mail`: this
  folder's scripts of those names. The `ez-*` scripts beside them are
  ExoZen's.
- `deploy` is in the `docker` group. Its one key, in
  `~deploy/.ssh/authorized_keys`, may run only the deploy script:

  ```
  command="/usr/local/bin/mila-deploy",restrict ssh-ed25519 AAAA... github-actions-mila-staging
  ```

  The private half is the secret `STAGING_SSH_KEY` of the repository's
  `staging` environment, which only `main` may deploy to, so only the
  deploy job can read it.

## A deploy

The workflow sends the image, by digest, and its own registry token on
stdin. `mila-deploy` logs in to GHCR in a throwaway folder, pulls the image,
logs out, writes the image into `.env`, runs `docker compose up -d` and waits
for `/readyz` through the edge. The workflow then checks that
`/api/v1/instance` reports the version it built.

## By hand

As an admin, `sudo -u deploy docker compose --project-directory /srv/mila logs -f mila`
follows the log, and `... up -d` starts what `.env` names.
`mila-set-mail` sets the Postmark settings from a server token read on stdin,
so the token stays out of command lines and shell history, and restarts Mila.
From a machine with the admin key:

```
read -rsp "Postmark server token: " T; echo; printf '%s\n' "$T" | ssh <admin>@<host> sudo mila-set-mail; unset T
```

When a deploy pins a new WordCraft or GridCraft (`server/internal/office`),
install it and restart Mila:

```
sudo docker exec mila-mila-1 mila office install
sudo -u deploy docker compose --project-directory /srv/mila restart mila
sudo docker exec mila-mila-1 mila office status
```

When `deploy/compose.proxy.yaml` changes, copy it to `/srv/mila/compose.yaml`
again; deploys do not. Keep a dated copy of the old one beside it.

A change to the edge (a new name, say) goes into ExoZen's
`deploy/staging-edge/Caddyfile` and into `/srv/edge/conf/Caddyfile`, and
takes effect with `sudo /srv/edge/reload.sh`, which checks the file,
reloads Caddy without dropping either site, checks both, and puts the last
good Caddyfile back if anything fails. Never restart the edge by hand: it
takes ExoZen down too.

On a new server, the first start prints a one-time setup link to the log.
