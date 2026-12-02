---
name: serial-console-ops
description: Operate console-attached network devices (H3C Comware / Huawei VRP / Cisco IOS) through the AITS serial bridge (aits_serial.exe + aits_ai.exe, TCP 127.0.0.1:7566) or the registered aits_serial_* MCP tools. Covers pre-flight status checks, screen paging control, prompt and login probing, per-command echo verification, the five-step config-change discipline with separate save, batch script execution in NetCfg format, and bridge/serial troubleshooting. Ships a built-in 拓智图 drawio drawing tool (tools/drawio) for network topology, architecture and flow diagrams (.drawio + white-background PNG + PDF). Use when the user asks AI to run display or config commands on a device connected via Console/串口/COM口, mentions aits_serial, aits_ai, 串口调试台, or the 7566 bridge, or needs a topology / 组网图 / 架构图 / 流程图 drawn (画拓扑图、出图).
name_cn: 串口控制台设备操作
description_cn: 通过 AITS 串口桥与 aits_serial_* MCP 工具操作 Console 接入的网络设备：分页控制、登录探测、回显核对、改配置五步法与保存纪律、批量脚本与桥接排障；内置拓智图 drawio 绘图小工具，拓扑图/组网图/架构图/流程图直接出三件套（.drawio + PNG + PDF）。
---

# 串口控制台设备操作（AITS 桥 / MCP，内置拓智图绘图）

## 适用场景

设备经 Console 线（USB 转串口）接入本机，需要 AI 远程敲命令、查状态、改配置、做巡检：

- H3C / 华为 / 思科设备的 display 查询、配置修改、配置备份
- 实验台、竞赛实操设备、装维现场排障
- 设备刷启动日志时的旁观抓取（只读、不发字节打断）
- 串口作业后要出图留档：巡检报告配图、交付拓扑图（内置绘图小工具，见下文）

两条路径，优先用已注册的 MCP 工具：

