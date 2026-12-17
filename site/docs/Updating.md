# Updating

<!-- description: Update Gavran by pulling a newer image and recreating the container. There is no database to migrate and nothing to back up. -->

Gavran keeps no state, so updating is pulling a newer image and recreating the container:

```sh
docker compose pull gavran
docker compose up -d gavran
```

Signed-in users stay signed in as long as `GAVRAN_SECRET_KEY` is the same. `GET /healthz` shows the version that runs.

## Image tags

| Tag | Points to |
| --- | --- |
| `{{version}}` | Exactly this release |
| `{{minor}}` | The newest patch of a minor version |
| `stable` | The newest release |
| `beta` | The newest beta or release candidate |

Pin an exact version in production. What changed in each release is in the [changelog](/changelog/).

## On a control panel

- **cPanel:** the **Update** button in WHM under **Plugins > Gavran**, or `/usr/local/gavran/cpanel/bin/gavran-update`.
- **OpenPanel:** Gavran follows the `stable` tag. Turning the module off and on again in OpenAdmin starts the newest image the server has.
