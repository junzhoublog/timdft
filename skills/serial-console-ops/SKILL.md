---
name: serial-console-ops
description: Operate console-attached network devices (H3C Comware / Huawei VRP / Cisco IOS) through TIMDFT's own MCP tools (timdft_script / timdft_save_gate / timdft_backup / timdft_audit plus the uniterm_* terminal tools). Covers session checks, prompt and view probing, per-command echo verification, the five-step config-change discipline with a separate save gate, full-configuration diff verification against the first-login baseline (timdft_config_diff), batch script execution in NetCfg format, native auto-paging and first-login backup, and serial/USB-adapter troubleshooting. Topology drawing uses the native timdft_topology tool group (.drawio + white-background PNG + PDF). Use when the user asks AI to run display or config commands on a device connected via Console/串口/COM口/telnet/SSH-to-vendor, mentions TIMDFT or 串口调试台, or needs a topology / 组网图 / 架构图 / 流程图 drawn (画拓扑图、出图).
name_cn: 串口控制台设备操作
description_cn: 通过 TIMDFT 原生 MCP 工具操作 Console 接入的网络设备：会话检查、提示符与视图探测、回显核对、改配置五步法与独立保存闸门、与首登基线的全量配置比对验证（timdft_config_diff）、NetCfg 批量脚本、原生自动翻页与首登备份、串口与 USB 适配器排障；拓扑图/组网图/架构图/流程图走原生 timdft_topology 工具组，直接出三件套（.drawio + PNG + PDF）。
---

# 串口控制台设备操作（TIMDFT 原生 MCP）

## 适用场景

设备经 Console 线（USB 转串口）、telnet 或 SSH 接入 TIMDFT，需要 AI 远程敲命令、查状态、改配置、做巡检：

- H3C / 华为 / 思科设备的 display 查询、配置修改、配置备份
- 实验台、竞赛实操设备、装维现场排障
- 设备刷启动日志时的旁观抓取（只读、不发字节打断）
- 串口作业后要出图留档：巡检报告配图、交付拓扑图

**工具全部由 TIMDFT 自身提供**，不经任何外部桥接程序。历史方案 AITS（`aits_serial.exe` / `aits_ai.exe` / TCP 127.0.0.1:7566 / `aits_serial_*` 工具）已被 TIMDFT 整体替代并退役——**那些工具与端口都不存在，不要调用、不要建议重建、不要去查 7566 监听**。旧记忆或日志提到 AITS 时以本技能为准。

## 工具 map

| 用途 | TIMDFT 工具 |
|---|---|
| 列已保存连接 / 列活动会话 | `list_connections` / `list_sessions` |
| 打开连接（串口/telnet/SSH/本地/WSL） | `connect`（传 `connection_id`） |
| 看当前屏幕（只读，不发字节） | `uniterm_capture` |
| 发按键/文本（须先看到提示符） | `uniterm_send_key` |
| 等后续输出（不发命令） | `uniterm_collect_output` |
| 批量脚本：解析计划 / 逐行执行 | `timdft_script` |
| 保存（独立闸门，多段交互全自动） | `timdft_save_gate` |
| 备份运行配置 | `timdft_backup` |
| **全量配置比对**（回读验证 / 找回原值） | `timdft_config_diff` |
| 当日操作日志尾部 | `timdft_audit` |
| 知识库检索 | `timdft_kb_search` / `kb_show` / `kb_query` / `kb_docs` / `kb_images` |
| 拓扑绘图 | `timdft_drawio_library` / `timdft_topology` / `topology_png` / `topology_pdf` / `topology_edit` / `topology_pages` / `topology_preview` |
| 技能清单 / 读技能内文件 | `timdft_skill_list` / `timdft_skill_read` |

工具参数、默认值与调用注意见 [references/timdft-tool-reference.md](references/timdft-tool-reference.md)。

## 第一步永远是会话检查

`list_sessions` 确认目标会话在列、拿到 `session_id`。没有就 `list_connections` 找已保存连接 → `connect`。

