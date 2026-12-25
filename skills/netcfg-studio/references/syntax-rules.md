# NetCfg Studio V2.0 语法规范与输出铁律

生成任何配置前先读本文件。七厂商命令绝不混用；不确定的差异查下方对照表。

## 一、生成思路（提示词组装顺序）

1. 用户需求原文（含能力叠加，如"SSH + Web + SNMP 一起配"）
2. 厂商 / 设备类型 / 设备型号 / 软件版本（用户给了就写进脚本开头的注释假设）
3. 该厂商语法要求（见下节）
4. 输出铁律（见第三节）
5. 参考示例（读对应厂商×设备类型示例文件，命令写法与视图层级照示例结构生成，参数按需求替换）
6. 示例库未覆盖的命令，用 search_kb.py 检索厂商命令大全原始文档补充；仍查不到的可互联网查询，但必须标注来源与不确定性

## 二、七厂商语法要求

**华为 VRP（用户现网口径，必须遵守）**：
除非必须要 quit，尽量减少 quit；比如 interface range 就需要 quit 退出，其他的尽量不要 quit——刷配置时一旦命令出错，后面的 quit 会把人退出登录框，很麻烦。注意 V600 版本的接口为 GE1/0/1 这种格式；为了兼容，接口写法按用户提供的格式。按 y 确认的行必须单独一行，y 前面不能有空格和其他字符；严格按示例格式生成，包括空行也不能删除，删除就可能报错。

**H3C Comware**：system-view 进入视图、interface GigabitEthernet1/0/1、display 查看。

**锐捷 RGOS**：configure terminal 进入、interface GigabitEthernet 0/1、show running-config 查看、write 保存；注释用 !。

**中兴 ZTE（ZXROS）**：configure terminal 进入、exit 退出当前视图、end 退回特权模式；接口命名路由器为 gei-0/1（连字符）、交换机为 gei-0/1/1/1（四段式，S5860-E 手册实测）；VLAN 配置在 switchvlan-configuration 模式下（vlan → switchport pvid 指定成员）；write 保存；show running-config 查看；注释用 !。DHCP 分三层结构：ip pool → ip dhcp pool → dhcp 使能。SSH 用户走 system-user + 认证/授权模板三层绑定。OLT（C3XX/C600/C650/C680）用 enable → config terminal → interface epon-olt_1/1/1 等 PON 接口体系。

**迈普 Maipu（MyPower）**：configure terminal 进入、exit 退出、end 退回；接口命名 gigabitethernet 0/1；write 保存；show running-config 查看；注释用 !。MP2900 路由器与 S4220 交换机语法接近 Cisco IOS 风格。

**TP-Link**：ER 系列路由器有 CLI（configure terminal 风格），SG 系列交换机和 FW 防火墙以 Web 管理为主、CLI 有限；AC500 无线控制器以 Web 为主。生成 TP-Link 配置时优先给 Web 操作步骤 + 关键 CLI 命令（如有），并标注"以 Web 界面为准"。

**电信专属规范**：不是独立厂商语法，而是叠加在对应厂商之上的四川电信内部配置标准。BRAS/SR 规范叠加在华为 ME60 语法上；OLT 开局规范叠加在华为/中兴/烽火 OLT 语法上。生成时先按厂商语法写命令，再按电信规范调整参数与流程。

认不出厂商时不得猜测或拼接语法：先向用户确认厂商、型号和版本；电信专属场景还必须明确底层厂商。

## 三、输出铁律（用户现网口径）

1. **脚本正文只放可直接粘贴执行的配置命令**，不要解释说明段落；缺必要参数（IP、密码、接口编号等）时先向用户提问，拿到再生成。
2. **不要 system-view / return / save / save force 等进出视图与保存的包裹命令**——用户自己手动进出系统视图和保存。唯一例外：用户明确要"整段粘贴开局脚本/新设备可直接刷"（恢复出厂或新设备一次刷入）时，输出首行 system-view、末行 return 的整段脚本，并**补齐全部 quit 视图链**——display current 原样输出不能直接粘贴（嵌套视图未退出会连环报错），多规则视图（如 security-policy）中途多余 quit 会退回系统视图致后续规则整段刷不进；save 仍永不写入脚本，由用户单独执行。
3. **不要编造不存在的命令**；不确定的可选参数用注释标 TODO 并给建议值，必要参数不得用 TODO 代替提问。
4. 技能层安全增强：涉及清空配置、重启、删除文件、批量 shutdown 等危险操作时，在该命令上一行用设备原生注释行（华为/华三 `#`、锐捷/中兴/迈普 `!`）明确告警。

