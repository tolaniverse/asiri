# getting started

Run a local vault, store a token, and approve its use. Run these steps yourself in a terminal. Do not put credentials into an agent conversation.

## before you begin

You need macOS or Linux, and Docker with Compose. The example uses GitHub CLI (`gh`). Install and sign in to it first if you want to try that example.

Contributing to asiri? See [build from source](#build-from-source) instead.

## install the CLI

```sh
curl -fsSL https://asiri.run/install.sh | sh
asiri version
```

The script installs the release it pins to `~/.local/bin/asiri`, after checking every file against the release's checksums. On macOS it also installs `asiri-touchid`, the Touch ID helper. If `~/.local/bin` is not on your PATH, the script says so: add it, then open a new terminal.

## start the vault

The vault runs in a container. Download its Compose file into asiri's config folder and work from there:

```sh
mkdir -p ~/.config/asiri && cd ~/.config/asiri
curl -fsSLO https://raw.githubusercontent.com/tolaniverse/asiri/main/deploy/compose.yaml
```

Generate a master key. Keep a secure backup of it, separate from your vault backup. Losing the key means losing access to the encrypted secrets.

```sh
asiri server keygen -o master.key
```

On native Linux Docker, the container runs as user 65532. Give that user ownership of the key file before starting. Docker Desktop and OrbStack handle the file mount differently and do not need this step.

```sh
# native Linux Docker only
sudo chown 65532 master.key
```

Start the container:

```sh
docker compose up -d
docker compose logs asiri
```

Compose pulls the server release pinned in `compose.yaml`, by tag and image digest. The server listens on `127.0.0.1:7420`. It is not exposed to your network. The Docker volume holds the vault and server identity.

Run the `docker compose` commands on this page from `~/.config/asiri`, where `compose.yaml` is.

## pair your machine

Generate a one-time owner pairing code inside the container:

```sh
docker compose exec asiri asiri server pair-code
```

Run the pairing command it prints. If you copy just the code, replace `CODE` below with it:

```sh
asiri pair --code CODE
asiri status
```

The code expires after ten minutes and works once. It includes the server's CA fingerprint. Pairing refuses a different server before it sends the code.

## store a secret

Add a GitHub token through the hidden terminal prompt:

```sh
asiri add dev/github
asiri ls
```

`asiri ls` shows names and metadata, never secret values. If `gh` is already signed in, you can pipe its token directly instead:

```sh
gh auth token | asiri add dev/github --stdin
```

## approve your first command

Allow only `gh` to receive this token. Then ask it to show your GitHub username:

```sh
asiri policy dev/github --bins gh --max-grant 1h
asiri run --env GH_TOKEN=asiri://dev/github \
  --reason "show my GitHub username" -- gh api user --jq .login
```

Approve once when prompted. The program receives the token. Its output passes through asiri's scrubber before it reaches the terminal.

### if the command waits

If Rex is available, the request appears there. Otherwise a human-run command can ask in the terminal. An agent request waits for you to run the printed `asiri approve ID` command in your own terminal.

Never give an agent your owner profile to remove this step. See [setups](/docs/setups/) for a separate agent profile.

On a Mac, run `asiri touchid enroll`. Then every approval needs Touch ID or your Mac password, so even an agent that reaches your owner profile can't approve. See [Touch ID approvals](/docs/cli/#touch-id-approvals).

### what to do next

Set up [Rex approvals](/docs/rex/) for decisions in your workspace. Read [CLI usage](/docs/cli/) for delivery options and [self-hosting](/docs/self-hosting/) before changing storage or network access.

## build from source

For contributors. You need Git and the Go toolchain named in `go.mod`. Build the CLI, then build and start the server from the same checkout:

```sh
git clone https://github.com/tolaniverse/asiri.git
cd asiri
go run ./dev bin
export PATH="$PWD/bin:$PATH"
asiri server keygen -o ~/.config/asiri/master.key
docker compose -f deploy/compose.yaml -f deploy/compose.build.yaml up -d --build
```

The PATH change lasts for this terminal session. Keep the binary at a stable path if you install the Rex integration. Use `docker compose -f deploy/compose.yaml` from the repository root for the other commands on this page.
