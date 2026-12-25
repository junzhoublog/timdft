# H3C Comware 交换机参考示例库

> 来源：V1.0 现网实战示例 + 厂商命令大全。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：system-view 进入视图、interface GigabitEthernet1/0/1、display 查看。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | Bridge-Aggregation（LACP） |
| 2 | DHCP 服务器 + Snooping |
| 3 | NTP 客户端 |
| 4 | SNMPv3 与 Trap |
| 5 | 开启 SSH 登录 |
| 6 | IRF 堆叠（两台） |
| 7 | Syslog 日志主机 |
| 8 | 开启 Web/HTTPS 管理 |
| 9 | 基于端口的 VLAN（跨交换机同 VLAN 互通） |
| 10 | OSPF 多区域（ABR 划分 Area 0/1/2） |
| 11 | 高级 ACL + 时间段报文过滤 |
| 12 | 本地端口镜像 |
| 13 | MSTP 多实例负载分担 |
| 14 | VRRP 单备份组（网关主备） |
| 15 | QinQ 双 VLAN Tag（运营商边缘） |
| 16 | IRF ARP MAD 检测（补充 V1.0 BFD MAD 方案） |
| 17 | IPSG（IPv4 端口绑定：静态+动态） |
| 18 | DHCP 静态绑定（固定 IP 分配） |
| 19 | Trunk Native VLAN（PVID） |
| 20 | DHCP Option 43（自定义选项） |

## 1. Bridge-Aggregation（LACP）

说明：成员口用 port link-aggregation group；聚合口与成员口属性需一致。

```
system-view

# 1) 创建聚合口
interface Bridge-Aggregation 1
 description to-CORE-SW-02
 link-aggregation mode dynamic
 port link-type trunk
 port trunk permit vlan 10 20 30 100
quit

# 2) 成员口加入聚合组
interface GigabitEthernet 1/0/1
 default
 port link-aggregation group 1
quit
interface GigabitEthernet 1/0/2
 default
 port link-aggregation group 1
quit

# 3) 最小激活链路数与负载分担
interface Bridge-Aggregation 1
 link-aggregation selected-port minimum 2
quit
link-aggregation load-sharing mode source-ip destination-ip
# 版本注：R22XX 系统视图全局负载分担为 link-aggregation global load-sharing mode（带 global）；本行为现网较新版本写法
lacp system-priority 32768

return
save force

# 验证：display link-aggregation verbose / display interface Bridge-Aggregation 1
```

## 2. DHCP 服务器 + Snooping

说明：Comware V7 用 dhcp server ip-pool；网关在 VLAN 接口上。

```
system-view
dhcp enable

# 1) 网关
interface Vlan-interface 10
 ip address 192.168.10.1 255.255.255.0
quit

# 2) 地址池
dhcp server ip-pool vlan10
 network 192.168.10.0 mask 255.255.255.0
 gateway-list 192.168.10.1
 dns-list 114.114.114.114 223.5.5.5
 forbidden-ip 192.168.10.1 192.168.10.20
 expired day 3
 option 66 ip-address 10.10.30.9
quit
interface Vlan-interface 10
 dhcp server apply ip-pool vlan10
quit

# 3) DHCP Snooping
dhcp snooping enable
interface GigabitEthernet 1/0/24
 dhcp snooping trust
quit
interface GigabitEthernet 1/0/1
 dhcp snooping enable
quit
# 版本注：R22XX 的 dhcp snooping enable 仅系统视图，接口下不支持/多余（全局已使能）；保留现网写法

return
save force

# 验证：display dhcp server ip-in-use / display dhcp snooping binding
```

## 3. NTP 客户端

说明：V7 语法：ntp-service enable + ntp-service unicast-server。

```
system-view
clock timezone Beijing add 08:00:00
ntp-service enable
ntp-service unicast-server 10.10.10.1
ntp-service source Vlan-interface 100
ntp-service authentication enable
ntp-service authentication-keyid 1 authentication-mode hmac-sha256 cipher Ntp@Key123
# 版本注：R22XX 仅支持 authentication-mode md5，且明文密钥用 simple，即 ntp-service authentication-keyid 1 authentication-mode md5 simple Ntp@Key123；hmac-sha256 为较新版本写法，cipher 后应接密文
ntp-service reliable authentication-keyid 1

info-center timestamp log date precision-time millisecond
# 版本注：R22XX 为 info-center timestamp { boot | date | none }（无 log/precision-time），即 info-center timestamp date；本行为较新版本统一语法
return
save force

# 验证：display ntp-service status / display clock
```