- **会话 id 会漂移**：TIMDFT 重启后全部会话丢失，需重新 `connect`；每次操作前重新 `list_sessions` 取最新 id，不要缓存旧 id。
- **用户说自己已开好串口时不碰连接开关**：`list_sessions` 里已有该会话就直接发命令。
- 串口被 TIMDFT 独占；报占用时请用户关掉其他程序（MobaXterm/SecureCRT）的串口会话标签。

## 已由 TIMDFT 原生实现，不要手工重复

这几件事程序自动做，AI 再手工做一遍只会添乱：

1. **自动翻页**：长输出撞 `---- More ----` 时自动逐页发空格收全，识别 ANSI 反显页脚、跨读分片、被限流推迟的页脚会补发。**不需要先发 `screen-length disable`**，也不需要手工翻空格。备份落盘前页脚行已剔除，`.cfg` 可直接 diff/回灌。
2. **首登自动备份**：串口/telnet 会话首次执行命令且该设备尚无备份时，自动跑 `display current-configuration` 全量留存。
3. **解析被拒后的视图重试**：命令按原样探发，被设备**解析拒绝**（`% Unrecognized command` 等，说明这条根本没执行）后自动换视图重试一次（用户视图→system-view，系统视图→return，深层→return 再 system-view）。**危险命令、以及已被接受后执行失败的命令不重试**。写命令不会被预先对齐视图——见下方「写命令必须自带视图导航」。
4. **保存多段交互**：`timdft_save_gate` 自动判断视图（在配置视图先 `return`）、驱动整段 Y/N → 文件名 → 覆盖确认对话，并**只在看到成功回显且提示符回归时才报 ok**。不要手工分三段发 `y`。
5. **报错即停**：脚本逐行核对回显，命中厂商报错（含 `% Ambiguous command` / `% Unknown command` / `Too many parameters`）立即停，返回失败行、已执行行与剩余行。
6. **写命令缩写防护**：`int g0/0/1` / `shut` 这类缩写按写操作分级，不会被误判只读而跳过确认或自动重试。

## 写命令必须自带视图导航（实测口径，别踩）

**写命令不会被预先对齐视图**；只有在设备**解析拒绝**后才换视图重试一次。危险命令、以及已被接受后执行失败的命令**不重试**——重发可能重复改状态。

**注意（v1.5.54 起与实现一致的口径）**：写命令在错误视图被解析拒绝后，会在它所属的视图里**真正执行**。所以「发错视图就等于安全失败」并不成立，写命令前必须自己先确认视图。

真机实测（H3C Comware，会话停在 `<H3C>` 用户视图）：

```
timdft_exec: description TIMDFT-WRONGVIEW
→ 用户视图回 % Unrecognized command found at '^' position.
→ 工具自动 system-view 重发（该命令在系统视图同样不合法，再次报错）
→ 工具 return 回用户视图，报 rejected at the user view and again after retrying from the system view
```

**正确写法：配置脚本首行显式带 `system-view`**，之后逐级视图由命令自身推进：

```
system-view
interface GigabitEthernet0/0/1
description XXX
```

实测三行全部成功，视图依次 `<H3C>` → `[H3C]` → `[H3C-GigabitEthernet0/0/1]`，回读确认配置落地。

要点：

- NetCfg Studio 的「不带 system-view/return 包裹」是**生成口径**（便于人工粘贴到已就位视图）；**交给 `timdft_script` 执行时必须补首行 `system-view`**，否则从用户视图起步一行都配不上。
- 深层视图切换靠脚本自身的 `quit` / `return`（按字面执行，`quit` 只退一级），程序不代劳。
- `save` / `reboot` / `reload` 是例外：程序**会**事前对齐到用户视图并内联应答 Y/N，不需要脚本带导航。
- 用户视图命令（`display` / `dir` / `reset saved-configuration` / `delete` / `format` / `copy` / `mkdir`）不要盲目加 `system-view`——它们本就该在用户视图跑。

## 核心纪律（每条都是实测踩出来的）

