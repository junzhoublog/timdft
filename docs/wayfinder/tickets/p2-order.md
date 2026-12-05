# 票：P2 修复顺序确认

- 类型：grilling（HITL）
- 状态：closed（2026-12-04）

## Question

P2 九项是否按建议顺序 8→9→2→7→1 全做？

## 决议

**只修 9→2→7→1，其余划掉**（用户确认，2026-12-04）：

1. **第 8 项（telnet NAWS）经核实无需修**：TelnetSession 不属于 TCPSession，
   sessionScreenSize 走 GetPendingSize() 协商尺寸，未协商时回退固定 200×60——
   从不走面板宽度，v1.5.8 折行缺陷在 telnet 上不会复现。此前判断有误，划掉。
2. **第 9 项已修**：promptEcho/barePrompt 正则补 Cisco 风格（`R1#`/`R1>`）；
   备份命令按 CLI 家族选择（backupReadCommand：Cisco→show running-config，
   华为/H3C→display current-configuration），自动首登备份与手动备份同路径。
3. **第 2 项已修**：vendorHostname 剥 `*`（华为提交态 `[*HUAWEI]` 与
   `<HUAWEI>` 归一为同一设备身份）。
4. **第 7 项已修**：package.ps1 构建后校验产物新鲜度（mtime 早于构建起点即
   中断），杜绝拿旧 exe 打包；脚本语法校验通过。
5. **第 1 项已修**：只读命令输出引用错误文本（如 logbuffer 里的 "failed to"）
   不再被误报为失败——成功路径改为只看行首锚定的解析拒绝；写级路径维持
   「错误标记 + 拒绝类才爬升」。
6. 第 3、4、5、6 项延后（低频/理论风险/已有兜底/纯外观），不再排期。

## 验证

- 新增测试：TestPromptEchoCiscoStyle、TestBackupReadCommandByFamily、
  TestVendorHostnameStripsCommitMarker、TestExecNetdevReadCommandWithQuotedErrorTextSucceeds
- `go test ./backend/... .` 全绿；package.ps1 通过 PowerShell 语法解析。
- 真机回归待做（H3C 上 display/备份路径不受 Cisco 分支影响，可复用冒烟二进制）。
