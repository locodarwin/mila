#!/bin/sh
# Installs Mila on Linux with systemd, upgrades it, or removes it.
#
#   sudo sh install.sh                 install, or upgrade what is installed
#   sudo sh install.sh --uninstall     remove Mila, keeping its data
#   sudo sh install.sh --uninstall --purge   remove Mila and its data
#
# Read it before running it. What it does:
#   1. Downloads the server program for this machine from Mila's latest
#      release (or --version's), with SHA256SUMS, and checks it; or takes
#      both from a folder you downloaded them to (--from, with --version).
#      From 3.0, with gh installed, it also checks GitHub's attestation that
#      Mila's release workflow built the program from that release's tag (no
#      sign-in needed); without gh, it says that only the checksum was
#      checked. It never replaces Mila with an older release unless
#      --version names that release.
#   2. Installs the program as /usr/local/bin/mila and the systemd unit as
#      /etc/systemd/system/mila.service, and makes the system user mila.
#   3. On a first install, asks for the domain, and whether Mila gets its own
#      HTTPS certificate (ports 80 and 443) or runs behind a proxy you have
#      (on 127.0.0.1:8080); the answers go in a drop-in beside the unit,
#      /etc/systemd/system/mila.service.d/, which upgrades leave alone.
#   4. Asks whether Word and Excel files are edited in the browser, and
#      with which editor (none by default). WordCraft and GridCraft are
#      downloaded into Mila's data and served by Mila on an address of their
#      own. Collabora Online runs beside Mila in Podman or Docker, as a
#      systemd service, mila-collabora, if you like.
#   5. Starts Mila and prints the link that makes the first account.
# The data, everything Mila keeps, is in /var/lib/mila.
#
# Options:
#   --domain NAME    the domain people use, such as mila.example.com
#   --email ADDRESS  for Let's Encrypt's notices about the certificate
#   --proxy          run behind a proxy you have, not with Mila's own HTTPS
#   --version vX.Y.Z install that release, not the latest, even if it is
#                    older than the Mila installed
#   --from DIR       take mila_<version>_linux_<arch>.tar.gz, SHA256SUMS and,
#                    from 3.0, mila.intoto.jsonl from DIR, for the release
#                    --version names (download them with: gh release download
#                    vX.Y.Z --repo locodarwin/mila --pattern
#                    'mila_*_linux_*.tar.gz' --pattern SHA256SUMS --pattern
#                    mila.intoto.jsonl)
#   --yes            ask nothing: --domain is then needed on a first install
#   --editor KIND    Word and Excel editing in the browser: none (the
#                    default), wordcraft (WordCraft and GridCraft) or
#                    collabora. On an upgrade, only given to change it.
#   --office-domain NAME  with wordcraft, the editors' second name for this
#                    server, such as office.mila.example.com
#   --office-port PORT    with wordcraft, a second port instead, such as 8081
#   --collabora-url URL   with collabora, its address as browsers and Mila
#                    reach it, such as https://collabora.mila.example.com
#   --collabora-image IMAGE  with collabora, the image to run, such as one
#                    built from Collabora's source; docker.io/collabora/code
#                    by default
#   --collabora-print     with collabora, print the command that runs it,
#                    rather than setting it up as a systemd service
#   --uninstall      stop and remove Mila; --purge also deletes its data and user
set -eu

REPO=locodarwin/mila
BIN=/usr/local/bin/mila
UNIT=/etc/systemd/system/mila.service
DROPINS=/etc/systemd/system/mila.service.d
DATA=/var/lib/mila
# Settings, passwords among them, readable by root and the mila group alone.
# Not in a drop-in's Environment= lines: systemd shows those to anyone.
CONF=/etc/mila/mila.toml

domain='' email='' proxy='' version='' from='' yes='' uninstall='' purge=''
editor='' office_domain='' office_port='' collabora_url='' collabora_print=''
collabora_image=docker.io/collabora/code:latest
# Collabora as a systemd service: a Quadlet file for Podman, or a unit that
# runs it with Docker; and its proof key.
QUADLET=/etc/containers/systemd/mila-collabora.container
COLLABORA_UNIT=/etc/systemd/system/mila-collabora.service
COLLABORA_DIR=/etc/mila/collabora

say() { printf '%s\n' "$*"; }
fail() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

while [ $# -gt 0 ]; do
	case $1 in
	--domain) domain=${2-}; shift ;;
	--email) email=${2-}; shift ;;
	--proxy) proxy=yes ;;
	--version) version=${2-}; shift ;;
	--from) from=${2-}; shift ;;
	--yes) yes=yes ;;
	--editor) editor=${2-}; shift ;;
	--office-domain) office_domain=${2-}; shift ;;
	--office-port) office_port=${2-}; shift ;;
	--collabora-url) collabora_url=${2-}; shift ;;
	--collabora-image) collabora_image=${2-}; shift ;;
	--collabora-print) collabora_print=yes ;;
	--uninstall) uninstall=yes ;;
	--purge) purge=yes ;;
	-h | --help)
		sed -n '/^set -eu$/q; 2,$p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*) fail "unknown option $1; --help lists them" ;;
	esac
	shift
done

[ "$(id -u)" = 0 ] || fail "run it as root, with sudo"
if ! [ -d /run/systemd/system ] || ! command -v systemctl >/dev/null; then
	fail "this computer does not run systemd; the guide has the other ways to run Mila"
