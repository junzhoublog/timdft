# 票：发布授权范围

- 类型：grilling（HITL）
- 状态：open

## Question

本轮修复（19 文件 +562/−56，含 3 个 ADR 决策与 GLOSSARY.md）只在工作树。提交、推送、GitHub Release 的授权范围如何划定？

需要决策的子问题：

1. 提交粒度：一个提交打包全部修复，还是按 P0/P1 语义拆分？
2. 是否同步 CHANGELOG（当前缺 v1.5.0–v1.5.3 段落、v1.5.5 段落重复——见 changelog-repair 票）与 TIMDFT改造蓝图？
3. 发版版本号：v1.5.9 还是其他？Release notes 里如何如实标注「真机验证范围」（三项仅单测覆盖）？
4. 是否在发版前把 CHANGELOG 补齐（依赖 changelog-repair 票完成）？

## 阻塞

- 前置：[CHANGELOG 补齐](changelog-repair.md)（若决定发版时文档同步）

## 记录

（解票时在此记录答案）
