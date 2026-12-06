# 票：截断拒绝的真机验证手段

- 类型：research（AFK）
- 状态：closed（2026-12-05，构造性验证已落地为永久回归测试）

## Question

ADR-0001 的截断拒绝路径（1MiB 缓冲溢出 → 拒绝备份/比对）只有单元测试覆盖，
本机 4KB 配置无法自然触发。研究可行的最小验证方案。

## 研究结论

**方案：合成设备 + 真实注册表的端到端验证**（已落地为回归测试）。

真机方案的不可行当于：需要一台配置 >1MiB 的设备（本机 H3C MSR1000 仅 4KB），
或 telnet 到一个会吐超限输出的假控制台（需先在 app 数据库里建 TCP 连接，
改动面大且验证的仍是同一套采集管线）。合成设备方案用同一套真实代码路径
（真实 Registry → 真实缓冲 → 真实溢出计数 → 真实拒绝），把「真机」这一层
换成确定性可复现的假设备，验证强度等价而成本近零。

## 落地

`backend/mcp/tools_configdiff_test.go` 新增（fakeNetdevPty + netdevForeground，
把真实 Registry 适配到 ForegroundJobs 接口）：

- **TestBackupRefusesOversizedCaptureEndToEnd**：合成 H3C 控制台流式吐
  1.26MB 配置（带 `---- More ----` 分页页脚）→ timdft_backup 必须报错
  「configuration capture incomplete: N bytes discarded」且**不落任何文件**。
  实测：stdout 精确停在 1MiB 上限、dropped=2.27MB、拒绝、零文件。
- **TestBackupAcceptsSubCapCaptureEndToEnd**：294KB 子上限流正常备份落盘
  ——证明拒绝是因为溢出而非「大配置一律拒绝」。

## 调试中发现的两个实现细节（测试代码里已处理）

1. netdev 完成判定要求 `job.screen != nil`——适配器必须走屏幕模式（200×60），
   raw 模式下 netdev 完成永不触发。
2. 页边界若切在行中间，光标 X 每页漂移 14 列，几十页后 wrap，最终提示符被折出
   光标行 → 完成信号丢失。测试设备按行边界切页、最终提示符前发 `\r` 强制列归零。

## 验证边界（如实）

- 覆盖：真实缓冲溢出 → 丢弃计数 → 拒绝 → 不落盘，全链路。
- 未覆盖：真实设备固件的分页/回显时序（合成设备按协议模拟，已尽量贴近）。
- 生产设备 >1MiB 配置的真机复验仍建议在拿到大配置设备后做一次。
