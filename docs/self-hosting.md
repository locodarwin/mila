# Self-hosting Mila

Mila is one program with everything in it: the app, the server and its database. By default it keeps its data in SQLite, a single file, so a whole instance is one folder. This guide gets one running in about five minutes and covers what to do afterward: email, backups, upgrades.

## What you need

- **A machine to run it.** Anything that runs Docker or Podman with Compose, such as a small VPS, a home server or a NAS. Mila needs very little: about 50 MB of memory when idle, and room for your files.
- **A domain or subdomain** for it, such as `mila.example.com`. Mila needs one of its own: it cannot live under a path like `example.com/mila`. Passkeys, the way Mila prefers you sign in, also need a name and HTTPS, not a bare IP address.

  The desktop app needs none of this when it keeps your work on its own computer: that mode has no server, no account and no sign-in. Connected to a server, it signs in through that server, so the server still needs its own domain and HTTPS.
- **Email, optionally.** Mila sends sign-in links, invitations, reminders and the daily digest by email through any SMTP service. Without one, it writes sign-in links to its log, which is enough to try it out.

## Trying it in a minute

To see Mila before setting it up, run it with Docker or Podman on your own computer:

```sh
docker run --rm -p 127.0.0.1:8080:8080 ghcr.io/locodarwin/mila:latest
```

It prints a setup link: open it, make an account, and look around at <http://localhost:8080>. Nothing is kept: stopping it with Ctrl+C deletes everything, so do not start real work there.

## Option 1: a machine of its own

Caddy comes along and gets the HTTPS certificate. Ports 80 and 443 must be free and open to the internet, and the domain must point at the machine.

1. Copy `deploy/compose.yaml`, `deploy/Caddyfile` and `deploy/.env.example` into a folder on the machine, and rename `.env.example` to `.env`.
2. In `.env`, set `MILA_DOMAIN` to your domain. Leave the rest for now.
3. Start it:

   ```sh
   docker compose up -d
   ```

4. Open the setup link from Mila's log (see [The first account](#the-first-account)).

`compose.yaml` puts Mila and Caddy on a network of their own, `172.30.80.0/24`, with Caddy at `172.30.80.200`, the one address Mila believes about where visitors come from. Other containers on the network get addresses from `172.30.80.0/25` only, so none can take Caddy's. Should the network clash with one already on the machine, set `MILA_SUBNET`, `MILA_IP_RANGE` and `MILA_CADDY_ADDRESS` in `.env`, with Caddy's address inside the subnet and outside the range.

