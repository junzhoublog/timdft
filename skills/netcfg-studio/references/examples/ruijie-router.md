# 锐捷 RSR 系列路由器参考示例库（RSR20 / RSR30 / RSR50，RGOS）

> 来源：V1.0 现网实战示例 + 厂商命令大全（RSR 与锐捷交换机同属 RGOS，语法基本一致）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：configure terminal 进入、interface GigabitEthernet 0/1、show running-config 查看、write 保存；注释用 !。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 开启 SSH 登录 |
| 2 | DHCP 服务器 |
| 3 | NAT 配置（Easy IP + 静态端口映射） |
| 4 | OSPF |
| 5 | 静态路由 |
| 6 | PPPoE 拨号上网（dialer + NAT） |
| 7 | NAT 地址池 + 静态映射（permit-inside） |
| 8 | 策略路由（route-map + ip policy） |
| 9 | GRE 隧道（分支与总部互联） |
| 10 | IPSec site-to-site VPN（预共享密钥） |
| 11 | OSPF 路由汇总（域内 area range + 域外 summary-address） |
| 12 | BGP 基础（IBGP/EBGP 邻居） |
| 13 | ACL 接口过滤（扩展 ACL + 时间段） |
| 14 | SNMPv3 与 Trap |
| 15 | NTP 客户端 |
| 16 | Syslog 日志主机 |

## 1. 开启 SSH 登录

说明：先 enable secret 再开 SSH；VTY 用 login local 走本地账号；与锐捷交换机写法一致。ip ssh time-out/authentication-retries 为现网常用参数（手册未收录，刷入前可用 ? 核实）。

```
configure terminal
hostname RSR-01

! 1) 特权密码与本地用户
enable secret level 15 Admin@12345
username netadmin privilege 15 password Admin@12345

! 2) 开启 SSH 服务
enable service ssh-server
crypto key generate rsa modulus 2048
! 手册口径：crypto key generate rsa 后交互输入模数（How many bits in the modulus[512]: 2048）；不支持内联 modulus 时改用交互式
ip ssh version 2
ip ssh authentication-retries 3
ip ssh time-out 60

! 3) VTY 只允许 SSH 登录
line vty 0 4
 login local
 transport input ssh
 exec-timeout 10 0
 exit

! 4) 关闭 Telnet
no enable service telnet-server

end
write

! 验证：show ip ssh / show users
```

## 2. DHCP 服务器

说明：锐捷用 service dhcp + ip dhcp pool；网关在三层接口上。

```
configure terminal
service dhcp

! 1) 内网网关接口
interface GigabitEthernet 0/1
 ip address 192.168.10.1 255.255.255.0
 exit

! 2) 地址池
ip dhcp pool vlan10
 network 192.168.10.0 255.255.255.0
 default-router 192.168.10.1
 dns-server 114.114.114.114 223.5.5.5
 lease 3 0 0
 exit
ip dhcp excluded-address 192.168.10.1 192.168.10.20

end
write

! 验证：show ip dhcp binding / show ip dhcp server statistics
```

## 3. NAT 配置（Easy IP + 静态端口映射）

说明：RSR 的 NAT 分 inside/outside 接口；ip nat inside source list ... interface ... overload 做 Easy IP；静态映射发布内网服务器。

```
configure terminal

! 1) 允许做 NAT 的内网网段
ip access-list standard NAT-ACL
 permit 192.168.10.0 0.0.0.255
 exit

! 2) 内外网接口标记
interface GigabitEthernet 0/1
 ip nat inside
 exit
interface GigabitEthernet 0/0
 ip address 202.100.1.10 255.255.255.252
 ip nat outside
 exit

! 3) Easy IP：复用出接口地址
ip nat inside source list NAT-ACL interface GigabitEthernet 0/0 overload

! 4) 静态端口映射：公网 8080 → 内网服务器 80
ip nat inside source static tcp 192.168.10.100 80 202.100.1.10 8080

end
write

! 验证：show ip nat translations / show ip nat statistics
```

