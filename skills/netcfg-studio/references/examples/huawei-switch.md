# 华为 VRP 交换机参考示例库

> 来源：V1.0 现网实战示例 + 厂商命令大全。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：除非必须要quit，尽量减少quit；V600版本接口为GE1/0/1格式；按y确认的行单独一行且y前面不能有空格；严格按示例格式生成，包括空行也不能删除。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | Eth-Trunk（LACP）链路聚合 |
| 2 | DHCP 服务器 + Snooping |
| 3 | NTP 客户端 |
| 4 | SNMPv3 与 Trap |
| 5 | 开启 SSH 登录 |
| 6 | iStack 堆叠（两台） |
| 7 | Syslog 日志主机 |
| 8 | 开启 Web/HTTPS 管理 |
| 9 | VLAN 划分与 VLANIF 实现 VLAN 间通信 |
| 10 | OSPF 基本功能（多区域，本机为 ABR） |
| 11 | 高级 ACL + 流策略限制不同网段互访 |
| 12 | 基于 ACL 的本地流镜像 |
| 13 | RSTP 环网（根桥/边缘端口/保护功能） |
| 14 | 基本 QinQ（dot1q-tunnel + 外层 TPID） |
| 15 | VRRP 主备备份（网关冗余） |
| 16 | VLAN 聚合（Super-VLAN + Proxy ARP） |
| 17 | IPSG 防止主机私自更改 IP（静态绑定） |
| 18 | DHCP 静态绑定（固定 MAC 分配固定 IP） |
| 19 | Trunk Native VLAN（PVID） |
| 20 | DHCP Option 43（为 AP 指定 AC 地址） |

## 1. Eth-Trunk（LACP）链路聚合

说明：成员口属性必须一致

```
interface GigabitEthernet0/0/1
 clear configuration this
interface GigabitEthernet0/0/2
 clear configuration this
interface Eth-Trunk1
 mode lacp-static
 port link-type trunk
 port trunk allow-pass vlan 10 20 30 100
interface GigabitEthernet0/0/1
 eth-trunk 1
interface GigabitEthernet0/0/2
 eth-trunk 1
quit
#
```

## 2. DHCP 服务器 + Snooping

说明：网关地址需与 VLANIF 一致；Snooping 上行口设信任，接入口不信任。

```
system-view
dhcp enable

# 1) 先配网关
interface Vlanif10
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 地址池
ip pool vlan10
 network 192.168.10.0 mask 255.255.255.0
 gateway-list 192.168.10.1
 dns-list 114.114.114.114 223.5.5.5
 excluded-ip-address 192.168.10.1 192.168.10.20
 lease day 3 hour 0 minute 0
 option 66 ip-address 10.10.30.9
quit
interface Vlanif10
 dhcp select global
quit

# 3) DHCP Snooping 防私接
dhcp snooping enable
interface GigabitEthernet0/0/24
 dhcp snooping trusted
quit
interface GigabitEthernet0/0/1
 dhcp snooping enable
 dhcp snooping check dhcp-giaddr enable
quit
# IPSG 绑定表检查使用 ip source check user-bind enable；具体检查项按对应视图的原厂手册生成。

return
save

# 验证：display ip pool / display dhcp snooping user-bind all
```

## 3. NTP 客户端

说明：先保证到 NTP 服务器三层可达；建议与日志时间戳一起配。

```
system-view
clock timezone CST add 08:00:00

# 1) NTP 服务器与源接口
ntp-service unicast-server 10.10.10.1
ntp-service source-interface Vlanif100
ntp-service authentication enable
ntp-service authentication-keyid 1 authentication-mode hmac-sha256 cipher Ntp@Key123
ntp-service reliable authentication-keyid 1

# 2) 让日志带上时间
info-center timestamp log date precision-time millisecond

return
save

# 验证：display ntp status / display clock
```

## 4. SNMPv3 与 Trap

