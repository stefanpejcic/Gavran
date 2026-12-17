# cPanel

<!-- description: Install Gavran on cPanel & WHM: next to phpMyAdmin and phpPgAdmin, signed in with the cPanel session, with settings and updates in WHM. -->



On a cPanel & WHM server, Gavran installs as a plugin and shows up in cPanel's Databases section, next to phpMyAdmin and phpPgAdmin. Users open it the same way, already signed in with their cPanel session. Administrators change its settings and update it in WHM.

![Gavran next to phpMyAdmin, and Gavran for PostgreSQL next to phpPgAdmin, in cPanel's Databases section](/screens/cpanel-databases.png)

## How it works
- Gavran opens at `https://your-server:2083/cpsess…/3rdparty/gavran/` on the cPanel port, inside the user's cPanel session, the way phpMyAdmin does. There is no extra port to open and no extra certificate.
- It signs in with the temporary database login cPanel creates for that session, the same one phpMyAdmin and phpPgAdmin use. That login reaches only the account's own databases. There is no admin account and no stored password, and logging out of cPanel ends Gavran's session too.
- The Gavran service listens only on `127.0.0.1`. A small PHP script, which cpsrvd runs as the cPanel user, passes each request on to it. Exports and imports stream through it without being held in memory.
- PostgreSQL gets its own icon, **Gavran for PostgreSQL**, when cPanel's PostgreSQL is set up. The account needs at least one PostgreSQL database.
- User accounts are managed in cPanel, so the User accounts tab is hidden.

![A table of the account's database, opened in Gavran from cPanel](/screens/cpanel-gavran.jpg)

## Install

As root, on cPanel & WHM with the Jupiter theme:

```sh
curl -fsSLO https://github.com/stefanpejcic/Gavran/releases/latest/download/gavran-linux-amd64.tar.gz
tar xzf gavran-linux-amd64.tar.gz
sh cpanel/install.sh
```

The installer puts Gavran in `/usr/local/gavran`, creates the system user `gavran` and the systemd service `gavran`, and writes the settings to `/etc/gavran.env` with new random secrets. It finds MySQL or MariaDB, and PostgreSQL when it is set up. It adds the icons to cPanel, **Plugins > Gavran** to WHM, and Gavran to WHM's Service Manager, which restarts it when it stops answering. Running it again upgrades Gavran and keeps the settings.

## Settings in WHM

**WHM > Plugins > Gavran** edits the database servers, limits, the internal address and the defaults for language and theme (see [Configuration](Configuration)). **Save and restart** checks the settings with Gavran first. If Gavran refuses them, nothing changes. If Gavran doesn't start with the new settings, the old ones are restored. The page also shows whether the service is running, the installed and the latest version, and the service log.

![Gavran's settings page in WHM](/screens/cpanel-whm.png)

## Update and uninstall

When a newer release is out, the WHM page shows an **Update** button. It downloads the release, checks it against the release's `SHA256SUMS` and runs the installer from it. If any step fails, the installed version keeps running. From the shell, `/usr/local/gavran/cpanel/bin/gavran-update` does the same, and `--check` only compares versions. `sh /usr/local/gavran/cpanel/uninstall.sh` removes Gavran and keeps `/etc/gavran.env`; add `--purge` to remove the settings too.