## 4. OSPF

说明：router ospf 进程下 network 宣告（反掩码 + area）；router-id 建议手工指定。

```
configure terminal
router ospf 1
 router-id 1.1.1.1
 network 192.168.10.0 0.0.0.255 area 0
 network 10.0.0.0 0.0.0.3 area 0
 exit

end
write

! 验证：show ip ospf neighbor / show ip route ospf
```

## 5. 静态路由

说明：缺省路由指向运营商网关；distance 值越大优先级越低，可做浮动备份。

```
configure terminal

! 1) 缺省路由
ip route 0.0.0.0 0.0.0.0 202.100.1.9

! 2) 明细路由
ip route 172.16.20.0 255.255.255.0 10.0.0.2

! 3) 浮动备份路由
ip route 172.16.20.0 255.255.255.0 10.0.0.6 100

end
write

! 验证：show ip route
```

## 6. PPPoE 拨号上网（dialer + NAT）

说明：外网物理口 pppoe enable + pppoe-client dial-pool-number 绑定 dialer；dialer 口 encapsulation ppp + chap/pap 账号 + ip address negotiate 协商地址；NAT 复用 dialer 口，默认路由指向 dialer（来源：锐捷RSR系列路由器产品一本通V5.4）。账号/密码/网段按实际替换。

```
configure terminal

! 1) 内网口
interface FastEthernet 0/1
 ip address 192.168.10.1 255.255.255.0
 ip nat inside
 exit

! 2) 拨号 dialer 口
interface dialer 0
 encapsulation ppp
 ppp chap hostname abcd
 ppp chap password 1234567
 ppp pap sent-username abcd password 1234567
 ip address negotiate
 dialer pool 5
 ip nat outside
 mtu 1492
 exit

! 3) 外网物理口启用 PPPoE 客户端
interface FastEthernet 0/0
 pppoe enable
 pppoe-client dial-pool-number 5 no-ddr
 exit

! 4) NAT + 默认路由
access-list 100 permit ip any any
ip nat inside source list 100 interface dialer 0 overload
ip route 0.0.0.0 0.0.0.0 dialer 0

! 5) 内网 DHCP（可选）
service dhcp
ip dhcp pool ruijie
 network 192.168.10.0 255.255.255.0
 dns-server 114.114.114.114 8.8.8.8
 default-router 192.168.10.1
 exit

end
write

! 验证：show ip nat translations / show interfaces dialer 0
```

## 7. NAT 地址池 + 静态映射（permit-inside）

说明：ip nat pool 定义公网地址池（起止可不连续、可与外网口不同网段）；ip nat inside source list ... pool ... overload 做地址池 NAT；静态映射建议加 permit-inside，让内网 PC 经公网地址访问内网服务器（来源：锐捷RSR系列路由器产品一本通V5.4）。参数按实际替换。

```
configure terminal

! 1) 内外网接口标记
interface GigabitEthernet 0/0
 ip nat inside
 exit
interface GigabitEthernet 0/1
 ip nat outside
 exit

! 2) 匹配内网流量
ip access-list standard 10
 10 permit 172.16.1.0 0.0.0.255
 exit

! 3) 公网地址池（起止可不连续）
ip nat pool ruijie netmask 255.255.255.0
 address 192.168.2.10 192.168.2.11
 address 192.168.2.15 192.168.2.15
 exit

! 4) 地址池 NAT（overload 复用，解决公网地址不足）
ip nat inside source list 10 pool ruijie overload

! 5) 静态一对一映射 / 端口映射（permit-inside 允许内网经公网地址访问）
ip nat inside source static 172.16.1.100 192.168.2.168 permit-inside
ip nat inside source static tcp 172.16.1.100 80 192.168.2.168 80 permit-inside

end
write

! 验证：show ip nat translations / show ip nat statistics
```

## 8. 策略路由（route-map + ip policy）

