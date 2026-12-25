# 锐捷 RGOS 交换机参考示例库

> 来源：V1.0 现网实战示例 + 厂商命令大全。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：configure terminal 进入、interface GigabitEthernet 0/1、show running-config 查看、write 保存；注释用 !。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | AggregatePort（LACP） |
| 2 | DHCP 服务器 + Snooping |
| 3 | NTP 客户端 |
| 4 | SNMPv3 与 Trap |
| 5 | 开启 SSH 登录 |
| 6 | VSU 虚拟交换单元（两台） |
| 7 | Syslog 日志主机 |
| 8 | 开启 Web 管理 |
| 9 | VLAN access/trunk 与 VLAN 裁剪 |
| 10 | ACL 限制管理访问（只允许指定网段 Telnet/SSH） |
| 11 | OSPF 多区域 + 重分发静态路由 |
| 12 | 端口镜像 SPAN（多对一） |
| 13 | MSTP 多实例负载分担 |
| 14 | VRRP 网关备份（双核心） |
| 15 | RLDP 环路检测 + BPDU Guard |
| 16 | IPSG IP 源防护（ip verify source port-security） |
| 17 | DHCP 静态绑定（固定终端固定 IP） |
| 18 | Trunk Native VLAN |
| 19 | DHCP Option 138/43（AP 发现 AC） |
| 20 | QinQ（dot1q-tunnel 双层标签） |

## 1. AggregatePort（LACP）

说明：锐捷聚合口叫 AggregatePort；成员口用 port-group 加入；trunk 裁剪用 only/add/remove 关键字写法；lacp short-timeout 在成员物理口上配置（来源：锐捷无线WLAN产品一本通11.X，动态聚合口作业务出口章节）。

```
configure terminal

! 1) 创建聚合口
interface AggregatePort 1
 description to-CORE-SW-02
 switchport mode trunk
 switchport trunk allowed vlan only 10,20,30,100
 exit

! 2) 成员口加入（LACP 动态）+ 短超时（在成员物理口上配置）
interface range GigabitEthernet 0/1-2
 port-group 1 mode active
 lacp short-timeout
 exit

! 3) 负载分担
aggregateport load-balance src-dst-ip

end
write

! 验证：show aggregatePort summary / show lacp summary
! 注：trunk 裁剪亦可用实施一本通写法：switchport trunk allowed vlan remove 1-4094 后 add 10,20,30,100
```

## 2. DHCP 服务器 + Snooping

说明：锐捷用 service dhcp + ip dhcp pool；Snooping 上行口设 trust。

```
configure terminal
service dhcp

! 1) 网关
interface vlan 10
 ip address 192.168.10.1 255.255.255.0
 exit

! 2) 地址池
ip dhcp pool vlan10
 network 192.168.10.0 255.255.255.0
 default-router 192.168.10.1
 dns-server 114.114.114.114 223.5.5.5
 lease 3 0 0
 option 66 ip 10.10.30.9
 exit
ip dhcp excluded-address 192.168.10.1 192.168.10.20

! 3) DHCP Snooping（所有口缺省 untrust，上行口设 trust）
ip dhcp snooping
interface GigabitEthernet 0/24
 ip dhcp snooping trust
 exit
! 注：实施一本通未收录 ip dhcp snooping limit rate 限速命令，如需限速先用设备 ? 核实

end
write

! 验证：show ip dhcp binding / show ip dhcp snooping binding
```

## 3. NTP 客户端

说明：锐捷 ntp server 指定服务器（source 参数指定发包源接口）；clock timezone 设北京时间（东八区，无 add 关键字）；ntp update-calendar 同步硬件时钟（来源：锐捷交换产品实施一本通V5.1，NTP章节）。

```
configure terminal
clock timezone BJ 8 0
ntp authentication-key 1 md5 Ntp@Key123
ntp authenticate
ntp trusted-key 1
ntp server 10.10.10.1 key 1 source vlan 100
ntp update-calendar
end
write

! 验证：show ntp status / show clock
```

## 4. SNMPv3 与 Trap