1. **MCP 工具**（TeleAgent 注册名 `aits-serial-v2`，stdio，v2 服务器 v1.2.0，共 11 个）：8 个串口工具 `aits_serial_status / aits_serial_ports / aits_serial_open / aits_serial_close / aits_serial_cmd / aits_serial_send / aits_serial_read / aits_serial_script` + 2 个知识库工具 `aits_kb_search / aits_kb_show`（勘察设计与交付故障知识库，274 页实战资料，离线脱敏）+ 1 个兑底审计工具 `aits_audit`（操作日志与首登备份清单，见下文「兜底保障」）。旧注册名 `aits-serial`（v1 服务器）已停用；代码分别在 `mcp-server\` 与 `mcp-server-v2\`，v2 复用 v1 的 .venv。
2. **CLI 兜底**：`aits_ai.exe --cmd "..."`（MCP 不可用时直接调 CLI，协议同源）

串口被 `aits_serial.exe` 独占：**该窗口必须保持开着**，AI 只是借道本机 7566 控制通道（只监听 127.0.0.1、无认证，多人共用机器别长开）。

**路径约定（2026-11-28 用户裁定）**：串口操作一律走上面的桥/MCP 路径。曾另建的"本地直开串口 CLI"孪生方案（不经桥、每条命令独立进程开口，含实时终端窗）已按用户要求整体删除退役——即使旧记忆或日志提到它，也不要再建议、重建或改走该路径。

## 第一步永远是状态检查

`aits_serial_status` 确认三件事：桥活着（7566 有监听）、串口已打开（`open: true`）、当前口/波特率。没打开就 `aits_serial_ports` 查口名 → `aits_serial_open COM5 9600`。**用户说自己已开好串口时（自带终端或在窗口里点过「打开」），不碰 open/close**——status 确认 `open: true` 后直接发命令；报错误码 5 说明口被对方程序占着，请用户断开其串口会话再接管。

## 核心纪律（每条都是实测踩出来的）

1. **分页必须先关，且是会话级**。长输出撞 `---- More ----` 后：AI 只拿到半页、设备挂在等翻页键、下一条命令会被当成翻页输入吞掉。每次接入/串口重开/设备重启后先发：
   - H3C Comware：`screen-length disable`
   - 华为 VRP：`screen-length 0 temporary`
   - 已卡在 More：先发空格翻完或 `q` 退出，再关分页。
2. **空回显 ≠ 失败**。设备回显偶尔回得慢于 idle 窗口，`cmd` 返回空时先 `aits_serial_read` 补读缓冲，确认无回显再考虑重发。不要盲目重发——串口设备会把重复输入拼进同一命令行（实测拼出过 `display clockdisplay clock` 导致 Unrecognized command）。
3. **先探提示符再干活**。`aits_serial_cmd ""`（空命令=只发回车）看当前状态：`<H3C>` 用户视图 / `[H3C]` 系统视图 / `Password:` 待登录。**登录态与视图跨调用持久**：进过 system-view 就一直停在系统视图，直到 return/quit；设备重启或串口重开才重置。
4. **回显即回执**。设备回显收到的每个字符，`output`/`hex` 字段可逐字节核对"设备实际收到了什么"。回显里的 `\r\r\n` 双 CR 是设备端正常行为，不是乱码。
5. **长输出调参**：`display current-configuration` 类命令把 `idle_ms` 调到 1200–1500、`timeout_ms` 8000–15000、`max_chars` 按需放大；旁观刷屏（启动日志）用 `read` 增量收，一个字节都不发。
6. **换线/换设备后必须验明正身**。提示符相同不代表是同一台设备（H3C 交换机与路由器都显示 `<H3C>`）——console 线挪到新设备后先 `display version` 核对型号/运行时长/镜像，确认接的是目标设备再操作（实测换线后探到 `<H3C>`，display version 才发现还是旧设备）。
7. **翻页结束后清行缓冲再发命令**。自动备份或手动 More 翻页收尾后，设备行缓冲可能残留字符，把下一条命令的前缀啃掉（实测翻页后 `display clock` 被啃成 `clock`，回显 `<H3C>clock` 报 Incomplete command）。先发一条空命令（只回车）清行，再重发原命令。
8. **Y/N 确认提示会吞字、会超时**。任何触发 "Are you sure to continue? [Y/N]" 的命令（save、network-extension、source-address 掩码写错等），悬挂的 Y/N 会把下一条命令的首字符吞作回答——实测 `network-extension manual-route` 的 `n` 被吞成"否"导致路由静默丢失、错掩码触发 Y/N 后 `egress-interface` 首字符被吞导致 NAT 规则缺两行。Y/N 还会超时，超时后补发的 `y` 被当新命令报 Unrecognized command。正确做法：用 `aits_serial_script` 把 `y` 单独一行紧跟着发（确认行自动识别），Y/N 悬挂期间绝不发下一条业务命令。

## 改配置五步法（不可跳步）

1. **列清单**：把要发的命令原样列出（含视图切换与连带改动，如改 WAN IP 要连带处理默认路由下一跳），摆给用户。
2. **等确认**：用户明确同意才执行；`reboot / reset saved-configuration / delete / format` 类危险命令必须单独点名确认。
3. **逐行执行**：一条一发，每条核对回显。Comware 静默成功、报错才出文字——"无报错 + 提示符回归"才算这条成功。
4. **回读验证**：`display current-configuration interface ...`、`| include xxx` 逐项核对。**发了什么不算数，设备里是什么才算数。**
5. **单独 save**：保存永远最后一步、单独确认后执行。改完不 save 掉电即丢——必须主动提醒用户当前未保存。save 本身是多段交互（Comware 实测三段：Y/N 确认 → 文件名提示（回车保留默认）→ 覆盖确认 Y/N；华为 VRP 实测一段：Y/N 确认后直接 "Save the configuration successfully"），每段单独发一条（`y` / 空命令 / `y`），看到保存成功回显才算完成。Y/N 段用脚本执行器 `save`+`y` 两行连发最稳——单独补发 `y` 间隔稍长就撞 Y/N 超时，被当新命令报错。

## 批量脚本：aits_serial_script（承接 NetCfg Studio 口径）

配合 netcfg-studio 技能生成的纯命令脚本使用：

- `dry_run` 默认 `true`：只解析执行计划（注释行/确认行/danger 行分类），不写任何字节；用户确认后 `dry_run=false` 才执行。
- `#` / `!` 开头 = 注释/告警行，不下发；空行跳过；单独一行 `y` = 确认行，原样发送。
- **报错即停**：返回失败行、已执行行、剩余行与当前提示符；已下发的行不自动回滚。
- 含 `reboot / reset saved-configuration / delete` 等特征的行标 `danger`，必须先取得用户确认。
- 脚本不含 save（NetCfg 铁律），保存单独走第五步。

