# self-hosting

The default deployment is a vault on your own machine. The public asiri website hosts documentation, not your secrets.

## the local boundary

The Compose file publishes only `127.0.0.1:7420`. The server uses mutual TLS: clients authenticate with certificates, and clients pin the server CA during pairing.

The container runs as user 65532, drops Linux capabilities, and has a read-only root filesystem. The `/data` volume remains writable. Keep it private and back it up.

Do not expose this port publicly just to let an agent connect. An agent on the same machine can use the local CLI with its own profile.

## build and run

Follow [getting started](/docs/getting-started/) to download `compose.yaml`, create a key and pair an owner. Run the commands on this page from the folder that holds `compose.yaml` (`~/.config/asiri` if you followed that guide):

```sh
docker compose up -d
docker compose ps
docker compose logs --tail 50 asiri
```

Compose pulls the release pinned in `compose.yaml`, by tag and image digest, so the image can't change under you. Set `ASIRI_VERSION=vX.Y.Z` to run another release by tag. Each release's notes, and its signed `asiri-VERSION-image.txt`, give that release's digest. Keep the host CLI and server on compatible releases.

Contributors building from a checkout add `-f deploy/compose.build.yaml` and `--build`; see [build from source](/docs/getting-started/#build-from-source).

### key-file mode

The Compose file mounts `~/.config/asiri/master.key` as a Docker secret. `ASIRI_KEY_FILE` can point Compose at another key file on the host.

The server unlocks from that file. Protect the file and its backups. On native Linux Docker, user 65532 must be able to read it. Do not make the key world-readable.

### passphrase mode

Choose this before creating a new vault. It is not a migration procedure for an existing key-file vault.

Remove both the service's `secrets` entry and the top-level `secrets` section from your `compose.yaml`. Then initialize the empty vault interactively:

```sh
docker compose run --rm -it asiri server init --passphrase
docker compose up -d
```

Pair your owner profile using `server pair-code`. Run `asiri unlock` and type the passphrase after each server start. Do not pass the passphrase in command arguments or an agent conversation.

## persistence and backups

Back up the entire `/data` directory, not only the database file. It also contains the server's identity. Back up the master key separately, or keep the passphrase in a secure recovery location.

For a consistent filesystem backup, stop the service first:

```sh
docker compose stop asiri
docker compose cp asiri:/data ./asiri-backup
docker compose start asiri
```

Choose a new backup destination each time. Protect that directory and test recovery on an isolated machine before depending on it. Do not use `docker compose down -v`: it deletes the vault volume.

## replacing a Mac with Touch ID approvals

If you enrolled [Touch ID approvals](/docs/cli/#touch-id-approvals) and lose or replace that Mac, only someone who can run commands where the server runs can remove the key:

```sh
docker compose exec asiri asiri server reset-approval-keys
```

Until you run `asiri touchid enroll` again, an owner profile can approve without Touch ID.

## updating

Make a backup before updating. Read the release notes for any migration instructions. Update the host CLI, then fetch the `compose.yaml` that pins the same release and restart the server:

```sh
asiri update
curl -fsSLO https://raw.githubusercontent.com/tolaniverse/asiri/main/deploy/compose.yaml
docker compose up -d
asiri status
```

The download replaces `compose.yaml`: if you edited it, for example for passphrase mode, make the same edit again. In passphrase mode, run `asiri unlock` after the restart. Contributors rebuild both from the same revision instead: `go run ./dev bin`, then `up -d --build` with `compose.build.yaml`. If the binary path changed, reinstall the [Rex integration](/docs/rex/).

## connection problems

If `asiri status` cannot connect, inspect the container status and logs. Make sure that port 7420 is free and the key file is readable by the container user.

If pairing fails, generate a fresh code. Do not bypass certificate checks. Replacing the server identity requires deliberate pairing with the new server.

Remote hosting changes the trust and network boundary. Configure private networking, firewall rules, and certificate host names before pairing remote clients. The local Compose example is not a public-internet deployment guide.
