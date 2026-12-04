---
name: netcfg-studio
description: "Generate paste-ready network device configuration scripts for Huawei VRP / H3C Comware / Ruijie RGOS switches, routers, and OLT (NetCfg Studio standards). Converts Chinese requirements into strictly vendor-isolated executable command sequences, with a real-example library as syntax reference covering SSH, Web/HTTPS, link aggregation, stacking (iStack/IRF/VSU), DHCP+SNMPv3+NTP+Syslog, OLT/ONU, plus any other config need (VLAN, OSPF, ACL…). Output follows the user's field-tested disciplines - pure commands only, no system-view/return/save wrappers, no fabricated commands, minimal quit, strict y-confirmation line format. Use when the user asks to 生成配置/出配置/写配置脚本/出脚本/刷配置 for 华为/华三/H3C/锐捷/交换机/路由器/OLT/ONU, mentions NetCfg Studio / 网络配置生成器, or requests 开启SSH/Web、配置链路聚合/堆叠/DHCP/SNMP/NTP/Syslog. Do NOT use for pure command queries or fault troubleshooting that requires no config generation."
name_cn: NetCfg网络配置生成器
description_cn: 把中文需求变成可直接粘贴的华为/华三/锐捷设备配置脚本：三厂商语法严格隔离、真实示例库参照、按现网口径输出（纯命令、不编造、格式严格）
create_source: super-agent-skill-creator
---
---
---

# NetCfg Studio — 网络设备配置生成器

把中文需求转成可直接粘贴执行的华为 VRP / H3C Comware / 锐捷 RGOS 配置脚本。规范与示例库完全继承自用户的 NetCfg Studio 工具（含现网实战覆盖），生成口径以用户习惯为准。

## 工作流（每次生成必走四步）

### 第 1 步：判定厂商与能力

- **厂商三选一**：华为 VRP / 华三 Comware / 锐捷 RGOS。用户没说厂商时先问，绝不猜。
- **识别能力**（可叠加，"SSH + Web 一起开"＝两个能力）：

| 能力 | 触发关键词 |
|---|---|
| ssh | SSH、远程登录、stelnet |
| web | Web、HTTPS、管理页面 |
| aggregation | 链路聚合、Eth-Trunk、Bridge-Aggregation、AggregatePort、port-channel |
| stack | 堆叠、iStack、IRF、VSU、集群 |
| dhcp | DHCP、地址池、Snooping |
| snmp | SNMP、网管、Trap |
| ntp | NTP、时间同步 |
| syslog | Syslog、日志主机 |
| 其他 | 任意配置需求（VLAN、OSPF、ACL、OLT/ONU 等）同样按本技能规范生成 |

- **型号/版本**：用户给了就按该型号真实命令差异处理；没给按 S 系列交换机通用写法，并在脚本开头注释注明假设。

### 第 2 步：读规范与示例

1. **必读** `references/syntax-rules.md`：三厂商语法要求、输出铁律、差异对照表、默认参数口径。
2. **按厂商读示例文件**（生成哪个厂商就读哪个；八大能力读对应条目，其他需求读任一相近条目学习该厂商写法与视图层级）：

| 厂商 | 示例文件 |
|---|---|
| 华为 | `references/examples-huawei.md`（9 条，含 OLT/ONU） |
| 华三 | `references/examples-h3c.md`（8 条） |
| 锐捷 | `references/examples-ruijie.md`（8 条） |

### 第 3 步：补齐参数

对照 `references/syntax-rules.md` 的"默认参数口径"表逐项核对：

- 口径表已覆盖的直接采用（如 DNS 114.114.114.114 + 223.5.5.5、SNMPv3 SHA256+AES256、堆叠走万兆 47/48 口、管理用户 admin）；
- 口径表标注"用户提供"的（密码、服务器 IP、接口编号、排除地址等）：
  - 缺 1~2 个：用占位符生成（如 `cipher <密码>`），注释标 TODO，一次性列出待补项；
  - 缺 3 个以上：先问齐再生成。
- 用户给出的参数永远优先于默认口径。

### 第 4 步：按铁律生成并交付

- 输出铁律全文见 `references/syntax-rules.md` 第三节，核心：**脚本正文纯命令、无解释段落、不带 system-view/return/save 包裹、不编造命令、华为 quit 最少化、y 确认行单独一行且前面无空格**。
- 交付形态：
  - ≤60 行：直接在回复中给代码块；
  - >60 行或多设备（堆叠每台一段、批量场景）：写成 `.txt` 文件交付。
- 回复末尾提醒一句：生成的配置是草稿，上生产前先在实验环境验证。

**交给 `timdft_script` 执行时的适配（不改本技能输出口径）**：上面的「不带 system-view/return 包裹」是**交付给人工粘贴**的口径——人自己先敲 `system-view`。若脚本改由 TIMDFT 的 `timdft_script` 下发，**执行方必须在脚本首行补 `system-view`**：写命令不做自动视图对齐（防重复执行），从用户视图起步会撞 `% Unrecognized command` 且剩余行不再执行。深层视图切换按脚本自身的 `quit`/`return` 走；save 仍单独走 `timdft_save_gate`。详见 serial-console-ops 技能「写命令必须自带视图导航」。

## 红线

- 三厂商命令**绝不混用**；拿不准的差异查 `references/syntax-rules.md` 差异对照表。
- **不编造命令**；命令不确定时用注释标 TODO + 建议值，不硬写。
- 示例库只作命令写法与视图层级参考，**参数一律按实际需求替换**；示例中混入的中文说明行不照抄进输出。
- 危险操作（清空配置、重启、删除文件、批量 shutdown）必须在命令上一行用设备原生注释告警。
- 本技能只生成配置正文；用户要 Word/PPT 包装、拓扑图时走对应技能。