说明：锐捷 v3 用 snmp-server user ... auth md5 priv des56（手册口径；较新版本是否支持 auth sha / priv aes128 以设备 ? 核实）；团体字方案仅作兼容。

```
configure terminal
snmp-server enable traps
snmp-server view iso-view 1.3.6.1 include

! 1) v3 用户：认证 MD5 + 加密 DES56（手册口径）
snmp-server group ro-group v3 priv read iso-view
snmp-server user monitor_ro ro-group v3 auth md5 Snmp@Auth123 priv des56 Snmp@Priv123

! 2) v2c 兼容（可选，必须限制来源）
snmp-server community Snmp@Read123 ro MGMT-ACL

! 3) Trap 目的主机
snmp-server host 10.10.10.2 traps version 3 priv monitor_ro

! 4) 限制来源 ACL
ip access-list standard MGMT-ACL
 permit 10.10.10.0 0.0.0.255
 deny any
 exit

end
write

! 验证：show snmp / show snmp user
```

## 5. 开启 SSH 登录

说明：先 enable secret 再开 SSH；VTY 用 login local 走本地账号。ip ssh time-out/authentication-retries 为现网常用参数（手册未收录，刷入前可用 ? 核实）。

```
configure terminal
hostname CORE-SW-01

! 1) 管理 VLAN 与地址
vlan 100
 name MGMT
exit
interface vlan 100
 ip address 192.168.100.2 255.255.255.0
exit
ip route 0.0.0.0 0.0.0.0 192.168.100.1

! 2) 特权密码与本地用户
enable secret level 15 Admin@12345
username netadmin privilege 15 password Admin@12345

! 3) 开启 SSH 服务
enable service ssh-server
crypto key generate rsa modulus 2048
! 手册口径：crypto key generate rsa 后交互输入模数（How many bits in the modulus [512]: 2048）；不支持内联 modulus 时改用交互式
ip ssh version 2
ip ssh authentication-retries 3
ip ssh time-out 60

! 4) VTY 只允许 SSH 登录
line vty 0 4
 login local
 transport input ssh
 exec-timeout 10 0
exit

! 5) 限制来源并关闭 Telnet
ip access-list standard MGMT-ACL
 permit 10.10.0.0 0.0.255.255
 deny any
exit
line vty 0 4
 access-class MGMT-ACL in
exit
no enable service telnet-server

end
write

! 验证：show ip ssh / show users
```

## 6. VSU 虚拟交换单元（两台）

说明：VSU 需要 switch virtual domain + 成员优先级 + VSL 端口（vsl-port 为全局视图，port-member 每条一个接口）；配置保存后在特权模式执行 switch convert mode virtual 切换 VSU 模式（设备自动重启，无需手动 reload）；VSU 建立后用 BFD 做双主机检测（BFD 口只需 no switchport，无需配 IP）（来源：锐捷交换产品实施一本通V5.1，VSU章节）。

```
! ===== 设备1（计划主）=====
configure terminal
switch virtual domain 10
 switch 1
 switch 1 priority 200
 switch 1 description SW1
 exit
vsl-port
 port-member interface TenGigabitEthernet 0/49
 port-member interface TenGigabitEthernet 0/50
 exit
end
write
switch convert mode virtual
y
! 按提示确认（部分版本还会询问是否从备份恢复配置，选 no 清空重配）；设备自动重启组建 VSU

! ===== 设备2（计划备）=====
configure terminal
switch virtual domain 10
 switch 2
 switch 2 priority 100
 switch 2 description SW2
 exit
vsl-port
 port-member interface TenGigabitEthernet 0/49
 port-member interface TenGigabitEthernet 0/50
 exit
end
write
switch convert mode virtual
y

! ===== VSU 建立后：BFD 双主机检测（在主机上配置）=====
configure terminal
interface TenGigabitEthernet 1/0/47
 no switchport
 exit
interface TenGigabitEthernet 2/0/47
 no switchport
 exit
switch virtual domain 10
 dual-active detection bfd
 dual-active bfd interface TenGigabitEthernet 1/0/47
 dual-active bfd interface TenGigabitEthernet 2/0/47
 exit
end
write

! 验证：show switch virtual role / show switch virtual dual-active summary
```

