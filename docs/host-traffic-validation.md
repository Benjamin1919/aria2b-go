# Host traffic-isolation validation

This is a **manual staging checklist**, not an automated CI test. Run it on a
Linux host that uses cgroup v2 and systemd v255 or newer. Do not run it on a
production host unless you have a maintenance window and understand the rollback
steps. The test temporarily blocks a destination IP for traffic selected by
aria2b; choose a destination you control and that is safe to interrupt.

The test proves the cgroup selector and output filtering against one controlled
destination. It does not prove that every peer, protocol, namespace, or host
network topology is covered.

## 1. Record the environment and preserve rules

Use the actual systemd unit name for aria2 (the examples use
`aria2.service`). Run the binary as installed on the host:

```sh
UNIT=aria2.service
sudo systemctl is-active "$UNIT"
sudo systemctl --version | head -n 1
stat -fc %T /sys/fs/cgroup
sudo nft list ruleset > "$HOME/nft-ruleset-before-aria2b.txt"
sudo nft list table inet aria2b
```

The cgroup filesystem should report `cgroup2fs`. If `inet aria2b` already
exists, stop here and review it; the normal installer intentionally refuses to
replace an existing table. Do not use `--replace-nft` unless you have confirmed
that every rule in that table belongs to aria2b and you intend to discard them.

Run the read-only preflight:

```sh
sudo aria2b --check --systemd-unit "$UNIT"
```

## 2. Install the table and systemd cgroup selector

Only when the table does not already exist, review and install the generated
configuration:

```sh
sudo aria2b --print-nft --systemd-unit "$UNIT"
sudo aria2b --print-systemd-dropin --systemd-unit "$UNIT"
sudo aria2b --install-nft --systemd-unit "$UNIT"
```

Create the unit drop-in directory and save the exact drop-in output from the
second command as
`/etc/systemd/system/${UNIT}.d/aria2b.conf`. It should contain:

```ini
[Service]
NFTSet=cgroup:inet:aria2b:aria2_cgroup
```

Then reload and restart the aria2 service:

```sh
sudo systemctl daemon-reload
sudo systemctl restart "$UNIT"
sudo systemctl is-active "$UNIT"
sudo nft list set inet aria2b aria2_cgroup
```

Confirm the set contains the running aria2 service's cgroup. Restart aria2
again and inspect the set: it should track the new cgroup, not retain a stale
selector. If the set is empty or stale, do not proceed to traffic testing.

## 3. Test IPv4 and IPv6 filtering with a controlled endpoint

Set `TEST4` and `TEST6` to addresses of a test server you control. Ensure the
server is reachable from this host before adding either address to a block set.
Use a temporary test URL served by that endpoint; avoid public services and
production download URLs.

First verify an unrelated process can reach the test endpoint. Then add the
test address to the corresponding timed set (the examples use a 60-second
timeout):

```sh
TEST4=192.0.2.10   # replace with your controlled test server's real IPv4
TEST6=2001:db8::10 # replace with your controlled test server's real IPv6
sudo nft add element inet aria2b blocked_ipv4 "{ $TEST4 timeout 60s }"
sudo nft add element inet aria2b blocked_ipv6 "{ $TEST6 timeout 60s }"
sudo nft list set inet aria2b blocked_ipv4
sudo nft list set inet aria2b blocked_ipv6
```

The documentation-only addresses above are not routable; replace them with
your actual controlled endpoint before running the commands.

Use aria2's existing JSON-RPC interface to start a short test download to the
same endpoint from the **existing aria2 service**. The request should fail or
time out while the matching destination is in the block set. During the same
window, run a direct `curl` from an unrelated shell/process to that same
endpoint; it should still succeed. This comparison is important: the test
should demonstrate that the rule affects aria2's cgroup, not all host traffic.

Repeat separately for IPv4 and IPv6. Confirm the IPv6 test is actually using
IPv6 (for example, with an IPv6-only test URL or server logs), rather than
silently falling back to IPv4. Check counters/logs if your host has additional
output-chain rules that could affect the result.

After the timeout, confirm the address has expired from the corresponding set
and that aria2 can reach the test endpoint again. Re-add the address and
restart aria2 while it is running; confirm the cgroup set follows the restart
and the block still applies to the new service process.

## 4. Check monitor-driven block/unblock

For a controlled test, use the CLI's explicit block/unblock operations with a
short TTL against the test server address:

```sh
sudo aria2b --block-ip "$TEST4" --block-ttl 60s
sudo aria2b --unblock-ip "$TEST4"
```

Verify the element appears and disappears from `blocked_ipv4`. Do not
manufacture suspicious peer behavior or enable automatic blocking against
real peers merely to test the heuristic. Review monitor output and use a
controlled fixture or an explicitly reviewed test case if testing heuristic
eligibility.

## 5. Roll back

Remove only the drop-in you created, reload systemd, and restart aria2:

```sh
sudo rm -f "/etc/systemd/system/${UNIT}.d/aria2b.conf"
sudo systemctl daemon-reload
sudo systemctl restart "$UNIT"
```

If and only if you created the `inet aria2b` table for this test and confirmed
no other application has added objects to it, remove that table:

```sh
sudo nft delete table inet aria2b
```

Otherwise remove only the test addresses you inserted, using the corresponding
`nft delete element` commands, and leave the shared table intact. Compare
`sudo nft list ruleset` with the saved snapshot. The snapshot is for review;
do not blindly restore the entire ruleset on a live host because that can
overwrite unrelated firewall changes.

## Acceptance criteria

- Preflight passes without modifying the host.
- `aria2_cgroup` contains the active aria2 service cgroup and follows service
  restart.
- A controlled IPv4 destination is blocked for aria2 while unrelated traffic to
  that same destination succeeds.
- The equivalent IPv6 test is confirmed to use IPv6 and behaves the same.
- Timed elements expire; explicit unblock removes an element.
- No unrelated nftables tables/rules are changed.
- The test is repeated with the actual service unit and deployment layout that
  will be used in production.
