# 迈普 MP2900 路由器参考示例库（MyPower MP2900 系列，MyPower-R OS）

> 来源：《MP2900系列路由器命令手册V5.2》《MP2900系列路由器配置手册V5.2》（厂商命令大全提取文本核实）。
> 示例仅作命令写法与视图层级参考：参数一律按实际需求替换，不要照抄示例值。

**本厂商语法要求**：configure terminal 进入、interface gigabitethernet 0（MP2900 接口为单编号 gi0/gi1，不是交换机的 0/1 格式）、show running-config 查看、write 保存；注释用 !。以下命令均已按手册核实；本地用户用 user 而非 username，不要凭 Cisco 经验类推。

## 目录

| 编号 | 场景 |
|---|---|
| 1 | 开启 SSH 登录 |
| 2 | DHCP 服务器 |
| 3 | NAT 配置（Easy IP + 静态端口映射） |
| 4 | OSPF |
| 5 | 静态路由 |
| 6 | ACL（标准/扩展 + 应用） |
| 7 | BGP |
| 8 | GRE 隧道 |
| 9 | IPSec VPN（crypto tunnel/policy 模型） |
| 10 | SNMPv3 |
| 11 | NTP 时间同步 |
| 12 | Syslog 日志服务器 |

## 1. 开启 SSH 登录

说明：本地用户用 user 命令 + ip ssh server 使能 SSH（配置手册 SSH 服务器示例即此三步，密钥自动生成）；VTY 用 login local。

```
configure terminal
hostname MP2900-01

! 1) 本地用户（手册 3.1.21 user：password 0 为明文密码，privilege 缺省 1，需显式提权）
user admin password 0 Admin@1234
user admin privilege 15

! 2) 开启 SSH（手册 2.1.1：ip ssh server 缺省仅支持 SSHv2，可加 listen-port 改端口）
ip ssh server
! 手册核实：SSH 密钥自动生成，无需手工生成；crypto key generate rsa 用于 IKE，模数交互式输入（512~2048），无 modulus 参数；无 ip ssh version 命令

! 3) 关闭 Telnet，只保留 SSH（手册 2.1.6 telnet server；无 transport input 命令）
telnet server disable

! 4) VTY 本地认证（配置手册示例用 line vty 0 15；SSH 缺省即 login local）
line vty 0 15
 login local
 exec-timeout 10 0
 exit

end
write

! 验证：show users（手册无 show ip ssh 命令）
```

## 2. DHCP 服务器

说明：ip dhcp service 开启 DHCP 服务（手册 6.1.23，缺省已开启）+ ip dhcp pool；网关在三层接口上。

```
configure terminal
ip dhcp service

! 1) 内网网关接口（MP2900 接口为单编号：gigabitethernet0、gigabitethernet1）
interface gigabitethernet 0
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

! 验证：show ip dhcp binding / show ip dhcp pool-statistic
```

## 3. NAT 配置（Easy IP + 静态端口映射）

说明：迈普 NAT 写法与 Cisco 一致（手册 10.1.4~10.1.8 核实）：inside/outside 接口标记 + ip nat inside source list ... interface ... overload；注意 MP2900 接口为单编号。

```
configure terminal

! 1) 允许做 NAT 的内网网段
ip access-list standard NAT-ACL
 permit 192.168.10.0 0.0.0.255
 exit

! 2) 内外网接口标记
interface gigabitethernet 0
 ip nat inside
 exit
interface gigabitethernet 1
 ip address 202.100.1.10 255.255.255.252
 ip nat outside
 exit

! 3) Easy IP：复用出接口地址
ip nat inside source list NAT-ACL interface gigabitethernet 1 overload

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

## 6. ACL（标准/扩展 + 应用）

说明：与交换机同语法（命令手册 10.1 ACL 配置命令）：标准编号 1~1000、扩展 1001~2000，也可用名称（不能以数字开头）；末尾隐含 deny all。接口应用 ip access-group <id> in|out|self（手册 10.1.30）：in 过滤目的为本机报文（含组播/广播）和三层转发报文，self 只过滤目的为本机的报文，对二层转发无影响。注意 MP2900 接口单编号 gi0。参数（网段/端口/接口）按实际替换。

```
configure terminal

