# Gavran for cPanel

Puts Gavran in cPanel's Databases section next to phpMyAdmin and phpPgAdmin. It opens the way they do, signed in with the cPanel session, and needs no password.

## Install

As root, from a release archive:

```sh
curl -fsSLO https://github.com/stefanpejcic/Gavran/releases/latest/download/gavran-linux-amd64.tar.gz
tar xzf gavran-linux-amd64.tar.gz && sh cpanel/install.sh
```

Settings, restart and updates are in WHM under Plugins > Gavran. To remove it: `sh /usr/local/gavran/cpanel/uninstall.sh` (add `--purge` to drop the settings too).

## How it works

- Gavran runs under systemd as the user `gavran` and listens only on 127.0.0.1:8097. Its settings are in `/etc/gavran.env`.
- `/usr/local/cpanel/base/3rdparty/gavran/` holds a small PHP proxy. cpsrvd runs it as the cPanel user, under the user's session, the same way it runs phpMyAdmin.
- The first request asks cPanel for the session's temporary database login (`Session::create_temp_user`, as cPanel's phpMyAdmin link does). Every request after that goes on to Gavran with that login and `GAVRAN_EMBED_SECRET`. Gavran keeps no session of its own, so signing out of cPanel ends it.
- MySQL: the temporary `cpses_` user, which has the account's grants, connects to 127.0.0.1.
- PostgreSQL: the account logs in through cPanel's PAM login (`postgresql_cpses`) from 127.0.0.200, so `GAVRAN_DB_HOSTS` holds `postgres://127.0.0.200:5432?source=127.0.0.200`. The account needs at least one PostgreSQL database.
- WHM's service monitor checks `/healthz` and restarts Gavran when it does not answer.