1. **空回显 ≠ 失败**。设备回显偶尔慢于 idle 窗口，返回空时先 `uniterm_capture` 看屏或 `uniterm_collect_output` 补读，确认无回显再考虑重发。**不要盲目重发**——串口设备会把重复输入拼进同一命令行（实测拼出过 `display clockdisplay clock` 导致 Unrecognized command）。
2. **先探提示符再干活**。`uniterm_capture` 看当前状态：`<H3C>` 用户视图 / `[H3C]` 系统视图 / `Password:` 待登录。**登录态与视图跨调用持久**，直到 return/quit；设备重启或串口重开才重置。发按键前必须先用 capture 看到提示符，**绝不盲打**。
3. **回显即回执**。设备回显收到的每个字符，可逐字节核对"设备实际收到了什么"。回显里的 `\r\r\n` 双 CR 是设备端正常行为，不是乱码。
4. **换线/换设备后必须验明正身**。提示符相同不代表是同一台设备（H3C 交换机与路由器都显示 `<H3C>`）——console 线挪到新设备后先 `display version` 核对型号/运行时长/镜像，确认接的是目标设备再操作。
5. **翻页结束后清行缓冲再发命令**。长输出收尾后设备行缓冲可能残留字符，把下一条命令的前缀啃掉（实测 `display clock` 被啃成 `clock`，回显 `<H3C>clock` 报 Incomplete command）。先用 `uniterm_send_key` 的 `control="enter"` 清行，再重发原命令。
6. **Y/N 确认提示会吞字、会超时**。悬挂的 Y/N 会把下一条命令的首字符吞作回答——实测 `network-extension manual-route` 的 `n` 被吞成"否"导致路由静默丢失、错掩码触发 Y/N 后 `egress-interface` 首字符被吞导致 NAT 规则缺两行。**Y/N 悬挂期间绝不发下一条业务命令**；用 `timdft_script` 把 `y` 单独一行紧跟着发（确认行自动识别），保存走 `timdft_save_gate`。
7. **网络设备单条查询可用 `timdft_exec`**：netdev 会话（无登录 shell 的串口/telnet 等）上它走厂商执行器——提示符 + 静默窗口完成判定、自动翻页、解析被拒后换视图重试，并受风险闸门/审批约束；交互应答未定时先 `uniterm_capture` 看屏再 `uniterm_send_key`；成组命令仍用 `timdft_script`。

## 改配置五步法（不可跳步）

1. **列清单**：把要发的命令原样列出（含连带改动，如改 WAN IP 要连带处理默认路由下一跳），摆给用户。**配置脚本首行必须显式写 `system-view`**，深层视图切换靠脚本自身的 `quit` / `return`——写命令不会被程序预先对齐视图（见上节）。
2. **等确认**：用户明确同意才执行；`reboot / reset saved-configuration / delete / format` 类危险命令必须单独点名确认。
3. **逐行执行**：`timdft_script` 先 `dry_run`（默认）出计划（获得 change_id 与 approval_id）→ `dry_run=false` 携带三 ID 执行。计划级审批已取消：执行时每条命令按 4 档命令审批策略过闸门（全部确认/写指令确认/高危指令确认/全部免确认）。每条核对回显。Comware 静默成功、报错才出文字——"无报错 + 提示符回归"才算这条成功。
4. **回读验证：全量比对，不靠肉眼**。`timdft_config_diff` 传 `session_id` 即把**首登备份**与**当前运行配置**逐行比对，返回每条差异的所属配置段与原始行号；只看单个接口段用 `section="interface GigabitEthernet0/0/1"`。**发了什么不算数，设备里是什么才算数；改动段干净也不算数，全量零差异才算数。** 需要单项确认时再补 `display current-configuration interface ...` / `| include xxx`。
5. **单独 save**：`timdft_save_gate`，永远最后一步、单独确认后执行。脚本里的 save 行会被自动摘出交闸门，不会在脚本内执行。改完不 save 掉电即丢——必须主动提醒用户当前未保存。

