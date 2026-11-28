# aria2b-go

[English](README.md) | [简体中文](README.zh-CN.md)

A Go implementation of aria2b for Linux, using nftables (no iptables).

See **[CLI options reference](docs/options-reference.md)** for the complete option table, defaults, accepted formats, usage examples, and option compatibility rules. See the [changelog](CHANGELOG.md) for changes between releases.

## Status

The latest release, **v0.2.0**, is available for Linux amd64 and arm64. It
includes the `aria2b` binary, documentation, an example systemd service, and
SHA-256 checksums. This release also fixes policy matching for unrecognized
peer ID formats and expands the default report-only peer markers.

The GitHub Actions release checks passed, including Go tests, race detection,
static analysis, nftables kernel validation, cgroup v2 IPv4/IPv6 traffic
isolation, unrelated-process connectivity, and systemd `NFTSet=` lifecycle
validation. These tests run on GitHub-hosted Linux runners; they do not replace
deployment-specific validation on your own host. Before enabling automatic
blocking in production, follow the [Host traffic-isolation validation](docs/host-traffic-validation.md)
checklist with a controlled endpoint and your actual aria2 systemd unit.

## License

This project is licensed under the [MIT License](LICENSE).

## Download v0.2.0

Download the archive for your Linux architecture from the
[**v0.2.0 release page**](https://github.com/Benjamin1919/aria2b-go/releases/tag/v0.2.0):

- [Linux amd64](https://github.com/Benjamin1919/aria2b-go/releases/download/v0.2.0/aria2b_0.2.0_linux_amd64.tar.gz)
- [Linux arm64](https://github.com/Benjamin1919/aria2b-go/releases/download/v0.2.0/aria2b_0.2.0_linux_arm64.tar.gz)

Each archive has an adjacent `.sha256` checksum file. Verify the downloaded
archive before extracting it:

```sh
ARCH=amd64 # use arm64 on 64-bit ARM
ASSET="aria2b_0.2.0_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/Benjamin1919/aria2b-go/releases/download/v0.1.0/${ASSET}"
curl -fLO "https://github.com/Benjamin1919/aria2b-go/releases/download/v0.1.0/${ASSET}.sha256"
sha256sum --check "${ASSET}.sha256"
tar -xzf "${ASSET}"
```

The release also provides a combined `SHA256SUMS` file. Archives contain the
binary, this README, the MIT license, the `docs/` documentation (including
the English and Simplified Chinese CLI references and host-validation guide),
and the example systemd service under `deploy/`.

Tags matching `v*` trigger the release workflow, which validates the tag,
tests the source, builds Linux amd64 and arm64 archives, and publishes the
checksums with the GitHub Release. The workflow can also be manually dispatched
to rebuild and repair an existing release tag without moving that tag.

## Targeting modes

- `cgroupv2` (default): select traffic belonging to a systemd unit's cgroup.
- `uid`: explicit compatibility mode; affects sockets owned by the selected UID.

The program never silently falls back from cgroup matching to UID matching.

## Build and test

```sh
go build ./cmd/aria2b
go test ./...
./aria2b --version
```

Release builds can inject the version, commit, and build timestamp through
Go linker flags for the `main.version`, `main.commit`, and
`main.buildDate` variables. Unreleased development builds report
`dev` and `unknown` metadata.

## Preflight

```sh
sudo ./aria2b --check --systemd-unit aria2.service
```

This checks cgroup v2, systemd v255 or later (required for `NFTSet=`), and
the systemd unit's cgroup path without modifying the host.

## nftables configuration

Print an initial nftables table:

```sh
sudo ./aria2b --print-nft --systemd-unit aria2.service
```

Print the systemd drop-in:

```sh
sudo ./aria2b --print-systemd-dropin --systemd-unit aria2.service
```

The table creates a dynamic cgroup set and IPv4/IPv6 timed block sets. Each
blocked-address set is capped at 65,536 entries to bound kernel memory use;
when a set is full, new block attempts fail and are logged rather than growing
the set without limit. Expired entries are reclaimed asynchronously by
nftables garbage collection, so a full set can temporarily reject new entries
even after some element timeouts have elapsed. The generated table is intended
for a first installation when `inet aria2b` does not exist. Review
before applying. The drop-in uses systemd `NFTSet=` (systemd v255+) to keep the
cgroup ID synchronized across service restarts. Install the table first, then
install the drop-in, run `systemctl daemon-reload`, and restart aria2. This
requires a system service, not a per-user unit. You can install the table
directly after reviewing the configuration:

```sh
sudo ./aria2b --install-nft --systemd-unit aria2.service
```

A normal install does not delete anything and fails if `inet aria2b` already
exists. If you intentionally want to replace that table, use the explicit
destructive option:

```sh
sudo ./aria2b --replace-nft --systemd-unit aria2.service
```

Replacement deletes and recreates only `table inet aria2b` in one nftables
transaction; **all existing rules and sets in that table are discarded**.
Do not use it if the table contains rules managed by another application.
Rules can also be printed for manual review instead of being applied. For
explicit UID compatibility mode, print or install UID-based output rules with
`--mode uid --uid <UID>`; the systemd cgroup drop-in is only applicable in
cgroup mode.

## aria2 JSON-RPC inspection

The endpoint defaults to `http://127.0.0.1:6800/jsonrpc`. Set the RPC secret
through `ARIA2_RPC_SECRET`; it is sent as the JSON-RPC `token:` parameter.

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-list-active
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-peers <GID>
```

Use `--rpc-url` to override the endpoint. These commands are read-only. Keep
the RPC endpoint bound to localhost or a trusted network. The RPC token is sent
in the HTTP request body; with an `http://` endpoint it is not encrypted on
the network. Use HTTPS for remote endpoints, and avoid exposing aria2 RPC
directly to the public internet.

## Peer monitor

Start monitoring (JSON Lines output, no blocking):

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --monitor
```

Read-only monitoring uses only aria2 JSON-RPC. It does not require root,
nftables, cgroup v2, or an active systemd unit. Automatic blocking additionally
requires the configured traffic target and an installed nftables table.

To enable automatic timed blocking:

```sh
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --monitor-block
```

The monitor supports tuning:

- `--monitor-interval`: scan interval (default 5s)
- `--monitor-markers`: comma-separated peer ID markers to report (default `XL,SD,XF,QN,BD`)
- `--block-keywords`: comma-separated client keywords eligible for immediate IP blocking (default `XL,SD,XF,QN,BD`)
- `--noprogress-keywords`: comma-separated client keywords eligible for the no-progress heuristic (default `XL,SD,XF,QN,BD,Unknown`)
- `--monitor-min-upload`: estimated upload bytes required for block eligibility (default 64 MiB)
- `--monitor-min-upload-speed`: minimum peer upload speed (default 16 KiB/s)
- `--monitor-no-download-samples`: consecutive zero-download samples (default 3)
- `--monitor-block-ttl`: timed block duration (default 24h)

An example hardened systemd unit is provided at `deploy/aria2b-monitor.service`.
Install it after placing the binary at `/usr/local/bin/aria2b`:

```sh
sudo useradd --system --no-create-home --shell /usr/sbin/nologin aria2b
sudo install -Dm644 deploy/aria2b-monitor.service /etc/systemd/system/aria2b-monitor.service
sudo install -d -o root -g aria2b -m 750 /etc/aria2b
sudo install -o root -g aria2b -m 640 /dev/null /etc/aria2b/aria2b.env
sudoedit /etc/aria2b/aria2b.env
sudo systemctl daemon-reload
sudo systemctl enable --now aria2b-monitor
```

Put `ARIA2_RPC_SECRET=your-secret` in the environment file. The default unit
runs as the dedicated unprivileged `aria2b` account and only monitors; it does
not need cgroup access or network-administration capabilities. To enable
automatic blocking, create a systemd override with `sudo systemctl edit
aria2b-monitor`:

```ini
[Service]
User=root
Group=root
CapabilityBoundingSet=CAP_NET_ADMIN
AmbientCapabilities=CAP_NET_ADMIN
ExecStart=
ExecStart=/usr/local/bin/aria2b --monitor --monitor-block --systemd-unit aria2.service
```

Change the aria2 unit name if your service differs. Automatic blocking requires
the aria2 service to be active, cgroup v2, systemd v255 or later, and the
nftables table to have been installed.

Peer ID markers configured with `--monitor-markers` are report-only and are
not alone eligible for automatic blocking; this list can match the raw peer
ID. The separate `--block-keywords` list (default `XL,SD,XF,QN,BD`) matches
decoded client names and makes matching peers immediately block-eligible when
`--monitor-block` is enabled. The `--noprogress-keywords` list (default
`XL,SD,XF,QN,BD,Unknown`) also matches decoded client names and gates the
sustained-upload heuristic. Unrecognized peer ID formats are classified as
`Unknown` for these two client-name policies, while their raw peer IDs remain
visible in findings: estimated uploaded data reaches the configured
threshold, download speed stays zero for the configured number of samples, and
upload speed remains above the configured minimum. Upload is estimated from
sampled speed, not an exact byte counter. Client names and peer IDs are
self-reported and can be spoofed; IP blocking may affect other peers sharing
the address. Review findings before enabling automatic blocking.

## Timed IP block management

```sh
sudo ./aria2b --block-ip 203.0.113.25 --block-ttl 2h
sudo ./aria2b --unblock-ip 203.0.113.25
```

The nftables table and sets must already exist. These commands modify timed set
elements only; they do not install the base table. Repeating `--block-ip` for
an address already in the set refreshes its TTL: the manager performs an
idempotent add, delete, and re-add in one nftables transaction, so the address
is not temporarily unblocked between commands.