Editing Word and Excel files in the browser is optional and off by default; to add an editor, see [Compose with Caddy](#compose-with-caddy-option-1).

## Option 2: behind a proxy you already run

If the machine already runs Nginx Proxy Manager, Traefik, nginx or a Caddy of its own, Mila goes behind it and brings no Caddy.

1. Copy `deploy/compose.proxy.yaml` and `deploy/.env.example` into a folder, and rename `.env.example` to `.env`.
2. In `.env`, set `MILA_DOMAIN`.
3. Start it:

   ```sh
   docker compose -f compose.proxy.yaml up -d
   ```

   Mila now answers on `127.0.0.1:8080`, on this machine only. `MILA_BIND` and `MILA_PORT` in `.env` change that, for a proxy that runs elsewhere. If you change `MILA_BIND`, set `MILA_TRUSTED_PROXIES` too (below).

4. Point the proxy at it:
   - Forward the domain to `http://127.0.0.1:8080` (or wherever `MILA_BIND` and `MILA_PORT` put it).
   - Turn WebSockets on. Mila keeps every open app up to date over one, at `/api/v1/sync/ws`.
   - Let request bodies through up to 256 MB, the largest import. Attachments are up to 25 MB. A file uploaded to Files can be as large as you let through: with no limit set in Settings, Admin, Files, the proxy's is the one that holds.
   - Pass `X-Forwarded-For`, as proxies do by default.

5. Open the setup link from Mila's log (see [The first account](#the-first-account)).

Mila believes `X-Forwarded-For` only from the addresses in `MILA_TRUSTED_PROXIES`. That is how it knows each visitor's address for its sign-in limits and the security log. If Mila's log says a request came through a proxy that `MILA_TRUSTED_PROXIES` does not name, add the address it gives to `MILA_TRUSTED_PROXIES` in `.env` and start Mila again. Until then, every visitor counts as one, so one of them could use up the sign-in limit for all.

`compose.proxy.yaml` puts Mila on a network of its own, `172.30.80.0/24` (`MILA_SUBNET` and `MILA_GATEWAY` change it), and trusts only its gateway, `172.30.80.1`, which is this machine: a proxy running here works as it is, and so does anything else running here, so give the machine to nobody you would not trust to say where visitors come from. A proxy in a container has an address of its own; name that instead.

That trust is safe only while `MILA_BIND` keeps Mila on `127.0.0.1`. Under a rootless engine (Podman, or rootless Docker), every request through the published port reaches Mila from one address of the engine's own, the network's gateway or Mila's own address on that network, whichever machine it came from. With `MILA_BIND` opened to the network, that one address is every visitor: if Mila believes it, or the address its log names, anyone could tell Mila they are someone else, to get around the sign-in limits or put a false address in the security log. So whenever you change `MILA_BIND`, also set `MILA_TRUSTED_PROXIES` in `.env`: to your proxy's own address if Mila sees it (with Docker run as root, the log names it), or, under a rootless engine, to nothing, a line `MILA_TRUSTED_PROXIES=` on its own, to believe no one. Then every visitor shares one sign-in limit; to have each counted apart, keep `MILA_BIND` at `127.0.0.1` and run the proxy on this machine, or put the proxy in a container on Mila's network and name its address.

Editing Word and Excel files in the browser is optional and off by default; to add an editor, with the proxy sites it needs, see [Your own proxy](#your-own-proxy-option-2).

## Option 3: the program on its own

Mila is also one file you can run without containers, getting its own HTTPS certificate or behind a reverse proxy.

Every release lists its files' checksums in `SHA256SUMS`, which catches a broken download. Each release also carries GitHub's attestation, `mila.intoto.jsonl`, that Mila's release workflow built its files on GitHub's own machines from the release's tag, which nobody can make for a file built anywhere else. With `gh` 2.49 or later, check any file you downloaded against the release you meant to download (here v3.0.0; use the release's own tag), with no sign-in:

```sh
gh attestation verify <file> --bundle mila.intoto.jsonl --repo locodarwin/mila \
  --signer-workflow locodarwin/mila/.github/workflows/desktop.yml \
  --source-ref refs/tags/v3.0.0 --deny-self-hosted-runners
```

Keep all four checks: `--repo` alone accepts a file attested by any workflow of the repository, from any branch or tag. The install script checks the program this way by itself when `gh` is installed. Releases cannot be changed once published, and `gh release verify-asset v3.0.0 <file> --repo locodarwin/mila` checks that a file is one the release was published with.

### With the install script

On Linux with systemd (Debian, Ubuntu, Fedora, Raspberry Pi OS and most others, on amd64 or arm64), `install.sh` from the release does it all: it downloads the program for the machine and checks it against `SHA256SUMS`, makes the `mila` user, installs the program and the systemd unit, asks for the domain and whether Mila gets its own certificate or runs behind a proxy, starts Mila and prints the link that makes the first account.

1. Download the script and the release's attestation, check the script, and read it before running it: it runs as root. Use the latest release's tag in place of v3.0.0 (the releases page shows it).

   ```sh
   curl -fsSLO https://github.com/locodarwin/mila/releases/download/v3.0.0/install.sh
   curl -fsSLO https://github.com/locodarwin/mila/releases/download/v3.0.0/mila.intoto.jsonl
   gh attestation verify install.sh --bundle mila.intoto.jsonl --repo locodarwin/mila \
     --signer-workflow locodarwin/mila/.github/workflows/desktop.yml \
     --source-ref refs/tags/v3.0.0 --deny-self-hosted-runners
   less install.sh
   ```

   Without `gh`, nothing shows where the script came from but GitHub's address; read all of it. The script itself checks the program it downloads by its checksum, and with `gh` by its attestation too, against the latest release's tag, or the one `--version` names. It never replaces Mila with an older release unless `--version` names that release.
2. Run it:

   ```sh
   sudo sh install.sh
   ```

   On a computer without the internet, download `SHA256SUMS`, the `mila_<version>_linux_<arch>.tar.gz` for it and `mila.intoto.jsonl` into a folder, and run `sudo sh install.sh --from <folder> --version v3.0.0`.

   It asks for the domain, then whether Mila should get its own HTTPS certificate (the domain must point at the machine, with ports 80 and 443 open) or run behind a proxy you have, on `127.0.0.1:8080` as in option 2. `--help` lists its options; with `--domain`, `--proxy` and `--yes` it asks nothing.
3. Open the link it prints.

It also asks whether Word and Excel files are edited in the browser, none by default; see [The install script](#the-install-script-option-3).

The answers go in `/etc/mila/mila.toml`, with any other settings you add (each is the setting's name in lower case without `MILA_`, so `MILA_SMTP_URL` is `smtp_url`). Only root and Mila can read that file, so passwords belong there; apply a change with `sudo systemctl restart mila`. The data is in `/var/lib/mila`. Behind a proxy on the same computer, the script also trusts that proxy alone to say who is asking, so each visitor has a sign-in limit of their own. To upgrade, run the script again: it replaces the program and the unit, keeps the settings and the data, and restarts Mila, which backs up the database before changing it. `sudo sh install.sh --uninstall` removes Mila and keeps the data and `/etc/mila/mila.toml`; installing again uses that file as it is, and stops first if it says otherwise than Mila's own HTTPS needs (another address, or a proxy to trust). `--uninstall --purge` deletes them too.

### On a Raspberry Pi

A Raspberry Pi 4, 5, 400 or 500 runs Mila well, with the install script above or the `.deb`. It needs the 64-bit Raspberry Pi OS (Lite is enough), since Mila is built for arm64 only, and 2 GB of memory or more. It was tried on a Raspberry Pi 400 with the 64-bit Raspberry Pi OS (Debian 13) and Mila 2.11.0, set up for the home network; say if a step differs on yours.

1. Use a USB drive or SSD for the system rather than the SD card if you can. Mila writes its database often, and SD cards wear out; the data is in `/var/lib/mila`.
2. Download and check `install.sh` as above, on the Pi itself, and run it there. On a Pi without the internet, download the files on another computer and copy them over:

   ```sh
   gh release download v3.0.0 --repo locodarwin/mila --pattern install.sh --pattern SHA256SUMS --pattern 'mila_*_linux_arm64.tar.gz' --pattern mila.intoto.jsonl
   scp install.sh SHA256SUMS mila_*_linux_arm64.tar.gz mila.intoto.jsonl pi@raspberrypi.local:
   ```

   Use the Pi's address in place of `raspberrypi.local` if your computer doesn't find `.local` names. Then, on the Pi, `sudo sh install.sh --from . --version v3.0.0`. On a home network any domain will do when it asks, such as the Pi's own name; step 3 sets the address people use.
3. Choose how it is reached.
   - **With its own certificate,** when the domain points at your home and the router forwards ports 80 and 443 to the Pi: answer yes to the certificate, and nothing more is needed.
   - **Otherwise,** answer that it runs behind a proxy, then let Mila listen on the network instead of only on the Pi itself. After the install script, that address is the service's own setting, which wins over `mila.toml`: run `sudo systemctl edit mila` and add these lines. (After the `.deb`, set `listen = "0.0.0.0:8080"` in `/etc/mila/mila.toml` instead.)

     ```ini
     [Service]
     Environment=MILA_LISTEN=0.0.0.0:8080
     ```

     Then change the settings in `/etc/mila/mila.toml` for how people reach it, and apply them with `sudo systemctl restart mila`:
     - **Behind a proxy you already run elsewhere,** such as on a NAS: trust the proxy's address, as `trusted_proxies = "192.168.1.50"`, and point the proxy at `http://<the Pi's address>:8080`, with WebSockets on.
     - **On your home network only:** take out `trusted_proxies`, and set `base_url = "http://<the Pi's address>:8080"`. Only email links and authenticator app codes sign in there, since passkeys need a domain and HTTPS. Until you set up [email](#email), Mila writes its emails, sign-in links among them, to its log: `sudo journalctl -u mila`.
4. Optionally, edit Word and Excel files in the browser with WordCraft and GridCraft, on a second port: see [A Raspberry Pi](#a-raspberry-pi).

### With a package

Each release has a `.deb` (Debian, Ubuntu, Raspberry Pi OS) and an `.rpm` (Fedora, RHEL, openSUSE) for amd64 and arm64. They come from the release, not from an apt or dnf repository, so an upgrade is the next release's package, installed the same way.

1. Download the one for the machine, and check it:

   ```sh
   gh release download v3.0.0 --repo locodarwin/mila --pattern 'mila_*_amd64.deb' --pattern SHA256SUMS --pattern mila.intoto.jsonl
   sha256sum --ignore-missing -c SHA256SUMS
   gh attestation verify mila_*_amd64.deb --bundle mila.intoto.jsonl --repo locodarwin/mila \
     --signer-workflow locodarwin/mila/.github/workflows/desktop.yml \
     --source-ref refs/tags/v3.0.0 --deny-self-hosted-runners
   ```

2. Install it: `sudo apt install ./mila_*_amd64.deb`, or `sudo dnf install ./mila-*.x86_64.rpm`. It makes the `mila` user and installs the program as `/usr/bin/mila`, the systemd unit, and the settings in `/etc/mila/mila.toml`. It does not start Mila yet.
3. In `/etc/mila/mila.toml`, set `base_url` to your domain. Mila listens on `127.0.0.1:8080` for a proxy, as in option 2. For Mila's own HTTPS instead, the file's comments say what to change, and which drop-in to add.
4. Start it, and find the first account's link in its log:

   ```sh
   sudo systemctl enable --now mila
   journalctl -u mila
   ```

An upgrade keeps the settings file as you left it and restarts Mila. Removing the package stops Mila and keeps its data in `/var/lib/mila`, and the user.

For editing Word and Excel files in the browser, uncomment the editor's lines at the end of `/etc/mila/mila.toml` (`editor`, with `office_origin` or `collabora_url`; see [Editing Word and Excel files](#editing-word-and-excel-files-optional)), and restart Mila.

### By hand

1. Download it from the release: `mila_<version>_linux_amd64.tar.gz` (or `linux_arm64`, for a Raspberry Pi or another ARM machine), with `SHA256SUMS` and `mila.intoto.jsonl` beside it. The `gh` tool downloads them and checks the file:

   ```sh
   gh release download v3.0.0 --repo locodarwin/mila --pattern 'mila_*_linux_amd64.tar.gz' --pattern SHA256SUMS --pattern mila.intoto.jsonl
   sha256sum --ignore-missing -c SHA256SUMS
   gh attestation verify mila_*_linux_amd64.tar.gz --bundle mila.intoto.jsonl --repo locodarwin/mila \
     --signer-workflow locodarwin/mila/.github/workflows/desktop.yml \
     --source-ref refs/tags/v3.0.0 --deny-self-hosted-runners
   tar -xzf mila_*_linux_amd64.tar.gz
   ```

   Each holds the program, `mila`, the systemd unit, `mila.service`, and its drop-in for Mila's own HTTPS, `mila-https.conf`. There is a zip for Windows too, and tar files for macOS, which are untested. To build it yourself instead, `make build` makes `bin/mila`, with Go 1.26 and Node 24.
2. Install it with the systemd unit. Its comments give the commands. Its `Environment=` lines hold the settings, or a drop-in in `/etc/systemd/system/mila.service.d/` does, which an upgrade leaves alone; but systemd shows those lines to anyone on the computer (`systemctl show mila`), so put passwords (`MILA_SMTP_URL`, `MILA_IMAP_URL`, `MILA_DATABASE_URL`) in a TOML file only root and Mila can read instead, and name it in the unit: `Environment=MILA_CONFIG=/etc/mila/mila.toml`, with the file owned by `root:mila` and mode 640. The unit keeps the data directory to the `mila` user alone, since it holds everything, webhook secrets among it, and limits what the program may do on the computer. If you installed an earlier unit, copy this one over it and run `sudo systemctl daemon-reload && sudo systemctl restart mila`; Mila makes a database other users could read readable by its owner only as it starts.
3. Point your proxy at `127.0.0.1:8080` as in option 2, and set `MILA_TRUSTED_PROXIES` to the proxy's address. Or, with no proxy, let Mila do its own HTTPS, below.

### Mila's own HTTPS

With `MILA_TLS_DOMAIN` set, Mila gets a certificate for that domain from Let's Encrypt, renews it before it runs out, and serves HTTPS itself, so it needs no proxy. It answers on port 443, and on port 80 it answers Let's Encrypt's checks and sends everyone else to the HTTPS address. The domain must point at the machine, with both ports open to the internet. The certificate is kept in `certs` in the data directory.

The install script sets this up when you say yes to Mila's own certificate. By hand, the download holds a drop-in for the systemd unit, `mila-https.conf` (or `deploy/mila-https.conf`). Its comments give the commands: it goes in `/etc/systemd/system/mila.service.d/`, with your domain and email in it. It lets Mila bind ports below 1024 and nothing more.

Mila says in its log once the certificate is ready, or why it is not: most often the domain does not point here yet, or a firewall closes port 80 or 443. It tries again on the next visit. Let's Encrypt allows only a few certificates for one domain a week, so while trying things out, `MILA_TLS_CA=https://acme-staging-v02.api.letsencrypt.org/directory` uses its staging service, whose certificates browsers do not trust; delete `certs` in the data directory before going back.

## Option 4: a NAS

Mila runs in the container app of a NAS, with its data in a folder of the NAS's, using `deploy/nas/compose.yaml`. The NAS's own reverse proxy, where it has one, gives it a domain and HTTPS; without one, Mila answers on port 8080 on your network, where only email links and authenticator app codes sign in, since passkeys need a domain and HTTPS. UGREEN's steps were followed on a UGREEN NAS (UGOS Pro) in November 2026; the others are written from each NAS's own documentation and have not been tried on it yet, so say if a step differs.

Behind a reverse proxy, Mila needs to know the proxy's address, as in option 2, to tell visitors apart for its sign-in limits and the security log. The NAS files trust no one until told, since every container on the NAS, and on some networks other computers too, would otherwise be believed. Once the proxy works, open Mila through it once; Mila's log then says "a request came through a proxy that MILA_TRUSTED_PROXIES does not name", with the address after `proxy=`. Set `MILA_TRUSTED_PROXIES` to that address and start Mila again. Until then nothing breaks, but everyone coming through the proxy shares one sign-in limit. If the proxy's address ever changes, the log says so again.

Editing Word and Excel files in the browser is optional and off by default; each NAS's steps below end with how to add an editor, and [A NAS](#a-nas-option-4) has the rest.

### Synology (DSM 7.2, Container Manager)

1. In File Station, make a folder for Mila's data, such as `docker/mila` (`/volume1/docker/mila`).
2. Let the image's user own it. Mila runs as user 65532, which DSM's permissions cannot name, so once, by SSH: `sudo chown 65532:65532 /volume1/docker/mila`. Without SSH, a scheduled task in Control Panel, Task Scheduler, run once as root, does the same.
3. In Container Manager, Project, Create: name it `mila`, set its path to the folder above, and paste `deploy/nas/compose.yaml`. Set `MILA_BASE_URL`, and the volume's path if it differs.
4. For a domain with HTTPS: in Control Panel, Login Portal, Advanced, Reverse Proxy, send `https://mila.example.com` to `http://localhost:8080`, and under Custom Header add WebSocket. Control Panel, Security, Certificate gets the certificate from Let's Encrypt. In the compose file, publish the port as `"127.0.0.1:8080:8080"`, so Mila is reached only through the proxy.
5. The setup link is in the project's log, under the container's Log tab.
6. Behind the reverse proxy, open Mila through it once and set `MILA_TRUSTED_PROXIES` to the address the log gives, as above, then build the project again.

To edit Word and Excel files in the browser, uncomment the editor's lines in the compose text ([A NAS](#a-nas-option-4)) and build the project again; for Collabora, make a second project, `collabora`, from `deploy/nas/compose.collabora.yaml`. Behind the reverse proxy, add a rule for the editor's name as in step 4: to `http://localhost:8080` for WordCraft and GridCraft, or `http://localhost:9980`, with WebSocket, for Collabora.

### TrueNAS SCALE (24.10 or later)

1. Make a dataset for Mila's data, such as `tank/apps/mila`, with the Apps permissions preset, which lets TrueNAS's apps user (568) write to it.
2. In Apps, Discover Apps, Install via YAML: name it `mila` and paste `deploy/nas/compose.yaml`, with `user: "568:568"` uncommented, `MILA_BASE_URL` set, and the volume pointing at the dataset (`/mnt/tank/apps/mila:/data`).
3. TrueNAS has no reverse proxy of its own: for a domain with HTTPS, put one in front (such as Nginx Proxy Manager from its apps), as in option 2.
4. The setup link is in the app's logs.
5. Behind the reverse proxy, open Mila through it once and set `MILA_TRUSTED_PROXIES` to the address the log gives, as above, then update the app.

To edit Word and Excel files in the browser, edit the app's YAML to uncomment the editor's lines ([A NAS](#a-nas-option-4)) and update the app; for Collabora, install a second app, `collabora`, from `deploy/nas/compose.collabora.yaml` the same way. Your proxy gets the editor's name as in option 2.

### Unraid (6.12 or later)

`deploy/unraid/mila.xml` is a template for Unraid's Docker page. Until Mila is in Community Applications, copy it to `/boot/config/plugins/dockerMan/templates-user/my-mila.xml` on the flash drive, then in Docker, Add Container, choose the template `mila`.

1. Set the address (`MILA_BASE_URL`), and the email server if you have one. The data goes in `/mnt/user/appdata/mila`.
2. Apply. The template runs Mila as Unraid's `nobody:users` (99:100), who own appdata, so the New Permissions tool leaves it working.
3. For a domain with HTTPS, a reverse proxy container such as SWAG or Nginx Proxy Manager goes in front, as in option 2.
4. The setup link is in the container's log.
5. Behind the reverse proxy, open Mila through it once and put the address the log gives in the template's Trusted proxies, as above, then apply.

To edit Word and Excel files in the browser with WordCraft and GridCraft, edit the container and add a Port (container port 8081, host port 8081) and three Variables, `MILA_EDITOR` `wordcraft`, `MILA_OFFICE_ORIGIN` `http://<the server's address>:8081` and `MILA_OFFICE_LISTEN` `:8081`, then choose Install in Settings, Admin, Editing. For Collabora, add the `collabora/code` image from Community Applications or Add Container, with port 9980 and the variables `aliasgroup1` and `extra_params` as in `deploy/nas/compose.collabora.yaml`, and give Mila `MILA_EDITOR` `collabora` and `MILA_COLLABORA_URL`. [A NAS](#a-nas-option-4) has the rest.

### UGREEN (UGOS Pro, the Docker app)

This follows the usual way of running apps on a UGREEN NAS: each app is a Project in the Docker app, its compose file kept in `docker/compose/<app>` and its data in `docker/appdata/<app>`, with Nginx Proxy Manager in front on a shared Docker network named `proxy`, holding the certificate. If you don't run a proxy yet, leave out the network changes in step 3 and Mila answers on port 8080 on your network.

1. In File Manager, make the folders `docker/compose/mila` and `docker/appdata/mila` (`/volume1/docker/...`; check the `docker` shared folder's path if your pool is elsewhere). The Docker app won't make a missing folder for you: Deploy fails with "NAS path not found".
2. Find who owns `appdata/mila`: by SSH, `ls -lnd` followed by the folder's full path (from step 1) gives the user and group as numbers, such as `1000 10`. Mila runs as that user, set in step 3, so it can write its data.
3. In the Docker app, Project, Create: name it `mila`, set its path to `/volume1/docker/compose/mila`, and paste `deploy/nas/compose.yaml`, with these changes:
   - `user: "1000:10"` uncommented, with the owner from step 2;
   - the volume as `/volume1/docker/appdata/mila:/data`;
   - `MILA_BASE_URL` as the address people will use, such as `https://mila.example.com`;
   - behind Nginx Proxy Manager, `container_name: mila` under the service, the `ports` lines taken out, and the shared network added:

   ```yaml
       networks: [proxy]

   networks:
     proxy:
       external: true
   ```

   Behind Nginx Proxy Manager, you can set `MILA_TRUSTED_PROXIES` now rather than in step 6: by SSH, `sudo docker inspect -f '{{(index .NetworkSettings.Networks "proxy").IPAddress}}' npm` gives its address on `proxy` (use your proxy container's name if it isn't `npm`).

   Deploy, then check the same compose text is in `docker/compose/mila`, with the rest of your compose files, and save it there if the Docker app didn't.
4. In Nginx Proxy Manager, Hosts, Proxy Hosts, Add Proxy Host:
   - Details: Domain Names `mila.example.com`; Scheme `http`; Forward Hostname `mila`; Forward Port `8080`; Block Common Exploits on; **Websockets Support on**, since Mila keeps every open page in step through a WebSocket.
   - SSL: your certificate, such as a wildcard for the domain; Force SSL and HTTP/2 Support on. HSTS can stay off: Mila sends its own.
   - Advanced: `client_max_body_size 260m;`, so a workspace import of up to 256 MB gets through. Files uploaded to Files get through up to the same size; raise it if you want larger ones.
5. The setup link is in the project's log: the Docker app, Project, `mila`, the container's log.
6. If you didn't set `MILA_TRUSTED_PROXIES` in step 3, open Mila through `https://mila.example.com` once. The log then names Nginx Proxy Manager's address on the `proxy` network (`proxy=172.20.0.2`, say): set `MILA_TRUSTED_PROXIES` to it in the compose text, as above, and deploy again. Without published ports, Mila is reached only over that network. Should Nginx Proxy Manager be made again and get another address, the log names the new one.

To edit Word and Excel files in the browser, uncomment the editor's lines in the compose text ([A NAS](#a-nas-option-4)) and deploy again. Behind Nginx Proxy Manager, give the editors a second name, such as `office.mila.example.com`, as a proxy host like Mila's (Forward Hostname `mila`, port `8080`). For Collabora, make a second project, `collabora`, from `deploy/nas/compose.collabora.yaml`, with `networks: [proxy]` as in step 3 and its `ports` taken out, and a proxy host for its name to `collabora` on port `9980` with Websockets Support on.

For use only at home and over a private network such as Tailscale, an internal name such as `mila.int.example.com` works the same way, as long as the certificate covers it and your own DNS answers for it: passkeys need the domain and HTTPS, not a public address. If your router forwards a port to Nginx Proxy Manager for some other app, anyone who sends Mila's name to your public address reaches Mila too, even with no public record for the name; an access list keeps it home-only. In Nginx Proxy Manager, Access Lists, add one that allows your network (such as `192.168.1.0/24`) and your tailnet (`100.64.0.0/10`), and choose it in the proxy host's Details; Nginx Proxy Manager denies everyone else. Settings, Security, Recent activity then shows your own addresses, never a Docker one, when the proxy is trusted. Everything Mila keeps, its nightly backups included, is in `appdata/mila`: back that folder up with the NAS.

## The first account

On its first start, Mila prints a one-time link that creates the first account, which is the instance's admin. Find it in the log:

```sh
docker compose logs mila | grep -o 'https://[^"]*/setup?token=[^"]*'
```

Open it, give your name and email address, and add a passkey when Mila offers. If the link is lost, start Mila again: until someone has used one, every start prints a new link.

Sign-up is by invitation only. Invite people from Settings, People.

If you are ever locked out, the server can make you a sign-in link or an admin:

```sh
docker compose exec mila mila user login-link you@example.com
docker compose exec mila mila user make-admin you@example.com
```

(For option 3, run `mila user login-link ...` with the same settings as the service.)

Someone who lost their second step (the phone with their authenticator app, and their recovery codes) can't finish a sign-in by email link, the link above included. An admin can reset it from Settings, Admin, Sign-in. If the admins themselves are the ones locked out, reset it at the server:

```sh
docker compose exec mila mila user reset-second-step you@example.com
docker compose exec mila mila user reset-second-step you@example.com --remove-passkeys
```

That takes away their authenticator apps, security keys and recovery codes. Until they set up a new second step or add a passkey, an email link alone signs them in, even where a passkey stood for the second step, and lets them set up a new one or remove an old passkey without a passkey sign-in first. Settings, Admin, Sign-in's Reset has the same choice, Remove their passkeys too. Their passkeys stay and still sign in on their own; add `--remove-passkeys` when the lost device held one, and those go too. It works with Mila running, goes in their security log, and emails them. If this Mila requires a second step, their days to set one up begin again from the reset, and the email link works without a second step for those days; otherwise for 14 days. After that their passkeys count as a second step again.

## Signing in with your organization

Mila can let people sign in with your organization's OpenID Connect provider: Okta, Microsoft Entra ID, Google Workspace, Authentik or any other. An admin sets it up in Settings, Admin, Sign-in, with nothing to add to `.env` unless the provider is on your own network (below). A sign-in this way never asks for Mila's second step: the provider's own sign-in policy stands for it.

Who can sign in: existing people at these domains. The organization's domains (at least one, an Admin setting beside the issuer) say who it is for. Someone on this Mila with an address there signs in with the button, found by the verified email address the provider gives and held to the account at the provider it is linked to (below); someone there who isn't on this Mila yet is told to ask for an invitation; any other address is refused and told to use the email link. While it is on, for addresses at its domains:

- the email link, passkeys and authenticator app codes are refused, with a message pointing to the button;
- an invitation makes the account and then sends the person to the button;
- an address can't be changed into or out of the domains in the app, by the person or an admin;
- when it is turned on, or its domains change, the sessions they had from an email link or a passkey end, and they sign in with the button next time;
- a session from the button lasts at most 7 days from that sign-in, however it is used, and a desktop app signed in through it ends with it, so someone turned off at the provider loses Mila within a week;
- an email link asked for before it was turned on, or a second step begun before, no longer signs them in;
- their API tokens keep working, since agents use them: when someone leaves, remove their tokens in Mila, or remove them from Mila.

Everyone else (guests, people with an address elsewhere) keeps the email link, passkeys and authenticator app codes. Trying and saving the settings, the second step rule, resetting someone's second step and unlinking someone (below) need a sign-in from the last 10 minutes; turning it off doesn't. Every admin is emailed when it is turned on or off, when its issuer, client ID or domains change, and when the second step rule changes.

The address only finds the account. An account's first sign-in with the button links it to the account at the provider that signed in (the ID token's `sub`, the provider's own name for the person, under that issuer and client ID), and from then on only that account signs in to it, whatever address the provider gives. So someone who can change their own address at the provider (some providers allow it, and some claim mappings still call the new address verified), or who is given a leaver's address, doesn't get the account; nor does one account at the provider sign in to two here. A refused sign-in is told to ask an admin, without anything about the account it is linked to, and goes in the account's security log and the server's log, which says why. Nothing else ties an account to the provider, so the first sign-in is trusted as it comes: accounts from before this are linked at their next sign-in with the button, and a new account at its first. A try links nothing.

To let another account at the provider in (the person's account there was made anew, or their address has passed to someone who should have this account), an admin chooses Unlink beside them under People's second steps in Settings, Admin, Sign-in. Their next sign-in with the button links it again, so make sure the right person signs in first. It goes in both people's security logs. It leaves the account's sessions as they are: for an address passed on to someone new, Sign out everywhere on Settings, Admin ends the ones the person before had. An admin refused this way themselves can be unlinked at the server, with the server running:

```sh
docker compose exec mila mila user unlink-organization <email>
```

Links belong to the issuer and client ID they were made under, since some providers (Microsoft Entra ID among them) give each app its own subjects. Saving a new issuer or client ID, which needs a recent sign-in and a try, starts afresh: each account is linked again at its next sign-in, so until then, as on the first day, whoever the provider signs in first with an address gets its account. The old links are kept, and hold again if that issuer and client ID come back. Deleting an account removes its links.

Mila reaches the provider over HTTPS from the server, for its discovery document, its keys and to finish each sign-in; the provider never needs to reach Mila. By default the provider must be on the public internet: since an admin of Mila need not be the person running its server, Mila refuses an issuer, keys or token endpoint inside the server's own network (checked on the address each connection opens to, following no redirects), as it does webhooks. For a provider on your own network, such as a self-hosted Keycloak or Authentik, set `MILA_OIDC_ALLOW_PRIVATE=on`; Try signing in names the setting when it is what's missing. If settings already saved point at a provider inside the network while the setting is off (as after upgrading to a Mila that refuses them), the organization's sign-in isn't enforced meanwhile, so nobody is locked out: the sign-in page has no button, people at the domains sign in with the email link or a passkey, and the log at start and Settings, Admin, Sign-in say why. Mila decides this only from the settings themselves and as it checks them, when it starts and when they are saved: an issuer inside the network by its name or written-out address, or one Mila's own check refuses as it reaches it then. A provider that is down or answers an error never does it. Nor does a refusal as someone signs in: if the provider's name leads inside the network then, that sign-in fails, the log says why, and every admin is emailed (once an hour at most), but the organization's sign-in stays enforced, so a name server's answer, perhaps someone else's doing, can't turn it off. If the provider really is inside the network now, restart Mila or save the settings again: people at the domains then sign in the other ways until the setting is on. Each sign-in is the authorization code flow with PKCE, a state and a nonce, and Mila checks the ID token's issuer, audience, expiry and signature against the provider's published keys.

1. At the provider, make a web app (a confidential client) that signs in with OpenID Connect, with the authorization code grant. Give it Mila's sign-in address as its redirect address: `https://mila.example.com/auth/oidc/callback`, which Settings, Admin, Sign-in shows with a Copy button. Ask for the scopes `openid`, `email` and `profile`, and let the people who will use Mila use the app.
2. In Settings, Admin, Sign-in, choose the provider and enter the issuer, the client ID and the client secret. Change the button's words if you like, and under Email addresses at, enter your organization's domains, separated by commas.
3. Choose Try signing in. A new tab runs the whole sign-in without saving and says whom the provider signed in. Then choose Save, which asks for a try of those settings (provider, issuer, client ID, secret and domains) that worked within the hour, and if your own address is at one of the domains, a try as yourself.

Mila sends the client secret only to a token endpoint on the issuer's host or over HTTPS. A saved secret is kept for the issuer and client ID it was saved with: change either and type the secret again.

| Provider | Issuer | What to know |
| --- | --- | --- |
| Okta | `https://<your-org>.okta.com` (or a custom authorization server's, such as `https://<your-org>.okta.com/oauth2/default`) | Applications, Create App Integration, OIDC, Web Application. Put the sign-in address under Sign-in redirect URIs, and assign the app to the people or groups who use Mila. Okta's own sign-in policy (its multifactor rules) decides what people go through. |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant ID>/v2.0` | App registrations, New registration, a Web redirect URI. Make a client secret under Certificates and secrets. Entra ID sends no `email_verified`: under Token configuration, add the optional claims `email` and `xms_edov` to the ID token, or Mila won't trust the address. |
| Google Workspace | `https://accounts.google.com` | In Google Cloud, APIs and Services, Credentials, make an OAuth client ID of type Web application with the sign-in address as an authorized redirect URI, and make the consent screen Internal so only your Workspace's accounts can use it. Mila also wants the ID token's `hd` (the Workspace's domain) to be one of the domains entered. |
| Authentik | The provider's OpenID Configuration Issuer, such as `https://authentik.example.com/application/o/mila/` (with its slash) | Make an OAuth2/OpenID Provider, Confidential, with the sign-in address as a redirect URI, and an application for it. If Mila says an address isn't verified, make the `email` scope mapping say `email_verified` is true for the addresses you trust. |

Mila keeps the client secret in its database sealed with `secret.key` in the data directory, as it does a Microsoft mailbox's sign-in, and never shows it again. Restored on another server without that key (and started with `MILA_FORGET_SEALED`, see [Backups](#backups)), the settings stay, the sign-in stops, and Settings, Admin, Sign-in asks for the secret again.

If the provider stops working, or a setting keeps everyone out, turn it off at the server. Everyone, admins included, gets the email link back, and the settings stay for when it is fixed:

```sh
docker compose exec mila mila oidc off
docker compose exec mila mila oidc status
```

(For option 3, run them with the same settings as the service.) While it is on, a sign-in link for an address at the organization's domains, `mila user login-link`'s included, is refused when opened: turn it off first.

## Email

An admin can set up the server Mila sends email through, and email to task's mailbox, in Settings, Admin, Email, with nothing to restart: see [Email servers in Settings](#email-servers-in-settings). The settings below are the server's own, a default that shows there as Server settings until an admin chooses another profile. To set them here instead, set two lines in `.env`, then run `docker compose up -d` again:

```sh
MILA_SMTP_URL=smtp://user:password@smtp.example.com:587
MILA_MAIL_FROM=Mila <mila@example.com>
```

- `smtp://` upgrades the connection with STARTTLS, usually on port 587; `smtps://` is TLS from the start, usually on port 465. A server that offers no STARTTLS is refused, since someone on the way could have taken it out of the answer, unless it is on this computer or the URL ends `?tls=none` (a relay on a network you trust). Characters such as `@`, `:` or `/` in the user name or password must be percent-encoded.
- The sender address must be on a domain your email service lets you send from, which usually means adding its DKIM and return-path records to your DNS.
- With Postmark, the server's API token is both the user name and the password: `smtp://<token>:<token>@smtp.postmarkapp.com:587`.

To check it, use Settings, Notifications, Send a test email.

## Email to task

People can forward an email to a private address and have it become a task. For that, Mila reads a mailbox you give it over IMAP, about once a minute, so nothing needs to reach Mila from outside. Set two lines in `.env`, then run `docker compose up -d` again:

```sh
MILA_IMAP_URL=imaps://user:password@imap.example.com:993/INBOX
MILA_INBOUND_ADDRESS=mila+{token}@example.com
```

Without them, Settings, Email to task says the server has no mailbox, and everything else works as usual. To see how it's going, look at Settings, Admin.

**The address.** `MILA_INBOUND_ADDRESS` is what each person's address looks like, with `{token}` standing for its private part. It must be an address that delivers to the mailbox in `MILA_IMAP_URL`. There are two ways to do that, and any mail provider that does either will work:

- **Plus addresses:** `mila+{token}@example.com`, for a mailbox `mila@example.com` whose provider delivers `mila+anything@` to it. Most do. Send yourself a test first, since a few use another character instead, in which case write that one.
- **A catch-all domain:** `{token}@in.example.com`, for a domain or subdomain that delivers everything to one mailbox.

**The mailbox.** `imaps://` is TLS from the start, usually on port 993; `imap://` upgrades with STARTTLS, usually on port 143. Characters such as `@` in the user name or password must be percent-encoded (`%40`), as in `MILA_SMTP_URL`. The path names the folder, `INBOX` if left out. Mila signs in with a password, so:

| Your mail is with | What to know |
| --- | --- |
| Your own server (Dovecot and the like) | Works with an ordinary password. With a certificate no authority signed, add `?verify=off`. On the same machine with no TLS at all, add `?tls=none`; Mila refuses that for any other host. |
| Fastmail, iCloud, Yahoo, Gmail | These generally ask for an app password rather than your own, made in the provider's account settings. Check their instructions, and that IMAP is on. |
| Proton | Reached through Proton Mail Bridge, which offers IMAP on your own machine, with a certificate of its own: `imap://user:password@127.0.0.1:1143/INBOX?verify=off`. |
| Microsoft (Outlook.com, Microsoft 365) | These take no password over IMAP: Mila signs in through Microsoft instead. See [A Microsoft mailbox](#a-microsoft-mailbox) below. |

**Forged mail.** Mila takes mail only from the person or someone they named, and turns away what the receiving mail server found forged. It reads that in the header `Authentication-Results`, so use a mail server that writes one and takes out any that a sender put in. Without it, only the address itself, which nobody else should know, guards the tasks.

### A Microsoft mailbox

Outlook.com, Hotmail and Microsoft 365 take no password over IMAP, so Mila signs in to them through Microsoft, with an app you register once in Microsoft Entra. It asks only to read and delete mail over IMAP, and to stay signed in; nothing else of the account. But that reaches every mailbox the account you sign in as can open, not only Mila's: sign in as the mailbox's own account. A 365 shared mailbox works too, such as `tasks@contoso.com`, made in the Exchange admin center (Recipients, Mailboxes, Add a shared mailbox). A shared mailbox cannot sign in itself: sign in as an account with full access to it and to nothing else. Settings, Admin warns when the account you signed in as is not the mailbox's own. Mila keeps the sign-in in its database, sealed with a key in the data directory, `secret.key`: a backup of the database alone can't use it, but a copy of the whole data directory can, so keep such copies as you would the mailbox's password.

1. Sign in to [Microsoft Entra](https://entra.microsoft.com) as an admin of your 365 organization (for Outlook.com, with any Microsoft account), and register the app: Applications, App registrations, New registration. Name it Mila. For a 365 mailbox, choose accounts in this organizational directory only; for Outlook.com, personal Microsoft accounts. Leave the redirect address empty.
2. In the app's Authentication, turn on Allow public client flows: Mila signs in with a code, and keeps no secret.
3. In its API permissions, add Microsoft Graph's delegated permissions `IMAP.AccessAsUser.All` and `offline_access`, and for a 365 organization, grant admin consent.
4. For a 365 mailbox, check that IMAP is on for it: in the Exchange admin center, Recipients, Mailboxes, choose the mailbox, then Manage email apps.
5. Set Mila's settings, with the mailbox's address in `MILA_IMAP_URL` and no password, and the two IDs from the app's Overview:

   ```sh
   MILA_IMAP_URL=imaps://tasks%40contoso.com@outlook.office365.com:993/INBOX
   MILA_INBOUND_ADDRESS=tasks+{token}@contoso.com
   MILA_IMAP_AUTH=microsoft
   MILA_MICROSOFT_CLIENT_ID=<Application (client) ID>
   MILA_MICROSOFT_TENANT=<Directory (tenant) ID>
   ```

   For Outlook.com, `MILA_MICROSOFT_TENANT=consumers`. Outlook.com and 365 deliver plus addresses, so `+{token}` needs nothing more.
6. Restart Mila, then in Settings, Admin, choose Connect a Microsoft mailbox. Open the address it shows (microsoft.com/devicelogin) on any device, enter the code, and sign in as the mailbox's account. Microsoft then says you have signed in to the app by its name on your device, and Settings, Admin shows the mailbox as Connected, with the account it is signed in as. Or, at the server, `mila mailbox connect` prints the code and waits.

Mila keeps the sign-in Microsoft hands back in its database, sealed and never shown again; `mila mailbox disconnect`, or Disconnect on Settings, Admin, forgets it, and removing Mila from the account's apps at Microsoft ends it there. If Microsoft stops taking it (the password changed, an admin revoked it, or it went unused for months), email to task pauses, Settings, Admin says so with Connect again, and each instance admin gets one email. Mail waits in the mailbox meanwhile, and is read once someone signs in again. If Mila can't open the sign-in (a database restored on another server without the data directory's `secret.key` and started with `MILA_FORGET_SEALED`, a key file it may not read, or Mila run with another data directory), email to task pauses and Settings, Admin says so, with the reason. Putting the key back where Mila can read it starts it again at the next check, with no new sign-in; or choose Connect again. Run `mila mailbox connect` and `mila config check` as the server's user (`sudo -u mila ...`): run as root, `mila mailbox connect` refuses rather than make a key the server couldn't read. `mila config check` changes nothing, even when the sign-in fails. These steps were tried against a Microsoft 365 organization with a shared mailbox (2026-11-13); Outlook.com has not been tried yet.

A mailbox of its own is best. If it shares one with other mail, Mila reads the headers of everything to find its own addresses, and downloads the rest of a message only if it is addressed to someone there from a sender they listed. It changes nothing: it leaves all of it where it is, and marks none of it read. A folder of its own, filled by a filter in your mail provider, keeps the rest out of its sight.

When a mailbox is first set, Mila starts from the newest mail, so what is already there stays out of it. It remembers how far it has read, so mail that arrives while Mila is stopped is read when it starts again. Sign-in failures slow its checks down, up to one every half hour, so that a wrong password doesn't get an account locked.

Mail stays in the mailbox unless you set `MILA_IMAP_AFTER=delete`, which deletes what was addressed to Mila once dealt with, and nothing else. A server that can't delete one message alone keeps it, and says so in the log.

## Email servers in Settings

Settings, Admin, Email keeps profiles of email servers: sending ones (an SMTP server, for sign-in links, invitations and notifications) and receiving ones (an IMAP mailbox for email to task, signed in with a password or through Microsoft). One of each kind is in use, and choosing another takes effect at once, with no restart: email under way finishes through the server it began on, and the mailbox reader stops and starts on the new one. With no receiving profile in use, email to task is off.

The server's own settings (`MILA_SMTP_URL` and `MILA_MAIL_FROM`; `MILA_IMAP_URL` and the rest of email to task's) show there as a read-only profile, Server settings, in use until an admin chooses another; choosing it again goes back to it. With none set and no sending profile in use, email goes to the log as before.

- Passwords and Microsoft sign-ins are kept in the database sealed with `secret.key` in the data directory, as the organization sign-in's secret is, and never shown again. A saved password goes only to the host and user name it was saved with. Restored on another server without that key (and started with `MILA_FORGET_SEALED`), a profile in use can't open its password: Mila uses the server's own settings meanwhile, Settings, Admin, Email says why, and entering the password again fixes it.
- Security is STARTTLS, TLS or none. None is for a relay on a network you trust, as `?tls=none` is, and Mila sends a password that way only to a server on the same computer; a mailbox without TLS must be on the same computer.
- Check signs in without sending or reading anything, and Send a test emails the admin through a sending profile.
- Export saves one profile or all of them as a JSON file without any password or sign-in; Import adds a file's profiles beside the ones there, never over them, each needing its password (or a Microsoft sign-in, which uses `MILA_MICROSOFT_CLIENT_ID` unless the profile names its own app) before it can be used.
- Every change needs a sign-in from the last 10 minutes and goes in the admin's security log. API tokens can't reach any of it, and the desktop app's own mode has no Email tab.
- `mila config check` tries the server's own settings only, not the profiles; use Check on each profile for those.

Profiles are kept in the database, so backups and `mila migrate-db` take them along.

## Editing Word and Excel files (optional)

Mila shows Word and Excel files by itself, and needs nothing more for people to change them in Word and Excel on their own computers: they check a file out, download it, and check it in with the new version (see [Files checked out](#files-checked-out)). To let them edit in the browser too, each save a new version of the file, choose one editor for the whole server with `MILA_EDITOR`:

| `MILA_EDITOR` | What it is | Choose it when |
|---|---|---|
| `none` (the default) | No editor in the browser. | People edit on their own computers, or you'd rather add nothing. |
| `wordcraft` | [WordCraft](https://github.com/storytold/wordcraft) for Word and [GridCraft](https://github.com/storytold/gridcraft) for Excel, open-source editors that run in the browser, served by Mila from its data directory. | You want something light, with nothing else to run. One person edits a file at a time. The editors are young (version 0.20): expect files they don't draw or save quite as Word and Excel do. |
| `collabora` | A [Collabora Online](https://www.collaboraonline.com/) server you run beside Mila, such as its free CODE image. | Several people edit the same file at once, and you can give Collabora a server of its own (2 to 4 GB of memory; not a Raspberry Pi). It is mature, and heavier. |

Without `MILA_EDITOR`, Mila works the choice out from the editors' own settings: `MILA_OFFICE_ORIGIN` alone means `wordcraft`, and `MILA_COLLABORA_URL` alone means `collabora`. Both set without `MILA_EDITOR` stops Mila at start with an error saying so. With `MILA_EDITOR` set, the other editor's settings are ignored, and the log says so once. One editor per server keeps a file from passing between the two, which save it differently.

Settings, Admin, Editing shows which editor is on and the setting that chose it, and the line to change it. With WordCraft, it shows the versions installed against the ones this Mila pins, installs or updates them, and checks that their address answers. With Collabora, Test fetches its discovery and reports its version, whether it publishes a proof key, and whether it has called Mila back yet. The setting itself stays in the environment, like every other; change it and restart Mila. Taking an editor away is setting `none`, restarting, and deleting its files or container. Versions made by an editor are ordinary versions, and stay.

### Turning one on

Each way of running Mila has its own few steps. Nothing else changes, and taking the editor away again is the same steps undone.

#### Compose with Caddy (option 1)

The editor's name goes in `.env`, and the `Caddyfile` takes it from there: Caddy gets its certificate and sends it on, with nothing to edit by hand.

- **WordCraft and GridCraft:** point a second name at the machine, as you did Mila's, and set it in `.env` as `MILA_OFFICE_DOMAIN=office.mila.example.com`. Run `docker compose up -d`, then choose Install in Settings, Admin, Editing.
- **Collabora:** point a name of its own at the machine, and set in `.env`:

  ```sh
  MILA_COLLABORA_DOMAIN=collabora.mila.example.com
  COMPOSE_PROFILES=collabora
  ```

  Run `docker compose up -d`. The `collabora` profile starts Collabora's CODE image beside Mila, set from `.env`: only this Mila may use it (`aliasgroup1`) and show it in its pages (`frame_ancestors`), and Caddy holds the certificate (`ssl.termination`). Mila and Collabora call each other through Caddy on the compose network. Collabora's first start downloads its image, over 1 GB. `COMPOSE_PROFILES` lets a plain `docker compose up -d` start it; `docker compose --profile collabora up -d` does the same without it (with Postgres too, `COMPOSE_PROFILES=postgres,collabora`).

For a proof key (see [Collabora Online](#collabora-online) below), make one in a folder `collabora` beside the compose file, readable by the image's user, then uncomment the two `volumes` lines under `collabora` in the compose file and run `docker compose up -d` again (with `compose.proxy.yaml` too):

```sh
mkdir -p collabora
docker run --rm -v "$PWD/collabora:/out:Z" docker.io/library/alpine:3 sh -c \
  'apk add -q --no-cache openssl && openssl genrsa -traditional -out /out/proof_key 3072 && chown 1001 /out/proof_key && chmod 400 /out/proof_key'
```

#### Your own proxy (option 2)

`compose.proxy.yaml` takes the same lines in `.env`, `MILA_OFFICE_DOMAIN`, or `MILA_COLLABORA_DOMAIN` with `COMPOSE_PROFILES=collabora`. Collabora then answers on `127.0.0.1:9980` (`MILA_BIND` and `COLLABORA_PORT` change that), and your proxy gets a site for each name:

- the editors' name goes to Mila, where Mila's own does, with the `Host` header passed on, since that is how Mila tells the two apart;
- Collabora's name goes to Collabora, with WebSockets on, since each open document keeps one.

With Caddy:

```
office.mila.example.com {
	reverse_proxy 127.0.0.1:8080
}

collabora.mila.example.com {
	reverse_proxy 127.0.0.1:9980
}
```

With nginx, beside Mila's own `server` block, and with the same certificate lines:

```nginx
server {
    listen 443 ssl;
    server_name office.mila.example.com;
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}

server {
    listen 443 ssl;
    server_name collabora.mila.example.com;
    client_max_body_size 0;
    location / {
        proxy_pass http://127.0.0.1:9980;
        proxy_set_header Host $host;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 36000s;
    }
}
```

With Traefik, in its file provider, using the certificate resolver Mila's router uses (Traefik passes `Host` on and carries WebSockets by itself):

```yaml
http:
  routers:
    mila-office:
      rule: Host(`office.mila.example.com`)
      service: mila
      tls:
        certResolver: letsencrypt
    collabora:
      rule: Host(`collabora.mila.example.com`)
      service: collabora
      tls:
        certResolver: letsencrypt
  services:
    mila:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8080
    collabora:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:9980
```

Without a second name, the proxy can give the editors a second port instead: set `MILA_OFFICE_ORIGIN=https://mila.example.com:8443` in `.env`, and have the proxy answer Mila's name on that port too, sending it to Mila with the port kept in `Host` (nginx: `listen 8443 ssl;` and `proxy_set_header Host $http_host;`, since `$host` drops the port).

#### The install script (option 3)

`install.sh` asks "Word and Excel editing in the browser: none, WordCraft and GridCraft, or Collabora?", none by default, and writes the answers in `/etc/mila/mila.toml`:

- **WordCraft and GridCraft:** it asks for a second name or a second port, then installs them as Mila's user. With Mila's own HTTPS, a second name, which gets its certificate too; behind a proxy, a name or port your proxy sends to Mila, as in option 2; on plain HTTP, a port Mila listens on itself. If the install fails (no way out to GitHub, say), choose Install in Settings, Admin, Editing later.
- **Collabora:** it needs Podman or Docker. It asks for Collabora's address, then sets it up as a systemd service, `mila-collabora` (a Quadlet file in `/etc/containers/systemd` for Podman, or a unit running `docker run`), with a proof key it makes in `/etc/mila/collabora`. Or it prints the one command to run it yourself. Behind a proxy, point Collabora's name at `127.0.0.1:9980`, WebSockets on, as in option 2. With Mila's own HTTPS there is no proxy to give Collabora a certificate, so install Mila behind a proxy instead.

Without questions: `--editor none|wordcraft|collabora`, with `--office-domain <name>` or `--office-port <port>` for WordCraft, and `--collabora-url <address>`, `--collabora-image <image>` and `--collabora-print` (the command, not the service) for Collabora. On an upgrade, the script changes the editor only when given `--editor`, so running it again with those options turns one on, changes it, or, with `--editor none`, turns it off. `--from` a folder that also holds `wordcraft-web-*.zip` and `gridcraft-web-*.zip` installs the editors from there.

#### A Raspberry Pi

WordCraft and GridCraft, on a second port. Once the Pi is set up for your home network (step 3 of [On a Raspberry Pi](#on-a-raspberry-pi), with `base_url = "http://<the Pi's address>:8080"`), run the install script again, as for an upgrade, with:

```sh
sudo sh install.sh --from . --version v3.0.0 --editor wordcraft --office-port 8081
```

It serves them on `http://<the Pi's address>:8081`, installs them, and restarts Mila. Open port 8081 as you did 8080. The editors are files the browser runs, so the Pi only serves them.

Collabora isn't offered on a Pi: it needs 2 to 4 GB of memory for itself, more than a Pi has to spare beside Mila, and its arm64 image is slow there. Run it on another machine and give Mila its address, or use WordCraft and GridCraft.

#### A NAS (option 4)

- **WordCraft and GridCraft:** in `deploy/nas/compose.yaml`, uncomment the `"8081:8081"` port and the three `MILA_EDITOR`, `MILA_OFFICE_ORIGIN` and `MILA_OFFICE_LISTEN` lines, with the NAS's address in `MILA_OFFICE_ORIGIN`, and deploy again. Behind the NAS's reverse proxy, give the editors a second name instead, sent to port 8080 like Mila's, and leave the port and `MILA_OFFICE_LISTEN` out. Then choose Install in Settings, Admin, Editing: no shell needed.
- **Collabora:** `deploy/nas/compose.collabora.yaml` runs it on port 9980, as a project of its own or added to Mila's. Set its two lines to Mila's address, then uncomment `MILA_EDITOR` and `MILA_COLLABORA_URL` in Mila's compose file, with Collabora's address. Behind the NAS's reverse proxy, Collabora's name goes to port 9980 with WebSockets on. It needs 2 to 4 GB of memory for itself.

#### A Collabora image of your own

An image built from Collabora's source (with your own name in it, say) takes the place of CODE: `COLLABORA_IMAGE=registry.example.com/office:26.04` in `.env` for both compose files, `--collabora-image` for the install script, or the `image` line in `compose.collabora.yaml`. `COLLABORA_EXTRA_PARAMS` in `.env` adds settings after the ones the compose files make, such as `--o:user_interface.brandProductName=Office` for the name it shows. Pull or build the new image when you choose; nothing in Mila changes with it.

### WordCraft and GridCraft

The editors run on an address of their own, never Mila's, so nothing they run can reach Mila's pages, its data in the browser or its sign-in. Mila frames a small relay page there, and passes the file in and each save out through it.

1. **Choose the editors' address.** Best is a second name for the same machine, such as `office.mila.example.com`, pointed at it in DNS like Mila's. On a home network without names, a second port on Mila's address works too, such as `http://192.168.1.37:8081` beside `http://192.168.1.37:8080`. It is the same scheme as Mila's: `https://` beside an `https://` Mila.
2. **Set the editor and its address,** and restart Mila:
   - A second name: `MILA_EDITOR=wordcraft` and `MILA_OFFICE_ORIGIN=https://office.mila.example.com`. Mila answers that name on the same port with the editors alone: no app, no API, no cookies. Point the name at Mila as you did Mila's. With Caddy, add a site beside Mila's:

     ```
     office.mila.example.com {
     	encode zstd gzip
     	reverse_proxy mila:8080
     }
     ```

     With the compose files, `MILA_OFFICE_DOMAIN` in `.env` does both (see [Turning one on](#turning-one-on)). Any proxy must pass the `Host` header on, as Caddy does (nginx: `proxy_set_header Host $host;`), since that is how Mila tells the two apart. With Mila's own HTTPS (`MILA_TLS_DOMAIN`), it gets the certificate for this name too.
   - A second port: `MILA_EDITOR=wordcraft`, `MILA_OFFICE_ORIGIN=http://192.168.1.37:8081` and `MILA_OFFICE_LISTEN=:8081`. Mila listens there too and serves only the editors on it. Open that port in the firewall as you did Mila's.
3. **Install the editors:** Install in Settings, Admin, Editing, which serves them as soon as it's done. Or, at the server, as the user Mila runs as and with its settings, so they land in its data directory, and restart Mila after:

   ```sh
   docker compose exec mila mila office install     # with Docker
   sudo -u mila env $(systemctl show mila -p Environment --value) mila office install   # with systemd
   ```

   Either way, Mila downloads the pinned releases from GitHub and checks each against the sha256 Mila pins and the release's `SHA256SUMS.txt`, then keeps them in `office` in the data directory: about 97 MB, each large file compressed twice (gzip for every browser, and brotli, a third smaller, for browsers over HTTPS). Without a connection on the server, download `wordcraft-web-0.21.0.zip` and `gridcraft-web-0.20.0.zip` from the editors' releases into a folder and run `mila office install --from <folder>`; they are checked the same way. They are not in Mila's program or image, and a Mila upgrade never downloads them by itself. A new Mila may pin newer releases: Settings, Admin, Editing and `mila office status` say so, and Update (or `mila office install` again) installs them.

A Word or Excel file open in Files then has Edit, for whoever may change it. The editors' files load the first time each is used, about 42 MB for Word and 14 MB for Excel, and the browser keeps them after that.

Editing goes through check-outs: Edit checks the file out to the person first, each Save is a new version made by them while they keep it, and Done checks it in. While someone has a file checked out, by Edit or by Check out and download, nobody else gets Edit on it, and their uploads wait. Closing the tab without Done leaves the file checked out, and its holder is reminded after three days; opening it again carries on, and a workspace owner or admin can release it.

The editors draw with WebGPU, or WebGL2 where there is none. On plain HTTP away from `localhost`, browsers give a page neither WebGPU nor the clipboard, so the editors fall back to WebGL2, and copying and pasting with other apps may not work in them. HTTPS gives both, and Settings, Admin, Editing warns when the editors are on plain HTTP.

A second port shares Mila's cookies, since browsers send cookies to every port of an address. Mila's side never trusts a request from the editors' address, and the editors' side never reads a cookie, but a second name keeps them apart in the browser too, and is the better choice when Mila is on the internet.

### Collabora Online

The compose files and the install script set Collabora up for you ([Turning one on](#turning-one-on)); this is what they do, for running it any other way. Set `MILA_EDITOR=collabora` and `MILA_COLLABORA_URL` to the Collabora server's address alone, with no path, as both people's browsers and Mila reach it (`http://` is fine on a home network). Files then has Edit on `.docx`, `.doc`, `.odt`, `.xlsx`, `.xls` and `.ods` files, which opens Collabora inside Mila. Several people can edit at once, and every save becomes a new version of the file. Collabora's saves on a timer fold into one recent version, so a long session doesn't leave dozens; saves people make themselves, and the save as the last person closes it, always stay.

Collabora calls Mila back at `MILA_BASE_URL`, so that address must reach Mila from the Collabora server too. Tell Collabora which Mila may use it, and that Mila may frame it:

```sh
docker run -d --name collabora -p 9980:9980 \
  -e "aliasgroup1=https://mila.example.com:443" \
  -e "extra_params=--o:ssl.enable=false --o:ssl.termination=true --o:net.frame_ancestors=https://mila.example.com" \
  collabora/code
```

Use `--o:ssl.termination=false` when Collabora is reached over plain http. Test in Settings, Admin, Editing can't see Collabora's allowed hosts; once someone has opened a file, it says whether Collabora has called Mila back, which it does only when `aliasgroup1` lets it.

Each editor session gets an access token that lasts 10 hours at most and ends when the person signs out; Mila checks the person's access again on every call, so someone who loses access to a file can no longer read or save it. When Collabora has a proof key, its discovery publishes it, and Mila then refuses any call to `/wopi/` not signed with it, so a token that leaks is no use to anyone but Collabora. The `collabora/code` image has none until you give it one: make it with `ssh-keygen -t rsa -N "" -m PEM -f proof_key` and mount it read-only at `/etc/coolwsd/proof_key`, readable by the container's user. Without one, Mila relies on the token alone.

Collabora sends that token in the address of each call to `/wopi/`, as WOPI requires. Mila never logs it, but a reverse proxy in front of Mila may log whole addresses: leave the query string out of its access log for `/wopi/`, or leave `/wopi/` out of the log.

Editing in Collabora needs no check-out, since everyone with the file open edits it together. The two go together this way:

- A file someone has checked out to change on their computer opens read only in Collabora, for them too, until it's checked in, and Mila refuses any save of it from Collabora (`409`). The copy on their computer is the one being changed.
- A file open in Collabora by someone who may save can't be checked out while it's open there, since the check-out would refuse their saves. Mila knows from the access tokens it gave: the app tells it every minute while the editor is open and again when it closes, and Collabora's own calls count too. An editor not heard from for five minutes (a browser that crashed, say) counts as closed. This is kept in Mila's memory: after a restart, editors still open count again within a minute.

## Settings

Each setting is an environment variable, a flag of the same name to `mila serve`, or a line in a TOML file named by `MILA_CONFIG` or `--config`. Flags win over the environment, which wins over the file. `mila config check` prints the settings in effect, with secrets hidden, and connects to the database. Then it tries what else must work, without changing anything: it signs in to the email server as sending would, and sends nothing; signs in to email to task's mailbox and opens it to read only; and asks `MILA_BASE_URL` for Mila's health, to see that the address reaches this Mila and not another, or a proxy with nothing behind it. Run it with the same settings as the server, while the server runs, which for a systemd install is the unit's: `sudo -u mila env $(systemctl show mila -p Environment --value) mila config check`. It ends with OK, or with the problems to fix. Settings, Admin lists what is not set up yet: email, HTTPS, a domain for passkeys, nightly backups, and a Microsoft mailbox Mila is not signed in to.

| Environment | Flag | Default | |
|---|---|---|---|
| `MILA_BASE_URL` | `--base-url` | `http://localhost:8080` | The address people use, a domain or subdomain. The compose files set it from `MILA_DOMAIN`. |
| `MILA_LISTEN` | `--listen` | `127.0.0.1:8080` | Where the server listens: this computer alone by default. The image listens on `:8080` inside its container. |
| `MILA_DATA_DIR` | `--data-dir` | `data` (`/data` in the image) | The database, attachments, pictures, exports and backups. |
| `MILA_DATABASE_URL` | `--database-url` | SQLite in the data directory | `sqlite:///path/to/mila.db` or `postgres://user:password@host/mila`. |
| `MILA_SMTP_URL` | `--smtp-url` | none: email goes to the log | See [Email](#email). `file:///some/dir` writes each email to a file instead. |
| `MILA_MAIL_FROM` | `--mail-from` | `mila@` the base URL's host | The sender of Mila's email. |
| `MILA_IMAP_URL` | `--imap-url` | none: email to task is off | The mailbox it reads. See [Email to task](#email-to-task). `file:///some/dir` reads `.eml` files from a folder instead, and deletes them, for trying it out. |
| `MILA_INBOUND_ADDRESS` | `--inbound-address` | none | What a person's address looks like, with `{token}` in it. Set both this and `MILA_IMAP_URL`, or neither. |
| `MILA_IMAP_POLL` | `--imap-poll` | `60` | How often to check the mailbox, in seconds. |
| `MILA_IMAP_AFTER` | `--imap-after` | `keep` | What becomes of mail addressed to Mila once dealt with: `keep` or `delete`. |
| `MILA_IMAP_AUTH` | `--imap-auth` | `password` | How Mila signs in to the mailbox: the password in `MILA_IMAP_URL`, or `microsoft`, through Microsoft. See [A Microsoft mailbox](#a-microsoft-mailbox). |
| `MILA_MICROSOFT_CLIENT_ID` | `--microsoft-client-id` | none | With `microsoft`, the Application (client) ID of the app registered in Microsoft Entra. |
| `MILA_MICROSOFT_TENANT` | `--microsoft-tenant` | `common` | With `microsoft`, the Directory (tenant) ID of a 365 organization, or `consumers` for Outlook.com. |
| `MILA_TLS_DOMAIN` | `--tls-domain` | none: HTTPS is a proxy's | The domain Mila gets its own HTTPS certificate for. See [Mila's own HTTPS](#milas-own-https). With it set, `MILA_BASE_URL` is `https://` and the domain, and `MILA_LISTEN` is not used. |
| `MILA_TLS_EMAIL` | `--tls-email` | none | An address Let's Encrypt writes to about the certificate, such as when renewing it keeps failing. |
| `MILA_TLS_CA` | `--tls-ca` | Let's Encrypt | The ACME directory certificates come from. |
| `MILA_TLS_LISTEN` | `--tls-listen` | `:443` | Where HTTPS is served, with `MILA_TLS_DOMAIN` set. |
| `MILA_TLS_HTTP_LISTEN` | `--tls-http-listen` | `:80` | Where plain HTTP answers the certificate's checks and sends people to HTTPS. Let's Encrypt checks port 80, so change it only behind a forward to it. |
| `MILA_EDITOR` | `--editor` | `none`, unless one of the next settings is set | The in-browser editor for Word and Excel files: `none`, `wordcraft` or `collabora`. See [Editing Word and Excel files](#editing-word-and-excel-files-optional). Not in the desktop app. |
| `MILA_OFFICE_ORIGIN` | `--office-origin` | none | With `wordcraft`, the address WordCraft and GridCraft are served on, another name or port than Mila's, such as `https://office.mila.example.com`. |
| `MILA_OFFICE_LISTEN` | `--office-listen` | none | A second address to listen on that serves only WordCraft and GridCraft, for a `MILA_OFFICE_ORIGIN` on a port of its own, such as `:8081`. |
| `MILA_COLLABORA_URL` | `--collabora-url` | none | With `collabora`, the Collabora Online server, such as `https://office.example.com`, as both browsers and Mila reach it. |
| `MILA_UPDATE_CHECK` | `--update-check` | `on` | Ask GitHub once a day whether a newer Mila is out, for Settings, Admin, sending nothing else. Always off in the desktop app. |
| `MILA_TRUSTED_PROXIES` | `--trusted-proxies` | none (`compose.yaml` sets Caddy's address, `172.30.80.200`, and `compose.proxy.yaml` its network's gateway, `172.30.80.1`, unless `.env` sets it, even to nothing) | Comma-separated addresses or networks, such as `172.18.0.5` or `10.0.0.0/24`, whose `X-Forwarded-For` Mila believes. An address alone is that one machine. |
| `MILA_SIGN_IN_RATE` | `--sign-in-rate` | `10` | Sign-in attempts a minute from one address, after a burst of twice as many. |
| `MILA_INVITE_RATE` | `--invite-rate` | `2` | Invitations a person may send an hour, after a burst of ten times as many (at least 20). |
| `MILA_WEBHOOK_ALLOW_PRIVATE` | `--webhook-allow-private` | `off` | `on` lets webhooks reach addresses inside this server's own network, and plain http. Off, one can only reach the public internet, so nobody who can add a webhook can use it to probe what sits beside Mila. |
| `MILA_OIDC_ALLOW_PRIVATE` | `--oidc-allow-private` | `off` | `on` lets [signing in with your organization](#signing-in-with-your-organization) reach a provider inside this server's own network, such as a self-hosted Keycloak or Authentik. Off, the provider's issuer, keys and token endpoint must be on the public internet, so an admin of Mila can't use the provider's settings to make the server send requests to what sits beside it. |
| `MILA_FORGET_SEALED` | `--forget-sealed` | `off` | `on` starts Mila even though `secret.key` doesn't open the secrets sealed in its database, giving them up (see [Backups](#backups)). For one start after losing the key; turn it off again. Off, Mila refuses to start rather than make a new key and seal more with it. |
| `MILA_IMAGE_LINK_ALLOW` | `--image-link-allow` | (empty) | Addresses inside this server's own network, as `IP:port` separated by commas, that an image put in a page by its link may still be fetched from, such as a NAS at `192.168.1.10:443`. Every member and guest of every workspace can then have Mila fetch any path on an allowed address, so name only one that serves nothing private. It is reached only by an address that names it, never by a redirect from another site. Otherwise Mila fetches only from web sites on the internet, on ports 80 and 443, and never from its own addresses. |
| `MILA_OAUTH` | `--oauth` | `off` | `on` lets apps that sign in by OAuth, such as hosted assistants, connect to the agents' MCP endpoint at `/api/v1/mcp` once a person says yes in Mila. Off, agents use API tokens only, and the tokens apps were given stop working. See [the guide for agents](agents.md). |
| `MILA_IMPORT_MAX_MB` | `--import-max-mb` | `256` | The largest JSON export an import takes, in megabytes. |
| `MILA_BACKUP` | `--backup` | `on` | The nightly backup of the database, `on` or `off`. |
| `MILA_BACKUP_DIR` | `--backup-dir` | `backups` in the data directory | Where backups go. |
| `MILA_BACKUP_HOUR` | `--backup-hour` | `3` | The hour, UTC, of the nightly backup. |
| `MILA_LOG_FORMAT` | `--log-format` | `json` | `json` or `text`. |
| `MILA_LOG_LEVEL` | `--log-level` | `info` | `debug`, `info`, `warn` or `error`. |

## Backups

Every night, and just before an upgrade changes the database, Mila copies its database into `backups` in the data directory. It keeps the newest of each of the last 7 days, 4 weeks and 6 months. Each backup is one SQLite file, whichever database Mila runs on. Settings, Admin shows the last one, and the instance's admins get an email if one fails.

Three things the backups do not cover:

- **Another machine.** The backups sit beside the database, so a failed disk takes both. Copy them elsewhere.
- **Files.** Attachments and people's pictures live in the data directory's `attachments` folder, not in the database.
- **The key.** `secret.key` in the data directory seals what Mila keeps in the database that would let someone act as it: the sign-in to a Microsoft mailbox and email servers' passwords, the keys of people's authenticator apps, the organization sign-in's client secret, webhook secrets, email-to-task addresses, and web push's keys (Mila's own and each browser's). Keep it with your backups. Mila won't start with a `secret.key` that doesn't open what its database holds (a database restored without its key, a data directory mounted in the wrong place, or another data directory pointed at the same Postgres): it says so and changes nothing, so put the right key back. If the key is lost for good, start Mila once with `MILA_FORGET_SEALED=on` to give those secrets up, then turn it off again. From then on each of them stops until it is made again: the mailbox needs connecting again; codes from authenticator apps no longer work, so people sign in with a recovery code or a passkey and add their app again, or an admin resets their second step; webhooks send nothing, and each delivery's log says so, until someone makes a new secret; email-to-task addresses still take mail but can't be shown, until their owners make new ones; and Mila makes itself a new push key, which forgets every browser's subscription, so a browser gets no pushes until Mila is opened in it again, when it subscribes afresh.

So copy the whole data directory off the machine now and then. With Docker:

```sh
docker run --rm -v mila_mila-data:/data:ro -v "$PWD":/out alpine \
  tar czf /out/mila-data-$(date +%F).tgz -C /data .
```

(`mila_mila-data` is the volume's name when the folder holding `compose.yaml` is called `mila`; `docker volume ls` lists it.)

The commands, run beside a running Mila:

```sh
docker compose exec mila mila backup now
docker compose exec mila mila backup list
```

To restore one, stop Mila first. The database as it is gets backed up before it is replaced, and every device loads its copy afresh, keeping edits it had not sent.

```sh
docker compose stop mila
docker compose run --rm mila restore <file from backup list>
docker compose start mila
```

## Files checked out

People can check a file in Files out while they change it on their computer, so nobody else's new version overwrites their work. There is nothing to set up. A check-out never ends by itself, so that nobody's work is overwritten without their knowing: its holder gets one reminder in Mila after three days, and a workspace's owners and admins can release it from the file. Deleting someone's account ends their check-outs. Backups, exports and imports keep check-outs as they are; a project copied to another workspace arrives with none.

With an editor in the browser, check-outs work with it: with WordCraft and GridCraft, Edit checks a file out and Done checks it in; with Collabora, a checked-out file opens read only there, and a file open there can't be checked out until it's closed. See [Editing Word and Excel files](#editing-word-and-excel-files-optional).

Apps opened before an upgrade that brought check-outs reload before they send changes again, as with any upgrade that changes what syncs, so an old app can't write a new version over someone's check-out.

## Upgrading

Settings, Admin says when a newer Mila is out, with a link to what changed. To know, Mila asks GitHub for its latest release once a day and sends nothing else; `MILA_UPDATE_CHECK=off` stops it. It never updates anything itself.

With Docker:

```sh
docker compose pull
docker compose up -d
```

A new version updates the database when it starts, after backing it up. Mila refuses to start on a database a newer version has updated, so going back means restoring the backup made just before. To choose when to upgrade, name a version in `.env`, such as `MILA_IMAGE=ghcr.io/locodarwin/mila:1.0.0`, and change it when you are ready. Open apps notice a new version and offer to reload.

The compose files name Caddy and Postgres by their exact image (`caddy:2-alpine@sha256:...`), so `docker compose pull` leaves them as they are, and an image changed upstream never arrives unseen. Newer images come with newer copies of the compose files: copy `compose.yaml` from the release you upgrade to, keeping your `.env`. Postgres stays on its major version (17) until you move its data yourself.

Installed with the install script, run it again. Installed with a package, install the new release's package. Installed by hand, replace the program and restart Mila.

## Postgres

SQLite suits Mila well, for one person or a team. To use Postgres instead, set `POSTGRES_PASSWORD` in `.env` to a long random one (`openssl rand -hex 24` makes one), set `MILA_DATABASE_URL=postgres://mila:<that password>@postgres:5432/mila?sslmode=disable`, and start with `docker compose --profile postgres up -d` (option 1's `compose.yaml` has the Postgres service). To move an existing instance across, stop Mila and copy it with `mila migrate-db --to <url>`; it works in either direction.

## Keeping it safe

- Serve Mila over HTTPS whenever people reach it from the internet. Every option above can do this, through a reverse proxy or with Mila's own certificate, and the base URL must then start with `https://`. Plain HTTP on port 8080 is only for a home network you trust.
- Set `MILA_TRUSTED_PROXIES` to your proxy's own address and nothing wider. Mila takes a trusted proxy's word for where each visitor comes from, so a wide range lets any machine in it fake that address and get around the sign-in limits.
- Keep the data directory and its backups private. The backups hold sign-in secrets. The data directory also holds `secret.key`, which unlocks Mila's sign-in to a Microsoft mailbox, the keys of people's authenticator apps, the client secret of signing in with your organization, webhook secrets, email-to-task addresses and web push's keys. A database backup on its own can't use them, but a copy of the whole data directory can, so store those copies as carefully as the mailbox's password.
- Upgrade when a new version comes out. Settings, Admin tells you when one is available; [Upgrading](#upgrading) above has the steps.
- Each person can see which devices their account is signed in on, and sign any of them out, in Settings, Security. An admin can sign someone out of every device at once from Settings, Admin.