完整工作流：**需求 → NetCfg 生成脚本 → dry_run 列计划 → 用户确认 → dry_run=false 逐行执行 → display 回读 → 单独确认 save**。

## 华为 VRP 配置实操要点（Eudemon/USG 实测）

- **查单项配置的语法**：`display current-configuration configuration <名字>` 在 VRP 报 Wrong parameter——查关键词用 `display current-configuration | include <关键词>`，查接口用 `display current-configuration interface <接口名>`，查安全域划分用 `display zone`。
- **视图深度数着 quit 发**：策略类配置是两层视图（`nat-policy` → `rule name xxx`），配完 rule 一次 quit 只回到 policy 视图，再 quit 才回系统视图；在错误深度发全局命令（dns / ospf / route-static）报 Wrong parameter。每步看 prompt_after 判断当前视图再发下一条。
- **二层口回三层的恢复顺序**：`undo port trunk allow-pass vlan ...` → `undo port link-type` → `undo portswitch` → 再 `ip address`，顺序不能乱。
- **Vlanif DHCP 地址冲突**：Vlanif 从 DHCP 拿过地址后 `shutdown` 并不释放地址，同网段配到别的接口会报 "The specified address conflicts with another address"——先 `undo ip address dhcp-alloc` + `undo ip address` 清干净再配。
- **全局前置开关**：接口下 `dhcp select interface` 依赖全局 `dhcp enable`，全局开关丢了接口命令必报错——先回系统视图补全局，再回接口配。
- **配置被清/被改时先确认设备身份**：管理口地址等配置标记本身可能已被破坏，不能只凭它判定连的是哪台（实测把总部误判成分支）——拿不准直接问用户，再选参考配置对照。
- **nat-policy 的 source-address 用反掩码**：`source-address 10.1.2.0 0.0.0.255`；写正掩码 255.255.255.0 会触发 "wildcard mask is discontinuous" 的 Y/N 确认并连锁吞掉后续命令（实测 NAT 规则因此丢了 source-address 与 egress-interface 两行，只能 undo rule 重建）。
- **v-gateway（SSLVPN）创建必须带接口绑定**：`v-gateway <名> interface GigabitEthernet0/0/4 private` 一步创建；直接 `v-gateway <名>` 报 "The virtual gateway does not exist"。`network-extension mode manual` 与每条 `manual-route` 都弹 Y/N，逐条 `y` 确认；mode manual 切换后须立即补至少一条 manual-route，否则模式无效。
- **security-policy 是系统视图命令**：用户视图直接发报 Unrecognized command——批量脚本首行先 `system-view`。
- **display firewall session table 不支持管道过滤**：`| include` 报 Too many parameters，先关分页全量取再自行筛选。
- **分支借道总部上网的排障链**：ping 互联口对端 → ping 出口网关 → ping 公网 IP → `ping -a <分支内网源IP>` 公网。设备自身 ping 通公网不代表内网 PC 能通（源地址不同）——必须用 `ping -a` 模拟 PC 源地址；该步 100% 丢包而链路 ping 全通 = 总部 NAT 未覆盖该源网段。互联口划 untrust 域时分支流量属 untrust 源，须加 `source-zone untrust + source-address <分支网段> <反掩码>` 的 NAT 规则；若按 1123 完善版把互联口划 trust，一条 trust 规则同时匹配两个内网段即可。修完看会话表：源地址后跟 `[公网IP:端口]` 即 NAT 翻译生效的直接证据。