fi
[ -z "$purge" ] || [ -n "$uninstall" ] || fail "--purge goes with --uninstall"
case $editor in
'' | none | wordcraft | collabora) ;;
*) fail "--editor $editor is not none, wordcraft or collabora" ;;
esac
[ -z "$office_domain" ] || [ -z "$office_port" ] || fail "--office-domain and --office-port are two ways to give the editors an address: give one"
case $office_port in
'') ;;
*[!0-9]* | 0*) fail "--office-port $office_port is not a port, such as 8081" ;;
*) [ "$office_port" -le 65535 ] || fail "--office-port $office_port is not a port, such as 8081" ;;
esac
case $collabora_image in '' | *[!A-Za-z0-9./:@_-]*) fail "--collabora-image $collabora_image is not an image name" ;; esac

# Whether there is a terminal to ask on. /dev/tty is there even without one,
# so it has to be opened to tell.
has_tty() { (: </dev/tty) 2>/dev/null; }

# Asks on the terminal, even when the script comes through a pipe.
ask() { # question default
	if [ -n "$yes" ] || ! has_tty; then
		printf '%s\n' "$2"
		return
	fi
	printf '%s ' "$1" >/dev/tty
	read -r answer </dev/tty || answer=''
	printf '%s\n' "${answer:-$2}"
}

# Whether the user mila is one an install made: a system account that cannot
# sign in. A person's own account of that name is left alone.
system_mila() {
	id mila >/dev/null 2>&1 || return 1
	uid=$(id -u mila)
	max=$(sed -n 's/^SYS_UID_MAX[[:space:]]\{1,\}\([0-9]\{1,\}\).*/\1/p' /etc/login.defs 2>/dev/null | tail -n 1)
	[ "$uid" -lt "${max:-999}" ] || [ "$uid" -eq "${max:-999}" ] || return 1
	shell=$(getent passwd mila | cut -d: -f7)
	case $shell in */nologin | */false) return 0 ;; esac
	return 1
}

# Uninstalling.

if [ -n "$uninstall" ]; then
	if [ -n "$purge" ] && [ -z "$yes" ]; then
		a=$(ask "This deletes $DATA, every task, page and file Mila holds, and its backups. Type delete to go on:" '')
		[ "$a" = delete ] || fail "nothing removed"
	fi
	systemctl disable --now mila 2>/dev/null || true
	rm -f "$UNIT" "$BIN"
	rm -rf "$DROPINS"
	# Collabora's service, if this script set it up; its image stays.
	if [ -f "$QUADLET" ] || [ -f "$COLLABORA_UNIT" ]; then
		systemctl disable --now mila-collabora 2>/dev/null || systemctl stop mila-collabora 2>/dev/null || true
		rm -f "$QUADLET" "$COLLABORA_UNIT"
		say "Collabora's service, mila-collabora, is removed too."
	fi
	systemctl daemon-reload
	if [ -n "$purge" ]; then
		rm -rf "$DATA"
		rm -f "$CONF"
		rm -rf "$COLLABORA_DIR"
		rmdir /etc/mila 2>/dev/null || true
		if system_mila; then userdel mila; else say "The user mila is not a system account, so it is kept."; fi
		say "Mila and its data are removed."
	else
		say "Mila is removed. Its data is still in $DATA, its settings in $CONF, and"
		say "the user mila is kept; installing again takes them up where they were, the"
		say "settings as they are. --uninstall --purge deletes them."
	fi
	exit 0
fi

# Downloading and checking.

case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fail "there is no Mila for $(uname -m) machines; Linux on amd64 or arm64 only" ;;
esac
command -v sha256sum >/dev/null || fail "sha256sum is needed to check the download"
command -v tar >/dev/null || fail "tar is needed to unpack the download"

# Whether a value is a version X.Y.Z, such as 3.0.0.
is_version() {
	case $1 in '' | *[!0-9.]*) return 1 ;; esac
	printf '%s\n' "$1" | grep -Eqx '(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)'
}

# Whether version $1 is older than version $2, both X.Y.Z.
older() {
	a=$1 b=$2
	for _ in 1 2 3; do
		x=${a%%.*} y=${b%%.*}
		[ "$x" -lt "$y" ] && return 0
		[ "$x" -gt "$y" ] && return 1
		a=${a#*.} b=${b#*.}
	done
	return 1
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

fetch() { # url file
	if command -v curl >/dev/null; then
		curl -fsSL --proto '=https' -o "$2" "$1"
	elif command -v wget >/dev/null; then
		wget -q --https-only -O "$2" "$1"
	else
		fail "curl or wget is needed to download Mila, or --from a folder you downloaded it to"
	fi
}

# The tag of the latest release, as GitHub says: where it sends the latest
# release's page, or with wget alone (whose kinds tell redirects differently),
# its API's answer.
latest_tag() {
	if command -v curl >/dev/null; then
		to=$(curl -sS --proto '=https' -o /dev/null -w '%{redirect_url}' "https://github.com/$REPO/releases/latest") || to=''
		case $to in
		"https://github.com/$REPO/releases/tag/"?*) printf '%s\n' "${to#"https://github.com/$REPO/releases/tag/"}" ;;
		esac
	elif command -v wget >/dev/null; then
		fetch "https://api.github.com/repos/$REPO/releases/latest" "$work/latest.json" 2>/dev/null || return 0
		# Each of , { and } becomes a line break, so each field is a line.
		# shellcheck disable=SC2020
		tr ',{}' '\n\n\n' <"$work/latest.json" |
			sed -n 's/^[[:space:]]*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)"[[:space:]]*$/\1/p' | head -n 1
	fi
}

# Which release, from what was asked for, never from the release's own files,
# which are what is being checked: --version's, or the one GitHub names as the
# latest. The program's name is then that release's, exactly.
explicit=''
if [ -n "$version" ]; then
	explicit=yes
	version=v${version#v}
	is_version "${version#v}" || fail "--version $version is not a release, such as v3.0.0"
elif [ -n "$from" ]; then
	fail "--from needs --version, the release the files in $from are from, such as --version v3.0.0"
else
	version=$(latest_tag)
	[ -n "$version" ] || fail "could not find Mila's latest release on GitHub; while the repository is private, use --from with --version"
	case $version in
	v*) is_version "${version#v}" || version='' ;;
	*) version='' ;;
	esac
	[ -n "$version" ] || fail "the latest release's tag is not a release such as v3.0.0, so nothing is installed"
