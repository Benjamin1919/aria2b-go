# aria2b-go

A Go implementation of aria2b for Linux, using nftables (no iptables).

## Status

The project is in early development. The current code provides the CLI and
target-selection preflight checks; peer inspection and nftables rule management
are not implemented yet.

## Targeting modes

- `cgroupv2` (default): select traffic belonging to a systemd unit's cgroup.
- `uid`: explicit compatibility mode; affects sockets owned by the selected UID.

The program never silently falls back from cgroup matching to UID matching.

## Build

```sh
go build ./cmd/aria2b
go test ./...
```

## Preflight

```sh
sudo ./aria2b --check --systemd-unit aria2.service
```

The preflight checks that the host uses cgroup v2 and that systemd reports a
cgroup path for the requested unit. It does not yet install or modify nftables
rules.

## Planned

- aria2 JSON-RPC peer inspection
- nftables cgroup v2 set/rule management
- dynamic handling of service cgroup changes
- explicit UID compatibility mode
- Linux amd64 and arm64 releases
