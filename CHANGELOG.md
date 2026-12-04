# TIMDFT 更新日志

基于 uniTerm（Apache-2.0）fork 改造的电信装维智能交付与故障处理终端。

## v1.5.6（2026-12-04）

现场使用视角专项：配置下发阻断、技能更新触达、技能工具链过时。

- **MCP 参数被字符串化导致配置完全下发不了（阻断级）**：部分 MCP 客户端
  把布尔与整数一律序列化成 JSON 字符串（`"true"` / `"50"`），SDK 在工具
  处理器之前按 schema 校验，直接拒绝：
  `validating /properties/dry_run: type: true has type "string", want boolean`。
  对 `timdft_script` 是致命而非表象——`dry_run` 默认 true，唯一能真正执行的
  方式是传 false，而客户端永远表达不出来，**五步法第 3 步「逐行执行」整条
  不可达**。现新增接收中间件，在校验前按各工具自己推断出的 input schema
  把字符串归位为布尔/整数/浮点（含 anyOf 可空、嵌套对象与数组递归），
  由 schema 驱动而非参数名词典，覆盖全部 18 个工具及后续新增工具；
  已满足 schema 的值一律不改写，真字符串字段不受影响
- **内嵌技能更新永远触达不了已安装副本**：`installBuiltinSkills` 只在目录
  不存在时安装，已装即跳过。后果是技能内容在新版里改好了，老用户仍永远
  读旧副本——**内容修复对现场完全失效**。现改为按内容哈希清单
  （`.system/.seed-manifest.json`）判定：清单与磁盘一致 = 未经用户改动的
  厂商副本，安全更新；不一致 = 用户编辑，保留不动；无清单记录的历史安装
  先备份到 `skills/.seed-backup/<名>-<时间戳>/` 再更新。备份目录点前缀，
  不会被技能扫描误收
- **serial-console-ops 技能整篇指向已退役的 AITS 工具链**：`aits_serial_*` /
  `aits_kb_*` / `aits_audit` / `aits_ai.exe` / TCP 7566 / `kb.py` 三级降级 /
  依赖 Node.js 的 `tools/drawio/cli.mjs` 在 TIMDFT 中均不存在，AI 照做即
  走错路。现工具层全部改写为 TIMDFT 原生工具，并新增「已由程序原生实现、
  不要手工重复」一节（自动翻页、首登备份、只读命令视图重试、保存多段交互、
  报错即停、写命令缩写防护），删除与内置自动化冲突的手工步骤；五步法、华为
  VRP 实操要点、蓝牙 SPP 认口、CH340 驱动案例、WEB 后备等厂商通用知识
  全部保留。新增 `references/timdft-tool-reference.md`（工具参数与默认值）
  与 `references/backup-pagination.md`（原生翻页机制与备份完整性核验）
- **知识库技能未指向原生工具**：与「内嵌为源、MCP 读取优先内嵌」的设计
  相悖。现在开头明确 TIMDFT 中优先用 `timdft_kb_*` 五工具，CLI 降为独立
  部署与脚本自动化的兜底，并给出命令对照表
- **文档口径纠错：写命令并不自动对齐视图（真机实测）**：`execNetdevCommand`
  只对**只读**命令做「被拒后换视图重试一次」，写命令一律不重试——这是刻意
  的防重复执行保护（厂商报错匹配一旦误判，`undo` 会被发两遍）。但 README、
  蓝图 v1.2.3 记录与新写的技能都表述成「全命令视图自动对齐、脚本不必自带
  system-view」，照做即撞墙：真机从 `<H3C>` 用户视图发
  `interface GigabitEthernet0/0/1` 得到 `% Unrecognized command`，工具报
  `rejected (write-level, not auto-retried)`，剩余行不再执行。现统一更正为
  准确口径，并在 serial-console-ops 新增「写命令必须自带视图导航」一节、
  在 netcfg-studio 补「交给 timdft_script 执行时首行补 system-view」的适配
  说明（**生成口径不变**，仍按用户铁律不带包裹）。`view.go` 报错文案由
  「or use timdft_script」（脚本行同样不重试，提示有歧义）改为「prepend the
  view navigation (e.g. system-view) to the script and resend」，头部注释
  补上「仅只读命令重试」限定。**执行行为零改动**

新增 4 组参数归位测试（含端到端证明中间件早于校验生效）+ 6 组种子更新
测试（新装/幂等/厂商更新触达/保留用户编辑/历史安装备份/备份不被误扫）。
全量测试通过，仅剩 3 项本机未装 WSL 导致的环境依赖失败，与改动前基线一致。