配置被清空/大面积破坏后的完整恢复打法（对照客户保存的标准配置逐项恢复，P0 先通网络、P1 再补策略）见 [references/huawei-vrp-config-recovery.md](references/huawei-vrp-config-recovery.md)。

## 知识库联动：查库定策 → 执行验证（已同步离线完整版能力）

排障/组网/交付类问题（环路、断网卡顿、私接小路由、AP 掉线、设备选型等）先查本地知识库再上设备。知识库 CLI 按能力优先级分三路，取第一个可用的：

1. **首选（本机离线技能）**：survey-delivery-fault-kb-offline 技能的 kb.py——四层资产全就位（主库文本 17 章/54 子节 + 图片库 375 张 + 附件原件 87 个 196MB + 附件内容库 83 个 2 万行）。
2. **次选（AITS 部署包 v2.2+）**：部署包根 `kb\scripts\kb.py`——v2.2 起同为全功能引擎与全量数据（`kb\references\` 含 attachments\、images\ 与三个索引 JSON），命令集与首选完全一致。
3. **降级（仅主库文本的旧包）**：MCP 工具 `aits_kb_search` / `aits_kb_show`（v2 及 v2.1 包，只有主库文本；或包内附件/图片层被删时）。

kb.py 标准用法（PowerShell 先设 `$env:PYTHONIOENCODING="utf-8"`；`<kb.py>` 取上述优先级命中路径）：

```powershell
python <kb.py> search <关键词>                                # 检索：子节 ID + 预览 + PDF 页码（多词默认 AND，--or 任一命中，--ch 限定章
python <kb.py> show <ID>                                      # 读子节/整章全文（配置命令已清理行号，末尾提示该节图片张数）
python <kb.py> attachments <关键词>                          # 检索 📎 附件名，命中即本地原件（references\attachments\）
python <kb.py> docs <关键词> / docs --full <附件名>             # 附件全文检索 / 直读某手册本体当答案骨架
python <kb.py> images <ID> / image <页码|页码-序号|ID|页码-full>   # 图片清单 / 出本地图片绝对路径，交读图能力解读拓扑与配置截图
```

三条能力增强链路（对应离线版检索策略）：

1. **形态/手册类问题先走附件**：问题指明交付形态或手册名时，先 `attachments <形态关键词>` 精准命中手册、`docs --full` 读本体作答案骨架，主库 `show` 只补手册未覆盖的环节（WAN/LAN/DMZ 配置、验证等），标明来源。
2. **图文结合**：`show` 末尾报图片数的子节，用 `image` 取截图路径交给读图能力——拓扑图、设备配置界面截图可看图说话，弥补文字速记的模糊处。
3. **上设备验证**：知识库/手册里的配置命令经 MCP `aits_serial_script` 或 `aits_serial_cmd` 下发（仍走 dry_run → 确认 → 执行的老规矩）。

典型链路：客户报环路 → `kb.py search 二层环路 排查` → `kb.py show 14-02` 拿六步排查法 → 需要对照拓扑时 `image 221-full` 看示意图页 → 串口跑 `display mac-address mac-move` / `display stp brief` 实查 → 按知识库配置刷抑制/STP。注意命令的平台差异（`mac-move` 是 S 系列交换机命令，MSR 路由平台报 Wrong parameter）。

数据边界：附件原件与渲染图含未脱敏界面画面，属内部资料，仅限**公司内部授权人员**检索使用——本机离线技能与 AITS v2.2 部署包均按此口径分发，接收方不得二次外发或上传公网；对非授权对象分享时使用仅含主库文本的轻量版。文本层已脱敏（凭据见［已脱敏］标记，原始凭据查内部资料）；资费、平台地址等为记录时点信息，引用时提醒核实时效。

## 兜底保障：首登自动备份 + 全量操作日志（服务器 v1.2 / AITS v2.3）

两项兜底由服务器自动执行，不依赖 AI 临场记忆：

- **首登原始配置自动备份**：`aits_serial_cmd` 首次探得设备提示符（`<xxx>` / `[xxx]`）时，服务器自动下发 `display current-configuration`（纯只读 + 自动翻页 `---- More ----` 逐页空格取全），把**改动前的原始配置**导出到部署包根 `backups\COM口_initial-config_时间戳.txt`，并在 cmd 返回里附 `initial_backup` 字段（文件路径、字符数、翻页次数、提示符、`complete` 完整性标记）。同串口会话只做一次；登录态（Password/Login）不误触发；失败自动重试至多 3 次，`initial_backup.ok=false` 时 AI 必须先手动备份再动配置。`aits_serial_open` 切口 / `aits_serial_close` 关口会重置备份状态（新设备会话重新首登备份）。
- **全量操作日志**：每一次 MCP 工具调用（工具名、参数摘要、成败、耗时）与备份事件（start/done/failed）都以 JSON 行追加到部署包根 `logs\operations-YYYYMMDD.log`，日志写入失败静默不影响主流程。
- **审计查询 `aits_audit`**（只读，不碰设备）：`mode="log"` 读当日日志尾部（`lines` 控制条数）；`mode="backups"` 列出备份文件清单（路径/大小/时间）。复盘"这台设备刚才被改了什么"、或误改后要恢复原始配置时用它。

**完整性核验（慢链路实测教训）**：蓝牙 SPP 等慢链路上，翻页数据常在 `---- More ----` 标记到达前被截断——早期版本曾把 4365 字符的完整配置截成 686 字符就收尾（真机 MSR1000 实测，差 6 倍且肉眼难察觉）。现服务器按拼接尾部状态驱动翻页（More → 继续翻；提示符回归 → 收全；两者皆无 → 补读再判而非直接结束），备份文件头带收尾标注（"提示符回归（完整）" / "无新数据容忍退出（可能不完整）"）。**只把 `complete=true` 的备份当可信对照基准**；不完整时手动 `display current-configuration` 全量留存补齐。翻页循环设计、踩坑与测试套路见 [references/aits-backup-pagination.md](references/aits-backup-pagination.md)。

纪律融入：

1. **改配置五步法的前置检查**：列清单确认前先看本会话是否已有 `initial_backup.ok=true` 且 `complete=true`；没有或不完整（旧包/备份失败/慢链路截断）则先手动 `display current-configuration` 全量留存（长输出调参 idle 1200–1500 / timeout 8000–15000）。
2. **误改恢复**：从 `aits_audit` backups 拿原始配置文件 → 对照 `display current-configuration` 找差异段 → 按五步法逐段回刷 → 回读验证。
3. 备份文件含设备真实配置（可能含 cipher 密文），随部署包留存本地，不外发。

## 内置小工具：拓扑绘图（拓智图 drawio CLI）

本技能内置完整的拓智图 drawio 绘图引擎（`tools/drawio/`，与「拓智图CLI绘图」技能同源同版本 v1.0.0）：串口作业到了要出图的环节（巡检报告配图、交付拓扑、组网示意图），直接调内置工具，不必另行手动调用绘图技能。依赖系统 Node.js（≥18，`node --version` 有输出即可）。

```powershell
node <技能目录>\tools\drawio\cli.mjs <命令> [选项]
```

标准出图流程：

1. **先读规则**：`cli.mjs rules`，或直接读 `tools/drawio/refs/绘图规则完整版.md`（15 章标准：分层布局、同层间距、角色配色、链路线型、接口双端标注、图例与检查清单）。
2. **查图标库**：`libraries` 列全部 31 个库，`library --id cisco19`（默认）/ `library --id huawei`（用户要华为时）查图标名。华为路径只用 `shape=huawei;icon=<目录名>` 占位符，不手工填 base64、不写 fillColor；cisco19 用 `shape=mxgraph.cisco19.rect;prIcon=<角色图标>;fillColor=<角色色>;strokeColor=none;`。
3. **建图**：`create --file <源> --out <图>`（XML 也可用 `--xml` / `--inline` 传入），先 `validate --file <图>` 过校验。
4. **改图**：`edit --file <图> --ops <json> [--page p]`；多页用 `list-pages / add-page / rename-page / delete-page`；页选择器支持索引、`id:xxx`、页名。
5. **交付**：`deliverables --file <图> --basename <名>` 一键三件套（可编辑 .drawio + 纯白底高清 PNG + PDF）；无浏览器环境至少交付 .drawio。`preview --file <图> --port <n>` 实时预览，`stop` 停服务。

实测注意（收编冒烟测试踩过）：

- `deliverables` / `export` 会**自动拉起常驻预览服务**（默认 6002 端口），导出完成后必须执行 `stop` 释放端口，否则残留进程占口；再次导出前确认端口空闲。
- PowerShell 会把 Node 写到 stderr 的 `[MCP-DrawIO] [INFO]` 日志显示为 NativeCommandError，不是失败——以退出码（0=成功）与 JSON 输出为准。
- `cli.mjs` 与 `chunks\` 必须同目录（相对引用，不可分开存放）。
- 本引擎与独立「拓智图CLI绘图」技能同源，升级引擎时两边同步。

规则要点（完整版在内置 refs，勿凭记忆简化）：同层左→右、层间自上而下；实线业务/灰虚线备份/红虚线 HA/蓝虚线堆叠；每条链路双端标接口 `本端 ↔ 对端`，一条物理链路一条 edge，不用正交折线与曲线；命名「角色-编号」；cisco19 角色色：Internet `#7AA6FF`、出口 `#4A90D9`、防火墙 `#E07050`、核心 `#1565C0`、汇聚 `#2E7D32`、接入 `#43A047`、AP `#00897B`、服务器 `#7E57C2`、PC `#607D8B`。

