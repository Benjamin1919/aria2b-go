# aria2b-go（简体中文）

[English](README.md) | **简体中文**

aria2b 的 Go 语言实现，面向 Linux，使用 nftables（不使用 iptables）。

- [命令行选项参考](docs/zh-CN/options-reference.md)：完整选项、默认值、格式、示例及选项兼容规则。
- [主机流量隔离验证](docs/zh-CN/host-traffic-validation.md)：分阶段测试与回滚流程。
- [更新日志](CHANGELOG.zh-CN.md)：查看各版本变更。

## 项目状态

最新正式版本 **v0.2.0** 已发布，支持 Linux amd64 和 arm64。发布包包含
`aria2b` 二进制文件、文档、示例 systemd 服务以及 SHA-256 校验文件。
该版本还修复了无法识别 peer ID 格式时的策略匹配问题，并扩展了默认报告标记。

GitHub Actions 发布检查已通过，包括 Go 测试、竞态检测、静态分析、
nftables 内核验证、cgroup v2 IPv4/IPv6 流量隔离、无关进程连通性检查，
以及 systemd `NFTSet=` 生命周期验证。这些测试运行在 GitHub 托管的 Linux
Runner 上，不能替代你自己的部署主机验证。在生产环境启用自动封禁前，
请使用受控测试端点和实际的 aria2 systemd unit，按照
[主机流量隔离验证清单](docs/zh-CN/host-traffic-validation.md) 完成检查。

## 许可证

本项目采用 [MIT 许可证](LICENSE)。

## 下载 v0.2.0

