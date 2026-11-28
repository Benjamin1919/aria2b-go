# 更新日志

这里记录 aria2b-go 的重要变更。

## [Unreleased]（尚未发布）

## [0.2.0] - 2026-11-28

### 修复

- 对无法识别格式的 peer ID，在客户端名称封禁规则和无进度规则中统一按 `Unknown` 处理。这样可避免原始 peer ID 中偶然出现的字符触发立即封禁，也使默认的 `Unknown` 无进度规则真正生效。监控结果和报告标记匹配仍保留原始 peer ID。

### 变更

- 将 `--monitor-markers` 的默认报告标记从 `XL,XF` 扩展为 `XL,SD,XF,QN,BD`。
- 将 Go 监控包 `DefaultPolicy().ClientMarkers` 与 CLI 默认值统一，确保直接使用 Go 包和通过命令行运行时行为一致。标记匹配仍然仅用于报告，不会单独赋予 peer 封禁资格。
