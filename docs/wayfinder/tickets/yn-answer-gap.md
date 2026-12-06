# 票：普通命令的交互 Y/N 提示无人应答（假成功）

- 类型：task
- 状态：部分关闭（2026-12-06）——exec 路径真机验证闭环；save 文件名步骤留档待续。随 v1.5.10 发布

## 问题

exec 路径只对 save/reboot/reload 头部命令应答 Y/N；普通命令（undo vlan…）
的交互 Y/N 无人应答 → 设备超时放弃、命令未生效、工具报 exit 0（假成功）。

## 已修复并真机验证（exec 路径）

- 应答机制重写为**按行状态机**（netdev.go answerPendingPromptLocked）：
  输入按 \r/\n 切成完整行（H3C 串口回 CR），逐行分类应答——Y/N 行答 `y\n`、
  文件名行（须以 `:` 结尾）答 `\n`；应答过的行用前缀去重（回显行
  `[Y/N]:y` 以应答行为前缀 → 跳过）；多行问题只在可执行行完整时应答。
- 真机（2026-12-06，COM3 H3C MSR1000）：`undo vlan 89` → Y/N 一次应答、
  真实删除、exit 0 如实报成功。**核心 bug 闭环。**

## save gate 文件名步骤：仍未解决（留档）

save 三段流（Y/N→文件名→覆盖）上，Y/N 能应答，但文件名提示在本机反复失败。
调试时间线（yn-debug.log，2026-12-06）：

```
line="The current configuration will be written … Are you sure? [Y/N]:"   ← 问题行被看到
line=""
line=""
line="<H3C>y"        ← 应答的 y 到达设备，但落在新提示符行——设备已放弃问题
line="^"
line="% Unrecognized command found at '^' position."   ← y 被当命令拒
```

即：状态机看到问题行、应答发出、字节到达设备（设备回显了 y），
**但设备在问题未答时先放弃了问题**（或输入在问题打印期间到达被缓存、
问题结束后按命令处理）。串口写路径的时序（tap 应答 vs 设备问题窗口）
无法远程定位——需要设备在场做逐毫秒插桩。exec 路径的 undo 验证不受
此影响（那条链路时序宽松）。

## 结论

- 交付：exec 路径 Y/N 自动应答（假成功 bug 的核心修复）已真机闭环。
- 留档：save 文件名步的手动序列（y → 回车 → y → 回车）仍可用；
  设备侧无半状态。