说明：ACL 匹配流量，route-map 用 set ip next-hop 强制下一跳，应用到入接口 ip policy route-map（只能 in 方向，out 方向不生效）；未匹配流量走正常 IP 路由（来源：锐捷RSR系列路由器产品一本通V5.4）。参数按实际替换。

```
configure terminal

! 1) ACL 匹配不同内网网段
ip access-list standard 10
 10 permit 172.16.1.0 0.0.0.255
 exit
ip access-list standard 20
 10 permit 172.16.2.0 0.0.0.255
 exit

! 2) route-map 强制下一跳（从上往下匹配，命中即转发）
route-map ruijie permit 10
 match ip address 10
 set ip next-hop 192.168.2.2
 exit
route-map ruijie permit 20
 match ip address 20
 set ip next-hop 192.168.3.2
 exit

! 3) 应用到入接口（必须 in 方向）
interface GigabitEthernet 0/0
 ip policy route-map ruijie
 exit

end
write

! 验证：traceroute 100.1.1.1 source 172.16.1.1
```

## 9. GRE 隧道（分支与总部互联）

说明：interface tunnel 配隧道地址，tunnel source/destination 指定源/目公网地址（源可用接口或 IP）；两端内网路由指向 tunnel；也可跑 OSPF 动态学习（来源：锐捷RSR系列路由器产品一本通V5.4，4G 分支组网案例）。参数按实际替换。

```
! ===== 分支路由器（4G 拨入公网）=====
configure terminal
interface tunnel 0
 ip address 172.16.100.2 255.255.255.0
 tunnel source cellular 0/0
 tunnel destination 10.0.0.1
 exit
ip route 0.0.0.0 0.0.0.0 cellular 0/0
ip route 192.168.2.0 255.255.255.0 tunnel 0
end
write

! ===== 总部汇聚路由器 =====
configure terminal
interface GigabitEthernet 0/0
 ip address 10.0.0.1 255.255.255.0
 exit
interface GigabitEthernet 0/1
 ip address 192.168.2.1 255.255.255.0
 exit
interface tunnel 0
 ip address 172.16.100.1 255.255.255.0
 tunnel source 10.0.0.1
 tunnel destination 202.102.13.4
 exit
ip route 0.0.0.0 0.0.0.0 GigabitEthernet 0/0 10.0.0.2
ip route 192.168.1.0 255.255.255.0 tunnel 0
end
write

! 验证：show interfaces tunnel 0 / ping 172.16.100.1
```

## 10. IPSec site-to-site VPN（预共享密钥）

说明：crypto isakmp policy（加密+预共享认证）+ crypto isakmp key + crypto ipsec transform-set + crypto map（set peer / set transform-set / match address 感兴趣流），应用到出接口；两端密钥/转换集必须一致，互访网段不能重叠（来源：锐捷RSR系列路由器产品一本通V5.4）。参数按实际替换。

```
configure terminal

! 1) 感兴趣流（分支内网→总部内网）
access-list 101 permit ip 192.168.1.0 0.0.0.255 192.168.0.0 0.0.0.255

! 2) ISAKMP 策略 + DPD 探测 + 预共享密钥
crypto isakmp keepalive 5 periodic
crypto isakmp policy 1
 authentication pre-share
 encryption 3des
 exit
crypto isakmp key 0 ruijie address 10.0.0.1

! 3) IPSec 转换集（esp 封装 des 加密 + MD5 校验）
crypto ipsec transform-set myset esp-des esp-md5-hmac

! 4) 加密图（peer 为总部公网地址/VRRP 虚IP）
crypto map mymap 5 ipsec-isakmp
 set peer 10.0.0.1
 set transform-set myset
 match address 101
 exit

! 5) 应用到出接口
interface dialer 0
 crypto map mymap
 exit

! 6) 总部网段路由指向出接口
ip route 192.168.0.0 255.255.255.0 dialer 0

end
write

! 验证：show crypto isakmp sa / show crypto ipsec sa
```

## 11. OSPF 路由汇总（域内 area range + 域外 summary-address）

