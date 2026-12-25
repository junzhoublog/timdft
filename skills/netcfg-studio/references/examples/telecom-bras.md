# 电信专属 BRAS/SR 业务配置规范示例

> 来源：四川电信《IP城域网BRAS SR业务配置规范V2.1.5》《IP城域网配置规范V5.1》《IP城域网大二层配置规范V1.0》《中国电信IP RAN网络组网与策略规范（2016版）》。
> 本文件是电信内部规范层，叠加在华为 ME60 / 中兴 M6000 等 BRAS/SR 设备语法之上。
> 规范原文 374 页；本文件已提取 PPPoE/专线/SNMP/NAT44 的真实配置示例（华为 ME60，含中兴 M6000 SNMP），其余业务用 search_kb.py 检索原始文档。

**适用设备**：华为 ME60、中兴 M6000（BRAS/SR 角色）。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 规范核心口径 |
| 2 | BRAS PPPoE 业务完整配置（华为 ME60，规范 §2.4） |
| 3 | BRAS 专线业务完整配置（华为 ME60，规范 §2.13） |
| 4 | SNMP 策略配置（电信规范 §2.3.2.5） |
| 5 | NAT44（CGN）配置（华为 ME60，规范 §2.4 PPPoE CGN） |
| 6 | 检索指引 |

## 1. 规范核心口径

| 维度 | 规范要求 |
|---|---|
| 命令大小写 | 专线及 VPN 命名/描述首字母大写，其余全部小写 |
| 下行端口描述 | 必须按规范格式填写（含业务类型、对端设备、端口号） |
| PPPoE 业务 | 按规范配 domain + authentication-scheme + accounting-scheme + address-pool |
| 专线业务 | 一个用户一个子接口 + user-vlan/qinq + 限速模板 + static-user + 规范描述 |
| SNMP 策略 | 按规范配 community（密文）+ ACL 限制来源（华为 ACL 2501 / 中兴 snmp-acl） |
| 端口控制 | 80/8080 端口按规范配 ACL 策略 |
| NAT44 | 按规范配 NAT 地址池 + 策略（V2.1.2+ 新增） |
| 商纤业务 | 按规范配（V2.1.3+ 新增） |
| iWiFi/校园WiFi | 按规范配（V2.1.4+ 新增） |

## 2. BRAS PPPoE 业务完整配置（华为 ME60，规范 §2.4）

说明：以下命令提取自规范 §2.4 真实配置示例。认证模板统一 pppoe-authentication、计费模板统一 pppoe-accounting、RADIUS 组统一 pppoe-radius、domain 统一 pppoe，不分地市州；共享密钥规范统一为 cisco，源接口 LoopBack0。RADIUS 服务器地址按全省统一规划（附录1），地址池网段/DNS/VLAN 等参数按实际替换。用户速率模板统一由 RADIUS 下发，设备上无需配置。绿通（error-691 L2TP 组）、增值业务（vas-hw-reset）、计费抄送（dacscoa）按规范 §2.4 另行配置。

```
# 1) 认证/计费方案（aaa 视图，模式统一 radius）
aaa
 authentication-scheme pppoe-authentication
  authentication-mode radius
  quit
 accounting-scheme pppoe-accounting
  accounting-mode radius
  quit
 quit

# 2) RADIUS 服务器组（地址及主备顺序按全省统一规划，此处为规范示例地址）
radius-server source interface LoopBack0
radius-server group pppoe-radius
 radius-server authentication 222.211.88.181 1812 weight 0
 radius-server authentication 202.98.110.126 1812 weight 0
 radius-server authentication 61.139.25.140 1812 weight 0
 radius-server accounting 222.211.88.181 1813 weight 0
 radius-server accounting 202.98.110.126 1813 weight 0
 radius-server accounting 61.139.25.140 1813 weight 0
 radius-server shared-key cisco
 radius-server user-name original
 quit

# 3) 用户组（统一 pppoe-user）
user-group pppoe-user

# 4) 地址池（公网池命名 pppoe-pool-gw-n，私网 CGN 池命名 pppoe-pool-sw-n；网段按实际替换）
ip pool pppoe-pool-gw-1 bas local
 gateway 192.168.1.1 255.255.255.0
 section 0 192.168.1.2 192.168.1.254
 dns-server 61.139.2.69 218.6.200.139
 warning-threshold 0
 quit

# 5) domain（aaa 视图，统一命名 pppoe；可绑定多个地址池）
aaa
 domain pppoe
  authentication-scheme pppoe-authentication
  accounting-scheme pppoe-accounting
  ip-pool pppoe-pool-gw-1
  radius-server group pppoe-radius
  user-group pppoe-user
  qos rate-limit-mode car inbound
  qos rate-limit-mode car outbound
  user-priority upstream 0
  user-priority downstream 0
  ip-warning-threshold 90
  quit
 quit

# 6) 虚模板（接口号统一 1，PPP 验证方式 auto）
interface Virtual-Template1
 description for-pppoe
 ppp authentication-mode auto
 quit

# 7) 用户侧接口（主端口用户终结模式；子接口 QinQ，外层 VLAN 按实际）
interface GigabitEthernet1/0/0
 description dT:255-P-ZXC220-OLT-01:pppoe(FTTB)
 undo shutdown
 mode user-termination
 quit
interface GigabitEthernet1/0/0.1305
 pppoe-server bind Virtual-Template 1
 description dT:255-P-ZXC220-OLT-01:pppoe(FTTB)
 user-vlan 101 900 qinq 1305
 bas
  access-type layer2-subscriber default-domain authentication pppoe
  roam-domain pppoe
  quit
 quit
```