典型用法：巡检/交付收尾「顺手出图」——按设备清单与互联关系画拓扑随报告交付；也承接单纯画图请求（网络拓扑图/架构图/流程图/组网图）。

## 排障路径

| 症状 | 判定 | 处置 |
|---|---|---|
| 工具报"连不上 127.0.0.1:7566" | `aits_serial.exe` 没在运行 | 重新启动它（`Start-Process`），再 status 确认桥与串口 |
| status 显示 `open: false` | 桥活着但串口没开 | ports 查口名 → open 打开 |
| open 报"错误码 5" | COM 口被其他程序占用（常见：MobaXterm/SecureCRT 的 Serial 会话开着） | 关掉对方的串口会话标签即可（终端程序本身不用退），再 open。**错误码 5=软件占用，错误码 31=芯片/驱动层卡死，先分清再处置** |
| open 报"错误码 31" | USB 转串口适配器卡死（SetCommState 阶段失败） | 先定性再处置：绕开应用用 PowerShell `[System.IO.Ports.SerialPort]` 开同口同波特率，同样报错即为 OS/驱动层问题；再查 Win32_PnPEntity（枚举正常但打不开）与 Win32_PnPSignedDriver（驱动版本）。处置分级见下方"错误码 31 根因与治本" |
| 命令发出无回显 | 回显晚到或设备挂起 | read 补读 → 空命令探提示符 → 检查是否卡 More / Password |
| 输出只有半页 | 卡在 `---- More ----` | 发空格或 `q`，然后关分页 |
| 回显 `Unrecognized command` | 命令行被污染或语法错 | 看插入符位置判断是拼接残留还是语法问题；必要时回车清行重来 |
| open/ports 报"串口不存在或已拔出"（预期口如 COM5 消失） | 口根本没枚举到，≠错误码 5 占用 | ports 枚举现役口；只剩蓝牙虚拟口时按下方「预期串口消失」流程试探 |
| 备份文件戛然而止 / `initial_backup.complete` 为 false | 慢链路（蓝牙 SPP）翻页数据在 More 标记到达前被截断 | 看文件头收尾标注；不完整时手动 `display current-configuration` 全量留存补齐（idle 1200–1500 / timeout 8000–15000），勿直接改配置 |
| 探测无提示符、备份不触发，回显尾部有 `---- More ----` | 上一会话翻页被中断，设备仍挂在分页等待态 | 发 `q` 中断残留分页回提示符，再探测/触发备份 |
| 命令回显只剩后半截（`<H3C>clock` 而非 `display clock`）报 Incomplete command | 翻页/长输出后行缓冲残留啃掉命令前缀 | 发空命令清行缓冲，重发原命令 |
| 改了 server.py 但 MCP 工具行为没变 | stdio MCP 服务器进程不热重载，运行中仍是旧代码 | 工具设置把 aits-serial-v2 停用→再启用（或重启客户端）；验证新代码用独立 Python 进程直连 7566 桥半真机测试，不动运行中进程 |