! 1) 标准 ACL：只匹配源地址（手册 10.1.32 创建 / permit 规则）
ip access-list standard 10
 permit 192.168.10.0 0.0.0.255
 exit

! 2) 扩展 ACL：只放行内网到服务器的 Web/DNS（手册 10.1.31 创建 / permit 规则；端口比较用 eq）
ip access-list extended 1001
 permit tcp 192.168.10.0 0.0.0.255 host 192.168.100.100 eq 80
 permit udp 192.168.10.0 0.0.0.255 host 192.168.100.100 eq 53
 permit icmp 192.168.10.0 0.0.0.255 any
 exit
! 手册核实：ACL 末尾隐含 deny 所有未匹配报文；需放行其余流量时显式 permit ip any any

! 3) 应用到内网口入方向（手册 10.1.30 举例：interface gigabitethernet 0 下 ip access-group 1001 in）
interface gigabitethernet 0
 ip access-group 1001 in
 exit

! 4) （可选）保护本机：只限制访问设备自身的流量（如只允许网管网段 SSH）
! ip access-list standard 20
!  permit 192.168.100.0 0.0.0.255
!  exit
! interface gigabitethernet 1
!  ip access-group 20 self
!  exit

end
write

! 验证：show access-list / show running-config
! 来源：命令手册 10.1 ACL 配置命令（10.1.30~10.1.32 / permit/deny 条目），均已核实
```

## 7. BGP

说明：router bgp <本端AS> 进入 BGP 模式（手册 5.1.34，AS 1~65535）；neighbor <ip> remote-as <对端AS> 建邻居（配置手册 7.3.1 实例同款）；network 用正掩码发布本地路由（手册 5.1.30，路由表中必须存在该非 BGP 路由）。IBGP 建议用 loopback 建邻 + update-source + next-hop-self。参数（AS/邻居/网段）按实际替换。

```
configure terminal

! 1) 互联口与环回口（MP2900 接口单编号）
interface gigabitethernet 1
 ip address 10.0.0.1 255.255.255.252
 exit
interface loopback 0
 ip address 1.1.1.1 255.255.255.255
 exit

! 2) BGP 进程与 EBGP 邻居（配置手册 7.3.1：router bgp 200 / neighbor 1.0.0.2 remote-as 100 / network 100.0.0.0 255.255.255.0）
router bgp 65001
 neighbor 10.0.0.2 remote-as 65002
 network 192.168.10.0 255.255.255.0
 exit

! 3) （可选）IBGP 用环回口建邻（配置手册 7.3.1 同款；需 IGP 先打通环回口路由）
! router bgp 65001
!  neighbor 2.2.2.2 remote-as 65001
!  neighbor 2.2.2.2 update-source loopback0
!  neighbor 2.2.2.2 next-hop-self
!  exit

end
write

! 验证：show ip bgp summary（配置手册 7.3.1 检验步骤）/ show ip bgp / show ip route
! 手册核实：缺省邻居在 IPv4 单播地址族下激活；非直连 EBGP 需 neighbor <ip> ebgp-multihop [ttl]（配置手册表 7-5）；network 掩码为正掩码（非 OSPF 反掩码）
! 来源：命令手册 5.1.30 network / 5.1.34 router bgp，配置手册 7.3.1 配置 BGP 基本功能实例，均已核实
```

## 8. GRE 隧道

说明：interface tunnel <0~1023> 创建隧道口（手册 12.1.1）；缺省工作模式即 GRE over IPv4（tunnel mode gre ip，手册 12.1.2）；tunnel source/destination 填两端公网地址（手册 12.1.6/12.1.3）；隧道口配私网 IP，去对端私网的路由出接口指 tunnel。两端对称配置。参数（公网/隧道/私网网段）按实际替换。

```
configure terminal

! 1) 公网出口（MP2900 接口单编号）
interface gigabitethernet 1
 ip address 202.100.1.10 255.255.255.252
 exit