**放弃与失败善后**：`dry_run` 获批后决定不做、或脚本失败后不再继续时，用 `timdft_change_cancel(change_id)` 放弃该 change（planned / approved / failed / stale 可取消）——释放设备互斥，并允许之后直接 `save_gate` 保存已成功的部分。已执行（executed / diff_reviewed / saved）的 change **不能取消**，仍需 `config_diff` 复核后保存。重启后未执行的计划自动作废（failed），重新 dry_run 即可。

## 回退不等于复原（真机事故，务必看）

`undo <key>` 删的是**当前值**，不是「本次新增的值」。原来就有配置时，一条 `undo` 会把**原有配置一起删掉**，而改动段的回读看起来完全干净。

真机实测（H3C Comware，GE0/0/1 原本就有 `description Single_Line1`）：

```
基线：  description Single_Line1
改成：  description TIMDFT-VERIFY      ← 本次改动
回退：  undo description               ← 以为是"撤销本次改动"
实际：  该行整条消失                    ← 原有配置被一并删除
```

当时只目视比对了接口段其余行，就下了「设备已复原」的结论——**错的**。事后对 208 行做全量比对才发现唯一差异正是这条被误删的原有配置。

**正确做法：**

1. **回退前先取原值**：`timdft_config_diff`（或 `timdft_backup` + 读基线文件）看清该行**原来是什么**，不要假设原来是空的。
2. **原值存在就显式写回原值**，不要用 `undo`：上例应发 `description Single_Line1`，而不是 `undo description`。
3. **原值确实不存在时才用 `undo`**（即本次是纯新增）。
4. **回退后必须再跑一次全量比对**，以「零差异」为复原的唯一判据，不以「改动段看着对了」为判据。

同理适用于所有「成对」操作：`undo ip address` 会连原有地址一起清、`undo port trunk allow-pass vlan` 会连原有放行 VLAN 一起删。华为 VRP 二层口回三层的恢复顺序之所以不能乱，也是这个道理。

## 批量脚本：timdft_script（承接 NetCfg Studio 口径）

配合 netcfg-studio 技能生成的纯命令脚本使用：

- `dry_run` 默认 `true`：只解析执行计划（行号、命令、风险分级、danger 标记、摘出的 save 行），不写任何字节；用户确认后传 `dry_run=false` 才执行。
- `#` / `!` 开头 = 注释/告警行，不下发；空行跳过；单独一行 `y` = 确认行，原样发送。
- **报错即停**：返回失败行、已执行行、剩余行；已下发的行不自动回滚。
- 含 `reboot / reset saved-configuration / delete` 等特征的行标 `danger`，必须先取得用户确认。
- 脚本不含 save（NetCfg 铁律），保存单独走第五步。

完整工作流：**需求 → NetCfg 生成脚本 → dry_run 列计划 → 用户确认 → dry_run=false 逐行执行 → display 回读 → 单独确认 save**。

## 华为 VRP 配置实操要点（Eudemon/USG 实测）