### 预期串口消失：蓝牙 SPP 口可能是 console 通道（实测）

惯用的 USB 转串口口（如 COM5）开不出来、`ports` 枚举只剩"蓝牙链接上的标准串行"（BTHENUM 虚拟口）时，别急着断定设备没连——配对设备（随身 WiFi、蓝牙串口桥等）可能经蓝牙 SPP 口提供 console。三步定位：

1. **枚举定性**：`aits_serial_ports` 看现役口；系统级用 `Get-CimInstance Win32_PnPEntity | Where-Object { $_.Name -match 'COM\d+|CH340|PL2303|FTDI|USB.*Serial' }` 确认 USB 转串口芯片是否真不在。
2. **认口**：出站 SPP 口（hwid 绑定具体远端 MAC）通向配对设备，才是候选；入站通用口（远端 `000000000000`）一般不是。`Get-PnpDevice -Class Bluetooth` 可看配对设备名与 SPP 口绑定关系。
3. **试探**：对出站口 `aits_serial_open`（9600）后发空命令探提示符——回显出 `<H3C>` 类提示符即命中（实测：H3C 测试路由器 console 走蓝牙 SPP 口，空命令即回 `<H3C>`，`display version` 全程正常）。命中后照常走关分页等核心纪律。

### 错误码 31 根因与治本（CH340 实测案例）