! 2) GRE 隧道（配置手册 12.3.1 实例同款：tunnel source/destination + 隧道口 IP）
interface tunnel 0
 ip address 10.0.0.1 255.255.255.252
 tunnel source 202.100.1.10
 tunnel destination 202.100.2.10
 keepalive 5 2
 exit
! 手册核实（12.1.1 keepalive）：保活周期 5 秒重试 2 次，仅 GRE over IPv4 生效，不要求两端同时配；可选 tunnel key <值>（两端必须一致，手册 12.1.5）

! 3) 去对端私网的路由出接口指隧道（配置手册 12.3.1：ip route 192.168.100.0 255.255.255.0 tunnel1）
ip route 192.168.20.0 255.255.255.0 tunnel 0

end
write

! 对端镜像配置：tunnel source 202.100.2.10 / tunnel destination 202.100.1.10 / 隧道口 10.0.0.2，回程路由指 tunnel 0
! 验证：show gre kernel（配置手册 12.3.1：Tunnel state is active/up）/ show interface tunnel 0
! 手册核实：隧道两端不在同一网段时需配到对端隧道网段的静态路由；GRE 本身不加密，需加密时叠加 IPSec（见示例 9）
! 来源：命令手册 12 GRE（12.1.1~12.1.6）、隧道接口章节 12.1.1~12.1.2，配置手册 12.3.1 实例，均已核实
```

## 9. IPSec VPN（crypto tunnel/policy 模型）

说明：重要差异——迈普 MP2900 不用 Cisco 式 crypto isakmp policy / crypto map，而是 crypto ike proposal + crypto ipsec proposal + crypto ike key + crypto tunnel（隧道）+ crypto policy（安全策略 flow 关联隧道）模型（命令手册 9.1，配置手册实例核实）。两端提议/密钥/策略对称。手册示例算法为 3DES/SHA1，若设备支持更强算法按手册提议参数调整。参数（公网 IP/密钥/保护网段）按实际替换。

```
configure terminal

! 1) IKE 提议（手册 9.1.15；配置手册实例：encryption 3des）
crypto ike proposal ikepro
 encryption 3des
 exit

! 2) IPsec 提议（手册 9.1.26；配置手册实例：esp 3des sha1）
crypto ipsec proposal ippro
 esp 3des sha1
 exit

! 3) 预共享密钥（配置手册实例：crypto ike key admin any，any 允许所有对端；密钥按实际替换）
crypto ike key Ipsec@1234 any

! 4) IPSec 隧道（手册 9.1.33 crypto tunnel / 9.1.49 local / 9.1.53 peer / set 系列）
crypto tunnel tun1
 local address 202.100.1.10
 peer address 202.100.2.10
 set authentication preshared
 set ike proposal ikepro
 set ipsec proposal ippro
 set auto-up
 exit
! 手册核实：本端也可用 local interface gigabitethernet 1；对端为动态 IP 时用 peer any；set auto-up 自动发起协商

! 5) 安全策略：保护两端私网互访流量（手册 9.1.39 flow；配置手册实例同款）
crypto policy policy1
 flow 192.168.10.0 255.255.255.0 192.168.20.0 255.255.255.0 ip tunnel tun1
 exit
! 手册核实：flow 用正掩码；一条流可关联 1~4 个隧道做备份/负载分担；bypass 关键字允许无 SA 时明文转发（慎用）

end
write

! 对端镜像配置：local address 202.100.2.10 / peer address 202.100.1.10，flow 源目的网段对调
! 验证：show crypto ipsec sa（配置手册检验步骤：能看到 inbound/outbound esp sa 即隧道建立）
! 手册无 crypto isakmp policy / crypto map / match address 命令，不要凭 Cisco 经验类推
! 来源：命令手册 9.1（crypto ike proposal/ipsec proposal/tunnel/policy/flow/local/peer/set 系列），配置手册 IPSec 实例（crypto ike key admin any + crypto tunnel + crypto policy），均已核实
```

## 10. SNMPv3

说明：与交换机同语法（命令手册 8.1）：snmp-server start 使能（缺省关闭）→ 视图 → 组 → 用户；snmp-server host 仅支持 v1/v2c 团体名 Trap。参数（组名/用户名/密码/网管 IP）按实际替换。

```
configure terminal