验证：`timdft_audit` 传 `lines=5` 精确返回 5 行（整数归位）；`timdft_script`
传 `dry_run=true` 正常出计划（exec 2 / save 1，save 正确摘出）；传
`dry_run=false` **不再被 schema 拒绝**，进入执行分支并尝试下发（dummy
会话报 session not found，属预期）——修复前此处必为 validating 错误。
种子更新真机确认：清单已建、两个历史副本已备份、`skill_read` 通过 MCP
读到的已是新内容与新参考文件。

真机字节下发已验证（H3C Comware，COM4@9600，用户重插 USB 后适配器恢复）：
`display clock` 经 `dry_run=false` 实际执行并取回回显；配置脚本首行带
`system-view` 时三行全部成功，视图依次 `<H3C>` → `[H3C]` →
`[H3C-GigabitEthernet0/0/1]`，回读确认 `description TIMDFT-VERIFY` 落地；
随后 `undo description` + `return` + 回读确认该行消失、其余配置原样，
**全程未 save**，设备已复原。同一脚本不带 `system-view` 时按预期被拒且
不重试，据此更正了上述文档口径。

上述链路在**更正后重新构建的 v1.5.6 二进制上复跑一遍**（H3C MSR1000，
Comware 9.1.041 R9119P12，`display version` 验明正身）：只读执行、无导航
写命令被拒、带 `system-view` 三行成功、回读落地、`undo description` 回退
后配置与基准逐行一致，全程未 save。新报错文案已在线确认：
`rejected (write-level, not auto-retried to avoid double execution);
prepend the view navigation (e.g. system-view) to the script and resend`。
种子更新二次确认：`netcfg-studio` 走「清单==磁盘」的安全更新路径，落盘副本
与源码 SHA256 逐字节一致，新增的执行侧适配说明已可经 `skill_read` 读到。

## v1.5.5（2026-12-04）

设备操作正确性专项审计（视图判定 / 报错识别 / 提示符 / 风险词典）：

- **写命令缩写绕过分级（安全）**：`int g0/0/1`、`shut`、`un shutdown` 等唯一前缀
  缩写此前被判为只读，既跳过确认，又落进自动视图爬升重试路径——等于写命令
  被执行两次。现为 write 动词补上与 danger 同款的缩写防护（宁可多确认）
- **tab 分隔命令漏判（安全）**：动词/短语匹配只按空格切分，脚本行
  `interface\tGigabitEthernet0/0/1`、`reset\tsaved-configuration` 的 head 带着
  tab，匹配不到任何动词，配置/破坏性命令被判只读。现统一归一化空白
- **文件系统操作漏判**：`copy` / `move` / `rename` / `mkdir` / `rmdir` 修改设备
  存储却被判只读，现归入 write（`more` 仍为只读，未误伤）
- **华为未提交态提示符不识别**：两阶段提交的 `[*Device]`（已改未提交）不在
  提示符模式内，导致每条命令都失去完成信号、跑满硬超时；且 `*` 未剥离使
  视图被误判为深层视图。现模式接受 `*`/`~`，视图判定两者都归系统视图
- **Cisco/Ruijie/ZTE 视图误判 + 爬升词错误**：`R1(config)#` 此前判为用户视图，
  且爬升一律发华为的 `system-view`/`return`（在这些设备上无效）。现
  `(config)` 判系统视图、`(config-*)` 判深层视图，并按提示符风格选择
  `configure terminal`/`end`
- **厂商报错漏判**：H3C/Cisco 的 `% Ambiguous command` / `% Unknown command`
  此前不匹配（旧条目要求 `error:` 前缀），命令被拒却看起来正常，脚本继续
  往下执行。现补 `ambiguous command` / `unknown command` / `too many parameters`
- **save/reboot/reload 前导空白**：`commandHead` 只按空格切首词，`  save` 或
  `save\tflash:/x.cfg` 取不到 head，错过预对齐交互路径而挂在 Y/N 提示上。
  现按空白分词

新增 5 组回归测试；`go vet ./backend/...` 通过；backend 全域测试通过
（仅剩 3 项本机未装 WSL 导致的环境依赖失败，与改动前基线一致）。

