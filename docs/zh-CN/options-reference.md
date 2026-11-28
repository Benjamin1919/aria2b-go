# 命令行选项参考（简体中文）

本文列出 `aria2b` 注册的所有命令行参数。默认值来自当前 CLI 参数定义。程序目前不读取独立配置文件：请使用命令行参数配置；RPC 密钥也可通过 `ARIA2_RPC_SECRET` 环境变量设置。

## 语法

Go `flag` 解析器支持值参数使用 `--name value` 或 `--name=value`。布尔参数可使用 `--name`（等同于 true）、`--name=true` 或 `--name=false`，例如 `--monitor` 表示启用监控。参数名区分大小写。

时间长度使用 Go duration 格式，例如 `30s`、`5m` 或 `24h`。字节阈值为整数 byte（不接受 MiB/KiB 字符串）；速度阈值为每秒整数 byte。逗号分隔的关键词列表会去除首尾空格，并以不区分大小写的子字符串方式匹配。

## 全部选项

| 选项 | 默认值 | 用法 / 作用 |
|---|---:|---|
| `--version` | `false` | 输出版本、提交和构建时间，然后退出。 |
| `--mode` | `cgroupv2` | 流量选择器：`cgroupv2`（推荐；systemd 服务 cgroup）或 `uid`（按 socket 所属 UID 匹配的兼容模式）。 |
| `--systemd-unit` | `aria2.service` | `cgroupv2` 模式下的目标 systemd unit。请填写实际服务名，例如 `--systemd-unit aria2-daemon.service`。 |
| `--uid` | `-1` | `--mode uid` 使用的 socket 所属 UID；该模式下必填，必须是非负 32 位 UID。 |
| `--check` | `false` | 执行目标环境预检查并退出，不更改主机状态。 |
| `--print-nft` | `false` | 输出初始 nftables 表配置，供审核。 |
| `--install-nft` | `false` | 安装基础 `inet aria2b` 表；如果表已存在则失败。 |
| `--replace-nft` | `false` | 显式删除并重建目标表。具有破坏性：会删除 `inet aria2b` 中的所有对象。 |
| `--print-systemd-dropin` | `false` | 输出 systemd `NFTSet=` drop-in；仅支持 `cgroupv2` 模式。 |
| `--block-ip` | 空 | 将指定 IPv4 或 IPv6 地址加入定时封禁集合。要求表和集合已存在。 |
| `--unblock-ip` | 空 | 从定时封禁集合中移除指定 IPv4 或 IPv6 地址。 |
| `--block-ttl` | `1h` | 手动执行 `--block-ip` 时的 TTL，必须为正值。例如 `--block-ttl 90m`。 |
| `--rpc-url` | `http://127.0.0.1:6800/jsonrpc` | aria2 JSON-RPC URL。远程使用时请采用 `https://`。 |
| `--rpc-secret` | `ARIA2_RPC_SECRET` 的值，或空 | aria2 RPC 密钥。显式参数优先于环境变量。作为 aria2 的 `token:` 参数发送。 |
| `--rpc-list-active` | `false` | 查询并以 JSON 输出活动下载任务。只读；RPC 请求超时为 10 秒。 |
| `--rpc-peers` | 空 | 查询并输出指定下载 GID 的 peer，例如 `--rpc-peers 0123456789abcdef`。只读；RPC 请求超时为 10 秒。 |
| `--monitor` | `false` | 持续扫描 aria2 活动下载，并以 JSON Lines 输出发现结果。启动后立即扫描一次，再按配置间隔扫描。 |
| `--monitor-block` | `false` | 对具备封禁资格的发现结果启用自动定时封禁。需要 `--monitor`、有效目标和已安装的 nftables 表。 |
| `--monitor-block-ttl` | `24h` | 监控触发封禁的时长；启用 `--monitor-block` 时必须为正值。 |
| `--monitor-interval` | `5s` | peer 扫描间隔；必须为正值。 |
| `--monitor-min-upload` | `67108864` byte（64 MiB） | peer 达到该估算上传量后，才可由无进度启发式判断封禁；必须大于零。 |
| `--monitor-min-upload-speed` | `16384` B/s（16 KiB/s） | 无进度样本要求的最低观测上传速度；必须大于零。 |
| `--monitor-no-download-samples` | `3` | 无下载进度启发式所需的连续零下载速度样本数；必须大于零。 |
| `--monitor-markers` | `XL,SD,XF,QN,BD` | 以逗号分隔的 peer ID/客户端标记，用于报告。仅报告；该列表本身不会赋予封禁资格。 |
| `--block-keywords` | `XL,SD,XF,QN,BD` | 以逗号分隔的客户端名称关键词；启用 `--monitor-block` 时，匹配后可立即具备封禁资格。 |
| `--noprogress-keywords` | `XL,SD,XF,QN,BD,Unknown` | 以逗号分隔的客户端名称关键词；匹配后可进入持续上传/无下载进度启发式判断。 |