- **查单项配置的语法**：`display current-configuration configuration <名字>` 在 VRP 报 Wrong parameter——查关键词用 `display current-configuration | include <关键词>`，查接口用 `display current-configuration interface <接口名>`，查安全域划分用 `display zone`。
- **视图深度数着 quit 发**：策略类配置是两层视图（`nat-policy` → `rule name xxx`），配完 rule 一次 quit 只回到 policy 视图，再 quit 才回系统视图；在错误深度发全局命令（dns / ospf / route-static）报 Wrong parameter。每步看提示符判断当前视图再发下一条。
- **二层口回三层的恢复顺序**：`undo port trunk allow-pass vlan ...` → `undo port link-type` → `undo portswitch` → 再 `ip address`，顺序不能乱。
- **Vlanif DHCP 地址冲突**：Vlanif 从 DHCP 拿过地址后 `shutdown` 并不释放地址，同网段配到别的接口会报 "The specified address conflicts with another address"——先 `undo ip address dhcp-alloc` + `undo ip address` 清干净再配。
- **全局前置开关**：接口下 `dhcp select interface` 依赖全局 `dhcp enable`，全局开关丢了接口命令必报错——先回系统视图补全局，再回接口配。
- **配置被清/被改时先确认设备身份**：管理口地址等配置标记本身可能已被破坏，不能只凭它判定连的是哪台（实测把总部误判成分支）——拿不准直接问用户，再选参考配置对照。
- **nat-policy 的 source-address 用反掩码**：`source-address 10.1.2.0 0.0.0.255`；写正掩码 255.255.255.0 会触发 "wildcard mask is discontinuous" 的 Y/N 确认并连锁吞掉后续命令（实测 NAT 规则因此丢了 source-address 与 egress-interface 两行，只能 undo rule 重建）。
- **v-gateway（SSLVPN）创建必须带接口绑定**：`v-gateway <名> interface GigabitEthernet0/0/4 private` 一步创建；直接 `v-gateway <名>` 报 "The virtual gateway does not exist"。`network-extension mode manual` 与每条 `manual-route` 都弹 Y/N，逐条 `y` 确认；mode manual 切换后须立即补至少一条 manual-route，否则模式无效。
- **security-policy 是系统视图命令**：用户视图直接发报 Unrecognized command。
- **display firewall session table 不支持管道过滤**：`| include` 报 Too many parameters，全量取再自行筛选。
- **两阶段提交提示符**：华为未提交态提示符形如 `[*Device]` / `[~Device]`，`*` 表示有未提交改动。TIMDFT 已识别该形态，别把它当成陌生提示符而反复探测。
- **分支借道总部上网的排障链**：ping 互联口对端 → ping 出口网关 → ping 公网 IP → `ping -a <分支内网源IP>` 公网。设备自身 ping 通公网不代表内网 PC 能通（源地址不同）——必须用 `ping -a` 模拟 PC 源地址；该步 100% 丢包而链路 ping 全通 = 总部 NAT 未覆盖该源网段。互联口划 untrust 域时分支流量属 untrust 源，须加 `source-zone untrust + source-address <分支网段> <反掩码>` 的 NAT 规则；若把互联口划 trust，一条 trust 规则同时匹配两个内网段即可。修完看会话表：源地址后跟 `[公网IP:端口]` 即 NAT 翻译生效的直接证据。

配置被清空/大面积破坏后的完整恢复打法（对照客户保存的标准配置逐项恢复，P0 先通网络、P1 再补策略）见 [references/huawei-vrp-config-recovery.md](references/huawei-vrp-config-recovery.md)。

## 知识库联动：查库定策 → 执行验证

排障/组网/交付类问题（环路、断网卡顿、私接小路由、AP 掉线、设备选型等）**先查知识库再上设备**。TIMDFT 已把知识库内嵌，直接用原生 MCP 工具，不需要 Python、不需要找 kb.py 路径：

| 需求 | 工具 |
|---|---|
| 主库检索（子节 ID + 预览 + PDF 页码） | `timdft_kb_search`（多词默认 AND，`mode="or"` 任一命中，`chapter` 限章） |
| 读子节/整章全文 | `timdft_kb_show`（`13-05` 或 `13`） |
| 一次查全主库 + 附件手册 + 图片语义 | `timdft_kb_query`（单关键词效果最好） |
| 附件手册全文检索 | `timdft_kb_docs` |
| 按描述语义找截图 | `timdft_kb_images` |

三条能力增强链路：

1. **形态/手册类问题先走附件**：问题指明交付形态或手册名时，先 `timdft_kb_docs` 精准命中手册本体作答案骨架，主库 `timdft_kb_show` 只补手册未覆盖的环节（WAN/LAN/DMZ 配置、验证等），标明来源。
2. **图文结合**：`timdft_kb_images` 按描述找拓扑图/配置界面截图，交读图能力解读——开关位置只在图里，弥补文字速记的模糊处。
3. **上设备验证**：知识库里的配置命令经 `timdft_script` 下发（仍走 dry_run → 确认 → 执行的老规矩）。

