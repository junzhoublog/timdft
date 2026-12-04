# TIMDFT 改造蓝图

> **TIMDFT** = **T**elecom **I**nstallation & **M**aintenance · **D**elivery & **F**ault-handling **T**erminal
> 中文名：电信装维智能交付与故障处理终端
> 本体：基于 ys-ll/uniterm（Apache 2.0）fork 的 TeleAgent 生态装维专属执行终端
> 蓝图基线：uniTerm main 分支（v2.0，2026-11-29 发布，经 Gitee 归档 8.2MB zip 落地本目录）

---

## 一、项目定位

一句话：**一个串口/SSH/Telnet 会话，人和 TeleAgent 共用；左边 xterm.js 真终端给人看，右边 AI 经纪律引擎进同一会话，备份/审计/五步法全程兜底。**

三层继承关系：

| 来源 | 继承什么 |
|---|---|
| uniTerm（底座） | GUI（五端、xterm.js、分屏、连接管理）、30+ 协议（串口/SSH/Telnet/Mosh/Raw TCP + SFTP/RDP/VNC）、内置 AI Agent、MCP Server（Streamable HTTP 61207 + Bearer Token）、审计 JSONL、GBK 编码 |
| AITS v3.0（灵魂） | 脚本纪律引擎（dry_run/danger 行/报错即停/y 确认行）、首登自动备份、操作审计日志、厂商提示符词典与分页处理、五步法闸门 |
| TeleAgent（生态位） | MCP 注册直连、勘察设计交付知识库（274 页 kb_data.json）5 工具、装维工作流（NetCfg 四步） |

## 二、底座勘察结论（已核实的代码事实）

代码规模：Go 506 文件 / 4.2MB + Vue-TS 431 文件 / 4.3MB，全模块带单测。关键模块定位：

| 能力 | 位置 | 状态 |
|---|---|---|
| MCP Server | `backend/mcp/`（server/tools/tools_job/tools_file/risk/job/completion） | 现成，HTTP 61207 + token，Env 结构体注入式架构，扩展点干净 |
| 前台作业（往活终端打字） | `backend/mcp/job.go` + `app_mcp.go:1094 StartForeground` | 现成，含屏幕仿真器/滚回/水印 |
| 串口会话 | `backend/session/serial_session.go` | 现成，go.bug.st/serial，支持 GBK/GX 换行模式/本地回显/Zmodem |
| 完成判定 | `backend/mcp/completion.go` | **缺陷点**：给命令追加 `__UT_<token>;` 回执标记，shell 专用；网络设备 CLI 不认识（已在 Eudemon1000E-C1 上实测"报错但不影响操作"） |
| 风险分级 | `backend/mcp/risk.go` | **缺陷点**：纯 Linux Shell 词典（rm -rf/mkfs/dd）；网络设备命令（reboot/reset saved-configuration/delete）全部漏判 |
| 确认策略 | `server.go` 四档（ConfirmAll/ConfirmWrite/ConfirmDangerous/Bypass）+ 审批弹窗 | 现成 |
| 审计 | `tools.go audit()` AuditEntry JSONL | 现成，需扩展为按日文件 + 中文装维口径 |
| 会话日志 | `backend/session/output_log.go` + `backend/recorder/` | 现成（AITS 备份/兑底可借力） |
| 持久化 | `backend/store/`（29 个 store） | 现成 |
| 连接管理导入 | `backend/importer/`（MobaXterm/Xshell 导入） | 现成 |
| AI Agent | `frontend/src/services/agent.ts`（50KB，规划-执行-观察循环） | 现成，Anthropic/OpenAI 兼容 |

**AITS 网关当年用约 800 行 Python 做的事（开口/收发/多协议/回显），底座全有且带 GUI——fork 决策成立。缺的只有装维纪律层，且都有干净注入口。**

## 三、三期改造路线

### M0 品牌改造 + 首次构建（预计 0.5~1 天）

改造点（构建身份层，≈10 个文件，不碰内部注释）：

