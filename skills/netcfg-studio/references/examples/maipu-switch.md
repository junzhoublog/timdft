# 迈普 S4220 交换机参考示例库（MyPower S4220 系列，MyPower OS）

> 来源：《MyPower S4220-S4320系列交换机命令手册V5.1》（厂商命令大全提取文本核实）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：configure terminal 进入、interface gigabitethernet 0/1、show running-config 查看、write 保存（特权模式，需输 y 确认）；注释用 !。以下命令均已按手册核实；迈普与 Cisco 形似但有关键差异（user 而非 username、link-aggregation 而非 channel-group、dhcp-snooping 带连字符），不要凭 Cisco 经验类推。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | VLAN 与接口配置 |
| 2 | 开启 SSH 登录 |
| 3 | DHCP 服务器 + Snooping |
| 4 | 链路聚合（LACP） |
| 5 | SNMPv3（含 Trap/Inform 上报） |
| 6 | NTP 时间同步 |
| 7 | Syslog 日志服务器 |
| 8 | OSPF |
| 9 | ACL（标准/扩展 + 应用） |
| 10 | STP/RSTP/MSTP 生成树 |
| 11 | VRRP 网关冗余 |
| 12 | 端口镜像 |
| 13 | IPSG 源地址校验 |

## 1. VLAN 与接口配置

说明：迈普 VLAN 写法接近 Cisco IOS：config 模式下 vlan <id> 创建（支持 vlan 10,20 批量），VLAN 模式下 name 命名；接口下 switchport mode access/trunk。注意 trunk 放行必须带 add 关键字，缺省仅允许 VLAN1。

```
configure terminal

! 1) 创建 VLAN
vlan 10
 name Office
 exit
vlan 20
 name Guest
 exit

! 2) 接入口
interface gigabitethernet 0/1
 switchport mode access
 switchport access vlan 10
 exit

! 3) 上联 Trunk（缺省仅允许 VLAN1，放行必须用 add；VLAN 需先创建）
interface gigabitethernet 0/24
 switchport mode trunk
 switchport trunk allowed vlan add 10,20
 exit

! 4) 管理 VLAN 网关（三层型号支持）
interface vlan 10
 ip address 192.168.10.1 255.255.255.0
 exit

end
write

! 验证：show vlan / show interface switchport brief
! 手册核实（4.1.17 vlan / 4.1.6 name）：全局 vlan <id> 创建并进入 VLAN 模式，无 vlan database 模式；Access 口 switchport access vlan 加入未创建的 VLAN 会自动创建
```

## 2. 开启 SSH 登录

说明：本地用户用 user 命令（不是 Cisco 的 username）；ssh hostKey length 设密钥长度；ip ssh server 使能 SSH（缺省仅支持 SSHv2）。VTY 用 login local 走本地账号。

```
configure terminal

! 1) 本地用户（手册 3.1.21 user：password 0 为明文密码，privilege 缺省 1，需显式提权）
user admin password 0 Admin@1234
user admin privilege 15

! 2) 密钥长度与 SSH 使能（手册 2.1.3 ssh hostKey / 2.1.1 ip ssh server）
ssh hostKey length 2048
ip ssh server
! 手册核实：ip ssh server 缺省仅支持 SSHv2（无需 ip ssh version 2）；密钥长度缺省 1024，用 ssh hostKey length 调整；手册无 crypto key generate rsa 命令

! 3) 关闭 Telnet，只保留 SSH（手册 2.1.6 telnet server；无 transport input 命令）
telnet server disable

! 4) VTY 本地认证（vty 编号 0~15，telnet/ssh 共用；SSH 缺省即 login local）
line vty 0 4
 login local
 exec-timeout 10 0
 exit

end
write

! 验证：show users（手册无 show ip ssh 命令）
```

## 3. DHCP 服务器 + Snooping

说明：手册收录 DHCP Server（ip dhcp pool 等），服务开关为 ip dhcp service（缺省已开启）。Snooping 命令为 dhcp-snooping（带连字符，无 ip 前缀），上行口设 trust。