典型链路：客户报环路 → `timdft_kb_search 二层环路 排查` → `timdft_kb_show 14-02` 拿六步排查法 → 需要对照拓扑时 `timdft_kb_images` 取示意图 → 串口跑 `display mac-address mac-move` / `display stp brief` 实查 → 按知识库配置刷抑制/STP。注意命令的平台差异（`mac-move` 是 S 系列交换机命令，MSR 路由平台报 Wrong parameter）。

数据边界：附件原件与渲染图含未脱敏界面画面，属内部资料，仅限**公司内部授权人员**检索使用，不得二次外发或上传公网。文本层已脱敏（凭据见［已脱敏］标记）；资费、平台地址等为记录时点信息，引用时提醒核实时效。

## 兜底保障：首登自动备份 + 全量操作日志

两项兜底由 TIMDFT 自动执行，不依赖 AI 临场记忆：

- **首登原始配置自动备份**：串口/telnet 会话首次执行命令且该设备尚无备份时，自动下发 `display current-configuration`（纯只读 + 原生自动翻页取全），把**改动前的原始配置**导出到备份目录。也可随时 `timdft_backup` 主动备份，返回路径与字节数。
- **全量操作日志**：每次工具调用与备份事件追加到当日 `operations-YYYYMMDD.log`，`timdft_audit` 读尾部（`lines` 控制条数）。复盘"这台设备刚才被改了什么"用它。

**完整性核验（慢链路实测教训）**：蓝牙 SPP 等慢链路上，翻页数据常在 More 标记到达前被截断——早期版本曾把 4365 字符的完整配置截成 686 字符就收尾（真机 MSR1000 实测，差 6 倍且肉眼难察觉）。核验备份时看**是否以 `return` + 提示符回归收尾**、行数与配置段数是否合理；可疑就重跑 `timdft_backup` 全量留存补齐，**不要把可疑备份当对照基准**。翻页机制与踩坑见 [references/backup-pagination.md](references/backup-pagination.md)。

纪律融入：

1. **改配置五步法的前置检查**：列清单确认前先看本设备是否已有可信备份；没有或可疑则先 `timdft_backup` 全量留存。
2. **误改恢复**：`timdft_audit` 定位改动 → `timdft_config_diff`（`session_id` + 默认首登基线）列出**全部**差异行与原值 → 按五步法逐段回刷 → 再跑一次 `timdft_config_diff` 确认零差异。差异清单就是恢复清单，不要凭记忆猜原来是什么。
3. 备份文件含设备真实配置（可能含 cipher 密文），留存本地，不外发。

## 拓扑绘图：原生 timdft_topology 工具组

串口作业到了要出图的环节（巡检报告配图、交付拓扑、组网示意图），直接用 TIMDFT 原生绘图工具，**不依赖 Node.js、不调用外部 CLI**：

1. **查图标库**：`timdft_drawio_library` 不带参数列全部库；传 `id="cisco19"`（默认优先）或 `id="huawei"` 查图标名。找不到对应图标才去其他库找替代。
2. **建图**：`timdft_topology` 传 mxGraphModel XML 与 `name`，工具会校验并落盘 `.drawio`，返回路径。
3. **改图**：`timdft_topology_edit`（ops 为 JSON 数组）；多页用 `timdft_topology_pages`（list/add/rename/delete）。
4. **交付**：`timdft_topology_png`（纯白底高清 PNG）+ `timdft_topology_pdf`，与 `.drawio` 合成三件套。
5. **实时预览**：`timdft_topology_preview` 起本地 HTTP 预览，返回 URL。

规则要点（完整版见内置 `tools/drawio/refs/绘图规则完整版.md`，勿凭记忆简化）：同层左→右、层间自上而下；实线业务/灰虚线备份/红虚线 HA/蓝虚线堆叠；每条链路双端标接口 `本端 ↔ 对端`，一条物理链路一条 edge，**用直线不用正交折线与曲线**；命名「角色-编号」；设备名/IP 用独立 text 标签节点渲染，确保标注可见可导出。cisco19 角色色：Internet `#dae8fc`、FW/DMZ `#f8cecc`、核心 `#d5e8d4`、接入 `#fff2cc`、服务器 `#e1d5e7`、PC/终端 `#f5f5f5`。