请根据 Linux 主机架构，从
[**v0.2.0 正式发布页面**](https://github.com/Benjamin1919/aria2b-go/releases/tag/v0.2.0)
下载对应归档包：

- [Linux amd64（x86-64）](https://github.com/Benjamin1919/aria2b-go/releases/download/v0.2.0/aria2b_0.2.0_linux_amd64.tar.gz)
- [Linux arm64（64 位 ARM）](https://github.com/Benjamin1919/aria2b-go/releases/download/v0.2.0/aria2b_0.2.0_linux_arm64.tar.gz)

每个归档包都附带对应的 `.sha256` 校验文件。解压前请先验证文件：

```sh
ARCH=amd64 # 64 位 ARM 主机请改为 arm64
ASSET="aria2b_0.2.0_linux_${ARCH}.tar.gz"
curl -fLO "https://github.com/Benjamin1919/aria2b-go/releases/download/v0.1.0/${ASSET}"
curl -fLO "https://github.com/Benjamin1919/aria2b-go/releases/download/v0.1.0/${ASSET}.sha256"
sha256sum --check "${ASSET}.sha256"
tar -xzf "${ASSET}"
```

发布页面还提供汇总校验文件 `SHA256SUMS`。归档包内含二进制文件、
英文 README（README.md）、MIT 许可证、`docs/` 文档（包括英文和简体中文命令行选项参考、
主机流量验证指南），以及位于 `deploy/` 下的示例 systemd 服务。

推送匹配 `v*` 的版本标签时，会触发发布工作流。工作流将验证标签、
运行测试、构建 Linux amd64 和 arm64 归档包，并将校验文件一并发布到
GitHub Release。也可以手动触发工作流，重新构建并修复已有版本的发布资源，
而无需移动现有标签。

## 流量选择模式

- `cgroupv2`（默认）：选择属于某个 systemd 服务 cgroup 的流量。
- `uid`：显式兼容模式；匹配指定 UID 所拥有的 socket。

程序不会在 cgroup 匹配失败时静默切换到 UID 匹配。

## 构建与测试

```sh
go build ./cmd/aria2b
go test ./...
./aria2b --version
```

发布构建可通过 Go linker flags 注入版本、提交和构建时间，分别对应 `main.version`、`main.commit` 和 `main.buildDate`。未发布的开发构建会显示 `dev` 和 `unknown` 元数据。

## 预检查

```sh
sudo ./aria2b --check --systemd-unit aria2.service
```

该命令检查 cgroup v2、systemd v255 或更高版本（`NFTSet=` 所需）以及 systemd 服务的 cgroup 路径，不会修改主机状态。

## nftables 配置

生成初始 nftables 表：

```sh
sudo ./aria2b --print-nft --systemd-unit aria2.service
```

生成 systemd drop-in 配置：

```sh
sudo ./aria2b --print-systemd-dropin --systemd-unit aria2.service
```

该表创建动态 cgroup 集合以及 IPv4/IPv6 定时封禁集合。每个封禁地址集合最多容纳 65,536 个元素，以限制内核内存占用；集合满时，新的封禁操作会失败并记录日志，不会无限增长。nftables 会异步回收过期元素，因此即使部分元素的超时时间已到，集合也可能暂时拒绝新元素。

生成的表适用于首次安装（系统中尚不存在 `inet aria2b`）。应用前请先检查。drop-in 使用 systemd `NFTSet=`（systemd v255+），确保 aria2 服务重启后 cgroup ID 仍能同步。先安装 nftables 表，再安装 drop-in，执行 `systemctl daemon-reload` 并重启 aria2。此功能要求使用系统级服务，而非用户级服务。

检查配置后，可直接安装：

```sh
sudo ./aria2b --install-nft --systemd-unit aria2.service
```

普通安装不会删除现有内容；如果 `inet aria2b` 已存在，安装会失败。若确实要替换该表，请显式使用破坏性选项：

```sh
sudo ./aria2b --replace-nft --systemd-unit aria2.service
```

替换操作会在一个 nftables 事务中删除并重建仅限 `table inet aria2b` 的表；该表中所有现有规则和集合都会被丢弃。如果表中包含其他应用管理的规则，请勿使用。也可以只输出规则供人工审核。显式使用 UID 兼容模式时，可通过 `--mode uid --uid <UID>` 输出或安装基于 UID 的规则；systemd cgroup drop-in 仅适用于 cgroup 模式。

## aria2 JSON-RPC 查询

默认端点为 `http://127.0.0.1:6800/jsonrpc`。通过 `ARIA2_RPC_SECRET` 环境变量设置 RPC 密钥；该密钥会作为 JSON-RPC 的 `token:` 参数发送。

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-list-active
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-peers <GID>
```

使用 `--rpc-url` 可覆盖端点。这些命令只读。请将 RPC 端点限制在 localhost 或可信网络。RPC token 位于 HTTP 请求正文中；使用 `http://` 时，网络传输不会加密。远程端点请使用 HTTPS，避免将 aria2 RPC 直接暴露到公网。

## Peer 监控

启动监控（输出 JSON Lines，不阻塞）：

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --monitor
```

只读监控仅使用 aria2 JSON-RPC，不需要 root、nftables、cgroup v2 或运行中的 systemd 服务。自动封禁还需要配置有效的流量目标并安装 nftables 表。

启用自动定时封禁：

```sh
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --monitor-block
```

监控参数包括：

- `--monitor-interval`：扫描间隔（默认 5s）
- `--monitor-markers`：用于报告的逗号分隔 peer ID 标记（默认 `XL,SD,XF,QN,BD`）
- `--block-keywords`：可立即触发 IP 封禁的客户端关键词（默认 `XL,SD,XF,QN,BD`）
- `--noprogress-keywords`：可进入无下载进度启发式判断的客户端关键词（默认 `XL,SD,XF,QN,BD,Unknown`）
- `--monitor-min-upload`：允许封禁所需的估算上传量（默认 64 MiB）
- `--monitor-min-upload-speed`：最低 peer 上传速度（默认 16 KiB/s）
- `--monitor-no-download-samples`：连续零下载样本数（默认 3）
- `--monitor-block-ttl`：定时封禁时长（默认 24h）

项目提供加固示例 systemd 服务：`deploy/aria2b-monitor.service`。安装方式及自动封禁所需权限请参阅英文 README 或完整选项文档。

`--monitor-markers` 配置的 peer ID 标记仅用于报告，不能单独触发自动封禁；该列表可以匹配原始 peer ID。独立的 `--block-keywords` 列表（默认 `XL,SD,XF,QN,BD`）匹配解码后的客户端名称，匹配成功后可立即使 peer 具备封禁资格。`--noprogress-keywords` 列表（默认 `XL,SD,XF,QN,BD,Unknown`）同样匹配解码后的客户端名称，用于持续上传/无下载启发式判断。无法识别格式的 peer ID 在这两套客户端名称规则中统一视为 `Unknown`，但监控结果仍保留原始 peer ID：估算上传量达到阈值、下载速度连续多个样本为零，且上传速度仍高于最低值。上传量由采样速度估算，并非精确计数。客户端名称和 peer ID 均由对端自报，可能被伪造；封禁 IP 也可能影响共享该地址的其他 peer。启用自动封禁前请先检查监控结果。

## 定时 IP 封禁管理

```sh
sudo ./aria2b --block-ip 203.0.113.25 --block-ttl 2h
sudo ./aria2b --unblock-ip 203.0.113.25
```

nftables 表和集合必须已存在。这些命令仅修改定时集合元素，不会安装基础表。若地址已存在于集合中，再次执行 `--block-ip` 会刷新 TTL：管理器会在一个 nftables 事务中执行幂等添加、删除和重新添加，因此命令之间不会短暂解除封禁。
