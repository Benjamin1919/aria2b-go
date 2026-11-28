# CLI options reference

This page documents every command-line flag registered by `aria2b`. Defaults below are taken from the current CLI flag definitions. The program does not currently read a separate configuration file: configure it with command-line flags and, for the RPC secret, optionally the `ARIA2_RPC_SECRET` environment variable.

## Syntax

The Go `flag` parser accepts either `--name value` or `--name=value` for value-taking options. Boolean flags accept `--name` (equivalent to true), `--name=true`, or `--name=false`; for example, `--monitor` enables monitoring. Options are case-sensitive.

Durations use Go duration syntax, such as `30s`, `5m`, or `24h`. Byte thresholds are integer bytes (not MiB/KiB strings); speed thresholds are integer bytes per second. Comma-separated keyword lists are trimmed and matched case-insensitively as substrings.

## All options

| Option | Default | How to use / effect |
|---|---:|---|
| `--version` | `false` | Print version, commit and build timestamp, then exit. |
| `--mode` | `cgroupv2` | Traffic selector: `cgroupv2` (recommended; systemd service cgroup) or `uid` (socket owner UID compatibility mode). |
| `--systemd-unit` | `aria2.service` | Systemd unit to target in `cgroupv2` mode. Use the actual service unit, e.g. `--systemd-unit aria2-daemon.service`. |
| `--uid` | `-1` | Socket owner UID for `--mode uid`; required in that mode. Must be a non-negative 32-bit UID. |
| `--check` | `false` | Run target preflight checks and exit without changing host state. |
| `--print-nft` | `false` | Print the initial nftables table configuration for review. |
| `--install-nft` | `false` | Install the base `inet aria2b` table; fails if it already exists. |
| `--replace-nft` | `false` | Explicitly delete and recreate the configured table. Destructive: removes all objects in `inet aria2b`. |
| `--print-systemd-dropin` | `false` | Print the systemd `NFTSet=` drop-in; available only in `cgroupv2` mode. |
| `--block-ip` | empty | Add the specified IPv4 or IPv6 address to the timed block set. Requires the table and sets to exist. |
| `--unblock-ip` | empty | Remove the specified IPv4 or IPv6 address from the timed block set. |
| `--block-ttl` | `1h` | TTL for manual `--block-ip`; must be positive. Example: `--block-ttl 90m`. |
| `--rpc-url` | `http://127.0.0.1:6800/jsonrpc` | aria2 JSON-RPC URL. Use `https://` for remote endpoints. |
| `--rpc-secret` | value of `ARIA2_RPC_SECRET`, or empty | aria2 RPC secret. The explicit flag value takes precedence over the environment variable. Sent as aria2's `token:` parameter. |
| `--rpc-list-active` | `false` | Query and print active downloads as JSON. Read-only; RPC request timeout is 10 seconds. |
| `--rpc-peers` | empty | Query and print peers for the supplied download GID, e.g. `--rpc-peers 0123456789abcdef`. Read-only; RPC request timeout is 10 seconds. |
| `--monitor` | `false` | Continuously scan active aria2 downloads and emit findings as JSON Lines. Performs one scan immediately, then scans at the configured interval. |
| `--monitor-block` | `false` | Enable automatic timed blocking for block-eligible findings. Requires `--monitor`, a valid target, and an installed nftables table. |
| `--monitor-block-ttl` | `24h` | Timed block duration for monitor-triggered blocks; must be positive when `--monitor-block` is enabled. |
| `--monitor-interval` | `5s` | Delay between peer scans; must be positive. |
| `--monitor-min-upload` | `67108864` bytes (64 MiB) | Estimated upload amount a peer must reach before the no-progress heuristic can block it; must be greater than zero. |
| `--monitor-min-upload-speed` | `16384` B/s (16 KiB/s) | Minimum observed upload speed for no-progress samples; must be greater than zero. |
| `--monitor-no-download-samples` | `3` | Consecutive samples with zero download speed required by the no-progress heuristic; must be greater than zero. |
| `--monitor-markers` | `XL,SD,XF,QN,BD` | Comma-separated peer ID/client markers to report. Report-only; this list alone does not make a peer block-eligible. |
| `--block-keywords` | `XL,SD,XF,QN,BD` | Comma-separated client-name keywords that make a peer immediately block-eligible when `--monitor-block` is enabled. |
| `--noprogress-keywords` | `XL,SD,XF,QN,BD,Unknown` | Comma-separated client-name keywords eligible for the sustained-upload/no-download heuristic. |

