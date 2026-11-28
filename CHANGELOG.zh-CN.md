# 更新日志

这里记录 aria2b-go 的重要变更。

## [Unreleased]（尚未发布）

### 变更

- 将 `--monitor-markers` 的默认报告标记从 `XL,XF` 扩展为 `XL,SD,XF,QN,BD`。
- 将 Go 监控包 `DefaultPolicy().ClientMarkers` 与 CLI 默认值统一，确保直接使用 Go 包和通过命令行运行时行为一致。标记匹配仍然仅用于报告，不会单独赋予 peer 封禁资格。
