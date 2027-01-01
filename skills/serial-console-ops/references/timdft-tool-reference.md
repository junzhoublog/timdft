# TIMDFT 设备操作工具速查

> 全部工具由 TIMDFT 自身提供（MCP 服务，默认回环监听）。**不存在外部桥接程序**：AITS 的 `aits_serial.exe` / `aits_ai.exe` / TCP 7566 / `aits_serial_*` 工具已整体退役，不要调用。

## 会话与连接

| 工具 | 关键参数 | 说明 |
|---|---|---|
| `list_connections` | — | 列已保存连接（SSH/本地/WSL/telnet/mosh/串口/TCP），不返回凭据 |
| `list_sessions` | — | 列活动会话，取 `id` 作为后续 `session_id` |
| `connect` | `connection_id`；无保存配置时 `type=local\|wsl` + `shell_path` | 打开可见终端，返回 session_id；**等 `list_sessions` 出现 connected 再执行命令** |

**会话易失**：TIMDFT 重启后所有会话丢失，必须重新 `connect`。会话 id 也会变化，每次操作前重新 `list_sessions`，不要缓存旧 id。

## 终端读写（任何已连接终端通用）

| 工具 | 关键参数与默认值 | 说明 |
|---|---|---|
| `uniterm_capture` | `tail_lines` 默认 200 | **只读**抓当前屏幕，已解析重绘、无转义序列。发按键前必须先用它看到提示符 |
| `uniterm_send_key` | `input` 文本 / `control=ctrl_c\|ctrl_d\|enter`；`send_enter` 默认 true | 往活终端打字。**只在 capture 看到提示符后才发，绝不盲打** |
| `uniterm_collect_output` | `timeout_ms` 默认 30000；`head_lines` 100 / `tail_lines` 300 | 不发命令，只等后续输出；等完成或超时，不以静默判完成 |
| `timdft_exec` | `timeout_ms` 默认 60000；`head_lines` 50 / `tail_lines` 300 | shell 会话跑命令并等 **退出码**。**netdev 会话（串口/telnet 等无登录 shell）走厂商执行器**：提示符 + 静默窗口完成判定、自动翻页、解析被拒后换视图重试、按风险闸门审批——**设备单条查询可直接用它**；交互应答未定时改用 `uniterm_capture` + `uniterm_send_key` |
| `uniterm_exec_result` | `job_id`；`offset` 默认 0；`max_bytes` 默认/上限 65536 | 取 job 输出，支持分页续读 |
| `uniterm_interrupt` | `job_id`；`signal` 默认 SIGINT | 停止仍在跑的 job（命令本身可能还需 `ctrl_c`） |

设备侧单条查询：`timdft_exec`（netdev 会话直接拿回显）；或 `uniterm_capture` 看提示符 → `uniterm_send_key` 发命令 → `uniterm_capture` / `uniterm_collect_output` 收回显。

## 装维纪律工具

| 工具 | 关键参数与默认值 | 说明 |
|---|---|---|
| `timdft_script` | `session_id`、`script`；`dry_run` **默认 true**；`validation_id`（先 `timdft_netcfg_validate` 获得）；执行再加 `change_id`、`approval_id` | NetCfg 风格脚本。dry_run 只出执行计划（行号/命令/风险分级/danger/摘出的 save 行），不写字节；带 `validation_id` 时获批并返回 `change_id` / `approval_id`（**不弹计划审批窗**）。**`dry_run=false` 必须三 ID 齐带**且脚本 hash 与校验内容一致；执行时每条命令按 4 档命令审批策略逐条过闸门，命中厂商报错即停 |
| `timdft_save_gate` | `session_id`；有未完成 change 时必带 `change_id` | 独立保存闸门：自动判视图（配置视图先 `return`）、驱动整段 Y/N 对话、**只在看到成功回显且提示符回归时报 ok**。带 change 时须先 `config_diff(change_id)` 完成回读复核，saved 后不可重放 |
| `timdft_backup` | `session_id` | 备份运行配置到备份目录，返回路径与字节数。串口/telnet 首次执行命令且无备份时也会自动备份 |
| `timdft_config_diff` | `session_id`；`change_id`（变更后实时回读复核）；`left_file` / `right_file` / `left_text` / `right_text`；`use_backup` 默认 `first`；`read_command` 默认 `display current-configuration`；`section`；`keep_volatile` 默认 false | **全量配置比对**（只读）。只传 `session_id` = 首登备份 vs 当前运行配置，答「自首登以来改了什么」。返回每条差异的所属配置段、原始行号与中文结论 |
| `timdft_audit` | `lines` 默认 50 | 读当日 `operations-YYYYMMDD.log` 尾部 |
| `timdft_change_cancel` | `change_id` 必填；`session_id` 可选 | 放弃不再继续的 change（planned / approved / failed / stale）：释放设备互斥、允许新 dry_run 与直接 save。已执行（executed / diff_reviewed / saved）的 change 不可取消，仍需 config_diff 复核后保存 |

脚本格式：`#` / `!` 开头为注释/告警行不下发；空行跳过；单独一行 `y` 为确认行原样发送；save 行被摘出交闸门，**永不在脚本内执行**。

**视图导航必须写进脚本**：程序只在设备**解析拒绝**后换视图重试一次（读/写命令均可能；**危险命令与已被接受后执行失败的命令不重试**，避免重复改状态），不会预先对齐视图。因此配置脚本**首行必须显式带 `system-view`**，深层视图切换靠脚本自身的 `quit`（退一级）/ `return`（退到用户视图）。例外：`save` / `reboot` / `reload` 由程序事前对齐到用户视图并内联应答 Y/N，无需脚本带导航。注意：写命令在错误视图被解析拒绝后，会在其所属视图里真正执行，「发错视图就等于安全失败」并不成立。