## 7. Syslog 日志主机

说明：锐捷用 logging server + logging buffered；级别用数字（6=informational）；源接口用 logging source interface；发 syslog 必须开时间戳或序号开关（来源：锐捷交换产品实施一本通V5.1 / RSR一本通V5.4，日志章节）。

```
configure terminal
logging on

! 日志主机与级别（6=informational）
logging server 10.10.10.2
logging trap 6
logging source interface vlan 100

! 本地缓冲与时间戳（缓冲推荐 128K=131072）
logging buffered 131072 6
service timestamps log datetime msec

end
write

! 验证：show logging
```

## 8. 开启 Web 管理

说明：Web 管理用 enable service web-server http/https；本地账号登录必须配 ip http authentication local 且用户需 15 级权限；手册口径 HTTPS 无需手动配置证书（来源：锐捷交换产品实施一本通V5.1，WEB登录章节）。

```
configure terminal

! 1) Web 用户与权限（web 管理需要 15 级权限）
username webadmin privilege 15 password Web@12345

! 2) 开启 HTTP / HTTPS，指定本地认证
enable service web-server http
enable service web-server https
ip http authentication local
ip http port 80

! 3) 关闭明文 HTTP
no enable service web-server http

end
write

! 验证：show service 确认 web 服务开启；浏览器 https://管理IP 登录
! 注：手册未收录 ip http access-class / ip http secure-port / crypto pki 自签名证书命令；
!      如需限制管理来源，请在上级设备/防火墙做 ACL，或用 ? 核实设备支持情况
```

## 9. VLAN access/trunk 与 VLAN 裁剪

说明：access 口用 switchport access vlan；trunk 口默认放通所有已创建 VLAN，项目实施务必做 trunk 裁剪只放通业务 VLAN，避免广播泛洪拥塞（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
configure terminal

! 1) 创建业务 VLAN
vlan 100
 exit

! 2) access 口（原 trunk 口改 access 须先 switchport mode access 才生效）
interface GigabitEthernet 1/10
 switchport mode access
 switchport access vlan 100
 exit

! 3) trunk 口
interface TenGigabitEthernet 1/45
 switchport mode trunk
 exit

! 4) trunk VLAN 裁剪（必配）：只放通 vlan 5,10,20-30，裁掉其余
interface GigabitEthernet 1/1
 switchport mode trunk
 switchport trunk allowed vlan remove 1-4,6-9,11-19,31-4094
 exit

end
write

! 验证：show vlan / show interfaces trunk
```

## 10. ACL 限制管理访问（只允许指定网段 Telnet/SSH）

说明：扩展 ACL 匹配管理员网段，在 line vty 下用 access-class in 调用；前提是已能正常 telnet/SSH 到设备（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
configure terminal

! 1) 扩展 ACL：只允许 192.168.10.0/24 管理
ip access-list extended 100
 5 permit ip 192.168.10.0 0.0.0.255 any
 exit

! 2) VTY 调用
line vty 0 4
 login
 password ruijie
 access-class 100 in
 exit

end
write

! 验证：show access-lists
```

## 11. OSPF 多区域 + 重分发静态路由

说明：router ospf 进程下 network 反掩码+area 宣告（同链路两端 area 必须一致）；点到点以太网互联口建议改 ip ospf network point-to-point 加快收敛；重分发静态路由必须加 subnets，否则只重分发主类网络（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
configure terminal

! 1) 三层互联口与 loopback（示例 SW3）
interface GigabitEthernet 0/26
 no switchport
 ip address 192.168.2.2 255.255.255.0
 exit
interface GigabitEthernet 0/25
 no switchport
 ip address 192.168.3.1 255.255.255.0
 exit
interface loopback 0
 ip address 3.3.3.3 255.255.255.255
 exit

! 2) OSPF 多区域宣告
router ospf 1
 network 192.168.2.2 0.0.0.0 area 0
 network 192.168.3.1 0.0.0.0 area 2
 exit