真机复验（COM4，H3C Comware 9.1.041）：dry_run 分级 11 行全对——缩写
`int`/`shut`/`un` 判 write，tab 分隔的 `reset\tsaved-configuration` 与
`reboot\tfast` 判 danger，`more`/`display version` 仍只读无误伤；只读歧义
前缀 `di` 触发设备 `% Ambiguous command found at '^' position.`，被正确识别
并如实报错（修复前会当成成功），爬升重试后诚实失败。分页修复无回归：
备份仍为 4035 字节 / 208 行、页脚残留 0。

真机复验（COM4，H3C Comware 9.1.041）：dry_run 分级 11 行全对——缩写
`int`/`shut`/`un` 判 write，tab 分隔的 `reset\tsaved-configuration` 与
`reboot\tfast` 判 danger，`more`/`display version` 仍只读无误伤；只读歧义
前缀 `di` 触发设备 `% Ambiguous command found at '^' position.`，被正确识别
并如实报错（修复前会当成成功），爬升重试后诚实失败。分页修复无回归：
备份仍为 4035 字节 / 208 行、页脚残留 0。

## v1.5.4（2026-12-04）

程序架构审计修复（逻辑 / 并发 / 资源类，非安全审计）：

- **设备分页翻页失效（真机暴露，影响所有长输出采集）**：`display
  current-configuration` 等长命令在 `---- More ----` 处卡死直至硬超时，
  `timdft_backup` 必然失败。三处根因一并修复：
  ① 页脚检测原先对**原始字节**做字面匹配，而 Comware 用反显高亮 More
  （线上字节为 `---- \x1b[7mMore\x1b[0m ----`，渲染后才是 `---- More ----`），
  匹配永不命中；现剥离 ANSI 后再匹配
  ② 9600 波特率下 14 字节页脚会跨多次串口读分片到达，逐 chunk 匹配同样
  永不命中；现保留 512 字节滚动窗口跨读匹配（同时容忍被截断的转义序列）
  ③ 被限流推迟的页脚原先永不补发——设备在等按键不会再有数据到达，检测
  路径无从重试；现由 watcher 定时器补发，并在命中后消费页脚避免重复空格
  ④ 真机复验发现页脚被当作普通行落盘（每 25 行一条 `---- More ----`），
  污染备份文件使其无法直接 diff/回灌；现在输出落盘点按整行相等剥离页脚
  （仅净化采集文本，屏幕显示不变；正文中提到 More 的配置行不受影响）
- 风险分级：`reset` 族命令不再漏判为只读（reset bgp/ospf/arp 等归入 write）；
  唯一前缀缩写防护（`reset sav` = reset saved-configuration、`reb` = reboot、
  `fo` = format 均正确判 danger），杜绝缩写绕过危险命令拦截
- 脚本引擎：`startup saved-configuration` 不再被误剥离为 save 行（save 闸门
  只发 save，被剥离的 startup 行会静默不执行）；现作为 write 级命令正常执行
- 后台结果缓存：同步完成的结果增加主动 TTL 清理（旧版仅在轮询时懒过期，
  从不轮询的条目永久堆积导致内存无限增长）
- 输出缓冲：后台命令改为与前台一致的稳定前缀策略（旧版滚动尾部算法在容量
  边界会整块清空缓冲，且使已返回的字节偏移失效）；轮询返回原始字节，截断
  标记不再污染 next_offset；同步结果缓存原始捕获，后续分页可读取全部输出
- draw.io 预览：同端口替换串行化（消除并发启动产生失控 node 进程的竞态）；
  进程退出由 reaper 回收（不再泄漏僵尸/句柄）；MCP 停止时清理全部预览；
  启动后探测端口实际监听，端口占用/瞬时崩溃返回错误而非死 URL
- draw.io 临时文件：create/edit/pages 改用唯一临时名（旧版固定名在并发操作
  同一文件时互相覆盖输入、误删对方正在使用的文件）
- 前台收集：Collect 不再返回已完成的 job（其 watcher 已退出、tap 已注销，
  复用会漏掉所有新终端输出）；改为新建观察器，旧结果仍可按 ID 轮询
- 打包脚本：修复 PS 5.1 下原生 exe（wails3/upx/makensis）stderr 触发
  NativeCommandError 的问题（Continue + 显式退出码检查）

真机验证（COM4 H3C Comware 9.1.041）：`timdft_backup` 采集 4035 字节 / 208 行
完整配置，以 `return` + 提示符收尾，页脚残留 0；与修复前逐行比对内容一致
（仅剥离 8 条页脚，配置零误伤）。修复前同一操作必然 `state=timeout`。
新增 7 组回归测试；全量测试仅剩 3 项本机未装 WSL 导致的环境依赖失败。

