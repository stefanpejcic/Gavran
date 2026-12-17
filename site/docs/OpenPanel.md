# OpenPanel

<!-- description: Gavran is built into OpenPanel as a module: turn it on in OpenAdmin and users manage MySQL, MariaDB and PostgreSQL databases from their panel. -->

[OpenPanel](https://openpanel.com) has Gavran built in from version 2.0.37, for MySQL, MariaDB and PostgreSQL. There is nothing to install: the administrator turns the module on, and users open Gavran from their panel, already signed in.

## Turn it on

1. In OpenAdmin, open **Settings > Modules**.
2. Turn on **Gavran** and save.
3. In **Hosting plans > Feature manager**, add it to the feature sets of the plans that should have it.

OpenAdmin starts the Gavran container right away. The first start downloads the image, so it can take a minute. While the module is off, the container does not run and takes no memory.

## Open it

Users find it in two places:

- **MySQL > Gavran** for MySQL and MariaDB
- **PostgreSQL > Gavran** for PostgreSQL

It opens in a new tab with all databases of the account. **Back to the control panel** in the top right corner leads back.

It works next to phpMyAdmin, not instead of it: both can be on at the same time.

## How it works

- The panel serves Gavran itself, under `/gavran/` on its own domain and port, inside the user's session. No other port has to be open.
- The panel signs in for the user. There is no second password, and a request without the panel's session does not get through.
- Every account has its own database server in OpenPanel, and Gavran reaches it through that account's socket, so one user can never see another's databases.

## Limits

CPU, memory, the longest query and the largest import are set in OpenAdmin under **Services > Service limits**.

## Turn it off

Turn the module off in **Settings > Modules**. OpenAdmin stops and removes the container. Databases are not touched.