## Common examples

### Preflight and generate configuration

```sh
sudo ./aria2b --check --systemd-unit aria2.service
sudo ./aria2b --print-nft --systemd-unit aria2.service
sudo ./aria2b --print-systemd-dropin --systemd-unit aria2.service
```

### Use UID compatibility mode

```sh
sudo ./aria2b --mode uid --uid 1001 --print-nft
```

UID mode matches sockets by UID, so other processes using that UID may also be affected. The systemd cgroup drop-in is not used in this mode.

### Inspect aria2 RPC

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-list-active
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-peers '<GID>'
```

### Monitor without blocking, then enable blocking deliberately

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --monitor
# After reviewing the JSONL findings:
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --monitor-block --systemd-unit aria2.service
```

### Adjust monitor thresholds

```sh
./aria2b --monitor --monitor-interval 10s \
  --monitor-min-upload 134217728 \
  --monitor-min-upload-speed 32768 \
  --monitor-no-download-samples 5 \
  --monitor-markers XL,SD,XF,QN,BD \
  --block-keywords XL,SD,XF,QN,BD \
  --noprogress-keywords XL,SD,XF,QN,BD,Unknown
```

### Add and remove a timed block manually

```sh
sudo ./aria2b --block-ip 203.0.113.25 --block-ttl 2h
sudo ./aria2b --unblock-ip 203.0.113.25
```

## Operation compatibility and safety

- `--install-nft` and `--replace-nft` are mutually exclusive and cannot be combined with other operation flags.
- `--rpc-list-active` and `--rpc-peers` are mutually exclusive and cannot be combined with target, nftables, block, or monitor operations.
- `--monitor-block` requires `--monitor`; monitor mode cannot be combined with preflight, nft output, or manual block operations.
- `--block-ip` and `--unblock-ip` cannot be used together.
- `--print-nft` and `--print-systemd-dropin` may be used together to review the two parts of an installation.
- Read-only RPC inspection and monitor mode do not need root. Installing/replacing nftables or changing timed sets normally requires root or `CAP_NET_ADMIN`.
- `--replace-nft` is destructive. Review the generated rules and existing table before using it.

## Important defaults and behavior

- The default selector is `cgroupv2`, targeting `aria2.service`. It requires unified cgroup v2 and systemd v255 or newer for `NFTSet=` synchronization.
- The generated table is named `inet aria2b`; blocked IPv4/IPv6 sets default to a 1-hour element timeout and are capped at 65,536 entries each. The CLI's manual and monitor block TTLs override the element timeout per entry.
- The RPC endpoint defaults to localhost. Keep aria2 RPC bound to localhost or a trusted network; an HTTP RPC secret is not encrypted in transit.
- Monitor upload is estimated from sampled upload speeds, not read from an exact per-peer byte counter. Peer IDs and client names are self-reported and can be spoofed.
- Matching is case-insensitive substring matching. `--monitor-markers` can match the raw peer ID; `--block-keywords` and `--noprogress-keywords` match the decoded client name. Unknown peer ID formats are treated as `Unknown` for the latter two policies, so arbitrary bytes in an unrecognized peer ID cannot accidentally trigger a client-name rule. Findings still retain the raw peer ID. Empty entries in comma-separated lists are ignored.
- The program has no daemon configuration file; a systemd service can pass options in `ExecStart=` and secrets through an environment file.

See [host traffic-isolation validation](host-traffic-validation.md) before treating cgroup-based filtering as production-verified.
