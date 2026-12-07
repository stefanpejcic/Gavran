#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
# Removes Gavran from the server. Settings in /etc/gavran.env stay, unless --purge.
set -eu
[ "$(id -u)" = 0 ] || { echo "Run as root." >&2; exit 1; }
prefix=/usr/local/gavran
systemctl disable --now gavran.service 2>/dev/null || true
rm -f /etc/systemd/system/gavran.service
systemctl daemon-reload
if [ -x "$prefix/cpanel/bin/gavran-cpanel" ]; then "$prefix/cpanel/bin/gavran-cpanel" --remove; fi
/usr/local/cpanel/bin/unregister_appconfig gavran >/dev/null 2>&1 || true
rm -rf /usr/local/cpanel/whostmgr/docroot/cgi/gavran /usr/local/cpanel/whostmgr/docroot/addon_plugins/gavran.png
rm -rf "$prefix"
if [ "${1:-}" = "--purge" ]; then
	rm -rf /etc/gavran /etc/gavran.env
	userdel gavran 2>/dev/null || true
fi
echo "Gavran removed."