! 3) 点到点互联口加快收敛（链路两端都要改）
interface GigabitEthernet 0/25
 ip ospf network point-to-point
 exit

! 4) 重分发静态路由（必须加 subnets）
ip route 10.1.2.0 255.255.255.0 192.168.11.2
router ospf 1
 redistribute static subnets
 exit

end
write

! 验证：show ip ospf neighbor / show ip route ospf
```

## 12. 端口镜像 SPAN（多对一）

说明：monitor session 指定源口（both 双向 / rx 入 / tx 出）与目的口；11.x 目的口必须加 switch 关键字，目的口才能同时访问外网（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
configure terminal

! 源口 g0/1、g0/2 双向流量镜像到目的口 g0/24（接监控服务器）
monitor session 1 source interface GigabitEthernet 0/1 both
monitor session 1 source interface GigabitEthernet 0/2 both
monitor session 1 destination interface GigabitEthernet 0/24 switch

end
write

! 验证：查看端口镜像状态（show monitor session，以设备 ? 帮助为准）
! 只镜像入方向把 both 改 rx，只镜像出方向改 tx
```

## 13. MSTP 多实例负载分担

说明：spanning-tree 开启（默认 mst 模式）；spanning-tree mst configuration 下 instance 映射 VLAN；两台核心对不同实例设不同优先级（越小越优先，默认 32768），实现 VLAN 级负载分担（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
! ===== 核心A（vlan10,20 的根桥在A）=====
configure terminal
vlan 10
vlan 20
vlan 30
vlan 40
 exit
spanning-tree
spanning-tree mst configuration
 instance 1 vlan 10,20
 instance 2 vlan 30,40
 exit
spanning-tree mst 1 priority 4096
interface FastEthernet 0/1
 switchport mode trunk
 exit
interface FastEthernet 0/2
 switchport mode trunk
 exit
end
write

! ===== 核心B（vlan30,40 的根桥在B）=====
configure terminal
vlan 10
vlan 20
vlan 30
vlan 40
 exit
spanning-tree
spanning-tree mst configuration
 instance 1 vlan 10,20
 instance 2 vlan 30,40
 exit
spanning-tree mst 2 priority 4096
interface FastEthernet 0/1
 switchport mode trunk
 exit
interface FastEthernet 0/2
 switchport mode trunk
 exit
end
write

! 验证：show spanning-tree summary / show spanning-tree mst configuration
```

## 14. VRRP 网关备份（双核心）

说明：SVI 接口配 vrrp <组> ip 虚拟网关；priority 越大越优先（默认 100）；可 track 上行口，口 down 时优先级默认减 10 触发主备切换（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
! ===== 核心A（主，priority 120）=====
configure terminal
vlan 10
 exit
interface vlan 10
 ip address 192.168.10.254 255.255.255.0
 vrrp 1 ip 192.168.10.1
 vrrp 1 priority 120
 exit
end
write

! ===== 核心B（备，默认 priority 100）=====
configure terminal
vlan 10
 exit
interface vlan 10
 ip address 192.168.10.253 255.255.255.0
 vrrp 1 ip 192.168.10.1
 exit
end
write

! 可选：track 上行口（口 down 优先级默认减10，低于100被抢占）
! interface vlan 10
!  vrrp 1 track GigabitEthernet 0/22

! 验证：show vrrp brief / show vrrp 1
```

## 15. RLDP 环路检测 + BPDU Guard

说明：全局 rldp enable，下联口 rldp port loop-detect shutdown-port 检测环路并 shutdown 端口；errdisable recovery interval 设自动恢复时间；不要在上联口开 RLDP；配合 STP 的 bpduguard+portfast（须先开 STP），上联口开 bpdufilter 防止 STP 报文影响核心（来源：锐捷交换产品实施一本通V5.1）。参数按实际替换。