```
snmp-agent group v3 admin privacy read-view iso write-view iso notify-view iso
snmp-agent target-host trap address udp-domain 30.244.32.60 params securityname esight-admin v3 privacy
# 已按 V200R020 手册使用 target-host trap 标准格式；其他版本按对应手册核实。
#
snmp-agent mib-view included iso iso
snmp-agent usm-user v3 esight-admin
snmp-agent usm-user v3 esight-admin group admin
snmp-agent usm-user v3 esight-admin authentication-mode sha2-256
snmp-agent usm-user v3 esight-admin privacy-mode aes128
# 手册核实修正：privacy-mode 必须带加密算法（aes128/aes192/aes256/des56），原行缺算法。
# authentication-mode/privacy-mode 回车后交互式输入认证/加密密码；如需免交互可改用 ... authentication-mode sha2-256 cipher <密码> / ... privacy-mode aes128 cipher <密码>。

#
snmp-agent protocol source-interface Vlanif10
#
snmp-agent trap enable
#
```

## 5. 开启 SSH 登录

说明：注意默认是V600版本，V600版本为新版本，V200版本为老版本。
（手册核实·版本差异保留）`ssh server-source all-interface` 为 V600 写法；V200R020 手册指定源接口用 `ssh server-source -i <接口>`（如 ssh server-source -i Vlanif 10）。`local-user ... password ir` 中 ir 为 irreversible-cipher 的合法缩写。privilege level 3（V600）/15（V200）差异见行内注。

```
严格按照如下格式生成华为设备ssh配置脚本，当然需要替换用户提供的用户名和密码
stelnet server enable
ssh client first-time enable
ssh authentication-type default password
ssh user huawei
ssh user huawei authentication-type password
ssh user huawei service-type stelnet

aaa
local-aaa-user password policy administrator
undo password alert original
quit
local-user huawei password ir Admin@123
local-user huawei service-type http ssh terminal
y
local-user huawei privilege level 3  #注意默认按V600版本，V200版本为level 15
y
quit
user-interface vty 0 4
authentication-mode aaa
protocol inbound ssh
quit
ssh server-source all-interface
y

注意：如果是华为防火墙，aaa下的配置换成这个,其他不变：
aaa
 manager-user admin
  password cipher Admin@123
  service-type ssh
  level 15
  quit
 quit
防火墙还需要在接口上加上service-manage，如下：
interface Vlanif1
service-manage all permit
```

## 6. iStack 堆叠（两台）

说明：版本必须一致；改成员编号与优先级后需保存并重启；MAD 建议直连检测 + BFD。

```
# ===== 设备1（计划主）=====
system-view
stack slot 0 priority 200
stack slot 0 renumber 1
interface stack-port 0/1
 port interface XGigabitEthernet0/0/1 enable
 port interface XGigabitEthernet0/0/2 enable
quit
quit
save
reboot

# ===== 设备2（计划备）=====
system-view
stack slot 0 priority 100
stack slot 0 renumber 2
interface stack-port 0/2
 port interface XGigabitEthernet0/0/1 enable
 port interface XGigabitEthernet0/0/2 enable
quit
quit
save
reboot

# ===== 堆叠建立后：双主机检测（MAD）=====
# 手册核实修正：mad detect mode relay 须在 Eth-Trunk 接口视图下配置（原误置于系统视图）。
system-view
interface Eth-Trunk10
 mode lacp-static
 mad detect mode relay
quit
interface GigabitEthernet1/0/23
 eth-trunk 10
quit
interface GigabitEthernet2/0/23
 eth-trunk 10
quit
return
save

# 验证：display stack / display stack configuration / display mad verbose
```

## 7. Syslog 日志主机

说明：日志级别 informational；配合 NTP 时间同步才能对上排障时间线。

```
system-view
info-center enable

# 1) 日志主机与级别
info-center loghost 10.10.10.2
info-center loghost 10.10.10.2 facility local5
info-center source default channel 2 log level informational

# 2) 时间戳、序列号与日志缓冲
info-center timestamp log date precision-time millisecond
info-center logbuffer size 1024
# 日志时间格式使用上面的 timestamp 配置，不额外添加格式命令。

# 3) 日志写入设备文件（便于取证）
info-center logfile size 8192
info-center source default channel 9 log level warning

return
save

# 验证：display info-center / display logbuffer
```

## 8. 开启 Web/HTTPS 管理

说明：需设备已加载 web 包（display web package）；关闭明文 HTTP，仅管理网段可访问。
（手册核实·版本差异保留）V200R020 手册：HTTPS 缺省已用随机自签名证书，无需额外加载即可开启；替换官方证书的标准做法是 `ssl policy http_server` → `certificate load pem-cert <证书> key-pair <类型> key-file <私钥> auth-code cipher <码>` → `http secure-server ssl-policy http_server`。示例中 pki rsa local-key-pair create / pki realm default 为现网实战口径，命令本身合法，保留。