```
configure terminal

! 1) DHCP 服务与地址池（手册 3.1.17：ip dhcp service 缺省已开启）
ip dhcp service
ip dhcp pool vlan10
 network 192.168.10.0 255.255.255.0
 default-router 192.168.10.1
 dns-server 114.114.114.114 223.5.5.5
 lease 3 0 0
 exit
ip dhcp excluded-address 192.168.10.1 192.168.10.20
! 手册核实：S4220/S4320 V5.1 手册收录 DHCP Server 全套命令（network/default-router/dns-server/lease/excluded-address）；lease 格式为 天 [时 [分]]

! 2) DHCP Snooping 防私接（手册 5.1.1：全局 dhcp-snooping 使能，缺省关闭）
dhcp-snooping
interface gigabitethernet 0/24
 dhcp-snooping trust
 exit
interface gigabitethernet 0/1
 dhcp-snooping rate-limit 20
 exit

end
write

! 验证：show ip dhcp binding / show dhcp-snooping（手册 5.2.4，无 database 关键字；可加 interface <口> 看指定端口 trust/rate-limit）
! 注：dhcp-snooping rate-limit 取值 1~80pps，缺省 40，仅对非信任口生效
```

## 4. 链路聚合（LACP）

说明：迈普聚合用 link-aggregation（不是 Cisco 的 channel-group/port-channel）：全局创建汇聚组并指定模式，接口下加入，VLAN/trunk 在汇聚组配置模式下配。

```
configure terminal

! 1) 创建动态汇聚组（手册 1.1.8：link-aggregation <1~32> mode lacp；静态用 mode manual；每组最多 8 个成员口）
link-aggregation 1 mode lacp

! 2) 成员口加入（手册 1.1.4：active 主动/passive 被动仅用于动态组，manual 仅用于静态组；加入后端口原 VLAN 等配置被清除）
interface gigabitethernet 0/23
 link-aggregation 1 active
 exit
interface gigabitethernet 0/24
 link-aggregation 1 active
 exit

! 3) 汇聚组配置模式下配 trunk（手册 3.1.1：link-aggregation <id> 进入汇聚组模式）
link-aggregation 1
 switchport mode trunk
 switchport trunk allowed vlan add 10,20
 exit

end
write

! 验证：show link-aggregation brief / show link-aggregation 1
! 手册核实：迈普无 channel-group/port-channel/etherchannel 命令；聚合口即汇聚组 link-aggregation <id>，成员口 VLAN 配置需在汇聚组模式下做
```

## 5. SNMPv3（含 Trap/Inform 上报）

说明：SNMP 服务缺省关闭，须先 snmp-server start 使能（手册 8.1.15）。v3 按 视图→组→用户 顺序配置；组安全级别 authpriv=认证+加密。注意 snmp-server host 只支持 v1/v2 团体名 Trap，v3 上报走 AddressParam/TargetAddress/notify 三件套。参数（组名/用户名/密码/网管 IP）按实际替换。

```
configure terminal

! 1) 使能 SNMP 服务（手册 8.1.15：缺省关闭）
snmp-server start

! 2) 视图（手册 8.1.19：缺省已有 default 视图，OID 1.3.6.1 include；此处自定义全网管视图）
snmp-server view viewAll 1.3.6.1 include

! 3) v3 组（手册 8.1.9：authpriv 认证+加密 / authnopriv 只认证 / noauth 不认证不加密）
snmp-server group grp-v3 v3 authpriv read viewAll

! 4) v3 用户（手册 8.1.18：认证 md5/sha，加密仅 des；先有认证才能配加密；密码按实际替换）
snmp-server user nmsuser grp-v3 v3 auth sha Auth@1234 encrypt des Priv@1234

! 5) v1/v2c Trap 上报（手册 8.1.10：host 仅支持 version 1/2 团体名方式；缺省 public/version 2，勿用默认团体字）
snmp-server host 192.168.100.100 traps Trap@1234 version 2
snmp-server enable traps
snmp-server trap-source 192.168.100.2
! 手册核实：trap-source 必须是设备已存在的接口 IP；enable traps 不带模块名则使能全部模块

! 6) （可选）v3 Inform 上报链（手册 8.1.1/8.1.16/8.1.13：地址参数→目的地址→通告→过滤映射）
snmp-server AddressParam mp-param v3 nmsuser authpriv
snmp-server TargetAddress mp-target 192.168.100.100 162 mp-param tag1 10 3
snmp-server notify notify n1 tag1 inform
snmp-server notify filter f1 1.3.6.1 include
snmp-server notify profile f1 mp-param
! 手册核实：TargetAddress 参数依次为 名称 目的IP UDP端口 地址参数名 标记列表 超时(2~30s) 重传次数(1~6)；notify 的 taglist 须与 TargetAddress 标记一致；inform 可去掉改为 trap

end
write

! 验证：show snmp-server user / show snmp-server group / show snmp-server Host / show snmp-server View
! 来源：命令手册 8.1 SNMP 配置命令（8.1.1~8.1.19）、8.2 监控命令，均已逐条核实
```

