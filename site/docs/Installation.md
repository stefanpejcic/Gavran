# Installation

<!-- description: Run Gavran with Docker Compose or docker run, put it behind HTTPS, and point it at your MySQL, MariaDB or PostgreSQL server. -->

Gavran is one container. It needs a secret key and a database server to connect to; everything else has a default.

On a control panel there is a shorter way: see [cPanel](cPanel) and [OpenPanel](OpenPanel).

## Docker Compose

```yaml
services:
  gavran:
    image: ghcr.io/stefanpejcic/gavran:stable
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      GAVRAN_DB_HOST: db.example.internal
      GAVRAN_SECRET_KEY: "..."          # create with: openssl rand -base64 32
```

For PostgreSQL add `GAVRAN_DB_ENGINE: postgres`. To offer both at sign-in, use a list instead of one host:

```yaml
    environment:
      GAVRAN_DB_MODE: list
      GAVRAN_DB_HOSTS: "MySQL=mysql.example.internal:3306,PostgreSQL=postgres://pg.example.internal:5432"
      GAVRAN_SECRET_KEY: "..."
```

Open `http://localhost:8080` and sign in with an account of the database server.

## docker run

```sh
docker run -d --name gavran -p 8080:8080 \
  -e GAVRAN_DB_HOST=db.example.internal \
  -e GAVRAN_SECRET_KEY="$(openssl rand -base64 32)" \
  ghcr.io/stefanpejcic/gavran:stable
```

## The secret key

`GAVRAN_SECRET_KEY` encrypts the session cookie, which holds the database login. Keep the same key across restarts and on every replica, or everyone is signed out.

## HTTPS

Put Gavran behind HTTPS before anyone signs in over a network. There are two ways:

- **A reverse proxy** in front of it. Set `GAVRAN_TRUST_PROXY` to the proxy's address as a CIDR, such as `172.18.0.2/32`, so login limits count the visitor's address and not the proxy's. Give the proxy an upload limit at least as large as `GAVRAN_IMPORT_MAX_SIZE`.
- **Its own certificate.** Set `GAVRAN_TLS_CERT` and `GAVRAN_TLS_KEY` to PEM files. They are read again when they change.

## Without Docker

Every [release](https://github.com/stefanpejcic/Gavran/releases) also has a static binary for Linux on amd64 and arm64. It takes the same environment variables; `gavran -check` validates them without starting.

## Health check

`GET /healthz` answers with the running version.