## 3. BRAS 专线业务完整配置（华为 ME60，规范 §2.13）

说明：以下命令提取自规范 §2.13 真实配置示例。专线要求一个用户一个子接口；认证/计费统一不认证不计费（none-authentication/none-accounting）；domain 统一 zhuanxian；用户组统一 zhuanxian-user；限速模板按速率命名（如 10M）。子接口描述强制格式：接入号+用户名称+speed limited to 速率+日期+配置人（示例 GQKD159669 yunkai_netbar speed limited to 8M 2010/10/12 tzl）。网管专线单独建域（地市-wg，如 gawg）且不限速。地址段/接入号/VLAN 等参数按实际替换；限速模板名须与实际速率一致（规范示例接口调用 2M each-vlan，需先创建对应速率模板）。

```
# 1) 地址池（zhuanxian-pool-gw-n；专线静态分配，排除整个网段）
ip pool zhuanxian-pool-gw-1 bas local
 gateway 61.157.78.129 255.255.255.128
 section 0 61.157.78.130 61.157.78.254
 excluded-ip-address 61.157.78.130 61.157.78.254
 dns-server 61.139.2.69 218.6.200.139
 quit

# 2) 认证/计费方案（aaa 视图，不认证不计费）
aaa
 authentication-scheme none-authentication
  authentication-mode none
  quit
 accounting-scheme none-accounting
  accounting-mode none
  quit
 quit

# 3) 用户组 + 限速模板（10M 示例，car cir/pir 单位 kbps）
user-group zhuanxian-user
qos-profile 10M
 car cir 10240 pir 10240
 quit

# 4) domain（aaa 视图，统一命名 zhuanxian）
aaa
 domain zhuanxian
  authentication-scheme none-authentication
  accounting-scheme none-accounting
  ip-pool zhuanxian-pool-gw-1
  user-group zhuanxian-user
  quit
 quit

# 5) 用户侧接口（一个用户一个子接口；each-vlan 表示对每个 VLAN 用户分别限速）
interface GigabitEthernet1/1/9
 undo shutdown
 mode user-termination
 quit
interface GigabitEthernet1/1/9.45
 description GQKD159669 yunkai_netbar speed limited to 8M 2010/10/12 tzl
 user-vlan 579 qinq 2751
 qos-profile 2M each-vlan inbound
 qos-profile 2M each-vlan outbound
 bas
  access-type layer2-subscriber default-domain authentication zhuanxian
  authentication-method bind
  arp-trigger
  quit
 quit

# 6) 静态用户（固定 IP 起止地址 + 网关 + 子接口 + VLAN/QinQ + 域，detect 开启探测）
static-user 61.157.78.130 61.157.78.130 gateway 61.157.78.129 interface GigabitEthernet1/1/9.45 vlan 579 qinq 2751 domain-name zhuanxian detect
```

## 4. SNMP 策略配置（电信规范 §2.3.2.5）

说明：以下命令提取自规范 §2.3.2.5 真实配置示例。华为 BRAS 的 SNMP 基于每个 community 控制：IP 网管 ACL 统一 2501（描述 for-ipnms-snmp-acl），IP 网管 community 统一 sc_eq2013，密钥必须为密文（cipher），其他 SNMP 由地市自行定义。ACL 允许地址见规范附录1，按实际替换。规范本节未定义 TRAP 主机配置。