fi
want=${version#v}
name=mila_${want}_linux_${arch}.tar.gz

# Attestations began with 3.0. An older release is installed only when asked
# for by name, and then with its checksum alone.
attested=yes
if older "$want" 3.0.0; then
	[ -n "$explicit" ] ||
		fail "the latest release, $version, is from before releases were attested; --version $version installs it all the same, checked by its checksum alone"
	attested=''
fi

# The Mila installed now, if any, is not replaced by an older one unless that
# is asked for. (This runs the program installed, root's own; the one
# downloaded is never run here.)
if [ -x "$BIN" ]; then
	installed=$("$BIN" version 2>/dev/null | sed -n '1s/^mila v\{0,1\}\([0-9][0-9.]*[0-9]\).*/\1/p' || true)
	if is_version "$installed" && older "$want" "$installed"; then
		[ -n "$explicit" ] ||
			fail "the latest release, $version, is older than the Mila installed, $installed, so nothing is installed; --version $version installs it all the same"
		say "Installing $version, older than the Mila installed ($installed), as asked."
	fi
fi

if [ -n "$from" ]; then
	[ -f "$from/SHA256SUMS" ] || fail "$from has no SHA256SUMS"
	cp "$from/SHA256SUMS" "$work/"
else
	base="https://github.com/$REPO/releases/download/$version"
	fetch "$base/SHA256SUMS" "$work/SHA256SUMS" ||
		fail "could not download $base/SHA256SUMS; while the repository is private, use --from with --version"
fi
grep -x "[0-9a-f]\{64\}  $(printf '%s' "$name" | sed 's/\./\\./g')" "$work/SHA256SUMS" >"$work/sum" ||
	fail "SHA256SUMS names no $name, the program of $version for linux $arch"
if [ -n "$from" ]; then
	[ -f "$from/$name" ] || fail "$from has no $name"
	cp "$from/$name" "$work/"
else
	fetch "$base/$name" "$work/$name" || fail "could not download $base/$name"
fi
(cd "$work" && sha256sum -c --status sum) ||
	fail "$name does not match its checksum in SHA256SUMS, so it is not installed"

# The checksums come from the same release as the program, so they catch a
# broken download, not a replaced release. From 3.0 each release also holds
# GitHub's attestation, signed for Mila's release workflow and the release's
# tag, which nobody can make for a program built anywhere else. gh checks it
# from the file alone, signed in or not, against the release chosen above.
BUNDLE=mila.intoto.jsonl
if [ -z "$attested" ]; then
	say "$version is from before releases were attested: only $name's checksum is"
	say "checked, not where it was built."
elif command -v gh >/dev/null && gh attestation verify --help >/dev/null 2>&1; then
	if [ -n "$from" ]; then
		[ -f "$from/$BUNDLE" ] && cp "$from/$BUNDLE" "$work/"
	else
		fetch "$base/$BUNDLE" "$work/$BUNDLE" || rm -f "$work/$BUNDLE"
	fi
	[ -f "$work/$BUNDLE" ] ||
		fail "the release has no $BUNDLE, which says where $name was built, so it is not installed${from:+ (download it into $from too)}"
	if ! GH_NO_UPDATE_NOTIFIER=1 GH_PROMPT_DISABLED=1 gh attestation verify "$work/$name" \
		--bundle "$work/$BUNDLE" --repo "$REPO" \
		--signer-workflow "$REPO/.github/workflows/desktop.yml" \
		--source-ref "refs/tags/$version" --deny-self-hosted-runners >"$work/attestation.log" 2>&1; then
		sed 's/^/  /' "$work/attestation.log" >&2
		fail "$name was not shown to be built by Mila's release workflow from $version, so it is not installed"
	fi
	say "Checked: $name was built by Mila's release workflow from $version."
else
	say "Only $name's checksum is checked, which a replaced release would pass too:"
	say "without gh 2.49 or later, nothing here shows that Mila's release workflow"
	say "built it. Install gh and run this again, or check it by hand as the guide shows."
fi
tar -xzf "$work/$name" -C "$work"
dir=$work/${name%.tar.gz}
[ -x "$dir/mila" ] && [ -f "$dir/mila.service" ] || fail "$name does not hold the program and its unit"
new=$want

# On a first install, the questions, before anything is installed.
upgrade=''
[ -f "$UNIT" ] && upgrade=yes
if [ -z "$upgrade" ]; then
	while [ -z "$domain" ]; do
		[ -z "$yes" ] || fail "--yes needs --domain on a first install"
		has_tty || fail "there is no terminal to ask on: give the domain with --domain"
		domain=$(ask "The domain people will use for Mila, such as mila.example.com:" '')
	done
	domain=$(printf '%s' "$domain" | tr '[:upper:]' '[:lower:]' | sed 's|^https\{0,1\}://||; s|/.*$||')
	case $domain in
	*[!a-z0-9.-]* | .* | *. | *..* | '') fail "$domain is not a domain name, such as mila.example.com" ;;
	*.*) ;;
	*) fail "$domain is not a domain name, such as mila.example.com" ;;
	esac
	if [ -z "$proxy" ]; then
		busy=''
		if command -v ss >/dev/null; then
			ss -Hltn 'sport = :80 or sport = :443' 2>/dev/null | grep -q . && busy=yes
		fi
		if [ -n "$busy" ]; then
			say "Something already listens on port 80 or 443, such as a proxy."
			a=$(ask "Run Mila behind it, on 127.0.0.1:8080? [Y/n]" y)
			case $a in [nN]*) ;; *) proxy=yes ;; esac
		else
			a=$(ask "Mila can get its own HTTPS certificate, if $domain points here and ports 80 and 443 are open. Do that? [Y/n]" y)
			case $a in [nN]*) proxy=yes ;; *) ;; esac
		fi
	fi
	if [ -z "$proxy" ]; then
		[ -n "$email" ] || email=$(ask "An email address for Let's Encrypt's notices about the certificate (optional):" '')
		case $email in
		'' | [!@]*@*.*) ;;
		*) fail "$email is not an email address" ;;
		esac
		case $email in *[!A-Za-z0-9.@+_-]*) fail "$email is not an email address" ;; esac
	fi
	# A settings file kept from an earlier install (--uninstall leaves it) is
	# used as it is. Mila's own HTTPS cannot start with an address other than
	# https://<the domain>, and nothing stands in front of it to trust; behind a
	# proxy, another address may be meant (the home network's), so it is said.
	if [ -f "$CONF" ]; then
		kept_url=$(sed -n 's/^[[:space:]]*base_url[[:space:]]*=[[:space:]]*//p' "$CONF" | tail -n 1 |
			sed 's/[[:space:]]*#.*$//; s/^["'"'"']//; s/["'"'"'][[:space:]]*$//')
		# As Mila reads it: the scheme and host count, a path and :443 do not.
		kept_site=$(printf '%s' "$kept_url" | tr '[:upper:]' '[:lower:]' | sed 's|^\([a-z]*://[^/]*\).*$|\1|; s|:443$||')
		kept_proxies=''
		grep -q '^[[:space:]]*trusted_proxies[[:space:]]*=' "$CONF" && kept_proxies=yes
		if [ -z "$proxy" ]; then
			wrong=''
			if [ -n "$kept_url" ] && [ "$kept_site" != "https://$domain" ]; then
				wrong="base_url is $kept_url, where Mila's own HTTPS needs https://$domain or none"
			fi
			if [ -n "$kept_proxies" ]; then
				wrong="${wrong:+$wrong, and }trusted_proxies trusts a proxy, where nothing stands in front of Mila"
			fi
			[ -z "$wrong" ] || fail "$CONF, kept from an earlier install, is used as it is: $wrong. Change or take out those lines, then run this again"
		elif [ -n "$kept_url" ] && [ "$kept_site" != "https://$domain" ]; then
			say "$CONF, kept from an earlier install, is used as it is: Mila's address stays"
			say "$kept_url, not https://$domain. Change base_url there if that is wrong."
		fi
	fi