```
system-view

# 1) Web 用户
aaa
 local-user webadmin password irreversible-cipher Web@12345
 local-user webadmin privilege level 15
 local-user webadmin service-type http
quit

# 2) 加载证书（自签名，按提示填写国家/组织）
pki rsa local-key-pair create
pki realm default
 quit

# 3) 开启 HTTPS（默认端口 443），HTTP 仅用于跳转或直接关闭
http server enable
http secure-server enable
http server port 80
http secure-server port 443
undo http server enable

# 4) 限制访问来源
acl 2001
 rule 5 permit source 10.10.0.0 0.0.255.255
quit
# 手册核实修正：HTTPS 访问控制命令为 http acl <acl-number>（系统视图），无 http server acl / http secure-server acl 写法。
http acl 2001

return
save

# 验证：display http server / display web users
```

## 9. VLAN 划分与 VLANIF 实现 VLAN 间通信

说明：批量创建 VLAN，Access 口划入 VLAN，VLANIF 作网关实现 VLAN 间三层互通；主机缺省网关必须指向对应 VLANIF 地址。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置通过VLANIF实现同设备VLAN间通信示例"）

```
system-view
vlan batch 10 20

# 1) 接入口划分 VLAN
interface GigabitEthernet1/0/1
 port link-type access
 port default vlan 10
quit
interface GigabitEthernet1/0/2
 port link-type access
 port default vlan 20
quit

# 2) VLANIF 网关
interface Vlanif10
 ip address 10.10.10.2 255.255.255.0
quit
interface Vlanif20
 ip address 10.10.20.2 255.255.255.0
quit

return

# 验证：display vlan / display ip interface brief
```

## 10. OSPF 基本功能（多区域，本机为 ABR）

说明：VLANIF 承载互联与业务网段；OSPF 进程下按 area 宣告网段（反掩码），area 0 为骨干区域，跨区域设备作为 ABR。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置OSPF基本功能示例"）

```
system-view
vlan batch 10 20

# 1) 互联口与 VLANIF 地址
interface GigabitEthernet1/0/1
 port link-type trunk
 port trunk allow-pass vlan 10
quit
interface GigabitEthernet1/0/2
 port link-type trunk
 port trunk allow-pass vlan 20
quit
interface Vlanif10
 ip address 192.168.0.1 255.255.255.0
quit
interface Vlanif20
 ip address 192.168.1.1 255.255.255.0
quit

# 2) OSPF：area 0 连接骨干，area 1 连接分支（SwitchA 为 ABR）
ospf 1 router-id 10.1.1.1
 area 0.0.0.0
  network 192.168.0.0 0.0.0.255
 quit
 area 0.0.0.1
  network 192.168.1.0 0.0.0.255
 quit
quit

return

# 对端设备：骨干侧只宣告 area 0，分支侧只宣告 area 1
# 验证：display ospf peer brief / display ospf routing
```

## 11. 高级 ACL + 流策略限制不同网段互访

说明：ACL 定义拒绝规则，MQC 三步（流分类 if-match acl → 流行为 deny → 流策略绑定），在源网段入接口应用 traffic-policy。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"使用高级ACL限制不同网段的用户互访示例"）

```
system-view
vlan batch 10 20

# 1) 部门 VLAN 与网关
interface GigabitEthernet1/0/1
 port link-type trunk
 port trunk allow-pass vlan 10
quit
interface GigabitEthernet1/0/2
 port link-type trunk
 port trunk allow-pass vlan 20
quit
interface Vlanif10
 ip address 10.1.1.1 255.255.255.0
quit
interface Vlanif20
 ip address 10.1.2.1 255.255.255.0
quit

# 2) 高级 ACL：拒绝研发部(10.1.1.0/24)访问市场部(10.1.2.0/24)
acl number 3001
 rule 5 deny ip source 10.1.1.0 0.0.0.255 destination 10.1.2.0 0.0.0.255
quit

# 3) 流分类 + 流行为(拒绝) + 流策略
traffic classifier tc1
 if-match acl 3001
quit
traffic behavior tb1
 deny
quit
traffic policy tp1
 classifier tc1 behavior tb1
quit

# 4) 在研发部流量入方向应用
interface GigabitEthernet1/0/1
 traffic-policy tp1 inbound
quit

return

# 验证：display acl 3001 / display traffic policy user-defined tp1
```