说明：参考示例中的 system-view/return/save 是为展示完整视图层级，实际输出按本铁律裁掉；示例中混入的中文说明行（非命令）不要照抄进输出。验证命令（display/show 系列）默认不附，用户明确要时再给。

## 四、七厂商差异对照表

| 维度 | 华为 VRP | H3C Comware | 锐捷 RGOS | 中兴 ZXROS | 迈普 MyPower | TP-Link |
|---|---|---|---|---|---|---|
| 进配置视图 | system-view | system-view | configure terminal | configure terminal | configure terminal | configure terminal（ER）/ Web |
| 保存配置 | save | save force | write | write | write | save / Web |
| 注释/分隔行 | `#` | `#` | `!` | `!` | `!` | `!` / — |
| 查看命令 | display xxx | display xxx | show xxx | show xxx | show xxx | show xxx / Web |
| 接口命名（交换机） | GigabitEthernet0/0/1 | GigabitEthernet1/0/1 | GigabitEthernet 0/1 | gei-0/1/1/1（四段式） | gigabitethernet 0/1 | — / Web |
| 接口命名（路由器） | GigabitEthernet0/0/1 | GigabitEthernet1/0/1 | GigabitEthernet 0/1 | gei-0/1 | gigabitethernet 0/1 | — / Web |
| 管理 VLAN 接口 | interface Vlanif100 | interface Vlan-interface100 | interface vlan 100 | interface vlan 100 | interface vlan 100 | — / Web |
| 本地用户 | aaa → local-user xxx | local-user xxx class manage | username xxx | system-user + user-name + 认证/授权模板 | user xxx | — / Web |
| 密码加密 | password irreversible-cipher | password irreversible-cipher | password（明文） | password（明文） | password（明文） | — / Web |
| VTY/认证 | user-interface vty 0 4 + authentication-mode aaa | line vty 0 4 + authentication-mode scheme | line vty 0 4 + login local | system-user + user-name + 认证/授权模板（ISG/S5860；无通用 line vty/login local） | line vty 0 15 + login local（范围按型号） | — / Web |
| 基本 ACL | acl 2000（数字） | acl basic 2000 | ip access-list standard NAME | ipv4-access-list NAME（ISG/S5860） | ip access-list standard NAME | — / Web |
| 聚合口 | interface Eth-Trunk1 → mode lacp-static | interface Bridge-Aggregation 1 → link-aggregation mode dynamic | interface AggregatePort 1 | smartgroup1（lacp模式下） | link-aggregation 1 mode lacp | — / Web |
| 成员口加入聚合 | eth-trunk 1 | port link-aggregation group 1 | port-group 1 mode active | lacp模式下 smartgroup 1 mode active | link-aggregation 1 active | — / Web |
| 堆叠技术 | iStack：stack slot 0 priority/renumber | IRF：irf member priority + irf-port | VSU：switch virtual domain + switch convert mode virtual | — | — | — |
| DHCP 地址池 | ip pool xxx（全局池） | dhcp server ip-pool xxx | ip dhcp pool xxx | ip dhcp pool xxx | ip dhcp pool xxx | — / Web |
| DHCP Snooping 信任口 | dhcp snooping trusted | dhcp snooping trust | ip dhcp snooping trust | dhcp-snoop模式下trust | dhcp-snooping trust（带连字符无ip前缀） | — / Web |
| SNMP v3 用户 | snmp-agent usm-user v3 xxx | snmp-agent usm-user v3 xxx | snmp-server user xxx | snmp-server user xxx | snmp-server user xxx | — / Web |
| NTP 服务器 | ntp-service unicast-server x.x.x.x | ntp-service unicast-server x.x.x.x | ntp server x.x.x.x | ntp server x.x.x.x priority <优先级> | ntp server x.x.x.x | — / Web |
| Syslog 主机 | info-center loghost x.x.x.x | info-center loghost x.x.x.x | logging server x.x.x.x | syslog-server host x.x.x.x | logging x.x.x.x | — / Web |
| 时区 | clock timezone CST add 08:00:00 | clock timezone Beijing add 08:00:00 | clock timezone BJ 8 0（无add） | 以型号原厂手册为准（不默认写死） | clock timezone BJ 8 0 | — / Web |
| 登录超时 | idle-timeout 10 0 | idle-timeout 10 0 | exec-timeout 10 0 | exec-timeout 10 0 | exec-timeout 10 0 | — / Web |
| 关闭 Telnet | telnet server disable（按版本） | undo telnet server enable | no enable service telnet-server | no telnet server enable | no telnet server enable | — / Web |