## v1.3.11（2026-12-02）

- 主题：电信红主题补全至顶栏快速切换与侧栏个性化面板（三处入口统一五项）

## v1.3.10（2026-12-02）

- 关于页：仅保留用户手册（GitHub README）与 GitHub 链接；更新源钉死 GitHub
- README 全面重写：交付能力 / 故障处理 / 内嵌知识库 / 真机验证记录

## v1.3.9（2026-12-02）

- 关于页链接改指向 GitHub 仓库，删除 Gitee；更新源去 Gitee 镜像选项

## v1.3.8（2026-12-02）

- 主题：默认改为跟随系统；新增电信红（Telecom Red）品牌主题

## v1.3.7（2026-12-02）

- 导航名恢复为 TIMDFT MCP

## v1.3.6（2026-12-02）

- 接入弹窗客户端标签单行横向滚动（修复 9 标签折行导致的选中态错位）

## v1.3.5（2026-12-02）

- 全新品牌图标：玻璃质感 "T" 字母 + 终端提示符 + 电信蓝渐变（修复上游构建链跳过图标再生成的问题）

## v1.3.3 ~ v1.3.4（2026-12-02）

- 知识库磁盘层：内嵌基线首用释放到数据目录、磁盘版优先（为免重编译更新铺路）
- 一键更新脚本 update_kb.ps1：母本变更检测 → 拷贝 → 版本自增 → 重编译
- 每周一 10:30 自动重编译定时任务（衔接 9:00 语雀增量更新）
- 技能文件读取修复 .system 系统技能路径解析

## v1.3.2（2026-12-02）

- 三个装维技能内置（netcfg-studio / serial-console-ops / survey-delivery-fault-kb），首启自动装进 skills/.system/
- 新增 timdft_skill_list / timdft_skill_read MCP 工具（外部 Agent 按需调阅技能细则）

## v1.3.0 ~ v1.3.1（2026-12-02）

- 知识库内嵌：274 页主库 + 83 附件手册全文 + 375 图片语义 + 同义词表（embed 进二进制）
- 知识库五工具：timdft_kb_search / kb_show / kb_query / kb_docs / kb_images
- 生成令牌弹窗新增 TeleAgent 客户端标签（第一个，默认选中）

## v1.2.6（2026-12-02）

- save 闸门 Y/N 竞态修复：设备确认提问在命令执行中毫秒级应答（此前等命令完成才发 y，被设备超时默认为 N）

## v1.2.3 ~ v1.2.5（2026-12-02）

- 全命令视图对齐（view.go）：下发前识别用户/系统/深层视图，自动 return/system-view 对齐；深层视图探测-攀升策略（字典无关，任何命令自适应）
  - **口径更正见 v1.5.6**：当时表述不准确。实际只对**只读**命令做被拒后重试，写命令一律不自动重试，配置脚本须首行自带 `system-view`

## v1.2.0 ~ v1.2.2（2026-12-02）

- 纪律引擎（M2）：timdft_script 脚本执行（dry_run 默认 / 逐行回显核对 / 报错即停 / save 拆出）、timdft_backup 首登自动备份、timdft_audit 按日中文审计、timdft_save_gate save 闸门
- 审计日志 O_APPEND 修复（并发写入不再互相覆盖）

## v1.1.0 ~ v1.1.1（2026-12-02）

- 网络设备模式（M1）：华为/H3C/锐捷提示符识别、静默+提示符完成判定（不再向设备追加 __UT_ 回执）、---- More ---- 自动翻页、网络设备命令风险分级（reboot/reset saved-configuration 等 danger 拦截）、SSH→厂商 CLI 扩展
- 真机验证：华为 Eudemon1000E-C1（COM4）全链路通过

## v1.0.0（2026-12-01）

- 首个版本：基于 uniTerm v2.0 fork 完成品牌改造（TIMDFT / com.teleagent.timdft module）、语言裁剪（简中+英文）、Apache-2.0 合规（NOTICE/THIRD_PARTY_NOTICES）、首次 wails3 构建成功

---

以下为上游 uniTerm 变更日志（v2.0.1 及更早，历史存档不再随本仓库维护，详见 https://github.com/ys-ll/uniterm/blob/main/CHANGELOG.md ）。