## 12. 基于 ACL 的本地流镜像

说明：observe-port 指定观察端口（接监控服务器），可选关闭观察端口数据转发；高级 ACL 匹配目标流量，traffic-mirror 在业务口入方向镜像到观察端口。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置基于ACL的本地流镜像示例"）

```
system-view

# 1) 本地观察端口
observe-port 1 interface GigabitEthernet1/0/2
observe-port 1 forwarding disable

# 2) 匹配待监控流量：访问 WWW 的报文、发往行政部的报文
acl number 3000
 rule 5 permit tcp source 10.1.1.0 0.0.0.255 destination-port eq www
quit
acl number 3001
 rule 5 permit ip source 10.1.1.0 0.0.0.255 destination 10.1.2.0 0.0.0.255
quit

# 3) 业务口入方向流镜像
interface GigabitEthernet1/0/1
 traffic-mirror inbound acl 3000 to observe-port 1
 traffic-mirror inbound acl 3001 to observe-port 1
quit

return

# 验证：display observe-port / display port-mirroring
```

## 13. RSTP 环网（根桥/边缘端口/保护功能）

说明：环网设备统一 stp mode rstp；根桥 stp root primary、备份根桥 stp root secondary；接 PC 口设边缘端口并开 BPDU 保护；根桥指定端口开根保护；需要阻塞的端口调大 cost。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置RSTP功能示例"）

```
# ===== SwitchA（根桥）=====
system-view
stp mode rstp
stp root primary
stp pathcost-standard legacy
interface GigabitEthernet1/0/1
 stp root-protection
quit
interface GigabitEthernet1/0/2
 stp root-protection
quit
stp enable
return

# ===== SwitchB（接入层：边缘端口 + BPDU 保护）=====
system-view
stp mode rstp
stp pathcost-standard legacy
stp bpdu-protection
interface GigabitEthernet1/0/2
 stp edged-port enable
quit
stp enable
return

# ===== SwitchC（调大端口开销使其被阻塞）=====
system-view
stp mode rstp
stp pathcost-standard legacy
interface GigabitEthernet1/0/1
 stp cost 20000
quit
stp enable
return

# ===== SwitchD（备份根桥）=====
system-view
stp mode rstp
stp root secondary
stp pathcost-standard legacy
stp enable
return

# 验证：display stp brief
```

## 14. 基本 QinQ（dot1q-tunnel + 外层 TPID）

说明：用户侧接口 port link-type dot1q-tunnel + port default vlan 打外层标签，不同企业用不同外层 VLAN 隔离；公网侧 trunk 放通外层 VLAN；对接第三方设备时 qinq protocol 修改外层 TPID（如 9100）。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置基本QinQ示例"）

```
system-view
vlan batch 100 200

# 1) 用户侧接口：QinQ 类型，外层 VLAN 100/200 区分两个企业
interface GigabitEthernet1/0/1
 port link-type dot1q-tunnel
 port default vlan 100
quit
interface GigabitEthernet1/0/2
 port link-type dot1q-tunnel
 port default vlan 200
quit

# 2) 公网侧接口：trunk 放通外层 VLAN，TPID 改为 9100 兼容其它厂商
interface GigabitEthernet1/0/3
 port link-type trunk
 port trunk allow-pass vlan 100 200
 qinq protocol 9100
quit

return

# 两端交换机配置对称；验证：display current-configuration interface GigabitEthernet1/0/1
```

## 15. VRRP 主备备份（网关冗余）

说明：两台网关设备在同一 VLANIF 上建 VRRP 备份组，虚拟 IP 作主机网关；主设备 priority 120 + 抢占延时 20s，备设备缺省优先级 100；上行用 OSPF 互通。此场景互联口不要使能 STP 并退出 VLAN1，避免环路阻塞三层口。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置VRRP主备备份示例"）

