# Security

asiri holds secrets, so a security bug in it matters more than most. Thank you for looking.

## Reporting a vulnerability

Report it privately through GitHub: **[open a private security advisory](https://github.com/gingered-cat/asiri/security/advisories/new)**. Only the maintainers can see it. Please don't open a public issue or pull request for a vulnerability.

Include what you can: the version (`asiri --version`), your OS, steps to reproduce, and what an attacker gains. A rough report sent early is better than a polished one sent late.

What to expect:

- an acknowledgement within 3 days;
- a first assessment (whether we can reproduce it and how severe it is) within 7 days;
- a fix, a release and a published advisory, with credit to you unless you'd rather not be named. We'll agree a disclosure date with you, normally within 90 days of the report.

Only the latest release gets security fixes.

## What counts

In scope: anything that lets a secret reach someone it shouldn't. For example: an agent or another local user reads a secret value or approves its own request, scrubbing misses a value in the output, a client gets past mutual TLS or pairing, the vault or audit log can be decrypted or changed without detection, or the installer or `asiri update` accepts a file that isn't ours.

Out of scope, because asiri doesn't claim to defend against them (see [ARCHITECTURE.md](ARCHITECTURE.md)): root or the account that runs the server on the vault's machine, since they can read the key file or the unlocked vault's memory; a program you allowed to receive a secret then sending it on; and a compromised Rex or terminal that shows you an approval prompt.

## Verifying a release

From the first release after v0.2.0, every release's `checksums.txt` is signed with minisign. The public key is [`internal/update/release.pub`](internal/update/release.pub), and the same key is in [`site/install.sh`](site/install.sh):

```sh
minisign -V -p internal/update/release.pub -m checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

`checksums.txt` also lists `asiri-VERSION-image.txt`, which names the server image by digest. Releases v0.1.0 to v0.2.0 came out before signing. Their `checksums.txt` files are pinned by SHA-256 in `install.sh` and in `asiri update`.

`install.sh` and `asiri update` run these checks for you, and refuse a release that fails them.