## 6. NTP 时间同步

说明：clock timezone 设时区（缺省 UTC+0）；ntp server 即启用 NTP 客户端（缺省未启用，version 缺省 4）。可选 MD5 认证。参数（服务器 IP/密钥）按实际替换。

```
configure terminal

! 1) 时区（手册 7.1.3：东 8 区偏移 +8，示例 clock timezone BEIJING 8）
clock timezone BEIJING 8

! 2) NTP 服务器（手册 4.1.5：ntp server 启用客户端；可配多台；version 1~4 缺省 4）
ntp server 192.168.100.10
ntp server 192.168.100.11

! 3) 指定 NTP 报文源接口（手册 4.1.6：示例 ntp source vlan2，接口名按实际替换）
ntp source vlan100

! 4) （可选）NTP 认证（手册 4.1.7 举例：authenticate + authentication-key + trusted-key 三步）
ntp authenticate
ntp authentication-key 1 md5 Ntp@1234
ntp trusted-key 1
! 启用认证后需 ntp server <ip> key 1 关联密钥，只与提供受信密钥的服务器同步

end
write

! 验证：show ntp status（手册 4.2.2：Clock is synchronized 表示已同步）
! 无 NTP 服务器时手工设时间（特权模式，手册 7.1.2：clock 年 月 日 时 分 秒）：clock 2026 12 23 14 30 0
! 来源：命令手册 NTP 章节 4.1.5~4.1.7 / 4.2.2、系统时钟 7.1.2~7.1.3，均已核实
```

## 7. Syslog 日志服务器

说明：日志服务器命令为 logging <服务器IP>（手册条目名 logging logging-server，举例即 logging 192.168.1.101 ...）；缺省 UDP 514、最低级别 5（notifications）。logging trap 缺省已开启。日志级别 0~7，数值越小越紧急。参数（服务器 IP/源 IP）按实际替换。

```
configure terminal

! 1) 日志服务器（手册 9.1.10：缺省端口 514、级别 5；可加 port 改端口；级别名 informational=6）
logging 192.168.100.100 informational

! 2) 日志发送开关（手册 9.1.15：缺省已开启，显式写出便于核查）
logging trap

! 3) 指定日志源地址（手册 9.1.14：必须是设备已存在的接口 IP）
logging source-ip 192.168.100.2

! 4) 日志设施类型（手册 9.1.6：缺省 local7，按需改）
logging facility local7

! 5) 内存日志与时间戳（手册 9.1.1 / 9.1.17：buffer 缺省开启级别 5；时间戳带年份毫秒便于溯源）
logging buffer informational
service timestamps log datetime year msec

end
write

! 验证：show logging（手册 9.2.3）/ show logging syslog（9.2.6）
! 可选：logging event 把控制台/监控台操作指令也发往日志服务器（手册 9.1.5，需先配 logging 服务器）
! 来源：命令手册 9 系统日志管理 9.1.1~9.1.17 / 9.2，均已核实
```

## 8. OSPF

说明：router ospf 创建进程（手册 4.1.59，进程号 1~65535）；network 用反掩码宣告网段并指定区域（手册 4.1.46）；router-id 建议手工指定，修改会导致邻居重建。三层 VLAN 接口需先配好 IP。参数（网段/区域/router-id）按实际替换。

```
configure terminal

! 1) 三层接口（手册 interface vlan；上联互联口可用物理口三层模式或 VLAN 接口）
interface vlan 10
 ip address 192.168.10.1 255.255.255.0
 exit
interface vlan 100
 ip address 10.0.0.1 255.255.255.252
 exit

! 2) OSPF 进程（手册 4.1.59 router ospf / 4.1.60 router-id / 4.1.46 network area）
router ospf 1
 router-id 1.1.1.1
 network 192.168.10.0 0.0.0.255 area 0
 network 10.0.0.0 0.0.0.3 area 0
 exit

end
write

! 验证：show ip ospf neighbor（手册 4.2.20）/ show ip route ospf / show ip ospf interface（4.2.19）
! 手册核实：area-id 支持十进制或点分十进制；一个接口只能属于一个 OSPF 进程和区域
! 来源：命令手册 OSPF 章节 4.1.46 / 4.1.59 / 4.1.60、4.2 监控命令，均已核实
```

