<div align="center">

  <img src="build/appicon.png" alt="TIMDFT" width="128" height="128" />

  # TIMDFT

  **电信装维智能交付与故障处理终端**
  Telecom Installation & Maintenance · Delivery & Fault-handling Terminal

  一个串口/SSH/Telnet 会话，人与 AI 共用 —— 左边真终端给工程师看，
  右边 TeleAgent 经纪律引擎进同一会话，备份 / 审计 / 五步法全程兜底。

  基于 [uniTerm](https://github.com/ys-ll/uniterm)（Apache-2.0）fork 改造 · TeleAgent 生态执行终端

</div>

---

## TIMDFT 是什么

TIMDFT 是面向电信装维场景的智能执行终端：网络设备的交付配置与故障处理，由 AI 在纪律引擎约束下代手，工程师只做确认。

覆盖设备：华为 VRP / H3C Comware / 锐捷 RGOS / 中兴 / 思科 的交换机、路由器、OLT、防火墙（Console 串口 / Telnet / SSH 接入）。

三层能力栈：

| 层 | 能力 |
|---|---|
| **全协议终端底座**（继承 uniTerm） | 串口 / SSH / Telnet / Mosh / Raw TCP、SFTP/SCP/FTP、RDP/VNC、30+ 数据库、K8s/容器；xterm.js 真终端、分屏工作区、GB 串口编码 |
| **装维纪律引擎**（TIMDFT 自研） | 见下"交付能力" |
| **装维知识库**（内嵌） | 见下"知识库" |

## 程序架构

**技术栈**：Go（后端）+ Wails v3（桌面框架）+ Vue 3 / TypeScript（前端）+ xterm.js（终端渲染）——单进程应用，WebView2 渲染本地界面。

```
┌─────────────────────────────────────────────────────────────┐
│                        TIMDFT.exe                            │
│                                                             │
│  ┌─────────────────────── 前端（Vue 3 + Element Plus） ─────┐ │
│  │  xterm.js 真终端 · 分屏工作区 · 连接管理 · 交付工作台    │ │
│  └────────────────────────────┬────────────────────────────┘ │
│                               │ Wails IPC                     │
│  ┌─────────────────────── 后端（Go） ───────────────────────┐ │
│  │                                                          │ │
│  │  session/     串口(GBK)/SSH/Telnet/Mosh 会话层          │ │
│  │  mcp/        MCP Server（HTTP 61207 + Bearer 令牌）     │ │
│  │      ├─ netdev.go      厂商提示符/翻页/静默完成判定     │ │
│  │      ├─ view.go        视图对齐（探测-攀升，字典无关）   │ │
│  │      └─ tools_*.go     纪律/知识库/技能 工具组          │ │
│  │  discipline/  纪律引擎（脚本解析/分级/审计/备份）        │ │
│  │  kb/          装维知识库（搜索/三库检索）               │ │
│  │  store/       持久化（设置/连接/技能/审计）               │ │
│  └────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
        │                                    │
   串口线/SSH/Telnet                  TeleAgent 等 AI 客户端
   （工程师的双手）                    （经 MCP 调 25+ 工具）
```

**数据双层架构**（知识库与技能）：`embed.FS` 内嵌基线随 exe 分发 → 首启释放到 `%APPDATA%\TIMDFT\kb\`（技能装进 `skills/.system/`）→ 之后**磁盘版优先**——外部落新 JSON 即生效，免重编译。

**MCP 工具面**（25+）：

| 组 | 工具 | 职责 |
|---|---|---|
| 连接/执行 | `list_connections` `list_sessions` `connect` `uniterm_exec` | 会话与命令执行（ netdev 完成判定） |
| 装维纪律 | `timdft_script` `timdft_backup` `timdft_config_diff` `timdft_audit` `timdft_save_gate` | dry_run 脚本 / 首登备份 / 全量配置比对 / 审计 / save 闸门 |
| 知识库 | `timdft_kb_search` `kb_show` `kb_query` `kb_docs` `kb_images` | 主库 + 83 手册 + 375 图 三库检索 |
| 技能 | `timdft_skill_list` `timdft_skill_read` | 调阅内置装维技能细则 |
| 文件 | `list_remote_dir` `download` `upload` | SFTP/SCP 传输 |

## 交付能力：AI 改配置，纪律兜底

- **只读命令视图自动重试**：按原样探发，被设备拒绝后自动换视图重试一次（用户视图→`system-view`，系统视图→`return`，深层→`return` 再 `system-view`），`display` 类查询从任何视图都能跑通。**写命令刻意不自动重试**（防厂商报错误判把 `undo` 发两遍），配置脚本需首行显式带 `system-view`；`save`/`reboot`/`reload` 由程序事前对齐到用户视图
- **脚本纪律引擎**（`timdft_script`）：NetCfg 口径脚本，`dry_run` 默认开（先出执行计划）、`#`/`!` 注释跳过、单独 `y` 确认行、**逐行下发核对回显、厂商报错即停**，返回已执行/失败/剩余清单
- **风险分级闸门**：reboot / reset saved-configuration / delete /unreserved / erase / format 等高危命令强制弹窗确认；save 等写级命令走写审批——审批策略四档可调（全部确认/写确认/高危确认/免确认）
- **save 闸门**（`timdft_save_gate`）：save 永不混入批量脚本，单独确认下发；设备 Y/N 二次提问毫秒级自动应答
- **首登自动备份**：串口/Telnet 会话首次执行命令前自动采集 `display current-configuration` 落盘 `backups/`，改坏了随时回溯
- **全量配置比对**（`timdft_config_diff`）：只传 `session_id` 即把**首登基线**与**当前运行配置**逐行比对，返回每条差异的所属配置段与原始行号。按分隔符与缩进切块（无厂商词典，Comware/VRP/IOS 通用），采集时点标记（版本横幅、`Last configuration updated at`、`Current configuration : N bytes`）默认剔除并报告，避免每次比对都假报。**只读，不发写命令、不生成回滚脚本**——恢复仍走五步法单独确认。回退前用它取原值，回退后用它确认零差异
- **按日操作审计**：`operations-YYYYMMDD.log` 中文操作日志，每条命令留痕（时间/工具/摘要/成败）
- **厂商 CLI 深度适配**：华为/H3C/锐捷提示符识别、命令完成判定（静默+提示符双条件）、`---- More ----` 多页输出自动翻页、`Error: Unrecognized command` 回显校验

**标准工作流（五步法）**：`timdft_script` dry_run 出计划 → 逐行执行核对 → `timdft_config_diff` 全量比对验证 → `timdft_save_gate` 单独保存 → 审计/备份可回溯。

> **回退不等于复原**：`undo <key>` 删的是「当前值」而非「本次新增的值」，原值存在时会连原有配置一起删掉，而改动段的回读看起来完全干净（真机实测踩过）。回退前先取原值、原值存在就显式写回，回退后以**全量零差异**为复原判据。

## 故障处理能力：知识库 + 终端联动

- **内嵌装维知识库**（274 页主库）：四川电信装维/政企条线实战知识结构化入库——安全大脑部署（二层/三层/旁路）、FTTR-B/无线 AC+AP、视频监控勘查、局域网设计选型（带机量/带宽公式）、二层环路/断网卡顿/私接路由器/NAT 回流排障、SDWAN、OTN 两线业务等
- **三库检索**：主库速记 + **83 份附件手册全文**（部署手册/故障案例）+ **375 张截图语义描述**（拓扑图/配置界面）一次查全
- **排障闭环**：`timdft_kb_search` 拿处置步骤 → 知识库命令直接经纪律引擎下发设备 → 回读验证——查到即修好，不用切窗口抄命令

## AI 接入：内置 + MCP 双通道

- **内置 AI 面板**：TIMDFT 自带 AI Agent，装维技能作为系统提示词自动生效，单机开箱即用
- **MCP Server**（25+ 工具）：连接/执行/文件 + 装维纪律 5 工具（script/backup/config_diff/audit/save_gate）+ 知识库 5 工具（search/show/query/docs/images）+ 技能读取 2 工具——TeleAgent 等 AI 客户端经 HTTP 61207 + Bearer 令牌接入，凭据不出应用
- **一键对接**：生成令牌弹窗内置 TeleAgent / Claude Code / Codex 等客户端配置模板，复制粘贴即接入

## 内置装维技能

随包分发三个系统技能（内置 AI 自动加载，外部 Agent 经 `timdft_skill_list` / `timdft_skill_read` 按需调阅）：

| 技能 | 用途 |
|---|---|
| **netcfg-studio** | 华为/H3C/锐捷配置脚本生成规范（NetCfg 口径：纯命令、无包裹、不编造命令） |
| **serial-console-ops** | 串口运维纪律（五步法、回显核对、全量比对与回退取原值、备份翻页实测经验） |
| **survey-delivery-fault-kb** | 装维知识库使用与数据重建流程 |

## 知识库更新链路

语雀源头 → 定时增量抓取 → 一键脚本 `update_kb.ps1` 检测变更自动重编译 → 新 exe 即新知识库（数据双层架构：内嵌基线 + 磁盘优先层）。

## 与上游 uniTerm 的差异

| 方面 | uniTerm 上游 | TIMDFT |
|---|---|---|
| 定位 | 通用一站式终端 | 电信装维智能交付与故障处理终端 |
| 命令风险分级 | Linux Shell 导向 | 网络设备命令分级 + 视图对齐 |
| 装维知识库 | 无 | 274 页主库 + 83 手册 + 375 图，MCP 检索 |
| 配置纪律 | 无 | dry_run/回显核对/save 闸门/首登备份/审计日志 |
| 界面语言 | 11 种 | 简体中文 + English |
| 主题 | 3 种 | 4 种（含电信红品牌主题） |

## 真机验证记录

华为 Eudemon1000E-C1 防火墙（COM4 串口）全链路实测：视图对齐（用户/系统/接口/policy 深层视图互切）✓ 多页自动翻页 ✓ reboot 高危拦截 ✓ dry_run 计划 → 逐行执行 → 回读 → save 闸门（Y/N 毫秒应答）✓ 首登备份落盘 ✓ 审计日志追加 ✓。

## 从源码构建

依赖：Go 1.26+、Node.js 20+、wails3 CLI v3.1.0

```bash
cd frontend && npm install && cd ..
wails3 build
```

Windows 产物在 `bin/TIMDFT.exe`；知识库/技能数据更新见 `update_kb.ps1`。

## 致谢与开源声明

- 本项目 fork 自 [ys-ll/uniterm](https://github.com/ys-ll/uniterm)（Apache License 2.0），感谢原作者及所有贡献者
- 上游许可证见 [LICENSE](LICENSE)，第三方声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)，改名与修改说明见 [NOTICE](NOTICE)

## License

Apache 2.0（继承自上游）

> AI生成
