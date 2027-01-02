# Changelog

## 0.3.2

- Security: with `--manage`, wgsee no longer writes through a link that leads out of the config directory. Whoever could write to that directory, for example a process in the WireGuard container, could put a link in place of `wg0.conf.bak` and make wgsee, running as root, overwrite another file of the machine at the next change. The config, its backup and the client files are all covered. Read-only use was not affected.
- If the config directory (`-c`, or the container's `/config`) holds a link to a config somewhere else, `--manage` now refuses to change it and says so. A link in `/etc/wireguard` itself still works.
- Fixed: a name in a comment above `[Peer]`, as many install scripts write it, was shown for the peer before it, so the wrong peer could be disabled or deleted. Disabling or deleting a peer now leaves the comment of the next one alone. Peers that an older version disabled are brought back as they were.
- The `.deb` package names ttysee <info@ttysee.de> as its maintainer.
- The old project page `docs/index.html` is removed; the site is [ttysee.de](https://ttysee.de).

## 0.3.1 - 2026-12-13

- The project moved to the ttysee organisation: github.com/ttysee/wgsee. The Go module path is now `github.com/ttysee/wgsee`. Releases up to 0.3.0 were signed while it was at `see-tools/wgsee`: to verify them, use that path in `--certificate-identity`.
- Releases are built and signed by the shared ttysee release workflow. The README shows how to verify them.
- Updated dependencies: golang.org/x/crypto 0.52.0, golang.org/x/net 0.55.0.

## 0.3.0

- `--check`: like `--status`, and the exit status says whether anything is wrong, for scripts and cron. 0 no warnings, 1 warnings, 2 WireGuard could not be read. Notes are not warnings. It only reads, so it cannot be combined with `--manage`.
- `f` in the dashboard lists only the peers that a line of "needs attention" is about.
- The `.deb` installs a manual: `man wgsee`.
- Every archive has an SBOM. It is listed in the signed `checksums.txt`.
- The repository checks its own dependencies and code: Dependabot for Go modules and GitHub Actions, CodeQL.
- The project moved to the see-tools organisation. Releases up to 0.2.0 were signed while it was at `maksim-chmel/wgsee`: to verify them, use that path in `--certificate-identity`.

## 0.2.0

- Renamed from wgtui to wgsee: the command, the package and the repository.

## 0.1.3 - 2026-12-11

- `--status` and `--json` print one reading and exit; they only read.
- The overview shows what needs attention, the peers with the most traffic and the server details (subnet, free addresses, config path).
- The first speeds appear after about half a second.
- A list to choose from when the machine has several WireGuard interfaces.
- Help inside the dashboard: `?` (or `h`) shows the keys for the current mode, what the statuses and panels mean; `wgsee --help` is grouped by purpose and has exit codes.
- README: a table of what `--manage` changes.

## 0.1.0

First public version.

- Monitor mode: peers, status, handshake age, endpoint, traffic totals, speeds and graphs, events (connections, idle peers, endpoint changes), search and sort.
- Manage mode (`--manage`, `-m`): add, disable, enable and delete peers, show a QR code.
- Docker support (`--docker`, `-d`) with a list to choose the container from.
- Protection against mistakes: confirmation by typing the name, a marker for the peer your SSH session uses, checks of every field, refusal of duplicate keys and addresses.
- Releases: archives and a `.deb` for amd64 and arm64, with a signed `checksums.txt`.