## 4. SNMPv3 与 Trap

说明：V7 用 snmp-agent usm-user v3 ... acl；查看用 display snmp-agent usm-user。
> 版本注（R22XX）：mib-view 用 included/excluded（非 include/exclude）；usm-user 为单行写法 snmp-agent usm-user v3 <user> <group> simple authentication-mode sha <认证密码> privacy-mode aes128 <加密密码> [acl <编号>]（无 group 关键字、不分行，且需先建 group）；community 无 cipher/simple 关键字（snmp-agent community read <团体名> acl <编号>）；acl basic 2000 在 R22XX 为 acl number 2000。本例为现网较新版本分行写法。

```
system-view
snmp-agent
snmp-agent sys-info version v3
snmp-agent mib-view include iso iso

# v3 用户：认证 SHA + 加密 AES128
snmp-agent usm-user v3 monitor_ro group ro-group
snmp-agent usm-user v3 monitor_ro authentication-mode sha
# 认证密码（示例 Snmp@Auth123）
snmp-agent usm-user v3 monitor_ro privacy-mode aes128
# 加密密码
snmp-agent group v3 ro-group privacy read-view iso
snmp-agent usm-user v3 monitor_ro acl 2000

# v2c 兼容（可选，必须限制来源）
snmp-agent sys-info version v3 v2c
snmp-agent community read cipher Snmp@Read123 acl 2000

# Trap 目的主机
snmp-agent target-host trap address udp-domain 10.10.10.2 params securityname monitor_ro v3 privacy
snmp-agent trap enable
snmp-agent trap source Vlan-interface 100

acl basic 2000
 rule 5 permit source 10.10.10.0 0.0.0.255
quit

return
save force

# 验证：display snmp-agent sys-info / display snmp-agent usm-user
```

## 5. 开启 SSH 登录

说明：注意华三密码要不小于10位，密码如果小于10位，提醒用户重新输入符合要求的密码

```
ssh server enable
ssh user admin service-type stelnet authentication-type password
local-user admin
 password simple Admin@1234  
 service-type ssh
 authorization-attribute user-role network-admin
 quit
user-interface vty 0 4
 authentication-mode scheme
 quit
```

## 6. IRF 堆叠（两台）

说明：注意不要缺少脚本里面的y，不然刷脚本的时候没有y确认，脚本就不生效

```
交换机1(Master)

irf member 1 priority 32
interface range Ten-GigabitEthernet 1/0/27 to Ten-GigabitEthernet 1/0/28
 shutdown
 quit
irf-port 1/1
 port group interface Ten-GigabitEthernet 1/0/27
y
 port group interface Ten-GigabitEthernet 1/0/28
y
 quit
interface range Ten-GigabitEthernet 1/0/27 to Ten-GigabitEthernet 1/0/28
 undo shutdown
 quit
save force
irf-port-configuration active

交换机2(Slave)

irf member 1 renumber 2
y
quit
reboot

interface range Ten-GigabitEthernet 2/0/27 to Ten-GigabitEthernet 2/0/28
 shutdown
 quit
irf-port 2/2
 port group interface Ten-GigabitEthernet 2/0/27
y
 port group interface Ten-GigabitEthernet 2/0/28
y
 quit
interface range Ten-GigabitEthernet 2/0/27 to Ten-GigabitEthernet 2/0/28
 undo shutdown
 quit
save force
irf-port-configuration active

MAD BFD 检测配置
vlan 4000
 port GigabitEthernet 1/0/24 GigabitEthernet 2/0/24
 quit
interface vlan-interface 4000
 mad bfd enable
 mad ip add 192.168.253.1 24 member 1
 mad ip add 192.168.253.2 24 member 2
 quit
interface range GigabitEthernet 1/0/24 GigabitEthernet 2/0/24
 undo stp enable
 quit
save force
```

## 7. Syslog 日志主机

说明：V7 用 info-center loghost + info-center source。