```
# ===== SwitchA（Master）=====
system-view
vlan batch 100 300
interface GigabitEthernet1/0/1
 port link-type hybrid
 port hybrid pvid vlan 300
 port hybrid untagged vlan 300
quit
interface GigabitEthernet1/0/2
 port link-type hybrid
 port hybrid pvid vlan 100
 port hybrid untagged vlan 100
quit
interface Vlanif100
 ip address 10.1.1.1 255.255.255.0
 vrrp vrid 1 virtual-ip 10.1.1.111
 vrrp vrid 1 priority 120
 vrrp vrid 1 preempt-mode timer delay 20
quit
interface Vlanif300
 ip address 192.168.1.1 255.255.255.0
quit
ospf 1
 area 0.0.0.0
  network 10.1.1.0 0.0.0.255
  network 192.168.1.0 0.0.0.255
 quit
quit
return

# ===== SwitchB（Backup）=====
system-view
vlan batch 100 200
interface GigabitEthernet1/0/1
 port link-type hybrid
 port hybrid pvid vlan 200
 port hybrid untagged vlan 200
quit
interface GigabitEthernet1/0/2
 port link-type hybrid
 port hybrid pvid vlan 100
 port hybrid untagged vlan 100
quit
interface Vlanif100
 ip address 10.1.1.2 255.255.255.0
 vrrp vrid 1 virtual-ip 10.1.1.111
quit
interface Vlanif200
 ip address 192.168.2.1 255.255.255.0
quit
ospf 1
 area 0.0.0.0
  network 10.1.1.0 0.0.0.255
  network 192.168.2.0 0.0.0.255
 quit
quit
return

# 主机网关指向虚拟 IP 10.1.1.111；验证：display vrrp
```

## 16. VLAN 聚合（Super-VLAN + Proxy ARP）

说明：多个 Sub-VLAN 聚合到 Super-VLAN，共用一个网段和 VLANIF 网关，节省 IP；Sub-VLAN 间三层互通需在 Super-VLAN 的 VLANIF 上开 arp-proxy inter-sub-vlan-proxy enable；Super-VLAN 不能加入物理口。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置VLAN聚合示例"）

```
# ===== SwitchB（聚合层）=====
system-view
vlan batch 2 to 4 10

# 1) VLAN4 为 Super-VLAN，VLAN2/3 为 Sub-VLAN
vlan 4
 aggregate-vlan
 access-vlan 2 to 3
quit

# 2) Super-VLAN 网关 + Sub-VLAN 间 Proxy ARP
interface Vlanif4
 ip address 10.1.1.1 255.255.255.0
 arp-proxy inter-sub-vlan-proxy enable
quit

# 3) 上行出口与缺省路由
interface Vlanif10
 ip address 10.10.1.1 255.255.255.0
quit
interface GigabitEthernet1/0/1
 port link-type trunk
 port trunk allow-pass vlan 10
quit
interface GigabitEthernet1/0/5
 port link-type trunk
 port trunk allow-pass vlan 2 to 3
quit
ip route-static 0.0.0.0 0.0.0.0 10.10.1.2
return

# ===== SwitchA（接入层，透传 Sub-VLAN）=====
system-view
vlan batch 2 to 3
interface GigabitEthernet1/0/1
 port link-type access
 port default vlan 2
quit
interface GigabitEthernet1/0/2
 port link-type access
 port default vlan 2
quit
interface GigabitEthernet1/0/3
 port link-type access
 port default vlan 3
quit
interface GigabitEthernet1/0/4
 port link-type access
 port default vlan 3
quit
interface GigabitEthernet1/0/5
 port link-type trunk
 port trunk allow-pass vlan 2 to 3
quit
return

# 各 Sub-VLAN 主机共用 10.1.1.0/24 网段、网关 10.1.1.1；验证：display vlan 4
```

## 17. IPSG 防止主机私自更改 IP（静态绑定）

说明：系统视图下用 user-bind static 建立 IP+MAC 静态绑定表，接入口使能 ip source check user-bind enable 后，只有匹配绑定表的报文才能通过，私自改 IP 即断网；可选开启丢包告警。动态绑定场景改用 DHCP Snooping 绑定表（先配示例 2 的 Snooping，再在接口/VLAN 视图使能 ip source check user-bind enable）。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置IPSG防止主机私自更改IP地址示例（静态绑定）"）