说明：ABR 上用 area <区域> range 汇总域内路由（area 须为路由起源区域）；ASBR 上用 summary-address 汇总重分发进来的外部路由（只能在外部路由重分发进来的 ASBR 上做）（来源：锐捷RSR系列路由器产品一本通V5.4）。参数按实际替换。

```
configure terminal

! 1) ABR 汇总域内路由（把 area 2 的 10.4.1.0/24 汇总成 10.4.0.0/16）
router ospf 1
 area 2 range 10.4.0.0 255.255.0.0
 exit

! 2) ASBR 汇总域外路由（汇总重分发进来的静态路由）
router ospf 1
 summary-address 10.1.0.0 255.255.0.0
 exit

end
write

! 验证：show ip route ospf
```

## 12. BGP 基础（IBGP/EBGP 邻居）

说明：router bgp + bgp router-id；neighbor remote-as 建邻（同 AS 为 IBGP、异 AS 为 EBGP），update-source Loopback 0 用环回口建邻，EBGP 非直连加 ebgp-multihop；no bgp default ipv4-unicast 关闭默认单播激活后，须在 address-family ipv4 下 network 宣告 + neighbor activate（来源：锐捷RSR系列路由器产品一本通V5.4，源自 MPLS VPN 案例的 BGP 部分）。参数按实际替换。

```
configure terminal
router bgp 100
 bgp router-id 3.3.3.3
 no bgp default ipv4-unicast
 bgp log-neighbor-changes
 neighbor 2.2.2.2 remote-as 100
 neighbor 2.2.2.2 update-source Loopback 0
 neighbor 4.4.4.4 remote-as 100
 neighbor 4.4.4.4 update-source Loopback 0
 neighbor 6.6.6.6 remote-as 200
 neighbor 6.6.6.6 ebgp-multihop 255
 neighbor 6.6.6.6 update-source Loopback 0
 address-family ipv4
  network 2.2.2.2 mask 255.255.255.255
  network 3.3.3.3 mask 255.255.255.255
  neighbor 4.4.4.4 activate
  exit-address-family
 exit
end
write

! 验证：show bgp ipv4 unicast summary / show ip route bgp
```

## 13. ACL 接口过滤（扩展 ACL + 时间段）

说明：ip access-list extended 建扩展 ACL（规则带序号），接口下 ip access-group <id> in 调用；ACL 末尾隐含 deny any，必须显式配 permit ip any any 放行其余流量；可关联 time-range 时间段只在指定时段生效（periodic daily 定义每日时段）。标准 ACL 用 ip access-list standard，permit host <ip> 匹配单主机（来源：锐捷RSR系列路由器产品一本通V5.4，时间段 ACL 章节行号 17530-17558、语音报文过滤行号 5065-5072、标准 ACL 行号 2675-2677）。网段/时段/接口按实际替换。

```
configure terminal

! 1) （可选）定义时间段：上班时间禁止上网
time-range work
 periodic daily 9:00 to 12:30
 periodic daily 14:00 to 18:30
 exit

! 2) 扩展 ACL：时段内拒绝内网网段访问外网，其余放行（permit 必配）
ip access-list extended 100
 10 deny ip 192.168.1.0 0.0.0.255 any time-range work
 20 permit ip any any
 exit

! 3) 内网口入方向调用
interface GigabitEthernet 0/1
 ip access-group 100 in
 exit

! 标准 ACL 写法（匹配单主机，供 NAT/管理控制等调用）：
! ip access-list standard 1
!  10 permit host 100.1.1.1
!  exit

end
write

! 验证：show access-lists（active/inactive 显示时段生效状态）/ show ip access-group
! 注：不关联时间段则去掉 time-range work，ACL 全天生效
```

## 14. SNMPv3 与 Trap