## 9. ACL（标准/扩展 + 应用）

说明：迈普 ACL 编号范围与 Cisco 不同：标准 1~1000、扩展 1001~2000（手册 10.1.23/10.1.24）；也可用名称（不能以数字开头）。ACL 末尾隐含 deny all，放行务必写全。应用：二层口/汇聚组/VLAN 用 ip access-group <id> in|out（手册 10.1.21）；三层接口 in/out/self 过滤上 CPU 报文（手册 10.1.22）。规则序号缺省从 10 步长 10 自动分配。参数（网段/端口/接口）按实际替换。

```
configure terminal

! 1) 标准 ACL：只匹配源地址（手册 10.1.24 创建 / 10.1.40 permit）
ip access-list standard 10
 permit 192.168.10.0 0.0.0.255
 exit

! 2) 扩展 ACL：协议+源目的+端口（手册 10.1.23 创建 / 10.1.39 permit；端口比较用 eq）
ip access-list extended 1001
 permit tcp 192.168.10.0 0.0.0.255 host 192.168.100.100 eq 80
 permit udp 192.168.10.0 0.0.0.255 host 192.168.100.100 eq 53
 permit icmp 192.168.10.0 0.0.0.255 any
 exit
! 手册核实：末尾隐含 deny 所有未匹配报文；如需放行其余流量须显式 permit ip any any

! 3) 应用到二层端口入方向（手册 10.1.21：in 过滤入方向所有报文，out 过滤出方向转发报文）
interface gigabitethernet 0/1
 ip access-group 1001 in
 exit

! 4) （可选）保护本机 CPU：三层接口 self 只过滤目的为本机的报文（手册 10.1.22）
interface vlan 100
 ip access-group 10 self
 exit

end
write

! 验证：show access-list（手册 10.2.4，可加编号如 show access-list 1001）/ show running-config
! 来源：命令手册 10.1 ACL 配置命令（10.1.21~10.1.24 / 10.1.39 / 10.1.40），均已核实
```

## 10. STP/RSTP/MSTP 生成树

说明：迈普用 spanning-tree 命令族（手册 10 生成树）：全局缺省未使能、端口缺省使能，须先 spanning-tree enable；模式缺省 MSTP，可选 stp/rstp/mstp（手册 10.1.17）。MST 域三要素（域名/修订级别/VLAN 映射）修改后必须 active configuration pending 激活，域内各设备三要素须一致。接终端的口设边缘端口。参数（域名/实例映射/优先级）按实际替换。

```
configure terminal

! 1) 全局使能与模式（手册 10.1.11 / 10.1.17：缺省 MSTP；改模式会引起协议重启、短暂中断）
spanning-tree enable
spanning-tree mode mstp

! 2) MST 域配置（手册 10.1.19 进入域模式 / 10.1.4 region-name / 10.1.3 revision-level / 10.1.2 instance vlan）
spanning-tree mst configuration
 region-name REGION1
 revision-level 1
 instance 1 vlan 10,20
 instance 2 vlan 30
 active configuration pending
 exit
! 手册核实：域参数修改不立即生效，必须 active configuration pending 激活；实例 0 为 CIST，缺省所有 VLAN 映射实例 0

! 3) 实例优先级（手册 10.1.24：0~61440 步长 4096，缺省 32768，值小优先；两台核心分别设 4096/8192 做负载分担）
spanning-tree mst instance 1 priority 4096
spanning-tree mst instance 2 priority 8192

! 4) 接入口设边缘端口（手册 10.1.30：仅限直连终端的口，收到 BPDU 会退化为非边缘口）
interface gigabitethernet 0/1
 spanning-tree portfast edgeport
 exit

end
write

! 验证：show spanning-tree mst / show spanning-tree mst configuration / show spanning-tree detail（手册 10.2）
! 仅需 RSTP 时：spanning-tree enable + spanning-tree mode rstp，无需 MST 域配置
! 来源：命令手册 10 生成树（10.1.1~10.1.37 / 10.2），均已核实
```

## 11. VRRP 网关冗余

说明：迈普标准 VRRP 在 VLAN 接口下配置（手册 5 VRRP）：vrrp <vrid> ip <虚拟IP> 即使能；虚拟 IP 须与接口 IP 同网段；优先级 1~254 缺省 100，值大优先；抢占缺省开启；track 上行口 down 时缺省降优先级 10。两台设备 vrid/虚拟 IP/通告周期须一致。参数（VLAN/IP/优先级）按实际替换。