## 排障路径

| 症状 | 判定 | 处置 |
|---|---|---|
| `list_sessions` 里没有目标会话 | TIMDFT 重启后会话全丢，或连接未打开 | `list_connections` → `connect` 重新接入 |
| 打开串口报「Access denied」 | COM 口被其他程序占用（常见 MobaXterm/SecureCRT 的 Serial 会话开着） | 关掉对方的串口会话标签即可（终端程序本身不用退）。**软件占用与芯片卡死要分清** |
| 打开串口报「A device attached to the system is not functioning」 | USB 转串口适配器芯片/驱动层卡死 | 先定性：绕开应用用 PowerShell `[System.IO.Ports.SerialPort]` 开同口同波特率，同样报错即 OS/驱动层问题；再查 Win32_PnPEntity 与驱动版本。**进一步用 raw Win32 探针区分 `CreateFile` 与 `SetCommState`**——前者成功、后者失败即芯片/驱动层，不是本程序关闭时序。处置见下方 CH340 案例 |
| 命令发出无回显 | 回显晚到或设备挂起 | `uniterm_capture` 看屏 → `uniterm_collect_output` 补读 → 检查是否卡 More / Password |
| 输出只有半页 | 自动翻页未收全（慢链路） | `uniterm_collect_output` 继续等；仍不全则重跑，勿把半截当完整 |
| 回显 `Unrecognized command` / `Incomplete command` | 命令行被污染或语法错 | 看插入符位置判断是拼接残留还是语法问题；`control="enter"` 清行重来 |
| 回显 `% Ambiguous command` | 命令前缀不唯一 | 补全命令再发；脚本会据此停行 |
| 预期 COM 口消失 | 口根本没枚举到，≠占用 | 枚举现役口；只剩蓝牙虚拟口时按下方「预期串口消失」流程试探 |
| 备份戛然而止、无 `return` 收尾 | 慢链路翻页截断 | 重跑 `timdft_backup` 全量留存，勿直接改配置 |
| 探测无提示符，回显尾部有 `---- More ----` | 上一会话翻页被中断，设备仍挂在分页等待态 | `uniterm_send_key` 发 `q` 中断残留分页回提示符，再探测 |
| 命令回显只剩后半截（`<H3C>clock`） | 长输出后行缓冲残留啃掉命令前缀 | `control="enter"` 清行缓冲，重发原命令 |
| 脚本一直空跑、配置发不出去 | `dry_run` 未真正传 false | 确认调用里显式带了 `dry_run=false`；TIMDFT 已能纠正客户端把布尔字符串化的问题，若仍被 schema 拒绝说明版本过旧，需升级 |

### 预期串口消失：蓝牙 SPP 口可能是 console 通道（实测）

惯用的 USB 转串口口开不出来、枚举只剩"蓝牙链接上的标准串行"（BTHENUM 虚拟口）时，别急着断定设备没连——配对设备（随身 WiFi、蓝牙串口桥等）可能经蓝牙 SPP 口提供 console。三步定位：

1. **枚举定性**：系统级用 `Get-CimInstance Win32_PnPEntity | Where-Object { $_.Name -match 'COM\d+|CH340|PL2303|FTDI|USB.*Serial' }` 确认 USB 转串口芯片是否真不在。
2. **认口**：出站 SPP 口（hwid 绑定具体远端 MAC）通向配对设备，才是候选；入站通用口（远端 `000000000000`）一般不是。`Get-PnpDevice -Class Bluetooth` 可看配对设备名与 SPP 口绑定关系。
3. **试探**：在 TIMDFT 里对该出站口建串口连接（9600）后发空回车探提示符——回显出 `<H3C>` 类提示符即命中（实测：H3C 测试路由器 console 走蓝牙 SPP 口）。命中后照常作业。

### USB 转串口适配器卡死根因与治本（CH340 实测案例）

