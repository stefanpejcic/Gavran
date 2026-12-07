#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Installs or upgrades Gavran on a cPanel server, as a database client next to phpMyAdmin and phpPgAdmin:
#
#   - the gavran binary in /usr/local/gavran, run by systemd as the unprivileged user gavran and
#     listening on the loopback interface only;
#   - its settings in /etc/gavran.env, edited in WHM under Plugins > Gavran;
#   - Gavran in cPanel's Databases section, served the way phpMyAdmin is, at /cpsess…/3rdparty/gavran/
#     on the cPanel port, signed in with the cPanel session's temporary database login;
#   - the WHM page, which also updates Gavran from GitHub releases.
#
# Run as root from an unpacked release archive (gavran, LICENSE, cpanel/):
#
#   curl -fsSLO https://github.com/stefanpejcic/Gavran/releases/latest/download/gavran-linux-amd64.tar.gz
#   tar xzf gavran-linux-amd64.tar.gz && sh cpanel/install.sh
#
# Settings already in /etc/gavran.env are kept; missing secrets are created.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
binary=$here/../gavran
while [ $# -gt 0 ]; do
	case "$1" in
	--binary) binary=$2; shift 2 ;;
	*) echo "usage: sh install.sh [--binary path/to/gavran]" >&2; exit 2 ;;
	esac
done

prefix=/usr/local/gavran
env=/etc/gavran.env

[ "$(id -u)" = 0 ] || { echo "Run as root." >&2; exit 1; }
[ -x /usr/local/cpanel/cpanel ] || { echo "This is not a cPanel server." >&2; exit 1; }
[ -f "$binary" ] || { echo "No gavran binary at $binary." >&2; exit 1; }
"$binary" -version >/dev/null 2>&1 || { echo "$binary does not run on this machine." >&2; exit 1; }

say() { printf '%s\n' "$*"; }

# --- binary and plugin files ---------------------------------------------------------------
id gavran >/dev/null 2>&1 || useradd --system --no-create-home --home-dir /nonexistent --shell /sbin/nologin gavran
install -d -m 755 "$prefix" /etc/gavran
install -m 755 "$binary" "$prefix/gavran.new"
mv -f "$prefix/gavran.new" "$prefix/gavran"
if [ "$here" != "$prefix/cpanel" ]; then
	rm -rf "$prefix/cpanel.new"
	cp -r "$here" "$prefix/cpanel.new"
	rm -rf "$prefix/cpanel"
	mv "$prefix/cpanel.new" "$prefix/cpanel"
fi
chmod 755 "$prefix/cpanel/bin/"*
say "Gavran $("$prefix/gavran" -version) installed in $prefix."

# --- settings -------------------------------------------------------------------------------
umask 077
if [ ! -f "$env" ]; then
	port=$(my_print_defaults mysqld 2>/dev/null | sed -n 's/^--port=//p' | tail -n 1)
	hosts="MySQL=127.0.0.1:${port:-3306}"
	# cPanel lets a session into PostgreSQL through PAM, only from 127.0.0.200
	if [ -f /etc/pam.d/postgresql_cpses ] && systemctl is-active --quiet postgresql 2>/dev/null; then
		hosts="$hosts,PostgreSQL=postgres://127.0.0.200:5432?source=127.0.0.200"
	fi
	cat >"$env" <<EOF
GAVRAN_LISTEN=127.0.0.1:8097
GAVRAN_DB_MODE=list
GAVRAN_DB_HOSTS=$hosts
GAVRAN_DB_TLS=none
EOF
	say "Created $env."
fi
grep -q '^GAVRAN_SECRET_KEY=.' "$env" || printf 'GAVRAN_SECRET_KEY=%s\n' "$(openssl rand -base64 32)" >>"$env"
grep -q '^GAVRAN_EMBED_SECRET=.' "$env" || printf 'GAVRAN_EMBED_SECRET=%s\n' "$(openssl rand -hex 32)" >>"$env"
chmod 600 "$env"
umask 022

# The session's MySQL user exists for localhost; a TCP connection from 127.0.0.1 only matches it while
# MySQL resolves names.
if [ "$(mysql -Nse 'SELECT @@skip_name_resolve' 2>/dev/null)" = 1 ]; then
	echo "Warning: MySQL runs with skip-name-resolve, so Gavran's sign-in from 127.0.0.1 will not match cPanel's session users." >&2
fi

# --- service --------------------------------------------------------------------------------
install -m 644 "$here/systemd/gavran.service" /etc/systemd/system/
systemctl daemon-reload
systemctl enable --quiet gavran.service
if ! "$prefix/cpanel/bin/gavran-envrun" "$prefix/gavran" -check >/dev/null; then
	"$prefix/cpanel/bin/gavran-envrun" "$prefix/gavran" -check || true
	echo "Fix $env (or the settings in WHM), then run: systemctl restart gavran" >&2
	exit 1
fi
systemctl restart gavran.service

# --- cPanel ---------------------------------------------------------------------------------
"$prefix/cpanel/bin/gavran-cpanel"

# --- WHM page -------------------------------------------------------------------------------
install -d -m 755 /usr/local/cpanel/whostmgr/docroot/cgi/gavran /usr/local/cpanel/whostmgr/docroot/addon_plugins
install -m 700 "$here/whm/index.cgi" /usr/local/cpanel/whostmgr/docroot/cgi/gavran/index.cgi
install -m 644 "$here/whm/gavran.png" /usr/local/cpanel/whostmgr/docroot/addon_plugins/gavran.png
/usr/local/cpanel/bin/register_appconfig "$here/whm/gavran.conf" >/dev/null

sleep 1
if systemctl is-active --quiet gavran.service; then
	say "Gavran is in cPanel's Databases section, next to phpMyAdmin."
	say "Settings and updates: WHM > Plugins > Gavran."
else
	echo "Gavran did not start; see: journalctl -u gavran" >&2
	exit 1
fi