```
! ===== 主设备（Master） =====
configure terminal
interface vlan 10
 ip address 192.168.10.2 255.255.255.0
 vrrp 1 ip 192.168.10.1
 vrrp 1 priority 120
 vrrp 1 preempt
 vrrp 1 timers advertise 1
 vrrp 1 track vlan 100 30
 exit
end
write

! ===== 备设备（Backup） =====
configure terminal
interface vlan 10
 ip address 192.168.10.3 255.255.255.0
 vrrp 1 ip 192.168.10.1
 vrrp 1 priority 100
 vrrp 1 preempt
 vrrp 1 timers advertise 1
 exit
end
write

! 手册核实（5.1.1~5.1.6）：vrid 1~255；priority 1~254 缺省 100；preempt 缺省启用；timers advertise 缺省 1 秒且组内各设备须一致；track <接口> [decrement] 缺省降 10，示例 vrrp 1 track vlan 2 20
! 可选认证：vrrp 1 authentication text <最长8字符>（手册 5.1.1，两端一致）
! 内网终端网关指向虚拟 IP 192.168.10.1
! 验证：show vrrp（手册 5.2.6）
! 来源：命令手册 5 VRRP（5.1.1~5.1.10 / 5.2.6），均已核实；手册另有 standby 命令族（类 HSRP），本例用标准 VRRP
```

## 12. 端口镜像

说明：monitor session 定义镜像会话（手册 5.1.1，会话号 1~64）：source 指定源口（可多口逗号分隔，both/tx/rx 选方向），destination 指定观察口（接抓包 PC）。支持 Local SPAN/RSPAN/ERSPAN。参数（会话号/源口/观察口）按实际替换。

```
configure terminal

! 1) 本地镜像：源口 0/1、0/2 双向流量镜像到观察口 0/3（手册 5.1.1 举例同款写法）
monitor session 1 source interface gigabitethernet 0/1,0/2 both
monitor session 1 destination interface gigabitethernet 0/3

! 2) （可选）只镜像接收方向：rx；只镜像发送方向：tx
! monitor session 2 source interface gigabitethernet 0/4 rx
! monitor session 2 destination interface gigabitethernet 0/5

end
write

! 验证：show monitor session（手册 5.2.3）
! 删除：no monitor session 1 / no monitor session all（手册核实：all 删全部会话）
! 手册核实：源端可为汇聚组 link-aggregation <id>；RSPAN 用 remote vlan <2~4094>，ERSPAN 用 destination type erspan-source source-ip ... destination-ip ...（跨三层抓包场景）
! 来源：命令手册 5 端口镜像（5.1.1 / 5.2.3），均已核实
```

## 13. IPSG 源地址校验

说明：迈普支持 IP Source Guard（手册 4 IP Source Guard）：接口下 ip verify source 使能（缺省关闭），无参数按 IP+VLAN 过滤，加 ip-mac 按 IP+MAC+VLAN 过滤；绑定表项=手工静态（ip source binding）+ DHCP Snooping 动态生成。防私接/仿冒 IP 常与 dhcp-snooping 配合。参数（MAC/VLAN/IP/接口）按实际替换。

```
configure terminal

! 1) 先启用 DHCP Snooping（动态绑定表项来源；手册 5.1.1，见示例 3）
dhcp-snooping
interface gigabitethernet 0/24
 dhcp-snooping trust
 exit

! 2) 接入口使能 IPSG（手册 4.1.2：ip-mac 为 IP+MAC+VLAN 严格过滤，任一不符即丢弃）
interface gigabitethernet 0/1
 ip verify source ip-mac
 exit

! 3) 静态绑定表项（手册 4.1.1：MAC 格式 xxxx.xxxx.xxxx；固定 IP 终端用静态，DHCP 终端靠动态表项）
interface gigabitethernet 0/1
 ip source binding 0001.7a00.0001 vlan 10 192.168.10.11
 exit

! 4) （可选）全局绑定（手册 4.1.3：source binding 同时开启全局 IPSG，对所有端口 ARP/IP 报文过滤）
! source binding 0001.7a00.0002 192.168.10.12

end
write

! 验证：show ip source guard（手册 4.2.3）
! 手册核实：静态表项在使能 Dynamic ARP Inspection 时还可作为 ARP 合法性检测依据；no ip source binding all 删除该口全部静态表项
! 来源：命令手册 4 IP Source Guard（4.1.1~4.1.3 / 4.2.3），均已核实
```

> AI生成