```
system-view
info-center enable

# 日志主机
info-center loghost 10.10.10.2
info-center loghost 10.10.10.2 facility local5
info-center source default loghost level informational

# 时间戳 / 序列号 / 缓冲
info-center timestamp log date precision-time millisecond
# 版本注：R22XX 为 info-center timestamp date（无 log/precision-time）；本行为较新版本统一语法
info-center logbuffer size 1024

return
save force

# 验证：display info-center / display logbuffer
```

## 8. 开启 Web/HTTPS 管理

说明：用户角色用 network-admin，HTTPS 默认 443。
> 版本/型号注：R22XX（S5830V2/S5820V2）命令参考未收录 ip http enable / ip https enable，service-type 亦无 http/https，即该型号不支持 Web 网管；本例适用于支持 Web 网管的 H3C 交换机（如 S5130/S5560 等），刷入前先确认设备支持。

```
参考以下脚本开启华三交换机web管理，如果用户要求同时开启ssh，共用用户名密码，可合并配置脚本
ip http enable
ip https enable
local-user admin
 password simple Admin@1234
 authorization-attribute user-role network-admin
 service-type http https
 quit
user-interface vty 0 4
 authentication-mode scheme
 quit
```

## 9. 基于端口的 VLAN（跨交换机同 VLAN 互通）

说明：vlan 视图下 port 加入 Access 口；互联口配 Trunk 并放行相应 VLAN。原例端口为 Ten-GigabitEthernet，按实际端口替换；Device B 配置与 Device A 相同。（来源：S5830V2/S5820V2 配置指导-R22XX「基于端口的VLAN典型配置举例」）

```
system-view

# 1) 创建 VLAN 100，加入接入口
vlan 100
 port ten-gigabitethernet 1/0/1
quit

# 2) 创建 VLAN 200，加入接入口
vlan 200
 port ten-gigabitethernet 1/0/2
quit

# 3) 互联口配 Trunk，放行两个 VLAN
interface ten-gigabitethernet 1/0/3
 port link-type trunk
 port trunk permit vlan 100 200
quit

# 验证：display vlan 100 / display vlan 200
# 同 VLAN 主机配同一网段（原例 192.168.100.0/24、192.168.200.0/24），按实际替换
```

## 10. OSPF 多区域（ABR 划分 Area 0/1/2）

说明：全局 router id 指定路由器 ID；ospf 进程下按 area + network（反掩码）宣告；A/B 为 ABR。各 Vlan-interface 接口 IP 按组网先配好（原例略）。（来源：S5830V2/S5820V2 配置指导-R22XX「OSPF典型配置举例-配置OSPF基本功能」）

```
# ---- Switch A（ABR：Area 0 + Area 1）----
system-view
router id 10.2.1.1
ospf
 area 0
  network 10.1.1.0 0.0.0.255
 quit
 area 1
  network 10.2.1.0 0.0.0.255
 quit
quit

# ---- Switch B（ABR：Area 0 + Area 2）----
system-view
router id 10.3.1.1
ospf
 area 0
  network 10.1.1.0 0.0.0.255
 quit
 area 2
  network 10.3.1.0 0.0.0.255
 quit
quit

# ---- Switch C（Area 1 内部）----
system-view
router id 10.4.1.1
ospf
 area 1
  network 10.2.1.0 0.0.0.255
  network 10.4.1.0 0.0.0.255
 quit
quit

# ---- Switch D（Area 2 内部）----
system-view
router id 10.5.1.1
ospf
 area 2
  network 10.3.1.0 0.0.0.255
  network 10.5.1.0 0.0.0.255
 quit
quit

# 验证：display ospf peer verbose / display ospf routing
# 网段与 router-id 均为原例值，按实际规划替换
```

## 11. 高级 ACL + 时间段报文过滤

说明：time-range 定义工作时间；acl number 3000 制订规则（先允许后拒绝，按顺序匹配）；接口出方向 packet-filter 应用。原例：总裁办任意时间、财务部仅工作时间可访问财务服务器。（来源：S5830V2/S5820V2 配置指导-R22XX「ACL典型配置举例」）