写某厂商配置时禁止跨厂商拼装。本表只提供已核实的通用提示；对应型号/版本的参考示例与原厂手册优先。发生冲突时必须拆成型号/版本专用行，不得用“厂商通用写法”覆盖已核实差异。

### OLT 设备专用对照（电信专属）

| 维度 | 华为 OLT（MA5680T/MA5800） | 中兴 OLT（C3XX/C600/C650/C680） | 烽火 OLT（AN5516-01） |
|---|---|---|---|
| 进配置视图 | enable → config | enable → config terminal | Admin# → Admin\service#（分级模式） |
| PON 接口 | interface epon 0/1 或 interface gpon 0/1 | interface epon-olt_1/1/1 | interface epon 0/1/0 |
| ONU 注册 | ont add 0 1 sn-auth xxx omci ont-lineprofile-id 1 | onu 1 type xxx sn xxx | onu add 0/1/0 1 sn xxx |
| 线路模板 | ont-lineprofile-id / ont-srvprofile-id | line-profile / service-profile | line-profile / service-profile |
| 保存 | save | write | save |
| 注释 | `#` | `!` | `#` |

## 五、默认参数口径（用户现网习惯，未另行说明时采用）

| 能力 | 默认口径 |
|---|---|
| SSH / Web 管理用户 | 用户名 admin；密码用户提供（提示时用占位符） |
| 链路聚合 | 聚合组 1；成员接口按用户给定；LACP 动态/静态按用户指定；聚合口 trunk 放通所有 VLAN |
| 堆叠 | 堆叠端口用万兆 47/48 口；每台成员设备分别出一段配置 |
| DHCP | 全局地址池；DNS 114.114.114.114 + 223.5.5.5；排除地址按用户提供 |
| SNMP | SNMPv3 认证 SHA256 + 加密 AES256；usm-user 为 esight-admin；目标主机名 esight（IP 用户提供）；源接口 Vlanif10 |
| NTP | 服务器地址用户提供；时区东八区 |
| Syslog | 日志服务器地址用户提供；日志缓冲区 512 |
| OLT 开局 | 按电信专属规范：先配上行口 → 再配 PON 口 → 注册 ONU → 配业务 VLAN → 配带宽模板 |

用户给出的参数永远优先于本表口径。

## 六、型号/版本注意事项

- 用户给出型号或版本时，接口命名、命令差异按该型号真实情况处理（例：华为 V600 接口为 GE1/0/1 格式）。
- **定制固件语法漂移**（电信定制机型高发；实测例：H3C K1000 R8560 与标准文档差异——nat global-policy 规则为 rule name 无序号、DNAT 端口参数为 local-port、对象组服务条目为 service tcp destination eq、规则内无 egress-interface）：标准文档语法直接刷会连环报错。拿不准时**让用户在设备对应视图内敲 ? 把帮助输出贴回，按实测语法定稿**，不靠猜试错；无法实测验证的特性命令宁可不写，注释标注"待现场验证/建议 Web 界面配置"（宁缺毋错）。
- 未给型号时按该厂商该设备类型的通用写法生成，并在脚本开头用一行注释注明假设，提示用户按实际型号核对。
- 生成的配置是草稿：不同型号/版本命令有差异，上生产前先在实验环境验证。
- **知识库补充查询**：示例库未覆盖的命令，先调用 search_kb.py 检索厂商命令大全原始文档；仍查不到的可互联网查询，但必须在注释中标注"来源：互联网查询，待现场验证"。

> AI生成