```
# 华为 ME60：SNMP 访问控制 ACL（2501 统一用于 IP 网管）
acl number 2501
 description for-ipnms-snmp-acl
 rule 5 permit source x.x.x.x x.x.x.x
 rule 100 deny
 quit

# community 必须密文；IP 网管 community 统一 sc_eq2013，****** 替换为实际密文密钥
snmp-agent community read cipher ****** acl 2501
```

```
# 中兴 M6000（规范同节）：SNMP 基于全局控制，ACL 统一命名 snmp-acl，community 统一 NOC2013
ipv4-access-list snmp-acl
 rule 1 permit 61.139.30.0 0.0.0.255
 rule 2 permit x.x.x.x x.x.x.x
 quit
snmp-server access-list ipv4 snmp-acl
```

## 5. NAT44（CGN）配置（华为 ME60，规范 §2.4 PPPoE CGN）

说明：以下命令提取自规范 §2.4「PPPoE 的 CGN 配置」真实示例。NAT 实例命名 业务-nat-n（id 与 n 一致），地址池命名 业务-nat-pool-n（group-id 与 n 一致），NAT 允许 ACL 全省统一 2080，NAT 用户策略 ACL 范围 6320~6500；拨号 NAT 域 IPv4 统一 sc-privateds、IPv6 统一 sc-publicds。HA 备份组 slot/engine 按实际硬件配置，CGN 需先激活 NAT license。地址池/网段参数按实际替换；用户侧接口配置同 §2 PPPoE。

```
# 1) NAT 允许 ACL（全省统一 2080，匹配 CGN 私网段）
acl number 2080
 description for-nat-permit-acl
 rule 5 permit source 100.64.0.0 0.1.255.255
 quit

# 2) HA 备份组 + 业务实例组（slot/engine 按实际硬件）
service-location 1
 location slot 7 engine 0 backup slot 16 engine 0
 quit
service-instance-group pppoe-nat-1
 service-location 1
 quit

# 3) NAT 实例 + 地址池 + 转换策略（全圆锥模式 + NAT 日志）
nat instance pppoe-nat-1 id 1
 port-range 4096
 service-instance-group pppoe-nat-1
 nat address-group pppoe-nat-pool-1 group-id 1
  section 0 220.166.216.0 mask 22
  quit
 nat outbound 2080 address-group pppoe-nat-pool-1
 nat alg all
 nat filter mode full-cone
 nat log session enable
 quit

# 4) NAT 用户组 + 用户策略（classifier/behavior 命名 业务-nat-n）
user-group pppoe-nat-1-user
acl number 6320
 description for-nat-user-acl
 rule 10 permit ip source user-group pppoe-nat-1
 quit
traffic classifier pppoe-nat-1 operator or
 if-match acl 6320
 quit
traffic behavior pppoe-nat-1
 nat bind instance pppoe-nat-1
 quit
traffic policy global-policy
 classifier pppoe-nat-1 behavior pppoe-nat-1
 quit

# 5) NAT 拨号域（aaa 视图，IPv4 统一 sc-privateds；域下绑定用户组和 NAT 实例）
aaa
 domain sc-privateds
  authentication-scheme pppoe-authentication
  accounting-scheme pppoe-accounting
  ip-pool pppoe-pool-sw-1
  radius-server group pppoe-radius
  user-group pppoe-nat-1-user bind nat instance pppoe-nat-1
  qos rate-limit-mode car inbound
  qos rate-limit-mode car outbound
  ip-warning-threshold 90
  quit
 quit
```

## 6. 检索指引

本文件已含 PPPoE/专线/SNMP/NAT44 真实命令示例。生成其他 BRAS/SR 业务配置时：
1. 用 `search_kb.py --vendor telecom --type bras-sr --query "IPTV"` 检索 IPTV 规范（§2.11）
2. 用 `search_kb.py --vendor telecom --type bras-sr --query "ITMS"` 检索 ITMS 规范（§2.12）
3. 用 `search_kb.py --vendor telecom --type bras-sr --query "商纤"` 检索商纤规范（§2.14）
4. 用 `search_kb.py --vendor telecom --type bras-sr --query "iWiFi"` 检索 iWiFi/校园WiFi 规范
5. 规范原文 374 页，涵盖 PPPoE/专线/VPN/WLAN/NAT44/商纤/iWiFi 等全部业务；中兴 M6000/T64E、Juniper、阿朗 7750 配置见规范各业务小节

> AI生成