fi

# Word and Excel editing in the browser: asked on a first install, and on an
# upgrade changed only by --editor. Mila's own address says what the
# editor's can be: https:// beside https://, and with Mila's own HTTPS, a
# name Mila gets a certificate for too.
site='' own_https=''
if [ -z "$upgrade" ]; then
	site=https://$domain
	[ -n "$proxy" ] || own_https=yes
elif [ -n "$editor" ]; then
	tls=$(sed -n 's/^Environment=MILA_TLS_DOMAIN=//p' "$DROPINS/https.conf" 2>/dev/null | tail -n 1)
	if [ -n "$tls" ]; then
		site=https://$tls own_https=yes
	elif [ -f "$CONF" ]; then
		site=$(sed -n 's/^[[:space:]]*base_url[[:space:]]*=[[:space:]]*//p' "$CONF" | tail -n 1 |
			sed 's/[[:space:]]*#.*$//; s/^["'"'"']//; s/["'"'"'][[:space:]]*$//' |
			tr '[:upper:]' '[:lower:]' | sed 's|^\([a-z]*://[^/]*\).*$|\1|')
	fi
	case $site in
	http://?* | https://?*) ;;
	*) fail "Mila's address is not in $CONF (base_url), nor is its own HTTPS set up, so the editor's address can't be worked out: set base_url there, then run this again" ;;
	esac
fi
if [ -z "$upgrade" ] && [ -z "$editor" ]; then
	a=$(ask "Word and Excel editing in the browser: none, WordCraft and GridCraft, or Collabora? [none/wordcraft/collabora]" none)
	case $a in
	[nN]*) editor=none ;;
	[wW]*) editor=wordcraft ;;
	[cC]*) editor=collabora ;;
	*) fail "$a is not none, wordcraft or collabora" ;;
	esac
