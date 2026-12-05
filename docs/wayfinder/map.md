# Wayfinder 地图：TIMDFT 审查修复到可安全发布

> 本地 markdown tracker（用户指定，未建 GitHub issue）。票在 `tickets/`，按文件名引用。

## Destination

P0/P1 已修复并真机回归通过（identical=true 137/137）；本图找到的路是：**P2/P3 修复顺序锁定、文档缺陷补齐、提交/推送/发版授权范围明确**——到达终点时，代码可安全发布且没有未决决策。

## Notes

- 领域词汇见根目录 `GLOSSARY.md`；决策见 `docs/adr/`（0001 采集完整性拒绝、0002 歧义缩写判级、0003 重试门槛）。
- 每次会话只解一张票（research 票除外）；票先认领再动手。
- 真机设备：H3C MSR1000（COM3@9600，只读约束）；冒烟二进制在 `.temp\TIMDFT-smoke.exe`（108MB，未压缩）。
- 代码当前只在工作树（19 文件 +562/−56），未提交、未推送、未发版。

## Decisions so far

- [采集完整性边界限定配置路径](tickets/truncation-boundary.md)：通用工具截断是分页策略，不纳入完整性承诺（ADR-0001 决策 5 的用户确认）。
- [ViewNavigator 拆分推迟到 P2 之后](tickets/viewnavigator-timing.md)：架构改动与行为修复分开提交。
- [handoff 技能不启用](tickets/handoff-skip.md)：用户选择跳过该技能尝试。
- [wayfinder 落本地文档](tickets/wayfinder-local.md)：不建 GitHub issue（仓库 PUBLIC，建票属外部发布）。
- [P2 只修 9→2→7→1，其余划掉](tickets/p2-order.md)：第 8 项经核实无需修（telnet 走协商尺寸）；9/2/7/1 四项已修复并全量回归通过。
- [发布授权范围：v1.5.9 已发布](tickets/release-authorization.md)：提交 4839869 已推送，Release 三资产 digest 逐字节一致，自动更新端点返回 v1.5.9。
- [CHANGELOG 补齐与去重](tickets/changelog-repair.md)：v1.5.0–v1.5.3 补齐、v1.5.5 重复删除，随发布提交完成。

## Not yet specified

- P3 六项是否纳入本 effort（健壮性卫生，当前不影响交付正确性）。
- CH340 串口释放时序排查（关闭端口后 device not functioning，需物理重插）——属新任务还是本 effort 尾巴，待定。
- 窄面板期旧备份折行：是否加「基线疑似折行」提示（新增功能，用户未定）。
- known_hosts 测试隔离缺陷（测试写用户真实 known_hosts）——只记录不修。
- 生产设备 >1MiB 配置的真机验证手段（本机 4KB 配置无法触发截断拒绝）。

## Out of scope

- handoff 技能尝试（用户已定不启用，见 Decisions so far）。
- GitHub issue 建票（用户选本地文档，避免 PUBLIC 仓库的外部发布）。
- 会话重启丢失、批量多设备下发、结构化 ping/tracert 等功能待办（属产品 backlog，非本 effort）。
