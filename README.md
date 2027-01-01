<div align="center">

  <img src="build/appicon.png" alt="TIMDFT" width="128" height="128" />

  # TIMDFT

  **电信装维智能交付与故障处理终端**
  Telecom Installation & Maintenance · Delivery & Fault-handling Terminal

  一个串口/SSH/Telnet/Web 会话，人与 AI 共用 —— 左边真终端给工程师看，
  右边 TeleAgent 经纪律引擎进同一会话，备份 / 审计 / 五步法全程兜底。

  基于 [uniTerm](https://github.com/ys-ll/uniterm)（Apache-2.0）fork 改造 · TeleAgent 生态执行终端

</div>

---

## TIMDFT 是什么

TIMDFT 是面向电信装维场景的智能执行终端：网络设备的交付配置与故障处理，由 AI 在纪律引擎约束下代手，工程师只做确认。

覆盖设备：华为 VRP / H3C Comware / 锐捷 RGOS / 中兴 / 思科 的交换机、路由器、OLT、防火墙（Console 串口 / Telnet / SSH 接入）。

能力分层（终端底座 + 装维三分法）：

| 层 | 内容 | 内嵌归属 |
|---|---|---|
| **全协议终端底座**（继承 uniTerm） | 串口 / SSH / Telnet / Mosh / Raw TCP、SFTP/SCP/FTP、RDP/VNC、30+ 数据库、K8s/容器；xterm.js 真终端、分屏工作区、GB 串口编码；原生 WebView2 内嵌浏览器 | — |
| **装维知识库层** | 274 页主库 + 107 个文本附件（共 111 条目，4 个 shell 类仅索引）+ 844 条图片语义描述；`survey-delivery-fault-kb` 技能（用法指导 + kb.py 检索 CLI） | 数据 `backend/kb/kb.go` `kb_data.json`；技能 `skills_seed.go` `all:skills` |
| **生成规范层** | `netcfg-studio` 技能（NetCfg Studio V2：七厂商×六设备类型，真实示例库、知识库检索、六层预检；纯命令、无包裹、不编造） | `skills_seed.go` `all:skills` |
| **纪律执行层** | `backend/mcp` 纪律引擎代码（dry_run/回显核对/save 闸门/首登备份/config_diff/审计/gateExec）+ `serial-console-ops` 技能（操作规程：五步法、回退不等于复原） | 引擎为 Go 代码（非内嵌资源）；规程 `skills_seed.go` `all:skills` |

> 技能=提示词方法论，知识库=数据，纪律引擎=执行代码；技能引用后两者而非复制。串口/SSH/浏览器均可调知识库（会话类型无关）；save/read gate 仅终端类会话。拓智图 drawio 由 `drawio_seed.go` 单独内嵌（serial 技能自带工具），以 `timdft_topology_*`/`timdft_drawio_*` 工具暴露，非技能条目。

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
│  │  session/     串口(GBK)/SSH/Telnet/Mosh/RDP/VNC 会话层          │ │
│  │  webviewembed/ 原生 WebView2 子窗口内嵌浏览器（CDP 可驱动）   │ │
│  │  cdpbridge/  固定 9222 CDP 代理（按调用路由目标会话）         │ │
│  │  mcp/        MCP Server（HTTP 61207 + Bearer 令牌）     │ │
│  │      ├─ netdev.go      厂商提示符/翻页/静默完成判定     │ │
│  │      ├─ view.go        视图对齐（探测-攀升，字典无关）   │ │
│  │      ├─ bridge.go      内部 playwright client → playwright_* 桥接 │ │
│  │      └─ tools_*.go     纪律/知识库/技能/浏览器 工具组    │ │
│  │  mcpclient/  内部 MCP client（内置 Node+npm，首次使用静默拉取 playwright/mcp）│ │
│  │  runtime_bundle.go  内嵌 Node+npm 运行时，首启释放+后台预热；playwright/mcp+Chromium 首次静默拉取 │ │
│  │  discipline/  纪律引擎（脚本解析/分级/审计/备份）        │ │
│  │  kb/          装维知识库（搜索/三库检索）               │ │
│  │  store/       持久化（设置/连接/技能/审计）               │ │
│  └────────────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────────────┘
        │                                    │
   串口线/SSH/Telnet                  TeleAgent 等 AI 客户端
   （工程师的双手）                    （经 MCP 调 100+ 工具）
```

**数据双层架构**（知识库与技能）：`embed.FS` 内嵌基线随 exe 分发 → 首启释放到 `%APPDATA%\TIMDFT\kb\`（技能装进 `skills/.system/`）→ 之后**磁盘版优先**——外部落新 JSON 即生效，免重编译。

**MCP 工具面**（100+）：

| 组 | 工具 | 职责 |
|---|---|---|
| 连接/执行 | `list_connections` `list_sessions` `connect` `timdft_exec` | 会话与命令执行（ netdev 完成判定） |
| 装维纪律 | `timdft_script` `timdft_backup` `timdft_config_diff` `timdft_audit` `timdft_save_gate` | dry_run 脚本 / 首登备份 / 全量配置比对 / 审计 / save 闸门 |
| 知识库 | `timdft_kb_search` `kb_show` `kb_query` `kb_docs` `kb_images` | 主库 + 107 文本附件 + 844 条图片语义 三库检索 |
| 技能 | `timdft_skill_list` `timdft_skill_read` | 调阅内置装维技能细则 |
| 文件 | `list_remote_dir` `download` `upload` | SFTP/SCP 传输 |
| 浏览器 | `browser_open` `browser_snapshot` `browser_click` `browser_fill` `browser_press` `browser_screenshot` | 内嵌 WebView2 设备 Web UI 驱动（CDP）；select 支持按显示文本选值 |
| 全量 Playwright | `playwright_*`（桥接内部 client） | 导航/点击/填表/evaluate/网络/控制台等全量 Playwright 工具，内外 AI 同源 |
| Wireshark 抓包分析 | `wireshark_*`（默认 12 工具，两条链） | 链A 实时抓包 `status → capture_guide → list_interfaces → capture_live`；链B pcap 分析 `get_packet_statistics → io_stat / conversation_stats → analyze_errors → analyze_pcap → extract_fields / analyze_protocols`；辅助 `get_protocols`。`max_packets` 为匹配报文数上限，带显示过滤器不漏帧；内外 AI 同源，无需 Python |
| 网络工具箱 | `timdft_toolbox_catalog` + `timdft_netops_*`（37 个） | 23 项 UI 工具箱功能的 MCP 版：目录查询 + 各项工具；只读调用在全部审批档位免命令审批，写/危险动作仍弹窗确认 |
| 拓扑 | `timdft_topology*` `timdft_drawio*` | Draw.io 拓扑生成/编辑/导出 |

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
- **三库检索**：主库速记 + **107 个附件手册全文**（共 111 条目，含 4 个 shell 类仅索引；部署手册/故障案例）+ **844 条截图语义描述**（拓扑图/配置界面）一次查全
- **排障闭环**：`timdft_kb_search` 拿处置步骤 → 知识库命令直接经纪律引擎下发设备 → 回读验证——查到即修好，不用切窗口抄命令

## 网络工具箱（23 项功能）

工具箱按「诊断检测 / 故障检测 / 速度测试 / 无线和监控 / 实用工具 / 网络服务」分组，23 项全部接真实后端，无占位页：

| 分组 | 功能 |
|---|---|
| 诊断检测 | Ping 测试（单个/持续/批量/网段/TCP）、路由追踪、端口扫描、主机发现、终端端口（LLDP/CDP 接入定位） |
| 故障检测 | 单独环路检测、DHCP 检测、IP 冲突检测 |
| 速度测试 | 外网测速、内网测速（内置 TCP/UDP 引擎 + iPerf3）、会话测试（并发 TCP 压测） |
| 无线和监控 | WiFi 分析、摄像头扫描（发现 / 厂商操控 / 在线预览 / 批量升级四页签） |
| 实用工具 | 子网计算、IP 信息检测、MAC 地址、WiFi 密码、路由表、连接测试、本机设置、运维百宝箱 |
| 网络服务 | HTTP/FTP/TFTP/Syslog/DHCP/RADIUS 本地服务、防火墙配置 |

要点：

- **网段 Ping**：后端并发作业 `NetopsPingMultiStart/Status/Stop`，实时统计 + 1–255 主机地图（绿在线/红离线/灰待测），支持停止与导出。
- **摄像头四页签**：扫描发现（组播/快速/深度指纹、品牌分布、设备详情）；厂商操控（ONVIF 只读探测厂商/型号/固件，修改密码需勾选授权并二次确认）；在线预览（RTSP 地址生成、JPEG 快照、25s 自动刷新）；批量升级（灰度首台 → 队列串行、失败即停、导出报告）。**写操作默认预演（dry-run），必须显式授权才执行；凭证仅内存使用，日志脱敏。**
- **厂商 CLI 适配修复**：SSH 到华为 MA5680T 等 OLT 时不再收到 `echo __UT_…` 回执（此前报 `% Too many parameters`）——提示符未识别的会话一律走无回执静默判定；明确 POSIX/Windows 提示符才保留 echo 回执。
- **主题与交互修复**：终端端口、环路检测、DHCP 检测、IP 冲突检测四个页面跟随系统浅色主题；设置里的「建议弹窗」开关已真正生效（弹窗关闭不再出下拉，行内灰字独立可控）。
- **MCP 化（v1.5.78–1.5.80）**：23 项功能各有对应 MCP 工具与中文功能描述，`timdft_toolbox_catalog` 可按功能名查工具、覆盖度与风险级；只读调用（扫描/探测/分析，含 `wireshark_*` 只读工具）在全部审批档位免命令审批；压测、服务启停、WiFi 密码 show、防火墙启停、全端口扫描、实时抓包等写/危险动作仍逐项确认。
- **Npcap 兼容（v1.5.82）**：优先加载 `System32\Npcap\wpcap.dll`，修复「Npcap 未勾 WinPcap 兼容模式且系统残留旧 WinPcap wpcap.dll」时环路/DHCP/LLDP 检测误报 Npcap 缺失的问题。

功能对账与逆向依据见 `reverse-network-toolkit/AUDIT-23.md` 及各专项 `REPORT-*.md`。

## AI 接入：内置 + MCP 双通道

- **内置 AI 面板**：TIMDFT 自带 AI Agent，装维技能作为系统提示词自动生效，单机开箱即用
- **独立 Wireshark MCP 进程**：`status / capture_guide / list_interfaces / capture_live / analyze_pcap / get_packet_statistics / io_stat / conversation_stats / extract_fields / analyze_protocols / analyze_errors / get_protocols` 由单独 `wireshark-mcp.exe` 以 stdio 提供，无需 Python。内置 AI 使用 `mcp__wireshark__*`，外接智能体经桥接使用 `wireshark_*`。安装提示仅在设置→MCP 或 AI 实际调用抓包/分析且依赖缺失时显示；实时抓包先引导用户接交换机镜像目的端口或以太网 TAP、选择网卡并复现故障。
- **MCP Server**（25+ 工具）：连接/执行/文件 + 装维纪律 5 工具（script/backup/config_diff/audit/save_gate）+ 知识库 5 工具（search/show/query/docs/images）+ 技能读取 2 工具——TeleAgent 等 AI 客户端经 HTTP 61207 + Bearer 令牌接入，凭据不出应用；`initialize` 握手即通过 `instructions` 自动下发五步法、回退取原值、危险确认与厂商控制台判定规则，外接智能体与内置 AI 纪律一致，无需先读技能文件（细则全文仍可用 `timdft_skill_read` 调阅）。执行模式默认**前台执行（任意终端）**，串口/Telnet/SSH/本地终端均可；仅显式选择后台才切换到 SSH-only 非 PTY 工具集
- **三层共享内核**：内置 AI 每次任务经 `GetAgentBootstrap`、外接智能体经 `timdft_agent_bootstrap` 获取同一核心规则及版本；技能清单返回内容哈希、核心小节、所需工具、必经闸门与能力层依赖（`layers` / `dependsOn`）。知识库层与生成规范层是横切能力——网络配置与故障处理两个场景都会用到：`timdft_agent_route` 返回主场景、全部命中场景（`kinds`）、判定依据（`match=intent|domain`）与完整能力层集合（kb 层常驻）；**排障意图优先作主层**（查库定策先行），意图词全不命中但含装维域词汇时兜底归 kb 并标记为启发式。内置 AI 经 `GetAgentSkillContext` 分级加载（主层全文 + 支撑层具名指引，不重复已在共享规则里的核心小节）。KB 主库/附件/图片语义及同义词支持有效磁盘覆盖刷新。
- **变更单闭环**：NetCfg 预检返回 validation_id、脚本哈希和结构化 findings；dry_run 形成完整计划并经用户确认后返回 change_id + approval_id；执行、全量 ConfigDiff 与独立保存按状态推进。校验/变更状态保存在本机 `agent-changes.json`。互斥按**设备身份**判定，同一设备的串口/Telnet/SSH 多会话共享一个活动变更名额；设备名无法解析时保守回退到会话级，并在审批文案与 dry_run 输出中标明。批准时采集运行配置指纹，执行前重采比对，配置漂移即中止并要求重新校验与预演——以乐观并发控制替代分布式锁。
- **统一工具面 + 审批把关**：所有 MCP 令牌可用的工具一致，与内置 AI 相同，不再区分只读/完整/自定义 scope；是否弹窗由命令审批策略决定，防注入回显确认在「全部免确认」下仍生效。外接文件与配置路径限制在应用数据目录，桥接调用纳入审计。
- **外接规则回执闸门**：写/变更类工具（连接、执行、按键、上传下载、script/backup/save_gate、netops_run、拓扑绘图、浏览器交互、实时抓包）要求客户端先调 `timdft_agent_bootstrap` 取得当前 rulesVersion 回执；未持有或版本过期即拒绝执行，拒绝响应只给短指引与所需版本号，完整规则由随后的 bootstrap 响应携带，避免同一份文本在一次往返里送两遍。只读与检索类工具不设卡，KB 检索与 NetCfg 预检结果尾部附对应层口径。内置 AI 每轮自动注入规则，不受此闸门限制。
- **技能读取去重**：`timdft_skill_read` 按客户端记录已读文件与内容哈希，重复读取同一未变文件只返回简短提示，不再重发全文；传 `force=true` 可重新获取（如上下文被压缩后）。内容变更、不同客户端、内置会话均照常返回全文。
- **危险判定同源契约**：内置 AI 的本地风险守卫（`localRisk.ts`）与外接 MCP 的服务端分类器（`backend/mcp/risk.go`）共享同一组命令向量 `backend/mcp/testdata/risk_contract.json`，Go 与 Vitest 双向断言危险/写/只读判定一致。eval、base64 管道、变量间接执行、命令替换、kill -9/killall/pkill、chmod 777、下载管道接解释器、系统路径写入两边同判危险；systemctl 状态变更、git 变更类子命令同判写，`> /dev/null` 静默器两边同判只读。**唯一保留的差异是默认策略**（前端未匹配 read、只升级，模型声明为主闸门；后端未匹配 write，未知不得当只读），已在契约中锁定，不会静默漂移。
- **远程传输保护**：非本机访问必须配置 PEM 证书和私钥并自动使用 HTTPS，缺证书拒绝启动；本机回环地址仍可使用 HTTP。
- **一键对接**：生成令牌弹窗内置 TeleAgent / Claude Code / Codex 等客户端配置模板，复制粘贴即接入
- **桥接工具参数透传（v1.5.81）**：`wireshark_*` / `playwright_*` 桥接工具对外暴露远端真实 InputSchema（参数名、必填、类型、说明），外接 AI 不再看到空参数表
- **内置 AI 能力对齐（v1.5.83）**：内置 AI 补上拓扑绘图组（`timdft_topology*` / `timdft_drawio_library`）与文件传输组（`list_remote_dir` / `upload_file` / `download_file`）；内置直连的 `mcp__playwright__*` / `mcp__wireshark__*` 同样过桥接同源的判级与审批（`browser_evaluate`、危险标签 click、`capture_live` 等会弹确认），并支持 `session_id` 聚焦浏览器会话
- **内置 AI 与外接 MCP 审批策略独立（v1.5.84）**：内置 AI 的命令审批策略由 AI 面板右下角档位控制（含其 MCP 工具）；「设置→TIMDFT MCP→命令审批策略」只作用于外接 MCP——两者互不影响，工具与判级保持一致

## 浏览器自动化与离线 Playwright 运行时（v1.5.18）

- **浏览器连接类型**：新建连接 → 终端 → 浏览器，设备 Web UI 在**原生 WebView2 子窗口**内嵌标签打开（与串口/SSH 并列），地址栏可改、支持自签证书、可切独立窗口。
- **AI 全量驱动**：`browser_snapshot/click/fill/press/open/screenshot` + 桥接 `playwright_*`（全量 Playwright：导航/点击/填表/evaluate/网络/控制台/多标签）。内置 AI 经 `mcp__playwright__*`、外接智能体经 `playwright_*`，**同一套底层能力**。
- **多内嵌会话**：browser 工具每次调用按解析到的会话重定向 CDP 代理（`BrowserFocus`），多个内嵌浏览器不再串台；`browser_fill` 的 select 支持按 option 显示文本选值。
- **离线运行时（Node）+ 首次使用静默拉取**：安装包内嵌 **Node.exe + npm**（离线可用，首启释放到数据目录 `runtime/`，后台预热）；`@playwright/mcp`（含 playwright/playwright-core 稳定 1.66.1）与 **Chromium 内核**首次使用时由内置 node/npm **后台静默下载，不提示用户**（`runtime/playwright-mcp`、`runtime/ms-playwright`）；MCP 工具先连上，Chromium 大包继续后台下载。
- **缺依赖可见化**：浏览器标签 + 设置→MCP + AI 侧栏显示缺失横幅（Node、WebView2 Runtime 等）+ 分类安装链接 + 重检；`@playwright/mcp` 与 Chromium 已改后台静默拉取、不再提示；启动前 WebView2 预检（注册表缺失时回退浏览器存在），缺失弹明确提示而非挂起；installer 自动补 WebView2（在线 bootstrapper）。
- **弹层不遮挡**：主界面菜单/对话框打开时浏览器区显示**冻结快照**（内容仍可见）、原生子窗口隐藏，关闭后恢复实时；快照 BMP 提速 + 扫描节流 + 快照防抖，无闪不延迟。

## 内置装维技能

随包分发三个系统技能（内置 AI 自动加载，外部 Agent 经 `timdft_skill_list` / `timdft_skill_read` 按需调阅）：

| 技能 | 用途 |
|---|---|
| **netcfg-studio** | NetCfg Studio V2 配置脚本生成规范（华为/H3C/锐捷/中兴/迈普/TP-Link/电信专属；交换机/路由器/防火墙/WLAN/OLT/BRAS-SR） |
| **serial-console-ops** | 串口运维纪律（五步法、回显核对、全量比对与回退取原值、备份翻页实测经验） |
| **survey-delivery-fault-kb** | 装维知识库使用与数据重建流程 |

## 知识库更新链路

语雀源头 → 定时增量抓取 → 一键脚本 `update_kb.ps1` 检测变更自动重编译 → 新 exe 即新知识库（数据双层架构：内嵌基线 + 磁盘优先层）。

## 与上游 uniTerm 的差异

| 方面 | uniTerm 上游 | TIMDFT |
|---|---|---|
| 定位 | 通用一站式终端 | 电信装维智能交付与故障处理终端 |
| 命令风险分级 | Linux Shell 导向 | 网络设备命令分级 + 视图对齐 |
| 装维知识库 | 无 | 274 页主库 + 107 文本附件 + 844 条图片语义，MCP 检索 |
| 配置纪律 | 无 | dry_run/回显核对/save 闸门/首登备份/审计日志 |
| 设备 Web 配置 | 无 | 原生 WebView2 内嵌 + 全量 Playwright + 内置 Node，playwright/mcp+Chromium 首次静默拉取 |
| 界面语言 | 11 种 | 简体中文 + English |
| 主题 | 3 种 | 4 种（含电信红品牌主题） |

## 真机验证记录

华为 Eudemon1000E-C1 防火墙（COM4 串口）全链路实测：视图对齐（用户/系统/接口/policy 深层视图互切）✓ 多页自动翻页 ✓ reboot 高危拦截 ✓ dry_run 计划 → 逐行执行 → 回读 → save 闸门（Y/N 毫秒应答）✓ 首登备份落盘 ✓ 审计日志追加 ✓。

## 下载与发布

当前发布版本 **v1.5.84**（[Release 页面](https://github.com/junzhoublog/timdft/releases/tag/v1.5.84)）：

| 产物 | 说明 | 下载 |
|---|---|---|
| `TIMDFT.exe` | UPX 压缩绿色版（44.9 MB） | [下载](https://github.com/junzhoublog/timdft/releases/download/v1.5.84/TIMDFT.exe) |
| `TIMDFT-amd64-installer.exe` | NSIS 安装包（47.4 MB，自动补 WebView2） | [下载](https://github.com/junzhoublog/timdft/releases/download/v1.5.84/TIMDFT-amd64-installer.exe) |

SHA256：`TIMDFT.exe` = `c78f2d27ae717995840b5a73a78619760aff6847398af696d289011d7622862c`；`TIMDFT-amd64-installer.exe` = `87341207f3b75dcb64e4e32912c66be90e7ed4615ae42fdaaf3e7511c2b6b8b5`。

本地复现打包：`build-local.ps1 -Target all` 产出 exe 与安装包后，再用 `upx -9` 压缩主程序并以 `-Target installer` 重打安装包即可；校验值（SHA256）随每次交付在 CHANGELOG 记录。

## 从源码构建

依赖：Go 1.26+、Node.js 20+、wails3 CLI v3.1.0

```bash
cd frontend && npm install && cd ..
wails3 build
```

Windows 产物在 `bin/TIMDFT.exe`；知识库/技能数据更新见 `update_kb.ps1`。

**工作区本地构建入口**：`build-local.ps1` 固定使用 `.temp/build-tools` 中的 Go 1.26.12、Wails3 3.1.0、NSIS 3.13 及本地缓存，不依赖全局环境，也不会自动下载工具。新任务可直接调用：

```powershell
# 自检本地工具链，不执行构建
powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Check
# 只构建主程序 EXE
powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target exe
# 使用现有 EXE 制作安装包
powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target installer
# 完整构建 EXE + 安装包（默认）
powershell -NoProfile -ExecutionPolicy Bypass -File .\build-local.ps1 -Target all
```

版本默认读取 `build/windows/info.json`，也可通过 `-Version 1.5.19` 指定。工具链若被清理，脚本会列出缺失路径并停止，需重新准备后再构建。

**发布打包**（`package.ps1 <版本>`）：构建 → 装配内嵌离线 **Node.exe + npm** → UPX → NSIS installer（自动补 WebView2）。`@playwright/mcp` 与 Chromium 不打包，首次使用时后台静默拉取。**最终用户机器不需装 Node/Playwright**；WebView2 Runtime 由安装包补齐。

**默认配置（v1.5.18）**：标签关闭按钮默认右侧；终端选中复制、右键粘贴、中键菜单、多行粘贴确认、逐行执行、Ctrl+滚轮缩放开启；最大历史行数 10000；MCP 默认前台执行；AI 转写默认关。已有用户配置不受影响。

## 致谢与开源声明

- 本项目 fork 自 [ys-ll/uniterm](https://github.com/ys-ll/uniterm)（Apache License 2.0），感谢原作者及所有贡献者
- 上游许可证见 [LICENSE](LICENSE)，第三方声明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)，改名与修改说明见 [NOTICE](NOTICE)

## License

Apache 2.0（继承自上游）

> AI生成