```
configure terminal

! 1) RLDP 环路检测（只在下联 PC/HUB 口开启）
rldp enable
interface range GigabitEthernet 0/1-24
 rldp port loop-detect shutdown-port
 exit
errdisable recovery interval 300

! 2) 配合 STP：下联口 portfast+bpduguard，上联口 bpdufilter
spanning-tree
interface range GigabitEthernet 0/1-24
 spanning-tree bpduguard enable
 spanning-tree portfast
 exit
interface GigabitEthernet 0/25
 spanning-tree bpdufilter enable
 exit

end
write

! 验证：show rldp / 立即恢复被 disable 的口：rldp reset
```

## 16. IPSG IP 源防护（ip verify source port-security）

说明：接入交换机全局开 ip dhcp snooping、上联口设 trust，下联用户口开 ip verify source port-security（源 IP+MAC 检测，把 Snooping 表写入地址绑定数据库）。手册明确要求用 port-security 写法，不要用仅绑 IP 的 ip verify source（部分产品只绑 IP 会异常）；静态 IP 终端在全局用 ip source binding <mac> vlan <id> <ip> interface <口> 手动加绑定后同样在接口开启检测；下挂级联交换机的口不要开 IPSG，应部署在最靠近用户的接入层（来源：锐捷交换产品实施一本通V5.1，IP Source Guard 章节，行号 14566-14591）。参数按实际替换。

```
configure terminal

! 1) 全局开启 DHCP Snooping（动态终端先建立绑定表）
ip dhcp snooping

! 2) 上联核心/DHCP 服务器方向设信任口
interface GigabitEthernet 0/24
 ip dhcp snooping trust
 exit

! 3) 下联用户口开启源 IP+MAC 检测（必须带 port-security）
interface range GigabitEthernet 0/1-2
 ip verify source port-security
 exit

! 4) 静态 IP 终端：全局手动加绑定条目，再在该口开启检测
ip source binding 001a.a2bc.3a4d vlan 10 192.168.10.5 interface GigabitEthernet 0/15
interface GigabitEthernet 0/15
 ip verify source port-security
 exit

end
write

! 验证：show ip dhcp snooping binding / 地址绑定数据库（具体 show 命令以设备 ? 为准）
! 注：IPSG 只检查 IP 报文不检查 ARP 报文；级联口不要开，避免重复消耗硬件绑定表项
```

## 17. DHCP 静态绑定（固定终端固定 IP）

说明：为固定 MAC 终端分配固定 IP 需单独建一个地址池（一个池只能绑定一个终端，10 个终端建 10 个池）；池内用 client-identifier 01+MAC（以太网类型 01 前缀，注意格式）或 hardware-address <mac> 二选一绑定 MAC，再用 host <ip> <mask> 指定固定地址（来源：锐捷交换产品实施一本通V5.1，固定终端获取固定地址章节，行号 6973-7010）。MAC/IP/网段按实际替换。

```
configure terminal
service dhcp

! 1) 用户网关（地址按实际替换）
interface vlan 10
 ip address 192.168.1.254 255.255.255.0
 exit

! 2) 为该终端单独建池：hardware-address 绑 MAC + host 指定固定 IP
ip dhcp pool P_192.168.1.1
 hardware-address 0021.cccf.6f70
 host 192.168.1.1 255.255.255.0
 lease 1 0 0
 dns-server 202.116.64.2 202.116.64.3
 default-router 192.168.1.254
 exit

! 另一种绑定写法（与 hardware-address 二选一）：
! client-identifier 0100.21cc.cf6f.70
! （网络类型 01 + MAC，点分格式注意每段位数）

end
write

! 验证：show ip dhcp binding / 终端 ipconfig /all 确认获取到固定地址
```

## 18. Trunk Native VLAN

说明：trunk 口用 switchport trunk native vlan <id> 指定缺省 VLAN（native VLAN 流量不带 tag 转发），须保证 native VLAN 已创建且在 trunk 许可列表内；配合 allowed vlan remove/add 做裁剪。典型场景：IP 电话语音 VLAN 与 PC 数据 VLAN 分离、AP 管理 VLAN 走 native（来源：锐捷交换产品实施一本通V5.1，Voice VLAN 章节行号 8247-8254、QinQ 管理 VLAN 章节行号 19251）。VLAN/接口按实际替换。