## 常用示例

### 预检查并生成配置

```sh
sudo ./aria2b --check --systemd-unit aria2.service
sudo ./aria2b --print-nft --systemd-unit aria2.service
sudo ./aria2b --print-systemd-dropin --systemd-unit aria2.service
```

### 使用 UID 兼容模式

```sh
sudo ./aria2b --mode uid --uid 1001 --print-nft
```

UID 模式按 socket 的 UID 匹配，因此同一 UID 下的其他进程也可能受到影响。此模式不使用 systemd cgroup drop-in。

### 查询 aria2 RPC

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-list-active
ARIA2_RPC_SECRET='your-secret' ./aria2b --rpc-peers '<GID>'
```

### 先监控、不封禁；审核后再启用封禁

```sh
ARIA2_RPC_SECRET='your-secret' ./aria2b --monitor
# 审核 JSONL 结果后：
ARIA2_RPC_SECRET='your-secret' sudo -E ./aria2b --monitor --monitor-block --systemd-unit aria2.service
```

### 调整监控阈值

```sh
./aria2b --monitor --monitor-interval 10s \
  --monitor-min-upload 134217728 \
  --monitor-min-upload-speed 32768 \
  --monitor-no-download-samples 5 \
  --monitor-markers XL,SD,XF,QN,BD \
  --block-keywords XL,SD,XF,QN,BD \
  --noprogress-keywords XL,SD,XF,QN,BD,Unknown
```

### 手动添加和解除定时封禁

```sh
sudo ./aria2b --block-ip 203.0.113.25 --block-ttl 2h
sudo ./aria2b --unblock-ip 203.0.113.25
```

## 操作兼容性与安全

- `--install-nft` 和 `--replace-nft` 互斥，且不能与其他操作参数组合使用。
- `--rpc-list-active` 和 `--rpc-peers` 互斥，且不能与目标、nftables、封禁或监控操作组合。
- `--monitor-block` 需要同时启用 `--monitor`；监控模式不能与预检查、nft 输出或手动封禁操作组合。
- `--block-ip` 和 `--unblock-ip` 不能同时使用。
- `--print-nft` 和 `--print-systemd-dropin` 可同时使用，以审核安装所需的两部分配置。
- 只读 RPC 查询和监控模式不需要 root。安装/替换 nftables 或修改定时集合通常需要 root 或 `CAP_NET_ADMIN`。
- `--replace-nft` 会破坏现有配置。使用前请检查生成规则和现有表。

## 重要默认值与行为

- 默认选择器为 `cgroupv2`，目标为 `aria2.service`。需要统一 cgroup v2，以及支持 `NFTSet=` 同步的 systemd v255 或更高版本。
- 生成的表名为 `inet aria2b`；IPv4/IPv6 封禁集合的默认元素超时为 1 小时，每个集合最多 65,536 个元素。CLI 手动封禁和监控封禁的 TTL 会覆盖每个元素的默认超时。
- RPC 默认监听端点为 localhost。请将 aria2 RPC 限制在 localhost 或可信网络；HTTP RPC 密钥不会在传输过程中加密。
- 监控上传量根据采样上传速度估算，并非精确的 peer 字节计数。peer ID 和客户端名称均由对端自报。
- 关键词/标记匹配不区分大小写，采用子字符串匹配。逗号分隔列表中的空项会被忽略。
- 程序没有 daemon 配置文件；可通过 systemd 服务的 `ExecStart=` 传递参数，并通过环境文件提供密钥。

在将 cgroup 流量过滤视为已通过生产验证之前，请先完成[主机流量隔离验证](host-traffic-validation.md)。