- **典型签名**：CH340（VID_1A86）适配器 + WCH 驱动 3.9.2024.9——设备管理器枚举正常（状态 OK、错误码 0），但任何程序打开都报"设备不能正常工作"；换波特率（115200/4800）全失败，排除参数问题。克隆芯片配 3.9 新驱动是著名不兼容。
- **救急不治本**：设备管理器对该设备禁用→启用（或卸载后扫描检测硬件改动）能立刻恢复，但**重启/重插即复发**；拔插 USB/换口对这类驱动不兼容型卡死通常无效（实测两次重插均未恢复）。
- **治本二选一**：换正品 FT232/CP210x 线（系统自带驱动即认）；或把 CH340 驱动降级到 3.4/3.5 老版本。

### 串口彻底不可用时的 WEB 后备（华为 Eudemon 安全大脑）

占用冲突与芯片卡死叠加、串口短期救不回来时，防护版02设备可走 WEB 管理口巡检：电脑直连 GE0/0/0（192.168.0.1 同网段），浏览器自动化登录 `https://192.168.0.1:8443` + 页面内嵌 CLI 控制台跑 display 命令。关键实测点：自签证书需 `ignoreHTTPSErrors` 上下文；密码框是 `#hide_pwd`（可见）+ `#platcontent`（隐藏真域），JS 双域赋值同步；CLI 控制台在 `#CLI-tab` → `iframe#cliFrame`（console.html 直接访问 404，必须挂 iframe）；命令提交要直调终端自己的 `enterKeyFuc(cmd)` 函数（合成键盘事件被忽略、真实键盘 Enter 不触发提交），提交前先清行防残留字符拼接导致 Wrong parameter。完整巡检口径与报告模板见 tianyi-security-brain-huawei-fanghu02-qa 技能。

## 底层协议与 CLI 速查

一行协议细节、`aits_ai.exe` CLI 参数、MCP 工具默认值见 [references/aits-bridge-protocol.md](references/aits-bridge-protocol.md)。

关键一条：**协议层 `CMD` 不自动补回车**（`aits_ai.exe --cmd` 与 MCP `aits_serial_cmd` 都在客户端层补齐）；裸连 7566 发 `CMD` 时必须自己带 `\r`，否则命令只被回显、不执行。

MCP 服务器本体的构建与注册规范见 mcp-builder 技能（1.5 封装既有本地工具）。