fi
scheme=${site%%://*}
host=${site#*://}
site_port=''
case $host in *:*) site_port=${host##*:} host=${host%:*} ;; esac

office_origin='' office_listen=''
if [ "$editor" = wordcraft ]; then
	if [ -z "$office_domain" ] && [ -z "$office_port" ]; then
		if [ -n "$own_https" ]; then
			a=$(ask "WordCraft and GridCraft need a second name for this server, pointed here like $host, and Mila gets its certificate too. Which? [office.$host]" "office.$host")
		elif [ "$scheme" = https ]; then
			a=$(ask "WordCraft and GridCraft need an address of their own: a second name for this server, sent to Mila by your proxy like $host, or a second port on the proxy. Which name or port? [office.$host]" "office.$host")
		else
			a=$(ask "WordCraft and GridCraft need an address of their own: a second port, or a second name for this computer. Which port or name? [8081]" 8081)
		fi
		case $a in
		'' | *[!0-9]*) office_domain=$a ;;
		*) office_port=$a ;;
		esac
	fi
	if [ -n "$office_domain" ]; then
		office_domain=$(printf '%s' "$office_domain" | tr '[:upper:]' '[:lower:]' | sed 's|^https\{0,1\}://||; s|/.*$||')
		case $office_domain in
		*[!a-z0-9.-]* | .* | *. | *..* | '') fail "$office_domain is not a name, such as office.$host" ;;
		esac
		[ "$office_domain" != "$host" ] || fail "the editors' name must be another than Mila's, such as office.$host"
		office_origin=$scheme://$office_domain${site_port:+:$site_port}
	else
		case $office_port in
		'' | *[!0-9]* | 0*) fail "$office_port is not a port, such as 8081" ;;
		esac
		[ "$office_port" -le 65535 ] || fail "$office_port is not a port, such as 8081"
		[ -z "$own_https" ] || fail "with Mila's own HTTPS, the editors need a second name (--office-domain), not a port"
		[ "$office_port" != "${site_port:-443}" ] && [ "$office_port" != 8080 ] ||
			fail "port $office_port is Mila's own: choose another, such as 8081"
		office_origin=$scheme://$host:$office_port
		# On plain HTTP, Mila listens on the port itself; behind a proxy with
		# HTTPS, the proxy answers on it and sends it to Mila's one port.
		[ "$scheme" = https ] || office_listen=:$office_port
	fi
fi

collabora_scheme='' publish='' engine=''
if [ "$editor" = collabora ]; then
	[ -z "$own_https" ] ||
		fail "Collabora needs a proxy in front of it for its own HTTPS name, and with Mila's own HTTPS there is none: install Mila behind a proxy (--proxy), or choose wordcraft"
	if [ -z "$collabora_url" ]; then
		if [ "$scheme" = https ]; then def=https://collabora.$host; else def=http://$host:9980; fi
		collabora_url=$(ask "Collabora's address, as browsers and Mila reach it: [$def]" "$def")
	fi
	collabora_url=$(printf '%s' "$collabora_url" | tr '[:upper:]' '[:lower:]' | sed 's|/*$||')
	printf '%s\n' "$collabora_url" | grep -Eqx 'https?://[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?' ||
		fail "$collabora_url is not an address of its own, such as https://collabora.$host, with no path"
	collabora_scheme=${collabora_url%%://*}
	[ "$collabora_scheme" = "$scheme" ] ||
		fail "Collabora's address must be $scheme:// like Mila's, since Mila's pages show it inside them"
	if [ "$collabora_scheme" = https ]; then
		# The proxy holds the certificate and sends Collabora's name here.
		publish=127.0.0.1:9980:9980
	else
		cport=${collabora_url##*:}
		case $cport in *[!0-9]*) cport=80 ;; esac
		publish=$cport:9980
	fi
	if command -v podman >/dev/null; then
		engine=podman
	elif command -v docker >/dev/null; then
		engine=docker
	fi
	if [ -z "$collabora_print" ] && [ -n "$engine" ]; then
		a=$(ask "Run Collabora ($collabora_image) in $engine as a service that systemd starts, mila-collabora? Its first start downloads over 1 GB. [Y/n]" y)
		case $a in [nN]*) collabora_print=yes ;; esac
	fi
fi

# The settings file, with lines given; one already there is left as it is.
write_conf() { # lines
	[ -f "$CONF" ] && return 0
	mkdir -p /etc/mila
	# Readable by root alone from the start, since it may hold passwords
	# carried from the old unit, and only then given to the mila group.
	rm -f "$CONF.new"
	(
		umask 077
		{
			say "# Mila's settings. docs/self-hosting.md lists every one; each is the name of"
			say "# its MILA_ variable in lower case, without MILA_ (MILA_SMTP_URL is smtp_url)."
			say "# Passwords belong here, readable by root and Mila alone, rather than in a"
			say "# drop-in's Environment= lines, which systemd shows to anyone on the computer."
			say "# After a change: sudo systemctl restart mila"
			say ""
			printf '%s' "$1"
		} >"$CONF.new"
	)
	chown root:mila "$CONF.new"
	chmod 640 "$CONF.new"
	mv -f "$CONF.new" "$CONF"
}

# Points the unit at the settings file. The unit's own example address is
# taken out, since a variable would win over the file.
write_dropin() {
	{
		say "# Mila's settings are in $CONF."
		say "[Service]"
		say "Environment=MILA_CONFIG=$CONF"
		say "Environment=MILA_BASE_URL="
	} >"$DROPINS/settings.conf"
	chmod 644 "$DROPINS/settings.conf"
}