! 1) 使能 SNMP（手册 8.1.16 snmp-server start：缺省关闭）
snmp-server start

! 2) 视图（手册 8.1.21：缺省已有 default 视图 OID 1.3.6.1 include）
snmp-server view viewAll 1.3.6.1 include

! 3) v3 组（手册 8.1.9：authpriv 认证+加密）
snmp-server group grp-v3 v3 authpriv read viewAll

! 4) v3 用户（手册 8.1.20：认证 md5/sha，加密仅 des；密码按实际替换）
snmp-server user nmsuser grp-v3 v3 auth sha Auth@1234 encrypt des Priv@1234

! 5) v2c Trap 上报（手册 8.1.11：host 仅支持 version 1/2；勿用默认团体字 public）
snmp-server host 192.168.100.100 traps Trap@1234 version 2
snmp-server enable traps
snmp-server trap-source 192.168.10.1
! 手册核实：trap-source 必须是设备已存在的接口 IP

end
write

! 验证：show snmp-server user / show snmp-server group / show snmp-server Host
! v3 Inform 上报链（AddressParam/TargetAddress/notify）写法同交换机示例 5，命令手册 8.1 同款
! 来源：命令手册 8.1 SNMP 配置命令（8.1.9/8.1.11/8.1.16/8.1.20/8.1.21），均已核实
```

## 11. NTP 时间同步

说明：路由器 clock timezone 支持 BEIJING 关键字直接设东 8 区（手册 7.1.3 举例即 clock timezone BEIJING，与交换机需带偏移 8 略有差异）；ntp server 即启用客户端（手册 4.1.8，version 缺省 4）。参数（服务器 IP）按实际替换。

```
configure terminal

! 1) 时区（手册 7.1.3：clock timezone BEIJING 或自定义名+偏移）
clock timezone BEIJING

! 2) NTP 服务器（手册 4.1.8：可配多台；version 1~4 缺省 4）
ntp server 192.168.100.10
ntp server 192.168.100.11

! 3) 指定 NTP 报文源接口（手册 4.1.9 举例：ntp source gigabitethernet0）
ntp source gigabitethernet0

! 4) （可选）NTP 认证（手册 4.1：authenticate + authentication-key + trusted-key，同交换机写法）
! ntp authenticate
! ntp authentication-key 1 md5 Ntp@1234
! ntp trusted-key 1

end
write

! 验证：show ntp status（手册 4.2.3：Clock is synchronized 表示已同步）
! 来源：命令手册 NTP 章节 4.1.8/4.1.9 / 4.2.3、系统时钟 7.1.3，均已核实
```

## 12. Syslog 日志服务器

说明：与交换机同语法（命令手册 9 系统日志）：logging <服务器IP> 指定日志服务器（条目名 logging logging-server，缺省 UDP 514、级别 5）；logging trap 缺省已开启；logging source-ip 指定源地址。参数（服务器 IP/源 IP）按实际替换。

```
configure terminal

! 1) 日志服务器（手册 9.1.12 举例：logging 192.168.1.101 port 524 informational；级别名 informational=6）
logging 192.168.100.100 informational

! 2) 日志发送开关（手册 9.1.18：缺省已开启）
logging trap

! 3) 指定日志源地址（手册 9.1.16：必须是设备已存在的接口 IP）
logging source-ip 192.168.10.1

! 4) 日志设施类型与时间戳（手册 9.1.7：缺省 local7；9.1.21：时间戳带年份毫秒）
logging facility local7
service timestamps log datetime year msec

end
write

! 验证：show logging（手册 9.2.2）
! 可选：logging buffer informational 调整内存日志级别；logging event 把操作指令发往日志服务器
! 来源：命令手册 9 系统日志（9.1.7/9.1.12/9.1.16/9.1.18/9.1.21 / 9.2.2），均已核实
```

> AI生成