```
system-view

# 1) 时间段：每周工作日 8:00-18:00
time-range work 08:00 to 18:00 working-day

# 2) 高级 ACL 3000
acl number 3000
 rule permit ip source 192.168.1.0 0.0.0.255 destination 192.168.0.100 0
 rule permit ip source 192.168.2.0 0.0.0.255 destination 192.168.0.100 0 time-range work
 rule deny ip source any destination 192.168.0.100 0
quit

# 3) 接口出方向应用过滤
interface ten-gigabitethernet 1/0/1
 packet-filter 3000 outbound
quit

# 验证：display acl 3000（可看规则匹配计数与 Active 状态）
# 网段/服务器地址/端口均为原例值，按实际替换
```

## 12. 本地端口镜像

说明：mirroring-group 1 local 建本地镜像组；mirroring-port 指定源口（both 双向）；monitor-port 指定目的口接监控服务器；目的口建议关闭生成树。（来源：S5830V2/S5820V2 配置指导-R22XX「端口镜像典型配置举例-本地端口镜像配置举例」）

```
system-view

# 1) 创建本地镜像组 1
mirroring-group 1 local

# 2) 源端口（两个部门口，双向镜像）与目的端口（接 Server）
mirroring-group 1 mirroring-port ten-gigabitethernet 1/0/1 ten-gigabitethernet 1/0/2 both
mirroring-group 1 monitor-port ten-gigabitethernet 1/0/3

# 3) 目的端口关闭生成树
interface ten-gigabitethernet 1/0/3
 undo stp enable
quit

# 验证：display mirroring-group all（Status 为 Active）
# 端口号按实际替换；原例为 Ten-GigabitEthernet
```

## 13. MSTP 多实例负载分担

说明：同一 MST 域内各设备域名/实例映射/修订级别必须一致，active region-configuration 激活；按实例指定根桥实现不同 VLAN 走不同路径；最后 stp global enable 全局使能。各设备 VLAN 与 Trunk 口先按组网配好（原例略）。（来源：S5830V2/S5820V2 配置指导-R22XX「生成树典型配置举例-MSTP典型配置举例」）

```
# ---- Device A（汇聚，MSTI 1 根桥）----
system-view
stp region-configuration
 region-name example
 instance 1 vlan 10
 instance 3 vlan 30
 instance 4 vlan 40
 revision-level 0
 active region-configuration
quit
stp instance 1 root primary
stp global enable

# ---- Device B（汇聚，MSTI 3 根桥）----
system-view
stp region-configuration
 region-name example
 instance 1 vlan 10
 instance 3 vlan 30
 instance 4 vlan 40
 revision-level 0
 active region-configuration
quit
stp instance 3 root primary
stp global enable

# ---- Device C（接入，MSTI 4 根桥）----
system-view
stp region-configuration
 region-name example
 instance 1 vlan 10
 instance 3 vlan 30
 instance 4 vlan 40
 revision-level 0
 active region-configuration
quit
stp instance 4 root primary
stp global enable

# ---- Device D（接入，非根桥）----
system-view
stp region-configuration
 region-name example
 instance 1 vlan 10
 instance 3 vlan 30
 instance 4 vlan 40
 revision-level 0
 active region-configuration
quit
stp global enable

# 验证：display stp brief / display stp region-configuration
# 域名 example、VLAN/实例映射均为原例值，按实际替换
```

## 14. VRRP 单备份组（网关主备）

说明：VLAN 接口下 vrrp vrid 建备份组并配虚拟 IP（即主机网关）；优先级高者为 Master；preempt-mode delay 防频繁切换。两台设备配同一 vrid 与虚拟 IP。（来源：S5830V2/S5820V2 配置指导-R22XX「IPv4 VRRP典型配置举例-VRRP单备份组配置举例」）

```
# ---- Switch A（Master，优先级 110）----
system-view
vlan 2
 port ten-gigabitethernet 1/0/5
quit
interface vlan-interface 2
 ip address 10.1.1.1 255.255.255.0
 vrrp vrid 1 virtual-ip 10.1.1.111
 vrrp vrid 1 priority 110
 vrrp vrid 1 preempt-mode delay 5
quit

# ---- Switch B（Backup，优先级 100）----
system-view
vlan 2
 port ten-gigabitethernet 1/0/5
quit
interface vlan-interface 2
 ip address 10.1.1.2 255.255.255.0
 vrrp vrid 1 virtual-ip 10.1.1.111
 vrrp vrid 1 priority 100
 vrrp vrid 1 preempt-mode delay 5
quit

# 验证：display vrrp verbose（State 为 Master/Backup）
# 主机网关指向虚拟 IP 10.1.1.111；地址/优先级按实际替换
```

