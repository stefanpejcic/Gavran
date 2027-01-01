# Configuration

<!-- description: Every Gavran environment variable with its default: servers, TLS, sessions, single sign-on, limits, language, theme, branding and logging. -->

Everything is set with environment variables, checked at startup: a wrong or contradictory value stops Gavran with a message naming the variable.

| Variable | Default | Meaning |
| --- | --- | --- |
| `GAVRAN_SECRET_KEY` | required | 32 random bytes, base64; encrypts the session cookie |
| `GAVRAN_LISTEN` | `:8080` | Address to listen on |
| `GAVRAN_TLS_CERT`, `GAVRAN_TLS_KEY` | | Serve HTTPS with these PEM files; reloaded on change and on `SIGHUP` |
| `GAVRAN_TRUST_PROXY` | | Comma-separated CIDRs of proxies whose `X-Forwarded-For` is believed |
| `GAVRAN_DB_MODE` | `fixed` | `fixed`: one server; `list`: named servers to pick from; `any`: the user types host and port |
| `GAVRAN_DB_ENGINE` | `mysql` | `mysql` (MySQL and MariaDB) or `postgres`, in `fixed`, `any` and `socket` modes; see [PostgreSQL](PostgreSQL) |
| `GAVRAN_DB_HOST`, `GAVRAN_DB_PORT` | port `3306`, `5432` for PostgreSQL | The server, in `fixed` mode |
| `GAVRAN_DB_HOSTS` | | `name=host:port,...`, in `list` mode; `name=postgres://host:port` adds a PostgreSQL server; `?source=IP` after a server sets the local address its connections leave from |
| `GAVRAN_DB_ALLOW_PRIVATE` | `false` | In `any` mode, allow private and loopback addresses |
| `GAVRAN_DB_TLS` | `preferred` | `preferred`, `required` or `none` (`none` only for private hosts, never in `any` mode) |
| `GAVRAN_TLS_CA` | | PEM file with the CA that signed the database server's certificate |
| `GAVRAN_SSO_SECRET`, `GAVRAN_SSO_ADMIN_USER`, `GAVRAN_SSO_ADMIN_PASSWORD`, `GAVRAN_SSO_GRANTS` | | Single sign-on, see below |
| `GAVRAN_EMBED_SECRET` | | Lets a panel on this machine serve Gavran under its own session, as the [cPanel plugin](cPanel) does; at least 32 characters, not in `any` mode |
| `GAVRAN_EMBED_FROM` | | Comma-separated CIDRs besides loopback that may send embedded requests, for a panel in another container |
| `GAVRAN_SESSION_TTL` | `12h` | How long a sign-in lasts |
| `GAVRAN_QUERY_TIMEOUT` | `5m` | Longest a statement may run |
| `GAVRAN_MAX_ROWS` | `1000` | Most rows one page or one result shows |
| `GAVRAN_IMPORT_MAX_SIZE` | `512M` | Largest file an import accepts |
| `GAVRAN_DEFAULT_LOCALE` | `en` | `en` or `sr-Latn`, until the browser or user picks |
| `GAVRAN_DEFAULT_THEME` | `system` | `system`, `light` or `dark` |
| `GAVRAN_BRAND_NAME` | `Gavran` | Name in the browser tab and on the login page |
| `GAVRAN_BRAND_LOGO`, `GAVRAN_BRAND_LOGO_DARK` | | Paths to `.png`, `.jpg`, `.svg` or `.webp` logos up to 512 KB, the second for dark surfaces; see [Branding](Branding) |
| `GAVRAN_BRAND_ICON` | | Path to the icon for the browser tab, same formats and `.ico` |
| `GAVRAN_BRAND_ACCENT` | | Accent colour, like `#2563eb` |
| `GAVRAN_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

`gavran -check` validates the configuration without starting, and names every variable that is wrong.
