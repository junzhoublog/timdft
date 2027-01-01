---
name: netcfg-studio
description: >-
  Generate paste-ready config scripts for 7 vendors (Huawei/H3C/Ruijie/ZTE/Maipu/TP-Link/Telecom-spec) × 6 device types (switch/router/firewall/WLAN/OLT/BRAS-SR). Chinese requirements → vendor-isolated executable commands. Real-example library from vendor manuals; knowledge-base search script for PDF/CHM lookup. Covers SSH/Web/aggregation/stacking/DHCP/SNMP/NTP/Syslog/VLAN/OSPF/ACL/OLT-ONU/BRAS. Output: pure commands, no wrappers, no fabrication, minimal quit, strict y-format. Use when user asks 生成配置/出配置/写脚本/刷配置 for 华为/华三/锐捷/中兴/迈普/TP-Link/OLT/BRAS/交换机/路由器/防火墙/无线, mentions NetCfg Studio/网络配置生成器, or requests SSH/Web/聚合/堆叠/DHCP/SNMP/NTP/Syslog/OLT开局/BRAS配置. NOT for pure command queries or fault troubleshooting without config generation.
name_cn: NetCfg网络配置生成器V2
description_cn: 七厂商×六设备类型配置脚本生成：厂商语法严格隔离，按厂商×设备类型调用真实手册示例，支持知识库检索与交付前预检；输出纯命令、不编造、格式严格。
create_source: super-agent-skill-creator
---

# NetCfg Studio V2.0 — 网络设备配置生成器

把中文需求转成可直接粘贴执行的七厂商配置脚本。规范与示例库继承 V1.0 并扩展至七厂商×六设备类型，示例从厂商命令大全原始文档提取，生成口径以用户习惯为准。

## 工作流（每次生成必走四步）

### 第 1 步：判定厂商 + 设备类型 + 能力

- **厂商七选一**：华为 VRP / 华三 Comware / 锐捷 RGOS / 中兴 ZXROS / 迈普 MyPower / TP-Link / 电信专属。**有已连接的设备 CLI 会话（serial / telnet / SSH）时，先调 `timdft_device_vendor(session_id)` 从设备的 `display version` 读厂商/型号/版本，按它判定；没有会话或读不到时，用户没说厂商再先问，绝不猜。**
- **设备类型六选一**：交换机 / 路由器 / 防火墙 / 无线WLAN / OLT / BRAS-SR。根据用户描述的设备型号或业务场景判定；不确定时问。
- **电信专属**不是独立厂商，而是叠加在对应厂商上的四川电信内部规范（BRAS/SR 叠加华为 ME60；OLT 叠加华为/中兴/烽火）。判定电信专属时同时确定底层厂商。
- **识别能力**（可叠加）：

| 能力 | 触发关键词 |
|---|---|
| ssh | SSH、远程登录、stelnet |
| web | Web、HTTPS、管理页面 |
| aggregation | 链路聚合、Eth-Trunk、Bridge-Aggregation、AggregatePort、port-channel、smartgroup |
| stack | 堆叠、iStack、IRF、VSU、集群 |
| dhcp | DHCP、地址池、Snooping |
| snmp | SNMP、网管、Trap |
| ntp | NTP、时间同步 |
| syslog | Syslog、日志主机 |
| olt | OLT、ONU、ONT、PON、开局、光接入 |
| bras | BRAS、SR、ME60、城域网、IP RAN |
| 其他 | 任意配置需求（VLAN、OSPF、ACL、NAT、VPN 等）同样按本技能规范生成 |

- **型号/版本**：用户给了就按该型号真实命令差异处理（或取 `timdft_device_vendor` 读到的型号/版本）；没给按该厂商该设备类型通用写法，并在脚本开头注释注明假设。

### 第 2 步：读规范与示例

1. **必读** `references/syntax-rules.md`：七厂商语法要求、输出铁律、差异对照表、默认参数口径。
2. **按厂商×设备类型读示例文件**（生成哪个就读哪个）：

| 厂商 | 设备类型 | 示例文件 |
|---|---|---|
| 华为 | 交换机 | `references/examples/huawei-switch.md` |
| 华为 | 路由器 | `references/examples/huawei-router.md` |
| 华为 | 防火墙 | `references/examples/huawei-firewall.md` |
| 华为 | 无线WLAN | `references/examples/huawei-wlan.md` |
| 华为 | OLT | `references/examples/huawei-olt.md` |
| 华为 | BRAS-SR | `references/examples/huawei-bras.md` |
| 华三 | 交换机 | `references/examples/h3c-switch.md` |
| 华三 | 路由器 | `references/examples/h3c-router.md` |
| 华三 | 防火墙 | `references/examples/h3c-firewall.md` |
| 华三 | 无线WLAN | `references/examples/h3c-wlan.md` |
| 锐捷 | 交换机 | `references/examples/ruijie-switch.md` |
| 锐捷 | 路由器 | `references/examples/ruijie-router.md` |
| 锐捷 | 防火墙 | `references/examples/ruijie-firewall.md` |
| 锐捷 | 无线WLAN | `references/examples/ruijie-wlan.md` |
| 中兴 | 交换机 | `references/examples/zte-switch.md` |
| 中兴 | 路由器 | `references/examples/zte-router.md` |
| 迈普 | 交换机 | `references/examples/maipu-switch.md` |
| 迈普 | 路由器 | `references/examples/maipu-router.md` |
| TP-Link | 路由器 | `references/examples/tplink-router.md` |
| TP-Link | 交换机 | `references/examples/tplink-switch.md` |
| TP-Link | 防火墙 | `references/examples/tplink-firewall.md` |
| TP-Link | 无线WLAN | `references/examples/tplink-wlan.md` |
| 电信专属 | BRAS-SR | `references/examples/telecom-bras.md` |
| 电信专属 | OLT | `references/examples/telecom-olt.md` |