```
configure terminal

! 1) 创建 VLAN（native VLAN 与业务 VLAN 都要创建）
vlan 5
 exit
vlan 2
 exit

! 2) trunk 口指定 native VLAN 并裁剪许可列表
interface GigabitEthernet 0/1
 switchport mode trunk
 switchport trunk native vlan 5
 switchport trunk allowed vlan remove 2
 exit

end
write

! 验证：show interfaces trunk / show vlan
! 注：native VLAN 两端须一致，否则会产生 VLAN 泄漏；上联口裁剪写法见示例 9
```

## 19. DHCP Option 138/43（AP 发现 AC）

说明：AP 管理地址池内用 option 138 ip <AC地址> 下发 AC 的 loopback 0 隧道地址，AP 据此跨三层发现 AC；11.x 版本 AP 也支持 option 43 ip <AC地址>。option 字段、网段、网关必须配置正确，否则 AP 拿不到 DHCP 信息无法建隧道；主备 AC 场景可下发多个 AC loopback 地址（来源：锐捷无线WLAN产品一本通11.X，行号 27725-27741、35228-35234、26423-26431；交换实施一本通未收录 option 138，RGOS 语法一致）。AC 地址/网段按实际替换。

```
configure terminal
service dhcp

! 1) AP 管理 VLAN 网关（不配地址 AP 将获取不到 IP）
interface vlan 10
 ip address 192.168.10.1 255.255.255.0
 exit

! 2) AP 地址池：option 138 指向 AC 的 loopback 0 地址
ip dhcp pool ap_pool
 network 192.168.10.0 255.255.255.0
 default-router 192.168.10.1
 option 138 ip 1.1.1.1
 exit

! 11.x AP 也可用 option 43（二选一，按 AC 要求）：
! option 43 ip 1.1.1.1

! 3) 到达 AC loopback 的路由（按实际组网替换）
ip route 1.1.1.1 255.255.255.255 192.168.30.2

end
write

! 验证：show ip dhcp binding / AP 侧确认获取到 option 138 字段并建立隧道
! 注：AC 经 NAT 映射时 option 138 填映射后的公网地址，并在出口映射 UDP 5246/5247
```

## 20. QinQ（dot1q-tunnel 双层标签）

说明：汇聚交换机下联接入的口设 switchport mode dot1q-tunnel，对用户上来的报文（无论是否带 tag）统一封装外层服务商 Tag；switchport dot1q-tunnel native vlan 指定外层缺省 VID，allowed vlan add untagged 让回程流量剥外层 Tag；上联运营商口设 switchport mode uplink（特殊 trunk，出方向报文全带 tag），对接华为等第三方设备时可用 frame-tag tpid 9100 改 TPID（锐捷缺省 0x8100）。开启 QinQ 后报文加 4 字节外层 Tag，运营商网络各接口 MTU 建议至少 1504（来源：锐捷交换产品实施一本通V5.1，基本 QinQ 章节，行号 19140-19179）。VLAN/接口按实际替换。

```
configure terminal

! 1) 创建运营商分配的外层 VLAN
vlan 1000
 exit

! 2) 下联接入交换机的口启用基本 QinQ
interface GigabitEthernet 0/1
 switchport mode dot1q-tunnel
 switchport dot1q-tunnel native vlan 1000
 switchport dot1q-tunnel allowed vlan add untagged 1000
 exit

! 3) 上联运营商网络口设 uplink
interface GigabitEthernet 0/2
 switchport mode uplink
 ! 可选：对接第三方设备改 TPID（华为缺省 0x9100）
 frame-tag tpid 9100
 exit

end
write

! 验证：show interfaces dot1q-tunnel
! 注：uplink 若用 trunk/hybrid 口，其 native vlan 不要设为 tunnel 口缺省 vlan（出方向会剥 tag）；
!      QinQ 设备无需创建用户内层 VLAN；开启 igmp snooping 需用 SVGL 共享模式
```

> AI生成