```
system-view

# 1) 静态绑定表（系统视图）
user-bind static ip-address 10.0.0.1 mac-address 0001-0001-0001
user-bind static ip-address 10.0.0.11 mac-address 0002-0002-0002

# 2) 接入口使能 IPSG + 丢包告警（阈值 200）
interface GigabitEthernet1/0/1
 ip source check user-bind enable
 ip source check user-bind alarm enable
 ip source check user-bind alarm threshold 200
quit
interface GigabitEthernet1/0/2
 ip source check user-bind enable
 ip source check user-bind alarm enable
 ip source check user-bind alarm threshold 200
quit

return

# 验证：display dhcp static user-bind all
# 绑定表还可带 interface/vlan 参数限定位置；IP/MAC 按实际替换
```

## 18. DHCP 静态绑定（固定 MAC 分配固定 IP）

说明：全局地址池视图下 static-bind ip-address ... mac-address ... 将池内 IP 与主机 MAC 绑定，该主机每次申请都获得固定 IP；绑定后此 IP 租期为无限长。被绑定 IP 不能落在 excluded-ip-address 排除范围内。需要同时下发启动配置文件/文件服务器时可选挂 option-template（先 dhcp option template 创建模板）。接口地址池场景改用接口视图 dhcp server static-bind ip-address ... mac-address ...。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置通过DHCP服务器为IP话机分配IP地址示例"及 static-bind 命令）

```
system-view
dhcp enable

# 1) 网关
interface Vlanif10
 ip address 10.1.1.1 255.255.255.0
quit

# 2) 地址池 + 静态绑定
ip pool pool1
 network 10.1.1.0 mask 255.255.255.0
 gateway-list 10.1.1.1
 dns-list 10.1.1.2
 excluded-ip-address 10.1.1.2 10.1.1.3
 static-bind ip-address 10.1.1.4 mac-address dcd2-fc96-e4c0
quit
interface Vlanif10
 dhcp select global
quit

return

# 验证：display ip pool name pool1
# 原例 static-bind 还带 option-template template1（为 IP Phone 下发 bootfile/next-server），按需添加
```

## 19. Trunk Native VLAN（PVID）

说明：port trunk pvid vlan 修改 Trunk 口缺省 VLAN：收到不带 Tag 的报文划入 PVID，发送 PVID 的报文时剥掉 Tag。两端设备 Trunk 口 PVID 必须一致，否则报文不能正确传输；配置 PVID 后必须用 port trunk allow-pass vlan 放通该 VLAN 才能转发。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置通过DHCP服务器为IP话机分配IP地址示例"接口配置部分及 port trunk pvid vlan 命令）

```
system-view
vlan batch 10
interface GigabitEthernet1/0/1
 port link-type trunk
 port trunk pvid vlan 10
 port trunk allow-pass vlan 10
quit

return

# 对端设备 Trunk 口 PVID 同样改为 10；验证：display current-configuration interface GigabitEthernet1/0/1
```

## 20. DHCP Option 43（为 AP 指定 AC 地址）

说明：AC 与 AP 不同网段时，必须在 AP 的管理地址池内用 Option 43 通告 AC 的 CAPWAP 源 IP，否则 AP 无法发现 AC 上线。sub-option 3 ascii 最直观（多 IP 用英文逗号分隔）；sub-option 1 hex / sub-option 2 ip-address / option 43 hex 为等价写法，建议只选其中一条。参数按实际替换。（来源：华为S12700 V200R020C00 产品文档"配置AP上线-通过配置Option 43字段方式"及 WLAN 三层组网示例 ip pool ap）

```
system-view
dhcp enable

# AP 管理地址池（与 STA 业务地址池分开）
ip pool ap
 network 10.23.100.0 mask 255.255.255.0
 gateway-list 10.23.100.1
 option 43 sub-option 3 ascii 10.45.200.1
quit

return

# 等价写法（任选其一，不要叠加）：
#  option 43 sub-option 2 ip-address 192.168.0.1 192.168.0.2
#  option 43 sub-option 1 hex C0A80001C0A80002
#  option 43 hex 031D3139322e3136382e3139342e35302c3139322e3136382e3139342e3534
# hex 整串格式：03 固定 + 长度(ASCII字符数,含点和逗号) + IP字符串的ASCII码
# 验证：display ip pool name ap
```

> AI生成