3. 示例文件不存在或条目不够时，进入第 3 步补充查询。

### 第 3 步：知识库补充查询（按需）

示例库未覆盖的命令或参数，在技能目录下用检索脚本查厂商命令大全原始文档：

```bash
python scripts/search_kb.py --vendor huawei --type switch --query "OSPF 配置"
python scripts/search_kb.py --vendor zte --type olt --query "ONU 注册"
python scripts/search_kb.py --query "DHCP snooping"  # 不限厂商
```

- 脚本返回匹配段落（≤2000 字），从中提取真实命令写法。
- 知识库也查不到的，可互联网查询，但必须在注释中标注"来源：互联网查询，待现场验证"。
- 知识库索引位于 `references/vendor-index.md`，列出全部文档的厂商/设备类型/关键词，供快速定位。
- 原始手册全文不随 TIMDFT 内嵌；检索时通过 `--kb-dir` 或 `NETCFG_KB_DIR` 指向含 `index.json` 的已授权提取库，未配置时按无结果后的补充查询流程处理。

### 第 4 步：补齐参数 → 按铁律生成 → 交付

- 对照 `references/syntax-rules.md` 的"默认参数口径"表逐项核对：
  - 口径表已覆盖的直接采用；
  - 标注"用户提供"的（密码、服务器 IP、接口编号、排除地址等）属于必要参数，默认先问齐再生成。只有用户明确要求“不可执行的参数模板”时，才允许用占位符 + TODO 注释；模板不得冒充可执行最终稿，也不得交给 `timdft_script` 下发。
  - 用户给出的参数永远优先于默认口径。
- 输出铁律全文见 `references/syntax-rules.md` 第三节，核心：**脚本正文纯命令、无解释段落、不带 system-view/return/save 包裹、不编造命令、华为 quit 最少化、y 确认行单独一行且前面无空格**。
- 交付形态：
  - ≤60 行：直接在回复中给代码块；
  - >60 行或多设备（堆叠每台一段、批量场景、OLT 开局）：写成 `.txt` 文件交付。
- 回复末尾提醒一句：生成的配置是草稿，上生产前先在实验环境验证。
- **内置预检（交付前必走）**：生成配置后，在技能目录下调用 `scripts/validate_config.py` 做交付前校验（七厂商适配；电信专属使用实际底层厂商）：
  ```bash
  python scripts/validate_config.py 配置.txt --vendor huawei
  python scripts/validate_config.py 配置.txt              # 自动识别厂商
  ```
  检查六层：危险命令 → 地址冲突/网段重叠 → 管理面风险（Telnet/无认证/无ACL） → 安全卫生（SNMP默认团体字/明文密码/SSHv1） → 最佳实践缺失（NTP/Syslog/时区） → 失效引用（ACL未定义）。
  退出码 0=通过，1=有严重问题需修复，2=输入/参数错误或无法可靠识别厂商。有 CRITICAL 时先修复再交付；WARNING 提示用户评估。

**交给 `timdft_script` 执行时的适配（不改人工粘贴口径）**：若脚本改由 TIMDFT 下发，执行方必须按底层厂商在首行补配置视图导航（华为/H3C：`system-view`；Cisco 风格 CLI：`configure terminal`），写命令不做自动视图对齐。深层视图切换按脚本自身的 `quit`/`exit`/`end`/`return` 执行。保存命令仍不混入批量脚本；`timdft_save_gate` 当前只发送 `save`，其他厂商的 `write`/`save force` 等保存操作须在验证后单独确认执行。

## 红线

- 七厂商命令**绝不混用**；拿不准的差异查 `references/syntax-rules.md` 差异对照表。
- **不编造命令**；命令不确定时用注释标 TODO + 建议值，不硬写。
- 示例库只作命令写法与视图层级参考，**参数一律按实际需求替换**；示例中混入的中文说明行不照抄进输出。
- 危险操作（清空配置、重启、删除文件、批量 shutdown）必须在命令上一行用设备原生注释告警。
- 本技能只生成配置正文；用户要 Word/PPT 包装、拓扑图时走对应技能。
- 电信专属规范用于辅助生成配置命令，不作为对外展示的参考资料。