## 15. QinQ 双 VLAN Tag（运营商边缘）

说明：用户侧口 Trunk + pvid 为运营商外层 VLAN + qinq enable，给用户报文打上外层 Tag；网络侧口配 qinq ethernet-type service-tag 修改外层 TPID 以兼容第三方设备。两端 PE 对称配置。VLAN 100/200 需先创建。（来源：S5830V2/S5820V2 配置指导-R22XX「QinQ典型配置举例-QinQ配置举例」）

```
# ---- PE 1 ----
system-view
# 用户侧口 1：公司 A（内层 VLAN 10-70，外层 VLAN 100）
interface ten-gigabitethernet 1/0/1
 port link-type trunk
 port trunk permit vlan 100 10 to 70
 port trunk pvid vlan 100
 qinq enable
quit
# 网络侧口：外层 TPID 改为 0x8200（对接第三方设备）
interface ten-gigabitethernet 1/0/2
 port link-type trunk
 port trunk permit vlan 100 200
 qinq ethernet-type service-tag 8200
quit
# 用户侧口 2：公司 B（内层 VLAN 30-90，外层 VLAN 200）
interface ten-gigabitethernet 1/0/3
 port link-type trunk
 port trunk permit vlan 200 30 to 90
 port trunk pvid vlan 200
 qinq enable
quit

# ---- PE 2（与 PE 1 对称）----
system-view
interface ten-gigabitethernet 1/0/1
 port link-type trunk
 port trunk permit vlan 200 30 to 90
 port trunk pvid vlan 200
 qinq enable
quit
interface ten-gigabitethernet 1/0/2
 port link-type trunk
 port trunk permit vlan 100 200
 qinq ethernet-type service-tag 8200
quit
interface ten-gigabitethernet 1/0/3
 port link-type trunk
 port trunk permit vlan 100 10 to 70
 port trunk pvid vlan 100
 qinq enable
quit

# 验证：display qinq
# 中间第三方设备互联口需允许 VLAN 100/200 带 Tag 通过；VLAN/TPID 按实际替换
```

## 16. IRF ARP MAD 检测（补充 V1.0 BFD MAD 方案）

说明：IRF 形成后配置；ARP MAD 借助中间设备转发 MAD 报文，无需专用检测链路。需全局开启生成树防环、关闭桥 MAC 立即改变、配置 IRF 域编号；中间设备若也是 IRF，其域编号必须与被检测 IRF 不同。mad arp enable 会提示确认域编号（缺省直接回车）。（来源：S5830V2/S5820V2 配置指导-R22XX「IRF典型配置举例」ARP MAD 部分）

```
# ---- IRF 系统（四成员示例，两成员同理）----
system-view
stp global enable
undo irf mac-address persistent
irf domain 1

# 专用 VLAN 3，成员设备各出一个口加入
vlan 3
 port ten-gigabitethernet 1/0/2 ten-gigabitethernet 2/0/1 ten-gigabitethernet 3/0/2 ten-gigabitethernet 4/0/1
quit
interface vlan-interface 3
 ip address 192.168.2.1 24
 mad arp enable
quit

# ---- 中间设备 Device E（普通二层交换机即可）----
system-view
stp global enable
vlan 3
 port ten-gigabitethernet 1/0/1 to ten-gigabitethernet 1/0/4
quit

# 验证：display mad verbose
# 端口/VLAN/地址均为原例值，按实际替换；与 V1.0 示例 6 的 BFD MAD 二选一
```

## 17. IPSG（IPv4 端口绑定：静态+动态）

说明：接入口下 ip source binding 配静态绑定表项（源 IP+MAC，可选 vlan），再 ip verify source ip-address mac-address 开启过滤，不匹配绑定表的报文被丢弃。动态绑定场景：先开 dhcp snooping enable（见示例 2），再在接入口或 VLAN 接口视图配 ip verify source，依据 DHCP Snooping/中继动态表项过滤。两命令均支持以太网端口/VLAN 接口视图；vlan 参数仅端口视图支持。端口/IP/MAC 按实际替换。（来源：S5830V2/S5820V2 命令参考-R22XX「ip source binding / ip verify source」及配置指导「IPv4 动态绑定功能配置举例」）

