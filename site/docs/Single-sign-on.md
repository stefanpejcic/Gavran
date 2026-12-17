# Single sign-on

<!-- description: Open Gavran for a user from your own app: signed single-use tokens with temporary database users, or encrypted credentials from the host app. -->

A host app (a control panel, for example) can open Gavran for a user without asking for a database password. There are two ways, chosen by whether an admin account is configured.

## Temporary users

For one shared server. It needs `GAVRAN_DB_MODE=fixed`, `GAVRAN_SSO_SECRET` (at least 32 characters), and an admin account in `GAVRAN_SSO_ADMIN_USER` and `GAVRAN_SSO_ADMIN_PASSWORD`.

The host app builds the payload

```
user|db1,db2|expiry|nonce|lang|theme
```

- `user`: who this is in the host app, only logged
- `db1,db2`: the databases the user may open
- `expiry`: Unix time, at most 60 seconds ahead
- `nonce`: at least 16 random characters; each token works once
- `lang` and `theme`: optional, `en` or `sr-Latn`, and `system`, `light` or `dark`

and redirects to `/sso?token=<base64url(payload)>.<base64url(HMAC-SHA256(secret, payload))>`, without padding. [`e2e/sso-link.sh`](https://github.com/stefanpejcic/Gavran/blob/main/e2e/sso-link.sh) shows it in a few lines of shell.

Gavran then creates a temporary database user named `gv_<expiry>_<random>` with a random password, grants it `GAVRAN_SSO_GRANTS` (default `ALL PRIVILEGES`, never `GRANT OPTION`) on exactly those databases, and runs all of the user's work as that account, so MySQL itself enforces the scope. The user is dropped on logout, and every Gavran instance drops expired `gv_` users on startup and every five minutes, so several replicas can share one server.

The admin account never runs user SQL. It needs:

```sql
CREATE USER 'gavran_sso'@'%' IDENTIFIED BY '...';
GRANT CREATE USER ON *.* TO 'gavran_sso'@'%';
GRANT SELECT ON mysql.user TO 'gavran_sso'@'%';
-- for every database (or name pattern) users may be given, the privileges Gavran hands out:
GRANT ALL PRIVILEGES ON `customer\_%`.* TO 'gavran_sso'@'%' WITH GRANT OPTION;
```

On PostgreSQL the temporary user is a role; see [PostgreSQL](PostgreSQL#single-sign-on) for what the admin role needs there.

## Credentials from the host app

For hosts where each account has its own server, or that already hold the MySQL login. Set `GAVRAN_SSO_SECRET` and no admin account; it works in `fixed`, `list` and `socket` modes, never in `any`. The host app encrypts a JSON object

```json
{"server": "alice", "user": "root", "password": "…", "database": "shop", "exp": 1800000030, "nonce": "16+ random characters", "lang": "en", "theme": "dark"}
```

where `server` is a server name from the current mode (in `socket` mode, the name that fills the `*`), `database`, `lang` and `theme` are optional, and `exp` is at most 60 seconds ahead. It encrypts it with AES-256-GCM, key `SHA-256("gavran-sso-v2|" + secret)`, a random 12-byte nonce and additional data `gavran-sso-credentials-v2`, and redirects to `/sso?token=v2.<base64url(nonce + ciphertext)>`, without padding. Each token works once; the password never appears in the clear, not even in the browser's history.

## Under a panel's own session

A panel can also serve Gavran inside its own pages and session. It proxies requests to Gavran and adds the login to each one in headers, together with `GAVRAN_EMBED_SECRET`. Only loopback may do that, and the addresses in `GAVRAN_EMBED_FROM`. The [cPanel plugin](cPanel) and [OpenPanel](OpenPanel) work this way.
