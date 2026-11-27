#!/usr/bin/env bash
set -Eeuo pipefail

if [[ ${EUID} -ne 0 ]]; then
  echo "This test must run as root (for example: sudo bash $0)." >&2
  exit 1
fi

if ! command -v nft >/dev/null 2>&1; then
  echo "nft is required." >&2
  exit 1
fi

if ! command -v systemctl >/dev/null 2>&1 || ! systemctl show-environment >/dev/null 2>&1; then
  echo "A running systemd manager is required." >&2
  exit 1
fi

systemd_version="$(systemctl --version | awk 'NR == 1 { print $2 }' | cut -d. -f1)"
if [[ -z "${systemd_version}" || "${systemd_version}" -lt 255 ]]; then
  echo "SKIP: systemd NFTSet requires systemd v255 or later (found ${systemd_version:-unknown})."
  exit 0
fi

table="aria2b_ci_$$"
set_name="cgroup_ids"
unit="aria2b-nftset-ci-$$"
unit_file="/run/systemd/system/${unit}.service"

contains_cgroup_path() {
  local expected="$1"
  nft list set inet "${table}" "${set_name}" 2>/dev/null |
    grep -Fq "\""${expected}"\""
}

cleanup() {
  systemctl stop "${unit}.service" >/dev/null 2>&1 || true
  rm -f "${unit_file}"
  systemctl daemon-reload >/dev/null 2>&1 || true
  nft delete table inet "${table}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

nft -f - <<EOF
table inet ${table} {
  set ${set_name} {
    type cgroupsv2
  }
}
EOF

cat >"${unit_file}" <<EOF
[Unit]
Description=aria2b systemd NFTSet integration test

[Service]
Type=simple
ExecStart=/usr/bin/sleep infinity
NFTSet=cgroup:inet:${table}:${set_name}
EOF

systemctl daemon-reload
systemctl start "${unit}.service"

control_group="$(systemctl show --property=ControlGroup --value "${unit}.service")"
if [[ -z "${control_group}" || "${control_group}" == "/" ]]; then
  echo "systemd did not create a service cgroup." >&2
  exit 1
fi

cgroup_path="/sys/fs/cgroup${control_group}"
if [[ ! -d "${cgroup_path}" ]]; then
  echo "service cgroup does not exist: ${cgroup_path}" >&2
  exit 1
fi

cgroup_element="${control_group#/}"
if ! contains_cgroup_path "${cgroup_element}"; then
  echo "systemd did not add cgroup path ${cgroup_element} to nftables set ${table}:${set_name}." >&2
  nft list set inet "${table}" "${set_name}" >&2 || true
  exit 1
fi
echo "PASS: systemd added cgroup path ${cgroup_element} to nftables."

systemctl stop "${unit}.service"
removed=0
for _ in $(seq 1 50); do
  if ! contains_cgroup_path "${cgroup_element}"; then
    removed=1
    break
  fi
  sleep 0.1
done
if [[ "${removed}" -ne 1 ]]; then
  echo "systemd did not remove cgroup path ${cgroup_element} after stopping the unit." >&2
  nft list set inet "${table}" "${set_name}" >&2 || true
  exit 1
fi
echo "PASS: systemd removed the cgroup path after stopping the service."

systemctl start "${unit}.service"
control_group="$(systemctl show --property=ControlGroup --value "${unit}.service")"
cgroup_path="/sys/fs/cgroup${control_group}"
cgroup_element="${control_group#/}"
if ! contains_cgroup_path "${cgroup_element}"; then
  echo "systemd did not restore cgroup path ${cgroup_element} after restarting the service." >&2
  nft list set inet "${table}" "${set_name}" >&2 || true
  exit 1
fi
echo "PASS: systemd restored the cgroup path after restarting the service."