```
system-view

# 1) 静态绑定：接入口仅允许指定源 IP+MAC 的报文通过
interface ten-gigabitethernet 1/0/1
 ip source binding ip-address 192.168.0.1 mac-address 0001-0001-0001
 ip verify source ip-address mac-address
quit

# 2) 动态绑定（可选，与 DHCP Snooping 配合）：VLAN 接口视图开启过滤
# interface vlan-interface 100
#  ip verify source ip-address mac-address
# quit

return
save force

# 验证：display ip source binding（静态/动态表项）
# 原例端口为 Ten-GigabitEthernet，按实际端口替换；仅静态表项过滤时 ip verify source 只起开关作用
```

## 18. DHCP 静态绑定（固定 IP 分配）

说明：dhcp server ip-pool 视图下 static-bind 支持两种绑定：client-identifier（客户端 ID）或 hardware-address（MAC），为指定客户端分配固定 IP；掩码长度可省略（采用自然掩码）。R22XX 接口下用 dhcp select server 开启 DHCP 服务器（较新版本用 dhcp server apply ip-pool，见示例 2 版本注）。参数按实际替换。（来源：S5830V2/S5820V2 配置指导-R22XX「静态绑定地址典型配置举例」及命令参考 static-bind）

```
system-view
dhcp enable

# 1) 网关接口开启 DHCP 服务器
interface vlan-interface 2
 ip address 10.1.1.1 255.255.255.128
 dhcp select server
quit

# 2) 地址池：按客户端 ID / MAC 静态绑定
dhcp server ip-pool 0
 static-bind ip-address 10.1.1.5 25 client-identifier 0030-3030-662e-6532-3439-2e38-3035-302d-566c-616e-2d69-6e74-6572-6661-6365-32
 static-bind ip-address 10.1.1.6 25 hardware-address 000f-e249-8050
 dns-list 10.1.1.2
 gateway-list 10.1.1.126
quit

return
save force

# 验证：display dhcp server ip-in-use
# 普通 PC 用 hardware-address 绑定即可；client-identifier 为原例交换机客户端的 ID，按实际替换
```

## 19. Trunk Native VLAN（PVID）

说明：port trunk pvid vlan 修改 Trunk 口缺省 VLAN（缺省为 VLAN 1）：无 Tag 报文划入 PVID，PVID 报文发出时去 Tag。两端 Trunk 口 PVID 必须一致；配置后必须用 port trunk permit vlan 放通该 VLAN 才能转发。在聚合接口视图配置则对所有成员端口生效。参数按实际替换。（来源：S5830V2/S5820V2 命令参考-R22XX「port trunk pvid vlan」）

```
system-view
vlan 100
quit
interface ten-gigabitethernet 1/0/1
 port link-type trunk
 port trunk pvid vlan 100
 port trunk permit vlan 100
quit

return
save force

# 验证：display interface ten-gigabitethernet 1/0/1（看 PVID）
# 对端设备 Trunk 口 PVID 同样改为 100；端口/VLAN 按实际替换
```

## 20. DHCP Option 43（自定义选项）

说明：dhcp server ip-pool 视图下 option <code> 支持 ascii/hex/ip-address 三种内容格式。原例为 PXE 引导服务器场景：hex 串 800B0000020102030402020202 中 80=子选项类型、0B=长度、0000=PXE 服务器类型、02=服务器数目、后跟两个服务器 IP（1.2.3.4 和 2.2.2.2）。为 AP 指定 AC 等其它用途时按厂商要求的子选项格式填充。参数按实际替换。（来源：S5830V2/S5820V2 配置指导-R22XX「自定义选项典型配置举例」及命令参考 option）

```
system-view
dhcp enable
interface vlan-interface 2
 dhcp select server
quit
dhcp server ip-pool 0
 network 10.1.1.0 mask 255.255.255.0
 option 43 hex 800B0000020102030402020202
quit

return
save force

# 等价写法（按客户端要求任选）：
#  option 43 ascii <字符串>
#  option 43 ip-address <IP1> <IP2>
# 验证：display dhcp server ip-in-use
```

> AI生成