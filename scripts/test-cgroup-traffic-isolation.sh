#!/usr/bin/env bash
# End-to-end cgroup-v2 nftables output filtering test on a disposable CI runner.
set -Eeuo pipefail

[[ ${EUID} -eq 0 ]] || { echo "Run as root." >&2; exit 1; }
command -v nft >/dev/null
command -v curl >/dev/null
command -v python3 >/dev/null
systemctl show-environment >/dev/null

systemd_version="$(systemctl --version | awk 'NR == 1 { print $2 }' | cut -d. -f1)"
if [[ -z "${systemd_version}" || "${systemd_version}" -lt 255 ]]; then
  echo "SKIP: systemd NFTSet requires v255+ (found ${systemd_version:-unknown})."
  exit 0
fi
[[ "$(stat -fc %T /sys/fs/cgroup)" == "cgroup2fs" ]] || {
  echo "SKIP: unified cgroup v2 is required."; exit 0;
}

suffix="$$"
table="aria2b_traffic_ci_${suffix}"
cgset="target_cgroups"
blocked4="test_blocked4"
blocked6="test_blocked6"
unit="aria2b-traffic-ci-${suffix}"
unit_file="/run/systemd/system/${unit}.service"
probe="/run/${unit}-probe.sh"
result="/run/${unit}-result"
server_script="/run/${unit}-server.py"
server4_pid=""
server6_pid=""
port4="$((20000 + (RANDOM % 20000)))"
port6="$((port4 + 1))"
work="/run/${unit}-www"

cleanup() {
  systemctl stop "${unit}.service" >/dev/null 2>&1 || true
  rm -f "${unit_file}" "${probe}" "${result}" "${server_script}"
  systemctl daemon-reload >/dev/null 2>&1 || true
  [[ -n "${server4_pid}" ]] && kill "${server4_pid}" >/dev/null 2>&1 || true
  [[ -n "${server6_pid}" ]] && kill "${server6_pid}" >/dev/null 2>&1 || true
  rm -rf "${work}"
  nft delete table inet "${table}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

mkdir -p "${work}"
printf 'aria2b cgroup traffic test\n' > "${work}/index.html"

cat > "${server_script}" <<'PY'
import http.server, socket, sys
family, port, directory = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3]
class V6Server(http.server.ThreadingHTTPServer):
    address_family = socket.AF_INET6
    daemon_threads = True
server_cls = V6Server if family == 6 else http.server.ThreadingHTTPServer
host = "::1" if family == 6 else "127.0.0.1"
handler = lambda *a, **kw: http.server.SimpleHTTPRequestHandler(*a, directory=directory, **kw)
with server_cls((host, port), handler) as server:
    server.serve_forever()
PY
python3 "${server_script}" 4 "${port4}" "${work}" >/run/${unit}-server4.log 2>&1 &
server4_pid=$!
python3 "${server_script}" 6 "${port6}" "${work}" >/run/${unit}-server6.log 2>&1 &
server6_pid=$!
for _ in $(seq 1 50); do
  if curl -fsS --max-time 1 "http://127.0.0.1:${port4}/" -o /dev/null &&
     curl -gfsS --max-time 1 "http://[::1]:${port6}/" -o /dev/null; then
    break
  fi
  sleep 0.1
done
curl -fsS --max-time 2 "http://127.0.0.1:${port4}/" -o /dev/null
curl -gfsS --max-time 2 "http://[::1]:${port6}/" -o /dev/null

nft -f - <<EOF
table inet ${table} {
  set ${cgset} { type cgroupsv2; }
  set ${blocked4} { type ipv4_addr; flags timeout; }
  set ${blocked6} { type ipv6_addr; flags timeout; }
  chain output {
    type filter hook output priority filter; policy accept;
    socket cgroupv2 level 2 @${cgset} ip daddr @${blocked4} drop
    socket cgroupv2 level 2 @${cgset} ip6 daddr @${blocked6} drop
  }
}
EOF

cat > "${probe}" <<'SH'
#!/usr/bin/env bash
set +e
curl -fsS --max-time 3 "$1" -o /dev/null
rc=$?
printf '%s\n' "$rc" > "$2"
sleep 5
exit 0
SH
chmod 755 "${probe}"

cat > "${unit_file}" <<EOF
[Unit]
Description=aria2b CI real cgroup traffic probe
[Service]
Type=simple
ExecStart=${probe} PLACEHOLDER_URL PLACEHOLDER_RESULT
NFTSet=cgroup:inet:${table}:${cgset}
EOF

run_probe() {
  local url="$1" expected="$2" label="$3" rc=""
  rm -f "${result}"
  cat > "${unit_file}" <<EOF
[Unit]
Description=aria2b CI real cgroup traffic probe
[Service]
Type=simple
ExecStart=${probe} ${url} ${result}
NFTSet=cgroup:inet:${table}:${cgset}
EOF
  systemctl daemon-reload
  systemctl reset-failed "${unit}.service" >/dev/null 2>&1 || true
  systemctl start "${unit}.service"
  for _ in $(seq 1 40); do
    [[ -s "${result}" ]] && break
    sleep 0.1
  done
  [[ -s "${result}" ]] || { echo "FAIL: probe did not report result (${label})." >&2; return 1; }
  rc="$(cat "${result}")"
  local cg
  cg="$(systemctl show --property=ControlGroup --value "${unit}.service")"
  [[ -n "${cg}" && "${cg}" != "/" ]] || { echo "FAIL: missing service cgroup." >&2; return 1; }
  if ! nft list set inet "${table}" "${cgset}" | grep -Fq "${cg#/}"; then
    echo "FAIL: systemd NFTSet does not contain service cgroup ${cg}." >&2
    nft list set inet "${table}" "${cgset}" >&2 || true
    return 1
  fi
  systemctl stop "${unit}.service" >/dev/null 2>&1 || true
  if [[ "${expected}" == "success" && "${rc}" == "0" ]]; then
    echo "PASS: ${label}"
  elif [[ "${expected}" == "blocked" && "${rc}" != "0" ]]; then
    echo "PASS: ${label} (curl exit ${rc})"
  else
    echo "FAIL: ${label}: expected ${expected}, curl exit ${rc}" >&2
    return 1
  fi
}

url4="http://127.0.0.1:${port4}/"
url6="http://[::1]:${port6}/"

run_probe "${url4}" success "IPv4 baseline from selected service cgroup"
nft add element inet "${table}" "${blocked4}" "{ 127.0.0.1 timeout 30s }"
run_probe "${url4}" blocked "IPv4 destination blocked for selected service cgroup"
curl -fsS --max-time 2 "${url4}" -o /dev/null
echo "PASS: unrelated process can still reach the IPv4 endpoint"
nft delete element inet "${table}" "${blocked4}" "{ 127.0.0.1 }"
run_probe "${url4}" success "IPv4 restored after unblock"

run_probe "${url6}" success "IPv6 baseline from selected service cgroup"
nft add element inet "${table}" "${blocked6}" "{ ::1 timeout 30s }"
run_probe "${url6}" blocked "IPv6 destination blocked for selected service cgroup"
curl -gfsS --max-time 2 "${url6}" -o /dev/null
echo "PASS: unrelated process can still reach the IPv6 endpoint"
nft delete element inet "${table}" "${blocked6}" "{ ::1 }"
run_probe "${url6}" success "IPv6 restored after unblock"

echo "PASS: IPv4/IPv6 cgroup-scoped output filtering and unblock behavior."