### timdft_config_diff 用法要点

- **两侧各自独立解析**：右侧（当前态）优先 `right_text` / `right_file`，都没给就用 `session_id` 实时回读；左侧（基线）优先 `left_text` / `left_file`，都没给就取该设备备份，`use_backup=first`（最旧 = 首登基线，默认）或 `latest`（最新）。同一侧给两个来源会报 ambiguous。
- **回读命令必须只读**：`read_command` 经风险分级校验，非只读一律拒绝。Cisco / 锐捷传 `show running-config`。回读走与备份同一套 job 引擎，**分页原生处理**；未完成或空回显一律拒绝比对（不把半截配置当完整态）。
- **只读，不回滚**：本工具不发任何写命令、**不生成恢复脚本**。恢复是一次独立的、需确认的五步法变更。
- **易变行默认剔除并报告**：版本横幅、`!Last configuration was updated/saved at …`、`Current configuration : N bytes`、`Building configuration…` 等采集时点标记不计作差异（否则每次比对都假报），剔除清单在 `ignored` 里列出。要看它们传 `keep_volatile=true`。
- **分段无厂商词典**：按分隔符（`#` / 裸 `!`）与「缩进回退到块头缩进」切块，Comware / VRP / IOS 通用。`section` 大小写不敏感，精确匹配优先，否则按「块名 + 空格」前缀匹配——`0/0/1` 绝不会误中 `0/0/10`。传了不存在的块名会报错并列出真实存在的块。
- **差异配对**：同段内首词相同、文本不同的删除+新增会合并为一条 changed（改值），而不是报成一删一增。
- **超大配置**：行级 LCS 有规模上限，超限报错并提示用 `section` 收窄到单块比对。
- **change_id 复核路径**：执行后先 `timdft_config_diff(change_id=…)` 把 change 推进到 diff_reviewed，再 `timdft_save_gate(change_id=…)`；approved（未执行）或 executed（未复核）阶段直接 save 会被拒，saved 后不可再 diff / save。
- **典型调用**：改完配置验证 `timdft_config_diff(session_id=…)`；回退前找原值同上；两份备份对比 `left_file` + `right_file`（不需会话）。

## 知识库（内嵌，无需 Python）

| 工具 | 关键参数与默认值 | 说明 |
|---|---|---|
| `timdft_kb_search` | `query`（空格分词）；`mode` 默认 and；`chapter`；`limit` 默认 5 | 主库检索，返回子节 ID + 片段 |
| `timdft_kb_show` | `section_id`（`13-05` 或整章 `13`） | 读子节/整章全文，含附件引用 |
| `timdft_kb_query` | `query`（**单关键词效果最好**）；`limit` 默认 5 | 主库 + 附件全文 + 图片语义三库一次查全 |
| `timdft_kb_docs` | `query`；`limit` 默认 5 | 107 个文本附件全文检索（共 111 条目，4 个 shell 类仅索引） |
| `timdft_kb_images` | `query`（描述关键词）；`limit` 默认 5 | 844 条图片语义描述检索（主库 379 + 附件 465；内嵌图 285 + 整页渲染 94） |

## 拓扑绘图（原生，无需 Node.js）

| 工具 | 关键参数 | 说明 |
|---|---|---|
| `timdft_drawio_library` | `id`（如 `cisco19` / `huawei`）；省略则列全部库 | 查图标风格名，建图前必查 |
| `timdft_topology` | `xml`（mxGraphModel）、`name` | 校验并落盘 `.drawio`，返回路径 |
| `timdft_topology_edit` | `file`、`ops`（JSON 数组）、`page` | 增/改/删单元格 |
| `timdft_topology_pages` | `action=list\|add\|rename\|delete`、`file`、`name`、`page`、`xml` | 多页管理 |
| `timdft_topology_png` | `file` | 纯白底高清 PNG |
| `timdft_topology_pdf` | `file` | 本地 PDF |
| `timdft_topology_preview` | `file`；`port` 默认 6010 | 起本地 HTTP 实时预览，返回 URL |

## 技能与文件

| 工具 | 说明 |
|---|---|
| `timdft_skill_list` | 列内置与用户技能（名称/描述/是否内置/参考与脚本数） |
| `timdft_skill_read` | 读技能内文件，默认 `SKILL.md`，可传 `references/…` 路径 |
| `upload_file` / `download_file` | 经连接的文件传输协议（SFTP/SCP）传文件，需用户批准 |
| `list_remote_dir` | 列远端目录（上限 500 条） |

## 调用注意

- **参数类型**：部分 MCP 客户端会把布尔与整数序列化成字符串（`"true"` / `"50"`）。TIMDFT 已在校验前按工具声明的 schema 自动归位，因此 `dry_run=false`、`lines=50` 这类调用可正常表达。若仍收到 `validating /properties/...: type: ... has type "string"` 报错，说明 TIMDFT 版本过旧，需升级——**不要靠省略参数绕过**：`dry_run` 省略即默认 true，脚本永远只空跑，配置一行都发不出去。
- **非关键参数不确定时优先省略用默认值**，不要猜测取值；但 `dry_run` 例外——要真执行就必须显式传 `false`，省略等于只空跑。
- 危险命令（`reboot` / `reset saved-configuration` / `delete` / `format`）必须先取得用户单独确认。
- 保存永远单独走 `timdft_save_gate`，且需用户确认；改完不保存掉电即丢，必须主动提醒。
- **回退不等于复原**：`undo <key>` 删的是当前值而非「本次新增的值」，原值存在时会连原有配置一起删掉。回退前先用 `timdft_config_diff` 取原值，原值存在就**显式写回原值**；回退后再跑一次全量比对，以零差异为复原判据。