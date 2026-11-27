# aria2b-go

A Go implementation of aria2b for Linux, using nftables (no iptables).

## Status

The project is in early development. It now includes the CLI, target preflight
checks, nftables configuration rendering for cgroup v2 isolation, and unit tests
for the renderer. It does not yet install rules, manage blocked-peer elements,
or connect to aria2 JSON-RPC.

## Targeting modes

- `cgroupv2` (default): select traffic belonging to a systemd unit's cgroup.
- `uid`: explicit compatibility mode; affects sockets owned by the selected UID.

The program never silently falls back from cgroup matching to UID matching.

## Build and test

```sh
go build ./cmd/aria2b
go test ./...
```

## Preflight

```sh
sudo ./aria2b --check --systemd-unit aria2.service
```

The preflight checks that the host uses cgroup v2 and that systemd reports a
cgroup path for the requested unit. It does not modify the host.

## Print nftables configuration

```sh
sudo ./aria2b --print-nft --systemd-unit aria2.service
```

This prints an initial nftables table containing the dynamic cgroup set, IPv4
and IPv6 blocked-address sets, and output-chain drop rules. Review the output
before applying it. It is intended for first installation when the
`inet aria2b` table does not already exist.

Print the systemd drop-in separately:

```sh
sudo ./aria2b --print-systemd-dropin --systemd-unit aria2.service
```

The drop-in uses systemd `NFTSet=` (systemd v255 or newer) to keep the service
cgroup ID in sync with the nftables set across service restarts. Install the
nftables table before enabling the drop-in, then run `systemctl daemon-reload`
and restart the target service. This feature requires a system service, not a
per-user systemd unit.

The generated rules use `socket cgroupv2 level` to match the service cgroup.
The level is derived from the unit's current cgroup path. The renderer does not
apply rules automatically.

## Planned

- safe, idempotent nftables installation and reconciliation
- dynamic blocked IPv4/IPv6 peer elements with timeouts
- aria2 JSON-RPC peer inspection
- service cgroup change monitoring
- explicit UID compatibility mode
- Linux amd64 and arm64 releases