说明：RSR 的 SNMPv3 用 snmp-server group <组> v3 priv read <视图> write <视图> + snmp-server user <用户> <组> v3 auth md5 <认证密码> priv des56 <加密密码>（手册口径 MD5+DES56）；视图用 snmp-server view <名> <OID> include，default 为缺省全视图；Trap 目的主机用 snmp-server host <ip> traps version 3 priv <用户>，并 snmp-server enable traps 开启上报（来源：锐捷RSR系列路由器产品一本通V5.4，SNMPv3 配置章节，行号 3397-3487）。密码/地址/视图按实际替换。

```
configure terminal

! 1) MIB 视图（按需限定范围；default 为全视图）
snmp-server view view1 1.3.6.1.2.1.1 include
snmp-server view view2 1.3.6.1.2.1.1.4.0 include

! 2) v3 组（priv 认证+加密）与用户（auth md5 + priv des56，手册口径）
snmp-server group g1 v3 priv read view1 write view2
snmp-server user user1 g1 v3 auth md5 Snmp@Auth123 priv des56 Snmp@Priv123

! 3) Trap 目的主机（version 3 priv 关联用户名）+ 开启上报
snmp-server host 192.168.3.2 traps version 3 priv user1
snmp-server enable traps

end
write

! 验证：show snmp user / show snmp group / show snmp view
! 注：只读监控可去掉 write 视图；读写视图用 default 则不限 OID 范围
```

## 15. NTP 客户端

说明：RSR 用 ntp server <ip> 指定时间服务器，ntp update-calendar 同步硬件时钟（断电重启后保留同步时间）；可用 source loopback 0 指定发包源接口；时钟 timezone 用 clock timezone BJ 8 0（东八区，无 add 关键字）；可选 MD5 认证：ntp authenticate + ntp authentication-key <id> md5 <密钥> + ntp trusted-key <id>，server 后加 key <id>（来源：锐捷RSR系列路由器产品一本通V5.4，NTP 配置章节行号 32617-32672、时区设置行号 6779）。服务器/密钥按实际替换。

```
configure terminal

! 1) 时区（北京时间东八区，无 add）
clock timezone BJ 8 0

! 2) NTP 客户端 + 硬件时钟同步
ntp server 192.168.2.1
ntp update-calendar

! 3) （可选）指定源接口
! ntp server 192.168.2.1 source loopback 0

! 4) （可选）MD5 认证：两端密钥一致
ntp authenticate
ntp authentication-key 6 md5 Ntp@Key123
ntp trusted-key 6
ntp server 192.168.2.1 key 6

end
write

! 验证：show clock 确认时间同步（NTP 状态可用 show ntp status，以设备 ? 为准）
! 注：RSR 也可作 NTP 服务器（ntp master），现网一般用专用时间服务器
```

## 16. Syslog 日志主机

说明：RSR 用 logging on 总开关（缺省开启）+ logging server <ip> 指定日志主机 + logging trap <级别> 控制上报级别（数字 0-7，7 含 debug）；logging source interface 指定发包源接口；logging buffered <字节数> <级别> 设内存缓冲（掉电丢失，排障建议另配 logging file flash:log 落盘）；发日志必须开时间戳 service timestamps log datetime msec；logging userinfo command-log 可把 CLI 操作记入日志（来源：锐捷RSR系列路由器产品一本通V5.4，日志配置章节，行号 41584-41628）。地址/级别/缓冲按实际替换。

```
configure terminal
logging on

! 1) 日志主机与上报级别（6=informational，7=含 debug）
logging server 192.168.1.2
logging trap 6
logging source interface loopback 0

! 2) 内存缓冲（手册示例 1000000 字节级别 7；按内存合理规划）
logging buffered 131072 6

! 3) 时间戳（必配，否则日志无时间信息）
service timestamps log datetime msec

! 4) （可选）CLI 操作记入日志 / 日志落盘 flash（排障建议）
logging userinfo command-log
! logging file flash:log 6000000 7

end
write

! 验证：show logging
! 注：telnet/ssh 远程登录默认不显示日志，特权模式 terminal monitor 开启实时显示
```

> AI生成