- **典型签名**：CH340（VID_1A86&PID_7523）+ WCH 驱动 `CH341SER_A64` 3.9.2024.9——设备管理器枚举正常（Status OK、ProblemCode 0）、系统事件日志无 USB 错误，但程序打开报「A device attached to the system is not functioning」（Win32 31）。克隆芯片配 3.9 新驱动是著名不兼容。
- **精确定位（勿停在「打开失败」）**：用 raw Win32 探针逐调用隔离，实测 **`CreateFile` 成功拿到有效句柄（重叠/非重叠均可），真正失败的是 `SetCommState`（err=203）**；`GetCommState` / `SetupComm` / `SetCommTimeouts` / `EscapeCommFunction` / `GetCommModemStatus` / `PurgeComm` 全部成功。故失败点是**驱动→芯片的线路参数控制传输**，不是句柄打开、不是软件占用、也不是终端程序的端口关闭时序。
- **间歇性且会劣化（更正旧口径）**：**不是「换波特率全失败」**——实测 9600 在 12 次扫描中成功 3 次失败 1 次，38400/57600 该轮失败，失败与波特率无关；连续重复测试可由间歇劣化为持续（末轮 38/38 全败）。重插 USB 可短暂恢复，但**换口重新枚举后仍可能立刻失败**（实测 COM4→COM5、InstanceId 变更、终端程序全关，首次 open 仍报 31）。所以「重插能好」**不能**作为软件根因的证据。
- **对照判据（最有力）**：换一块适配器跑同一套探针。实测 Prolific PL2303（VID_067B&PID_23A3，Dtech，驱动 5.2.12.0）`SetCommState` 9600 **38/38 成功**，两轮关闭终端程序后探测均 38/38 完好，**2/2 关闭→重启→不重插重连成功**；同一系统同一探针下 CH340 末轮 **0/38**。据此判定为适配器/驱动层，而非终端程序缺陷。
- **救急不治本**：设备管理器对该设备禁用→启用（或卸载后扫描检测硬件改动）能立刻恢复，但**重启/重插易复发**。
- **治本二选一**：换正品 FT232/CP210x/PL2303 线；或把 CH340 驱动降级到 3.4/3.5 老版本。
- **排查纪律**：串口 open 报 `Invalid serial port` 时**不要先怀疑终端程序的端口释放时序**。「关闭程序→下次打开失败→重插恢复」即使高度可重复，也可能是劣化硬件造成的**假相关**；定性必须靠**绕开被怀疑组件的独立探针**。另注意探针脚本要自包含——每次 shell 调用是新进程，`Add-Type` 定义的类型不跨调用保留，类型缺失时陈旧 `GetLastWin32Error` 会输出看似合理的**假错误码**，比无结果更危险。

### 串口彻底不可用时的 WEB 后备（华为 Eudemon 安全大脑）

占用冲突与芯片卡死叠加、串口短期救不回来时，防护版02设备可走 WEB 管理口巡检：电脑直连 GE0/0/0（192.168.0.1 同网段），浏览器自动化登录 `https://192.168.0.1:8443` + 页面内嵌 CLI 控制台跑 display 命令。关键实测点：自签证书需 `ignoreHTTPSErrors` 上下文；密码框是 `#hide_pwd`（可见）+ `#platcontent`（隐藏真域），JS 双域赋值同步；CLI 控制台在 `#CLI-tab` → `iframe#cliFrame`（console.html 直接访问 404，必须挂 iframe）；命令提交要直调终端自己的 `enterKeyFuc(cmd)` 函数（合成键盘事件被忽略、真实键盘 Enter 不触发提交），提交前先清行防残留字符拼接导致 Wrong parameter。

## 参考

- [references/timdft-tool-reference.md](references/timdft-tool-reference.md)：工具参数、默认值与调用注意
- [references/backup-pagination.md](references/backup-pagination.md)：自动翻页与备份完整性核验
- [references/huawei-vrp-config-recovery.md](references/huawei-vrp-config-recovery.md)：配置被破坏后的恢复打法