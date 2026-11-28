# 主机流量隔离验证（简体中文）

这是一份**人工 staging 验证清单**，不是自动化 CI 测试。请在使用 cgroup v2 和 systemd v255 或更高版本的 Linux 主机上执行。除非处于维护窗口且理解回滚步骤，否则不要在生产主机上执行。本测试会暂时阻断 aria2b 所选流量到某个目标 IP 的访问；请选择由你控制且可以安全中断的目标。

该测试验证 cgroup 选择器和出站过滤对一个受控目标的效果。它不能证明所有 peer、协议、命名空间或主机网络拓扑均被覆盖。

## 1. 记录环境并备份现有规则

使用 aria2 实际的 systemd unit 名称（以下示例使用 `aria2.service`）。在主机上运行已安装的二进制文件：

```sh
UNIT=aria2.service
sudo systemctl is-active "$UNIT"
sudo systemctl --version | head -n 1
stat -fc %T /sys/fs/cgroup
sudo nft list ruleset > "$HOME/nft-ruleset-before-aria2b.txt"
sudo nft list table inet aria2b
```

cgroup 文件系统应显示 `cgroup2fs`。如果 `inet aria2b` 已存在，请停止并检查；普通安装会有意拒绝替换已有表。除非确认该表中的每条规则都属于 aria2b，且确实打算全部丢弃，否则不要使用 `--replace-nft`。

执行只读预检查：

```sh
sudo aria2b --check --systemd-unit "$UNIT"
```

## 2. 安装表和 systemd cgroup 选择器

仅当目标表不存在时，才审核并安装生成的配置：

```sh
sudo aria2b --print-nft --systemd-unit "$UNIT"
sudo aria2b --print-systemd-dropin --systemd-unit "$UNIT"
sudo aria2b --install-nft --systemd-unit "$UNIT"
```

创建 unit drop-in 目录，并将第二条命令输出的内容原样保存为
`/etc/systemd/system/${UNIT}.d/aria2b.conf`。内容应为：

```ini
[Service]
NFTSet=cgroup:inet:aria2b:aria2_cgroup
```

随后重新加载并重启 aria2 服务：

```sh
sudo systemctl daemon-reload
sudo systemctl restart "$UNIT"
sudo systemctl is-active "$UNIT"
sudo nft list set inet aria2b aria2_cgroup
```

确认集合包含正在运行的 aria2 服务 cgroup。再次重启 aria2 并检查集合：它应跟踪新的 cgroup，而不是保留过期选择器。如果集合为空或已过期，请勿继续流量测试。

## 3. 使用受控端点测试 IPv4 和 IPv6 过滤

将 `TEST4` 和 `TEST6` 设置为你控制的测试服务器地址。在将地址加入封禁集合前，先确认主机能够访问测试端点。使用该端点提供的临时测试 URL；不要使用公共服务或生产下载 URL。

先确认无关进程能够访问测试端点。然后将测试地址加入对应的定时集合（示例超时为 60 秒）：

```sh
TEST4=192.0.2.10   # 替换为受控测试服务器的真实 IPv4 地址
TEST6=2001:db8::10 # 替换为受控测试服务器的真实 IPv6 地址
sudo nft add element inet aria2b blocked_ipv4 "{ $TEST4 timeout 60s }"
sudo nft add element inet aria2b blocked_ipv6 "{ $TEST6 timeout 60s }"
sudo nft list set inet aria2b blocked_ipv4
sudo nft list set inet aria2b blocked_ipv6
```

上面的文档示例地址不可路由。执行前必须替换为实际受控端点地址。

通过 aria2 现有的 JSON-RPC 接口，让**正在运行的 aria2 服务**发起到同一端点的短时测试下载。匹配的目标地址处于封禁集合时，该下载应失败或超时。在同一时间窗口内，从无关 shell/进程运行直接的 `curl` 访问同一端点，应该仍然成功。这个对比很重要：它应证明规则只影响 aria2 的 cgroup，而不是阻断整台主机的流量。

IPv4 和 IPv6 分别测试。确认 IPv6 测试确实使用 IPv6（例如使用仅 IPv6 的测试 URL，或查看服务器日志），而不是静默回退到 IPv4。如果主机还有其他 output 链规则可能影响结果，请检查计数器或日志。

超时后，确认地址已从对应集合过期，并且 aria2 可以再次访问测试端点。重新添加地址并在 aria2 运行期间重启服务；确认 cgroup 集合跟随重启，且新服务进程仍受到封禁规则约束。

## 4. 检查监控触发的封禁/解除封禁

进行受控测试时，可使用 CLI 显式封禁/解除封禁操作，并对测试服务器地址设置较短 TTL：

```sh
sudo aria2b --block-ip "$TEST4" --block-ttl 60s
sudo aria2b --unblock-ip "$TEST4"
```

确认元素出现在 `blocked_ipv4` 中，并在解除封禁后消失。不要为了测试启发式规则而伪造可疑 peer 行为，也不要针对真实 peer 启用自动封禁。若要测试启发式资格判断，请审核监控输出，并使用受控 fixture 或明确审核过的测试用例。

## 5. 回滚

仅删除你创建的 drop-in，然后重新加载 systemd 并重启 aria2：

```sh
sudo rm -f "/etc/systemd/system/${UNIT}.d/aria2b.conf"
sudo systemctl daemon-reload
sudo systemctl restart "$UNIT"
```

只有在该测试中由你创建了 `inet aria2b` 表，并确认没有其他应用向其中添加对象时，才删除整张表：

```sh
sudo nft delete table inet aria2b
```

否则，只使用对应的 `nft delete element` 命令移除你插入的测试地址，并保留共享表。将当前 `sudo nft list ruleset` 与保存的快照进行比较。快照仅用于检查；不要在运行中的主机上盲目恢复整份规则集，因为这可能覆盖无关的防火墙变更。

## 验收标准

- 预检查通过，且未修改主机状态。
- `aria2_cgroup` 包含活动 aria2 服务 cgroup，并能跟随服务重启更新。
- 受控 IPv4 目标对 aria2 被阻断，但无关流量仍可访问同一目标。
- IPv6 测试确认实际使用 IPv6，并呈现相同结果。
- 定时元素会过期；显式解除封禁可移除元素。
- 未修改任何无关 nftables 表或规则。
- 使用最终生产部署中实际的服务 unit 和网络布局重复测试。
