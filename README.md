# aria2b-go

A Go implementation of aria2b for Linux, using nftables (no iptables).

## Status

The project is in early development. It includes target preflight checks,
nftables configuration rendering, timed IP-set management, and an aria2
JSON-RPC client for inspecting active downloads and peers. The monitor polls
peer lists every five seconds, tracks history, and reports suspected peers;
automatic timed blocking is opt-in.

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

## aria2 JSON-RPC inspection

The RPC endpoint defaults to `http://127.0.0.1:6800/jsonrpc`. Configure the
aria2 RPC secret through the `ARIA2_RPC_SECRET` environment variable; the
secret is sent as the JSON-RPC `token:` parameter and is not included in the
URL.

List active downloads:

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-list-active
```

List peers for a specific GID:

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-peers <GID>
```

Override the endpoint with `--rpc-url`. These commands output JSON and do not
change aria2 or firewall state. Keep the RPC endpoint bound to localhost or a
trusted network and protect its secret.

## Peer monitor

Run the peer monitor in the foreground:

```sh
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --systemd-unit aria2.service
```

By default it reports findings as JSON Lines and does not block. Enable timed
nftables blocking explicitly:

```sh
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --monitor-block
```

The initial heuristic reports peer IDs containing the configured XL/XF markers,
or peers whose estimated uploaded data reaches 64 MiB while their reported
download speed remains zero for three consecutive samples at or above 16 KiB/s.
The upload estimate is derived from sampled speed, not an exact byte counter.
These defaults are conservative starting points and can still produce false
positives; review findings before enabling automatic blocking. Blocking is by IP,
so it can affect other peers sharing that address.

## Peer monitor

Run the peer monitor in the foreground:

```sh
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --systemd-unit aria2.service
```

By default it reports findings as JSON Lines and does not block. Enable timed
nftables blocking explicitly:

```sh
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --monitor-block
```

The initial heuristic reports peer IDs containing the XL/XF markers, or peers
whose estimated uploaded data reaches 64 MiB while their reported download
speed remains zero for three consecutive samples at or above 16 KiB/s. Upload
is estimated from sampled speed, not an exact byte counter. These are starting
heuristics and can produce false positives; review findings before enabling
automatic blocking. Blocking is by IP and can affect other peers sharing it.

## Timed IP block management

```sh
sudo ./aria2b --block-ip 203.0.113.25 --block-ttl 2h
sudo ./aria2b --unblock-ip 203.0.113.25
```

The block manager uses nftables set elements with timeouts. The nftables table
and sets must already exist; this command does not install the base table.

## Planned

- safe, idempotent nftables installation and reconciliation
- peer scanning loop and client classification
- configurable blocking policy and automatic timed blocks
- service cgroup change monitoring
- Linux amd64 and arm64 releases