# A first install's answers.
write_settings() {
	if [ -z "$proxy" ]; then
		sed -e "s|^Environment=MILA_TLS_DOMAIN=.*|Environment=MILA_TLS_DOMAIN=$domain|" \
			-e "s|^Environment=MILA_TLS_EMAIL=.*|Environment=MILA_TLS_EMAIL=$email|" \
			"$dir/mila-https.conf" >"$DROPINS/https.conf"
		chmod 644 "$DROPINS/https.conf"
		write_conf ''
	else
		# Behind a proxy on this computer, Mila trusts it alone to say who is
		# asking, so each visitor has a sign-in limit of their own.
		write_conf "base_url = \"https://$domain\"
trusted_proxies = \"127.0.0.1/32,::1/128\"
"
	fi
	write_dropin
}

# A TOML string of a value.
toml_string() { printf '"%s"' "$(printf '%s' "$1" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')"; }

# The editor's lines in the settings file, in place of any it had (before
# the first table, should someone have added one).
set_editor_conf() { # lines
	[ -f "$CONF" ] || write_conf ''
	printf '%s' "$1" >"$work/editor.toml"
	rm -f "$CONF.new"
	(
		umask 077
		awk -v lines="$work/editor.toml" '
			function put(l) { while ((getline l < lines) > 0) print l; done = 1 }
			/^[ \t]*(editor|office_origin|office_listen|collabora_url)[ \t]*=/ { next }
			/^[ \t]*\[/ && !done { put() }
			{ print }
			END { if (!done) put() }
		' "$CONF" >"$CONF.new"
	)
	chown root:mila "$CONF.new"
	chmod 640 "$CONF.new"
	mv -f "$CONF.new" "$CONF"
}

# Collabora's proof key, which lets Mila check that each call comes from it:
# readable by the image's user (1001) alone, in a folder nobody else may
# enter. Made once; false when there is nothing here to make one with.
proof_key() {
	[ -s "$COLLABORA_DIR/proof_key" ] && return 0
	mkdir -p "$COLLABORA_DIR"
	chmod 700 "$COLLABORA_DIR"
	key=$COLLABORA_DIR/proof_key.new
	rm -f "$key" "$key.pub"
	(
		umask 077
		if command -v ssh-keygen >/dev/null; then
			ssh-keygen -q -t rsa -N '' -m PEM -f "$key" >/dev/null && rm -f "$key.pub"
		elif command -v openssl >/dev/null; then
			openssl genrsa -traditional -out "$key" 3072 2>/dev/null || openssl genrsa -out "$key" 3072 2>/dev/null
		else
			exit 1
		fi
	) || return 1
	chown 1001:1001 "$key"
	chmod 400 "$key"
	mv -f "$key" "$COLLABORA_DIR/proof_key"
}

# Collabora's settings: Mila's address (with its port), which alone may use
# it and show it in its pages, and whether HTTPS ends at a proxy.
collabora_settings() {
	alias=$scheme://$host:${site_port:-443}
	[ "$scheme" = https ] || alias=$scheme://$host:${site_port:-80}
	termination=false
	[ "$collabora_scheme" = https ] && termination=true
	params="--o:ssl.enable=false --o:ssl.termination=$termination --o:net.frame_ancestors=$site"
}

# The one command that runs Collabora, for whoever runs it themselves.
collabora_command() { # engine
	key_arg=''
	[ -s "$COLLABORA_DIR/proof_key" ] && key_arg=" -v $COLLABORA_DIR/proof_key:/etc/coolwsd/proof_key:ro,Z"
	printf '%s run -d --name mila-collabora --restart unless-stopped -p %s -e aliasgroup1=%s -e "extra_params=%s"%s %s\n' \
		"$1" "$publish" "$alias" "$params" "$key_arg" "$collabora_image"
}

# Collabora as a systemd service: a Quadlet file for Podman 4.4 or later,
# or a unit that runs the container with Docker (or an older Podman).
write_collabora_service() {
	rm -f "$QUADLET" "$COLLABORA_UNIT"
	v=$(podman --version 2>/dev/null | sed -n 's/^.* \([0-9]\{1,\}\)\.\([0-9]\{1,\}\).*$/\1 \2/p')
	if [ "$engine" = podman ] && [ -n "$v" ] && { [ "${v% *}" -gt 4 ] || { [ "${v% *}" -eq 4 ] && [ "${v#* }" -ge 4 ]; }; }; then
		mkdir -p "${QUADLET%/*}"
		{
			say "# Collabora Online for Mila, written by Mila's install.sh (run it again with"
			say "# --editor to change it). After a change by hand:"
			say "#   sudo systemctl daemon-reload && sudo systemctl restart mila-collabora"
			say "[Unit]"
			say "Description=Collabora Online for Mila"
			say "Wants=network-online.target"
			say "After=network-online.target"
			say ""
			say "[Container]"
			say "ContainerName=mila-collabora"
			say "Image=$collabora_image"
			say "PublishPort=$publish"
			say "Environment=aliasgroup1=$alias"
			say "Environment=\"extra_params=$params\""
			[ -s "$COLLABORA_DIR/proof_key" ] && say "Volume=$COLLABORA_DIR/proof_key:/etc/coolwsd/proof_key:ro,Z"
			say ""
			say "[Service]"
			say "Restart=always"
			say "# The first start downloads the image, over 1 GB."
			say "TimeoutStartSec=900"
			say ""
			say "[Install]"
			say "WantedBy=multi-user.target"
		} >"$QUADLET"
		chmod 644 "$QUADLET"
		collabora_service=quadlet
	else
		bin=$(command -v "$engine")
		{
			say "# Collabora Online for Mila, written by Mila's install.sh (run it again with"
			say "# --editor to change it). After a change by hand:"
			say "#   sudo systemctl daemon-reload && sudo systemctl restart mila-collabora"
			say "[Unit]"
			say "Description=Collabora Online for Mila"
			say "Wants=network-online.target"
			if [ "$engine" = docker ]; then
				say "After=network-online.target docker.service"
				say "Wants=docker.service"
			else
				say "After=network-online.target"
			fi
			say ""
			say "[Service]"
			say "ExecStartPre=-$bin rm -f mila-collabora"
			say "ExecStart=$(collabora_command "$bin" | sed 's/ run -d / run --rm /; s/ --restart unless-stopped//')"
			say "ExecStop=$bin stop mila-collabora"
			say "Restart=always"
			say ""
			say "[Install]"
			say "WantedBy=multi-user.target"
		} >"$COLLABORA_UNIT"
		chmod 644 "$COLLABORA_UNIT"
		collabora_service=unit
	fi
}

# Installing.

if ! id mila >/dev/null 2>&1; then
	nologin=$(command -v nologin || echo /bin/false)
	useradd --system --home-dir "$DATA" --no-create-home --shell "$nologin" mila
elif ! system_mila; then
	fail "a user called mila already exists and is not a system account; Mila would own its files. Rename it, or remove it, first"
fi

install -m 755 "$dir/mila" "$BIN.new"
mv -f "$BIN.new" "$BIN"

mkdir -p "$DROPINS"
if [ -n "$upgrade" ]; then
	# Settings written into the unit itself, as the guide once said, move to a
	# drop-in before the unit is replaced, so the upgrade keeps them.
	if ! [ -f "$DROPINS/settings.conf" ] && ! [ -f "$DROPINS/https.conf" ] &&
		! cmp -s "$UNIT" "$dir/mila.service"; then
		kept=$(grep '^Environment=' "$UNIT" || true)
		shipped=$(grep '^Environment=' "$dir/mila.service" || true)
		if [ -n "$kept" ] && [ "$kept" != "$shipped" ]; then
			# The unit's own three stay variables, since the unit sets them too;
			# the rest, passwords perhaps among them, go in the settings file.
			conf='' env=''
			while IFS= read -r line; do
				kv=${line#Environment=}
				kv=${kv#\"}
				kv=${kv%\"}
				key=${kv%%=*}
				value=${kv#*=}
				case $key in
				MILA_DATA_DIR | MILA_LISTEN | MILA_BASE_URL) env="${env}Environment=$key=$value
" ;;
				MILA_*) conf="${conf}$(printf '%s' "${key#MILA_}" | tr '[:upper:]' '[:lower:]') = $(toml_string "$value")
" ;;
				esac
			done <<EOF_KEPT
$kept
EOF_KEPT
			write_conf "$conf"
			{
				say "# Settings carried from the unit as it was before an upgrade; the"
				say "# rest of them are in $CONF."
				say "[Service]"
				say "Environment=MILA_CONFIG=$CONF"
				printf '%s' "$env"
			} >"$DROPINS/settings.conf"
			chmod 644 "$DROPINS/settings.conf"
			say "The settings in the old unit are kept: passwords and the like in $CONF, the rest in $DROPINS/settings.conf."
		fi
	fi
	# A password written into a drop-in, as the guide once said, is shown by
	# systemd to anyone on the computer.
	if grep -qs '^Environment=.*://[^/ ]*:[^@/ ]*@' "$DROPINS"/*.conf; then
		say "A drop-in in $DROPINS holds a password in a URL, which systemd shows to anyone"
		say "on this computer. Move that setting into $CONF (its name in lower case, without"
		say "MILA_), point the unit at it with Environment=MILA_CONFIG=$CONF, and restart Mila."
	fi
	install -m 644 "$dir/mila.service" "$UNIT"
else
	install -m 644 "$dir/mila.service" "$UNIT"
	write_settings
fi

# The editor's settings, and Collabora's service.
collabora_service=''
case $editor in
none)
	# Said outright, so that an editor's address left behind chooses nothing.
	[ -z "$upgrade" ] || set_editor_conf 'editor = "none"
'
	;;
wordcraft)
	set_editor_conf "editor = \"wordcraft\"
office_origin = $(toml_string "$office_origin")
${office_listen:+office_listen = $(toml_string "$office_listen")
}"
	;;
collabora)
	set_editor_conf "editor = \"collabora\"
collabora_url = $(toml_string "$collabora_url")
"
	collabora_settings
	proof_key || say "Neither ssh-keygen nor openssl is here to make Collabora's proof key, so Mila relies on its access tokens alone."
	if [ -z "$collabora_print" ] && [ -n "$engine" ]; then
		write_collabora_service
	fi
	;;
esac

systemctl daemon-reload

# WordCraft and GridCraft, into Mila's data, as Mila's user and with its
# settings, before Mila starts so that it serves them.
office_installed=''
if [ "$editor" = wordcraft ]; then
	[ -d "$DATA" ] || install -d -o mila -g mila -m 700 "$DATA"
	# A folder given with --from may hold the editors' zips too.
	office_from=''
	if [ -n "$from" ]; then
		for z in "$from"/wordcraft-web-*.zip; do [ -f "$z" ] && office_from=$from; done
	fi
	say "Installing WordCraft and GridCraft (about 100 MB from GitHub)..."
	# shellcheck disable=SC2046 # the unit's settings, one word each
	if runuser -u mila -- env $(systemctl show mila -p Environment --value) \
		"$BIN" office install ${office_from:+--from "$office_from"}; then
		office_installed=yes
	else
		say "Installing WordCraft and GridCraft did not work (above). Install them later"
		say "with Install in Settings, Admin, Editing."
	fi
fi
collabora_started=''
if [ "$collabora_service" = quadlet ]; then
	systemctl start --no-block mila-collabora && collabora_started=yes
elif [ "$collabora_service" = unit ]; then
	systemctl enable --now --no-block mila-collabora >/dev/null 2>&1 && collabora_started=yes
fi

since=$(date '+%Y-%m-%d %H:%M:%S')
systemctl enable mila >/dev/null 2>&1
systemctl restart mila

# Waiting for it, and the first account's link.
link=''
i=0
while [ $i -lt 30 ]; do
	sleep 1
	i=$((i + 1))
	log=$(journalctl -u mila --since "$since" -o cat 2>/dev/null || true)
	link=$(printf '%s\n' "$log" | grep -o 'https\{0,1\}://[^" ]*/setup?token=[A-Za-z0-9_-]*' | tail -n 1 || true)
	if printf '%s\n' "$log" | grep -q '"msg":"listening"\|msg=listening'; then
		[ -n "$link" ] || sleep 1
		link=$(journalctl -u mila --since "$since" -o cat 2>/dev/null | grep -o 'https\{0,1\}://[^" ]*/setup?token=[A-Za-z0-9_-]*' | tail -n 1 || true)
		break
	fi
	systemctl is-active --quiet mila || break
done
if ! systemctl is-active --quiet mila; then
	say "Mila did not start. What it said:"
	journalctl -u mila --since "$since" -n 20 -o cat >&2 || true
	exit 1
fi

if [ -n "$upgrade" ]; then
	say "Mila is upgraded${new:+ to $new}, and running."
else
	say "Mila${new:+ $new} is installed and running."
fi
if [ -n "$link" ]; then
	say ""
	say "Open this link to make the first account. It works once:"
	say "  $link"
fi
if [ -n "$proxy" ] && [ -z "$upgrade" ]; then
	say ""
	say "Point your proxy for $domain at http://127.0.0.1:8080, with WebSockets on."
	say "docs/self-hosting.md, option 2, has the rest."
elif [ -z "$upgrade" ]; then
	say ""
	say "Mila is getting its certificate for $domain. If the page does not open over"
	say "HTTPS in a minute: journalctl -u mila says why."
fi

# What the editor still needs.
case $editor in
wordcraft)
	say ""
	if [ -n "$office_installed" ]; then
		say "WordCraft and GridCraft are installed, at $office_origin."
	fi
	if [ -n "$office_domain" ] && [ -n "$own_https" ]; then
		say "Point $office_domain at this machine, as $host is: Mila gets its certificate too."
	elif [ -n "$office_domain" ] && [ "$scheme" = https ]; then
		say "Point your proxy for $office_domain at http://127.0.0.1:8080 too, as for $host,"
		say "passing the Host header on."
	elif [ -n "$office_domain" ]; then
		say "Point $office_domain at this computer, as $host is."
	elif [ "$scheme" = https ]; then
		say "Have your proxy answer $host on port $office_port with HTTPS too, and send it to"
		say "http://127.0.0.1:8080, passing the Host header on with the port."
	else
		say "Open port $office_port in the firewall, as for Mila's."
	fi
	say "Settings, Admin, Editing shows how they are doing."
	;;
collabora)
	say ""
	if [ -n "$collabora_service" ]; then
		where=$COLLABORA_UNIT
		[ "$collabora_service" = quadlet ] && where=$QUADLET
		say "Collabora runs as the service mila-collabora, set up in"
		say "  $where"
		if [ -n "$collabora_started" ]; then
			say "It is starting. Its first start downloads the image, over 1 GB:"
			say "journalctl -u mila-collabora shows how it goes."
		else
			say "It did not start: systemctl status mila-collabora says why."
		fi
	else
		if [ -n "$engine" ]; then
			say "Run Collabora with:"
		else
			say "Collabora runs in Podman or Docker, and neither is here. With one installed, run:"
			engine=docker
		fi
		say "  $(collabora_command "$engine")"
	fi
	if [ "$collabora_scheme" = https ]; then
		say "Point your proxy for ${collabora_url#https://} at http://127.0.0.1:9980, with WebSockets on."
	fi
	say "Settings, Admin, Editing's Test says when Mila reaches it."
	;;
esac
if [ -n "$upgrade" ] && [ "$editor" = none ]; then
	for f in "$QUADLET" "$COLLABORA_UNIT"; do
		[ -f "$f" ] || continue
		say ""
		say "Collabora's service, mila-collabora, is still set up. To remove it:"
		say "  sudo systemctl stop mila-collabora && sudo rm $f && sudo systemctl daemon-reload"
	done
fi

say ""
say "Settings: $CONF   Data: $DATA   Log: journalctl -u mila"