| 文件 | 改什么 |
|---|---|
| `build/config.yml` | productName/companyName → TIMDFT；productIdentifier → 如 `github.com/junzhoublog/timdft`；description 版权声名含 fork 来源 |
| `wails.json` | name/outputfilename → TIMDFT；author 改本人 |
| `build/appicon*.png` | 换图标（可后续用绘制工具出新标） |
| `frontend` 标题/i18n | 应用名 TIMDFT；界面语言裁剪为 简中+英文（其余 9 语言删除，减维护面） |
| `README.md` | 重写为 TIMDFT 中文 README，**顶部显著标注 Forked from [ys-ll/uniterm](https://github.com/ys-ll/uniterm) (Apache-2.0)**，附改造说明清单 |
| `NOTICE`（新增） | 按 Apache 2.0 §4(b)-(d)：产品改名声明、上游版权、修改范围概述 |

Apache 2.0 合规三件套必须保留：`LICENSE`、`THIRD_PARTY_NOTICES.md`、上游版权声明。

**module 路径决策（需拍板）**：推荐硬 fork——`go mod edit -module github.com/<你的账号>/timdft` + 全局 import 重写。理由：TIMDFT 改的恰是上游高速迭代的文件（risk/job/tools），保留原 module 路径换不来干净合并，改名换清晰产权。代价：上游有价值特性需 cherry-pick 手工移植。

**工具链 gap（构建前必须补齐）**：
- Go：本机 1.21.5 → **需升 1.26+**（go.mod 要求 go 1.26.2）
- git：本机缺失 → 安装（fork 血统管理与上游对照必需）
- Node：v24.18.0 ✓（要求 20+）
- wails3 CLI v3.1.0：`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- 构建命令：`cd TIMDFT/frontend && npm install && cd .. && wails3 build`

验收标准：本地构建出 TIMDFT.exe，GUI 可开，TeleAgent 能注册并连上其 MCP（HTTP 61207 + token），原版所有功能不回退。

### M1 网络设备模式（预计 2~3 天）——让底座认识网络设备

| 注入点 | 改造内容 | 移植来源 |
|---|---|---|
| `backend/mcp/risk.go` | 新增网络设备命令分级器：danger 词典（reboot / reset saved-configuration / delete ...unreserved / erase / format / restore factory-configuration 等）+ write 词典（system-view/save/undo/批量接口配置）；serial/telnet 会话自动启用该分级器 | AITS danger 行识别口径 |
| `backend/mcp/completion.go` | 网络设备 CLITerm 策略：**不追加 `__UT_` 标记**，改用"厂商提示符正则 + 静默窗口"双条件（idle_ms 口径）判定行结束；连上设备先空回车探提示符，学习厂商类型 | AITS idle 判定 + 厂商词典 |
| `backend/mcp/job.go` | 分页处理：检测 `---- More ----` / `请按空格键` 自动发送空格翻页直到结束（display current-configuration 最长 8 页场景） | AITS 自动翻页 |
| `backend/session/` | 无需改动（serial 已含 GBK/换行/回显） | — |

验收标准（真机，COM 口接华为 Eudemon + H3C）：① 对设备下发命令不再出现 `__UT_` 未识别报错；② display current-configuration 8 页自动翻完无人工介入；③ reboot 类命令触发 danger 弹窗。

### M2 纪律引擎移植（预计 3~5 天）——AITS 灵魂进 Go

新增 `backend/discipline/` 包，四个文件，通过 `Env` 新增函数字段注入 server.go 骨架（零侵入扩展）：

| 文件 | 职责 | 对应 AITS 能力 |
|---|---|---|
| `script.go` | 脚本引擎：`#`/`!` 注释行跳过、单独 `y` 确认行、danger 行标红、逐行下发核对回显、报错即停（stop_on_error）、dry_run 默认 true 只出执行计划 | aits_serial_script |
| `backup.go` | 首登自动备份：首次连上设备自动采集 display current-configuration（经 M1 翻页）存 `backups/设备名_时间戳.cfg` | v2 首登备份 |
| `audit.go` | 按日操作日志 `operations-YYYYMMDD.log`（中文口径：时间/工具/参数摘要/成败/耗时） | 兑底保障 |
| `vendor.go` | 厂商词典：提示符正则、分页关闭命令、save 命令、视图切换识别（华为 `[...]`/H3C `[...]`/锐捷 `#`/中兴新旧平台） | 五步法支撑 |

MCP 工具面新增（沿用现有 uniterm_* 命名风格，装维组改名 timdft_*）：
`timdft_script`（脚本执行，dry_run 默认）、`timdft_backup`（手动/查询备份）、`timdft_audit`（查操作日志）、**`timdft_save_gate`（save 闸门：任何 save/write 命令单独弹确认，永不进批量脚本）**。

验收标准：与 MCTS 同口径回归——T2 干跑解析正确（8 行→5 条待发行）、T3 只读脚本两步全过、T4 第 2 行伪命令报错即停、首登备份产出 5KB+ 原始配置。真机按五步法完整改一次接口配置（清单→确认→逐行→display 回读→单独 save）。

### M3 知识库 + TeleAgent 深度对接（预计 2~3 天）

| 事项 | 内容 |
|---|---|
| 知识库内嵌 | kb_data.json（267KB，274 页主库）以 `embed.FS` 编进 Go；新增 `timdft_kb_search / kb_show / kb_query / kb_docs / kb_images` 五工具，与 AITS 工具语义对齐 |
| TeleAgent 一键注册 | 设置页加"对接 TeleAgent"按钮：自动生成 MCP 配置（URL+token）复制到剪贴板/导出 JSON |
| 五步法向导（可选） | 前端新增"交付工作台"面板：工单式引导 清单→确认→执行→回读→save，每步留痕进 audit |
| 双知识库策略 | 装维库随包分发；华为安全大脑库（17586 节）继续本机个人版，不进分发包（既定口径不变） |
| AITS 退役路线 | TIMDFT M2 验收通过后，AITS v3.0 停止迭代、归档为应急回退（同 C 版 exe 待遇）；TeleAgent MCP 注册从 aits mcp-server-v2 切换到 TIMDFT |

## 四、改造前后 MCP 工具面全景

| 组 | 工具 | 来源 |
|---|---|---|
| 连接 | list_connections / list_sessions / connect（含串口） | 底座原样 |
| 执行-前台 | uniterm_exec / exec_result / interrupt / capture / collect_output / send_key | 底座（M1 改完成判定） |
| 执行-后台 | exec_command / get_command_output（SSH 模式） | 底座原样 |
| 文件 | list_remote_dir / download / upload | 底座原样 |
| **装维** | **timdft_script / timdft_backup / timdft_audit / timdft_save_gate** | M2 新增 |
| **知识** | **timdft_kb_search / kb_show / kb_query / kb_docs / kb_images** | M3 新增 |

## 五、风险与对策

| 风险 | 对策 |
|---|---|
| 上游迭代快（40+ alpha/半年），合并地狱 | 硬 fork + module 改名；上游有价值特性按 cherry-pick 移植，不追全量 |
| 247 个文件含 "uniTerm" 字符串 | 只改构建身份层；内部注释/常量不追求清零（不影响产品呈现） |
| Go 1.26 + wails3 工具链 | M0 一次性装齐；构建失败优先查 WebView2/gcc 环境 |
| 单机维护精力 | 砍语言包（留中英）、砍用不到的面板（数据库/K8s 面板可后续隐藏不删），聚焦装维 |
| 知识库合规 | 沿用既定策略：主库脱敏分发、内部手册不外传；凭据保持 RFC5737 口径 |

## 六、决策待定项（已拍板，2026-12-01）

1. **module 改名**：已执行，`github.com/junzhoublog/timdft`（硬 fork，2026-12-02 按仓库地址格式第二次修正）。
2. **语言裁剪**：已执行，11 语言 → 简中+英文（zh-TW 用户回落简中）。
3. **GitHub 仓库**：已建，https://github.com/junzhoublog/timdft（私有，commit 历史从 v1.0.0 起步）。
4. **图标**：已生成全新图标（深蓝→青蓝渐变 + 终端窗口 >_ 提示符 + 齿轮扳手），替换 appicon/tray/favicon 三处。

## 七、M0 完成记录（2026-12-01）

| 事项 | 状态 |
|---|---|
| 源码获取 | Gitee 归档 zip（GitHub 超时），8.2MB |
| 品牌改造 | config.yml/wails.json/go 源/前端/Taskfile/README/NOTICE 全部完成，247 文件级品牌串与 module 路径改写 |
| 语言裁剪 | 9 个语言 json 已删、i18n/Element locale/LANGUAGE_OPTIONS 同步精简 |
| 图标 | ImageGen 生成 → System.Drawing 缩放部署 1024/64/256 三处，PNG 验签通过 |
| 合规 | LICENSE + THIRD_PARTY_NOTICES.md 保留；NOTICE 声明 fork 来源与修改范围；exe 版权字段内嵌 fork 声明 |
| 工具链 | Go 1.26.2（工作区 tools\go，不污染系统）、wails3 v3.1.0（tools\gopath\bin）、Node 24（TeleAgent runtime）|
| 构建 | `wails3 build VERSION=1.0.0` 全绿，产出 `bin\TIMDFT.exe` 74.3MB，版本资源五项验证通过 |
| 保留兼容层 | importer .utm 格式标识、unitermerr 协议、uniterm-* MCP 工具名（TeleAgent 对接兼容）、终端主题 id、web staging 目录 |

**踩坑记录（重要）**：PowerShell 5.1 + [IO.File]::WriteAllText 批量改写在本机曾造成不可再现的字符级损坏（`"`→U、P→r、d→e，疑似终端安全软件挂钩写盘），导致首轮改名产生的 3 个源文件损坏。已改为 Python 脚本重做全部替换并内置读回自验 + 坏特征全树扫描（19 项断言全 PASS）后重新构建通过。**后续所有批量文本改写一律使用 Python 路径。**

## 八、M1 完成记录（2026-12-02，v1.1.0）——网络设备模式

| 能力 | 实现位置 | 说明 |
|---|---|---|
| 厂商提示符词典 | `backend/mcp/netdev.go` | 华为 VRP/H3C Comware（`<H>` `[H]` `[H-GigabitEthernet0/0/1]` `[~H]`）、锐捷/思科/中兴（`H#` `H(config)#` `H>`）；`<CR>` 等输出词黑名单防误判 |
| 网络设备命令分级 | `netdev.go` `classifyNetdevCommand` | danger：reboot/reload/reset saved-configuration/delete /unreserved/erase/format/factory-reset；write：save/interface/undo/vlan/ip/sysname 等配置动词；**serial/telnet 会话自动启用**，SSH/Linux 分级零影响 |
| 提示符+静默完成判定 | `job.go` netdevTracker | 串口/Telnet **不再追加 `__UT_` 回执标记**（设备不再报 unrecognized command）；700ms 静默 + 光标行提示符双条件，400ms 最小运行时间防误判 |
| 自动翻页 | `netdev.go` + `job.go` | 检测 `---- More ----` / `--More--` / `Press ENTER` 自动发空格，600ms 节流；display current-configuration 多页零人工介入 |
| 会话类型感知 | `Env.SessionShell` + 种子提示符判定 | 工具层按会话选分级器；无 shell 回执的会话（串口/Telnet/SSH→厂商 CLI）走 netdev 完成路径 |

回归：backend 全域 20 包测试全过；新增 netdev 单测 4 组。构建 v1.1.0（74.4MB）。v1.1.1 扩展 SSH→厂商 CLI 场景（种子提示符判定 + 单测）。

**踩坑记录二**：本机 PortableGit 解压后被安全软件批量删除 libexec/exe 文件（`git --exec-path` 指向的 git-core 只剩 75 个文件）；测试环境用 `GIT_EXEC_PATH=<git>\cmd` 兜底跑通 sync 全套。git 仅构建/测试用，产品 sync 功能仍依赖用户机器安装的 git（上游既有依赖）。

**真机验收已通过**（2026-12-02，COM4 华为 Eudemon1000E-C1，前台模式 MCP 通道）：
① `display version` 完整返回，**无 `__UT_` 未识别报错**（netdev 静默判定完成生效）；
② `display current-configuration` 8069 字节全量采集，多页**自动翻页零人工介入**，结尾 `<FZ-FW>` 提示符判定完成；
③ `reboot` 触发 **DANGER 确认弹窗**，用户拒绝后命令未下发，设备零影响。

## 九、M2 完成记录（2026-12-02，v1.2.0）——纪律引擎

| 能力 | 实现位置 | 说明 |
|---|---|---|
| 脚本纪律引擎 | `backend/discipline/script.go` + `backend/mcp/tools_discipline.go` | NetCfg 口径：`#`/`!` 注释行跳过、空行跳过、单独 `y` 确认行原样发送、**save 行从脚本中拆出**（永不进批量脚本）；逐行下发核对回显，vendor 报错即停（stop_on_error），返回已执行/失败行/剩余行 |
| dry_run 默认开 | `timdft_script` | 默认只解析出执行计划（行号/命令/风险级/danger 标记/save 行清单），确认后 dry_run=false 才逐行执行 |
| 首登自动备份 | `discipline/backup.go` + `autoBackupIfFirst` | 串口/Telnet 会话首次执行命令前自动采集 `display current-configuration` 存 `~/AppData/Roaming/TIMDFT/backups/<设备>_<时间戳>.cfg`；已有备份不重复；`timdft_backup` 手动备份/查询 |
| 按日中文审计 | `discipline/audit.go` | `operations-YYYYMMDD.log`，每行 `时间 | 工具 | 摘要 | 成败`；四个装维工具 + netdev 执行全部留痕；`timdft_audit` 查日志尾 |
| save 闸门 | `timdft_save_gate` | save 单独确认下发（write 级审批），设备 y/n 提示自动应答 `y`；脚本永不携带 save |
| 厂商分级器归一 | `discipline/grading.go` | 从 mcp 迁入共享包，mcp 工具层与脚本引擎同一套 danger/write 词典 |

回归：backend 全域 20 包测试全过（discipline 新增 parse/grading/error 单测）。构建 v1.2.0（74.5MB）。

**现场修复（v1.2.1 / v1.2.2 / v1.2.3）**：① 审计日志截断 bug——`OpsLog.Append` 改 O_APPEND 追加模式（并发写入不再互相覆盖），补 20 路并发回归测试；② save 闸门视图检测——save_gate 先 capture 提示符，配置视图自动先发 `return`；③ **全命令视图对齐（view.go）**——任何命令（脚本行或单命令）下发前 capture 提示符推断实际视图：save/return/quit 等用户视图命令在配置视图 → 自动先发 `return`；interface/vlan 等配置命令在用户视图 → 自动先发 `system-view`；display 等全视图命令不动。批量刷配置可从任意视图状态安全执行。

> **口径更正（2026-12-04，v1.5.6）**：上述③的「全命令视图对齐」表述不准确，已被真机实测推翻。实际实现是「**探发优先、被拒才爬升**」，且**只对只读命令重试**；写命令一律不自动重试（防厂商报错误判把 `undo` 发两遍），配置脚本必须首行自带 `system-view`。详见下方踩坑记录六。

**M3 完成记录（2026-12-02，v1.3.0）——知识库 + TeleAgent 对接**

| 能力 | 实现位置 | 说明 |
|---|---|---|
| 知识库内嵌 | `backend/kb/`（6 份 JSON 共 1.83MB，embed.FS 编进二进制） | 主库 274 页（19 章/86 子节/1586 行）+ 83 附件手册全文 + 375 图片语义 + 同义词表；已脱敏（凭据打码）随包分发 |
| 五工具组 | `timdft_kb_search / kb_show / kb_query / kb_docs / kb_images` | search：AND/OR + 章限定 + 同义词扩展；show：子节/整章全文；query：三库一次扫；docs：附件全文检索；images：语义找图 |
| TeleAgent 一键注册 | 生成令牌弹窗（MCPSetupDialog）第一个客户端 tab | 生成令牌后弹窗默认展示 TeleAgent tab：一键复制 `{mcpServers:{timdft:{url, headers:{Authorization:Bearer <token>}}}}` JSON，粘贴到 TeleAgent MCP 设置即接入（v1.3.1 按用户要求并入弹窗，不再单独卡片） |

真机验证（TeleAgent MCP 通道）：kb_search "二层环路" 章 13 命中 13-15；kb_query "云电脑" 三库全中（主库 02-01 + 附件手册 3 篇 + 图片语义 3 张含拓扑描述）。

**五步法向导面板**：未做前端面板——五步法已通过 MCP 工具链完全可操作（dry_run→执行→回读→save 闸门→审计），面板属 UI 糖，按需再做。

**技能自带（v1.3.2）**：三个 AITS 技能（netcfg-studio / serial-console-ops / survey-delivery-fault-kb，共 4MB）embed 进二进制（`skills/` + `skills_seed.go`），首启自动装进 `skills/.system/`（不覆盖用户改动），技能页显示为自带系统技能（锁定）；补 `timdft_skill_list` / `timdft_skill_read` MCP 工具，外部 Agent 可读技能细则（如 serial-console-ops 的五步法）。注意：技能是给提示词用的 Skill 而非 MCP 工具——TeleAgent 经 skill_read 工具按需读取，技能内容不会自动注入其上下文。

**M3 之后**：NSIS 安装包（等用户拍板）、AITS 退役切换（TIMDFT 已可全面替代）、五步法向导面板（可选）。

**架构审计与真机缺陷修复（2026-12-04，v1.5.4，已发布）**

本轮做程序架构审计（逻辑/并发/资源类，区别于此前 3 项安全审计），共修 11 项 + 真机暴露的分页缺陷。本地提交 `38c52aa`（审计 11 项）、`afe3392`（分页）、`b03bde2`（页脚净化）。

审计 11 项要点：`reset` 族漏判只读 + 唯一前缀缩写绕过（`reset sav`/`reb`/`fo`）；`startup saved-configuration` 被误剥离为 save 行导致静默不执行；后台结果缓存无主动 TTL（从不轮询的条目永久堆积）；后台输出滚动尾部算法在容量边界整块清空缓冲且使已返回 offset 失效（改为与前台一致的稳定前缀）；截断 marker 污染 next_offset；draw.io 预览同端口替换竞态 + 进程泄漏 + 固定临时名互相覆盖；`Collect` 返回已完成 job（watcher 已退出、tap 已注销，复用漏掉全部新输出）；PS 5.1 原生 exe stderr 触发 NativeCommandError。

**踩坑记录三：设备分页翻页在 H3C 上从未生效（高影响）**

症状：`timdft_backup` 必然 `state=timeout`，所有长输出采集卡在第一个 `---- More ----`。

定位链路：设备恢复后重试仍超时 → 手动发 Enter 输出前进一行（证明设备与输入通路正常）→ 排除超时不足（备份用 60s 硬超时 / 90s 轮询，9600 波特率足够）→ 锁定自动翻页未触发。

三处根因（`backend/mcp/netdev.go` + `job.go`）：
1. **ANSI 高亮**：页脚检测对**原始字节**做字面 `strings.Contains`，而 Comware 反显 More，线上字节是 `---- \x1b[7mMore\x1b[0m ----`，渲染后才是 `---- More ----` → 永不命中。**跨厂商佐证**：本蓝图 2026-12-02 记录华为 Eudemon 上 8069 字节自动翻页成功——华为发纯文本页脚，字面匹配恰好命中，掩盖了该缺陷。
2. **串口分片**：9600 波特率下 14 字节页脚跨多次读到达，逐 chunk 匹配各自都不完整。
3. **限流无重试**：被 600ms 限流推迟的页脚永不补发——设备在等按键不会再有数据到达，检测路径无从重试。

修法：剥离 ANSI 后匹配 + 512 字节滚动窗口跨读匹配（容忍被截断的转义序列）+ watcher 定时器补发被推迟页脚 + 命中后消费页脚防重复空格。

**真机复验（COM4 H3C，新版）**：`timdft_backup` 成功，4155 字节 / 216 行完整配置，以 `return` + `<H3C>` 收尾（翻完所有页）。修复前同一操作必然超时。

复验中发现次生缺陷：页脚被当作普通行落盘（每 25 行一条 `---- More ----`），污染 .cfg 使其无法直接 diff/回灌。已在输出落盘点按**整行相等**剥离页脚（仅净化采集文本，屏幕显示不变；正文提到 More 的配置行不受影响）。

**页脚净化真机复验已通过**（重插 USB 线后 COM4 恢复）：备份 4035 字节 / 208 行，More 残留 0，仍以 `return` + `<H3C>` 完整收尾。与修复前文件逐行比对（旧文件剔除页脚后 208 行）**内容完全一致**——只删页脚，配置零误伤。字节差 120 = 8 条页脚 × 15 字节，行数差 8，完全吻合。

**硬件坑（非代码问题，已解决）**：USB 转串口适配器接触不良，COM4 交替报「A device attached to the system is not functioning」（硬件/驱动层）与「Access denied」（被 TIMDFT 正常占用）。前者出现时会话注册不上。**重新拔插 USB 线即恢复**——后续遇到同样报错先查物理连接，不要误判为代码缺陷。

**环境依赖失败（非回归）**：全量测试恒剩 3 项失败——`TestCompletionCommandsInRealShells/bash`、`TestCompletionCommandGBKFilter`、`TestGeneratedStartupCwdHookHasValidBashSyntax`，均因本机未装 WSL（GBK 乱码报错）。git 不在 PATH，实际在 `工作空间\tools\git\cmd\git.exe`。

**MCP 客户端坑**：TeleAgent 侧把布尔参数序列化成字符串，`dry_run=true`/`send_enter=false` 均被 schema 拒绝（want boolean）；**整数同样被序列化成字符串**（`kb_search` 的 `limit=3` 报 want integer）。规避方式一律是省略该参数用默认值。`uniterm_send_key` 的 input 为纯空格会被判空拒绝。

**待办**：CHANGELOG 缺 v1.4~v1.5.3 条目可补。分页与页脚净化两项修复均已真机复验通过。

**发布记录**：v1.5.4 已 push（`2f2e190..5ec285a`）并建 GitHub Release（Latest，非 draft/prerelease），三资产齐：安装包 19538509 B、exe 19092992 B、checksums.txt 170 B；本地 SHA256 与 checksums.txt 逐一对上。注：UPX 打包后的产物未能再跑一次真机冒烟（适配器故障复发），但两项修复已在**同一份源码**构建的二进制上真机确认，UPX 为无损压缩。

**设备操作正确性专项审计（2026-12-04，v1.5.5）**

前两轮审的是安全与通用架构，这轮审**设备操作正确性链路**——视图判定、厂商报错识别、提示符模式、风险词典。共 7 类修复，其中两类是实质安全缺口：

| 缺陷 | 后果 | 修法 |
|---|---|---|
| write 动词无缩写防护 | `int g0/0/1`/`shut`/`un shutdown` 判只读 → 跳过确认 + 落进自动爬升重试 → **写命令执行两次** | 补上与 danger 同款唯一前缀防护（宁可多确认） |
| tab 分隔漏判 | 动词匹配只按空格切，`reset\tsaved-configuration` 的 head 带 tab → 破坏性命令判只读 | ClassifyNetdevCommand 统一归一化空白 |
| 文件系统操作漏判 | copy/move/rename/mkdir/rmdir 判只读 | 归入 write；`more` 仍只读未误伤 |
| 华为 `[*Device]` 不识别 | 两阶段提交未提交态提示符不在模式内 → 每条命令失去完成信号、跑满硬超时；`*` 未剥离还误判深层视图 | 模式接受 `*`/`~`，两者都归系统视图 |
| Cisco 视图误判 + 爬升词错 | `R1(config)#` 判用户视图；爬升一律发华为 `system-view`/`return`（Cisco/Ruijie/ZTE 上无效） | `(config)`→系统视图、`(config-*)`→深层；按提示符风格选 `configure terminal`/`end` |
| 厂商报错漏判 | H3C/Cisco `% Ambiguous command`/`% Unknown command` 不匹配（旧条目要求 `error:` 前缀）→ 命令被拒却看起来正常，**脚本继续往下执行** | 补 ambiguous/unknown command、too many parameters |
| save 前导空白 | `commandHead` 只按空格切首词，`  save`/`save\tflash:/x.cfg` 错过预对齐交互路径 → 挂在 Y/N 提示 | 按空白分词 |

**审计方法记录**：`parseView` 的既有测试断言了 `R1(config)#` → viewUser，即**把错误行为固化成了期望值**——修分类时必须同步修正该断言，否则测试会"保护"缺陷。

**验证**：新增 5 组回归测试；go vet 通过；backend 全域测试通过（sync 需 git 在 PATH，否则 14 项假失败）。本轮均为纯逻辑修复（分级/解析/模式匹配），单测可完整覆盖，不像分页缺陷那样依赖真实线上字节流。

**真机复验已通过**（重插 USB 后 COM4 恢复）：① dry_run 分级 11 行全对——`int`/`shut`/`un` 判 write（1），`copy`/`mkdir`/`rmdir` 判 write，`more`/`display version` 仍只读（0）无误伤，tab 分隔的 `reset\tsaved-configuration` 与 `reboot\tfast` 判 danger（2），has_danger=true；② 只读歧义前缀 `di` 触发设备实际回显 `% Ambiguous command found at '^' position.`（**措辞假设得到证实**），被正确识别并如实报错，爬升 system-view 重试后诚实失败；③ 分页修复无回归，备份仍 4035 字节 / 208 行 / 页脚残留 0。复验后已发 `return` 将设备退回用户视图。

**发布记录**：v1.5.5 已 push（至 `d89b386`）并建 GitHub Release（Latest，非 draft/prerelease），三资产齐：安装包 19540261 B、exe 19092992 B、checksums.txt 170 B。发布后已重启加载新版。

**发布产物真机冒烟已通过**（补上最后一环：此前复验跑在 UPX 压缩前的构建上）：运行中 exe 的 SHA256 `3b5333…` 与已发布 checksums.txt 逐字一致，确认就是发布产物本身。① 备份 4035 字节 / 208 行 / 页脚残留 0，与复验基准 `H3C_20261204-120652.cfg` **逐行比对完全一致**；② dry_run 分级 6 行全对（`int`/`shut`/`un`→write，`more`→read，tab 分隔 `reset`/`reboot`→danger，has_danger=true）。UPX 无损压缩未改变任何行为，发布闭环完成。

**现场使用视角专项（2026-12-04，v1.5.6）**

前三轮审的是代码正确性（安全 / 架构 / 设备操作链路）。这轮换视角：**不找代码 bug，找现场交付与排障工作流的缺环**。结论是三项互相依赖的缺陷，其中一项把核心能力整条堵死。

**踩坑记录四：MCP 参数被字符串化，配置一行都发不出去（阻断级）**

此前只把它当"客户端小毛病"，规避方式是省略参数用默认值——**这个规避恰恰掩盖了致命后果**。实测复现：

```
timdft_script(dry_run=true) →
validating /properties/dry_run: type: true has type "string", want one of "null, boolean"
```

推理链：`dry_run` 默认 true（只解析计划）→ 唯一能真正执行的方式是显式传 false → 客户端把 false 也序列化成字符串 → schema 校验拒绝 → **只能省略 → 永远默认 true → 永远空跑**。即五步法第 3 步「逐行执行」整条不可达，`timdft_script` 这个配置交付核心工具通过该客户端**完全失效**。整数同理（`lines`/`timeout_ms`/`tail_lines` 全不可传）。

修法（`backend/mcp/argnorm.go`）：加接收中间件，在 SDK 校验**之前**重写原始 arguments。要点：
- 由**各工具自己推断出的 input schema** 驱动（`jsonschema.For[In]`），不是参数名词典——覆盖全部 18 个工具与后续新增工具，符合"通用动态方案优于硬编码"的口径
- 只归位「schema 声明为布尔/整数/浮点、实际到达为字符串」的值；**已满足 schema 的一律不改写**，真字符串字段不受影响；支持 anyOf 可空、嵌套对象与数组递归；反向漂移（声明字符串却到达裸数字）也归位
- 解析失败一律保持原样，让 SDK 报出原始准确错误，不掩盖问题
- 注册点用 `addTool(s, srv, …)` 包装 `mcp.AddTool` 记录 schema（37 处）。**注意 Go 不支持泛型方法**，包装器只能是泛型函数；批量替换时须排除包装器自身，否则内部调用被改成自调用 → 无限递归

**踩坑记录五：内嵌技能更新永远触达不了已安装副本**

`installBuiltinSkills` 原逻辑：`os.Stat(dst)` 成功即 `continue`（"保留用户编辑"）。技能虽 `//go:embed all:skills` 内嵌，但**只在首次运行种一次**。后果：技能内容在新版里改好了，老用户仍永远读旧副本——**任何技能内容修复对现场完全失效**。这意味着若不先修种子机制，本轮技能改写做了也白做。

修法（`skills_seed.go`）：内容哈希清单 `.system/.seed-manifest.json` 记录安装时哈希，使"未经改动"可判定：

| 状态 | 判定 | 动作 |
|---|---|---|
| 目录不存在 | 新装 | 安装并记哈希 |
| 清单哈希 == 磁盘哈希 | 未经用户改动的厂商副本 | 安全更新到内嵌新版 |
| 清单哈希 != 磁盘哈希 | 用户编辑过 | **保留不动**，记日志 |
| 无清单记录 | 历史安装，provenance 未知 | 先备份到 `skills/.seed-backup/<名>-<时间戳>/` 再更新 |

备份目录点前缀，`scanDir` 跳过，不会被误收成技能（已加测试断言）。

**技能工具链过时（P0 内容缺陷）**

`serial-console-ops` 整篇为**已退役的 AITS 桥**而写：`aits_serial_status/ports/open/cmd/send/read/script`、`aits_kb_search/show`、`aits_audit`、`aits_ai.exe --cmd`、7566 监听检查、`kb.py` 三级降级、依赖 Node.js 的 `tools/drawio/cli.mjs`——在 TIMDFT 中**全部不存在**。技能是给 AI 读的指令，照做即走错路。更麻烦的是它与内置自动化**重复冲突**：教 AI 手工关分页、手工分三段发 y 保存、手工首登备份，而这些程序已原生实现。

改写口径：工具层全换 TIMDFT 原生工具；新增「已由程序原生实现、不要手工重复」一节（自动翻页 / 首登备份 / 只读命令视图重试 / 保存多段交互 / 报错即停 / 写命令缩写防护）；**厂商通用知识全部保留**（五步法、华为 VRP 实操要点、蓝牙 SPP 认口、CH340 驱动案例、WEB 后备、慢链路截断教训）。新增 `references/timdft-tool-reference.md` 与 `references/backup-pagination.md`。知识库技能改为 TIMDFT 中优先 `timdft_kb_*` 五工具、CLI 降为兜底并给命令对照表。

**验证**：新增 4 组参数归位测试（含端到端证明中间件早于校验生效）+ 6 组种子测试（新装 / 幂等 / 厂商更新触达 / 保留用户编辑 / 历史安装备份 / 备份不被误扫）。全量测试通过，仅剩 3 项 WSL 环境依赖失败（基线一致）。

不依赖设备的归位验证：`timdft_audit` 传 `lines=5` 精确返回 5 行；`timdft_script` 传 `dry_run=true` 正常出计划（exec 2 / save 1，save 正确摘出）；传 `dry_run=false` **不再被 schema 拒绝**，进入执行分支并尝试下发（dummy 会话报 session not found，属预期）。种子更新真机确认：清单已建、两个历史副本已备份、`skill_read` 经 MCP 读到的已是新内容与新参考文件。

**真机字节下发验证（已完成）**：CH340 适配器一度进入硬件故障态——OS 层直接用 `[System.IO.Ports.SerialPort]` 开 COM4 同样报 device not functioning，而 PnP 枚举正常、错误码 0，确认非软件占用；**用户物理重插 USB 线后恢复**（AI 无法代做）。随后在 H3C Comware（COM4@9600）上跑通全链路：

| 步骤 | 脚本 | 结果 |
|---|---|---|
| 只读执行 | `display clock`（`dry_run=false`） | 实际下发，回显 `00:28:43 UTC Thu 01/07/2021`，提示符回归 |
| 写命令无导航 | `interface GigabitEthernet0/0/1` + `description …` | `% Unrecognized command`，报 rejected (write-level, not auto-retried)，剩余行不执行 |
| 写命令带导航 | 首行 `system-view` + 同上两行 | 三行全成功，视图 `<H3C>` → `[H3C]` → `[H3C-GigabitEthernet0/0/1]` |
| 回读验证 | `display current-configuration interface …` | `description TIMDFT-VERIFY` 已落地 |
| 回退 | `system-view` + `interface …` + `undo description` + `return` | 回读确认该行消失、其余配置原样，**全程未 save** |

**更正后重建的 v1.5.6 二进制上复跑同一链路**（用户重新接好 COM4 后）：`display version` 验明正身为 H3C MSR1000 / Comware 9.1.041 R9119P12；只读执行、无导航写命令被拒（新文案 `prepend the view navigation (e.g. system-view) to the script and resend` 在线确认）、带 `system-view` 三行成功、回读落地、`undo description` 回退后与基准逐行一致，全程未 save。种子机制二次确认：`netcfg-studio` 命中「清单==磁盘」的安全更新路径（无需备份），落盘副本与源码 SHA256 一致，执行侧适配说明已可经 `skill_read` 读到。

**踩坑记录六：写命令不自动对齐视图，而文档一直说会自动对齐**

上表第二行不是偶发故障，是设计行为与文档口径长期不一致。`view.go` 的实际语义：

- 探发优先（probe first），命令按原样下发，回显即回执；
- 仅当回显命中厂商报错标记时爬升重试一次，**且仅限 `risk == RiskRead`**；
- 写命令不重试的理由是正确的：`LooksLikeVendorError` 一旦误判，重试会把改状态的命令（尤其 `undo`）发两遍；
- 刻意**不用命令词典**判定该进哪个视图（历史上六词白名单把用户视图命令拖进系统视图，MSR1000 console 上 `screen-length disable` 连续失败三次）；
- 例外：`save` / `reboot` / `reload` 事前对齐到用户视图（它们在任何视图都会弹 Y/N，探发会挂住 30s job）；`quit` / `return` 按字面执行。

两者叠加的后果：**写命令从用户视图发出去撞墙一次就被放弃**，而 README、蓝图 v1.2.3 记录、以及本轮新写的技能都写着「脚本不必自带 system-view，程序自动对齐」——AI 照做即一行都配不上。更隐蔽的是它与 NetCfg Studio 的生成铁律（不带 system-view/return 包裹，用户实测口径）叠加后看起来「天经地义」，实际缺了执行侧的适配环节。

处置：**只改文档，不改代码**。不重试是安全取舍，不应为了便利放开；统一更正 README / 蓝图 / SKILL.md / tool-reference 的表述，serial-console-ops 新增「写命令必须自带视图导航」整节（含真机反例与正例），netcfg-studio 补「交给 `timdft_script` 执行时首行补 `system-view`」的适配说明——**生成口径保持不变**，适配责任落在执行侧。`timdft_script` 报错文案里的「or use timdft_script」提示有歧义（脚本行同样走 `execNetdevCommand`，不带导航一样被拒），已改为「prepend the view navigation (e.g. system-view) to the script and resend」，`view.go` 头部注释同步补上「仅只读命令重试」的限定。**执行行为零改动**。

**本轮识别但未做的工作流缺环（P1/P2，待用户定优先级）**：无配置比对工具（五步法第 4 步回读验证与误改恢复全靠人工比对）、会话重启即丢、无批量多设备下发、无结构化 ping/tracert 诊断、接入不自动关分页、技能内置 2.1MB Node 版 drawio 与原生绘图工具重复。另：写命令事前对齐（不靠重试、不靠词典，例如按脚本首行导航声明推断目标视图）属安全取舍，需用户拍板后再动。

> AI生成
