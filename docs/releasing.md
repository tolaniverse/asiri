# releasing

For maintainers. This page is not on asiri.run.

## once: the release signing key

Releases are signed with [minisign](https://jedisct1.github.io/minisign/). Generate the key on your own machine, with a password:

```sh
minisign -G -f -p internal/update/release.pub -s ~/.minisign/asiri.key
```

Then:

1. Put the key line from `internal/update/release.pub` (the line starting `RW`) into `site/install.sh` as `release_key="RW..."`. `go test ./internal/update` fails until the two match.
2. Add two repository secrets (Settings → Secrets and variables → Actions): `MINISIGN_SECRET_KEY`, set to the full contents of `~/.minisign/asiri.key`, and `MINISIGN_PASSWORD`, set to its password.
3. Back up `~/.minisign/asiri.key` and its password somewhere offline. Without them you can't sign releases with this key again, and changing the key means every installed asiri has to be reinstalled before it accepts new releases.
4. Commit `release.pub` and `install.sh`, and let the site deploy.

Builds compile `release.pub` into the binary. A build with an empty `release.pub` can still install v0.1.0 to v0.2.0, which are pinned, but refuses anything newer. The release workflow's `preflight` job refuses to build when `release.pub` is empty, doesn't match `install.sh`, or the secret is missing.

## each release

1. Tag and push: `git tag v0.3.0 && git push origin v0.3.0`. The `release` workflow builds the binaries and the image, writes `asiri-v0.3.0-image.txt` with the image digest, signs `checksums.txt`, and publishes the release.
2. Pin the site and Compose to the new release:

   ```sh
   go run ./dev pin v0.3.0
   ```

   This downloads `checksums.txt` and its signature, checks them against `release.pub`, and updates `pinned_version` and the checksum list in `site/install.sh`, the `data-release` versions on the homepage, and the image digest in `deploy/compose.yaml`. `go test ./dev` fails if those three disagree.
3. Commit, merge to `main`, and let the site deploy. Until then, `curl | sh` keeps installing the previous pinned release, and `asiri update` already sees the new one.

## if the key is lost or leaked

Generate a new key, follow the steps under "once" above, and publish a security advisory saying so. Binaries carrying the old key will refuse releases signed with the new one, so tell users to reinstall with the install script.
